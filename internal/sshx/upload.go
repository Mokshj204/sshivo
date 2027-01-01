package sshx

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"time"

	"github.com/pkg/sftp"
)

const (
	// Files from this size go to a temporary ".part" file first, which makes them resumable.
	defaultPartMin = 8 << 20

	// Data is sent in chunks. Within a chunk many writes are under way at once (up to 2 MB), so a
	// distant server does not slow things down; the next chunk starts when all of them have arrived.
	// Chunks start small and only grow while the link keeps up, so that the terminal, which shares
	// the connection, stays responsive on slow lines.
	chunkMin        = 256 << 10
	defaultChunkMax = 8 << 20
)

var errSourceChanged = errors.New("the file changed while it was being uploaded - upload it again")

// fileStamp tells whether a local file is still the one that was sent.
type fileStamp struct{ size, mtime int64 }

func stampOf(fi fs.FileInfo) fileStamp { return fileStamp{fi.Size(), fi.ModTime().UnixNano()} }

// partName is where an unfinished upload is kept. It depends on the local file, so a file that was
// edited in the meantime never continues an old upload.
func partName(target, local string, fi fs.FileInfo) string {
	if abs, err := filepath.Abs(local); err == nil {
		local = abs
	}
	sum := sha256.Sum256(fmt.Appendf(nil, "%s\n%d\n%d", local, fi.Size(), fi.ModTime().UnixNano()))
	return target + ".sshivo-" + hex.EncodeToString(sum[:4]) + ".part"
}

// Existing returns the names of the local items that are already present in remoteDir.
func (s *SFTPService) Existing(id string, locals []string, remoteDir string) ([]string, error) {
	cl, err := s.get(id)
	if err != nil {
		return nil, err
	}
	out := []string{}
	for _, l := range locals {
		name := filepath.Base(l)
		if _, err := cl.Lstat(path.Join(remoteDir, name)); err == nil {
			out = append(out, name)
		} else if !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
	}
	return out, nil
}

func (s *SFTPService) runUpload(ctx context.Context, x *xfer) error {
	t := x.snapshot()
	cl, err := s.get(t.SftpID)
	if err != nil {
		return err
	}
	var total int64
	_ = filepath.WalkDir(t.Source, func(_ string, d fs.DirEntry, err error) error {
		if err == nil && d.Type().IsRegular() {
			if fi, err := d.Info(); err == nil {
				total += fi.Size()
			}
		}
		return nil
	})
	x.update(func(t *Transfer) { t.Total = total })

	return filepath.WalkDir(t.Source, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		rel, err := filepath.Rel(t.Source, p)
		if err != nil {
			return err
		}
		remote := path.Join(t.Target, filepath.ToSlash(rel))
		if d.IsDir() {
			return cl.MkdirAll(remote)
		}
		if !d.Type().IsRegular() {
			return nil
		}
		fi, err := d.Info()
		if err != nil {
			return err
		}
		// Resuming a folder: skip what already arrived.
		if x.sent[rel] == stampOf(fi) {
			x.done.Add(fi.Size())
			return nil
		}
		if err := s.uploadFile(ctx, x, cl, p, remote); err != nil {
			return err
		}
		x.sent[rel] = stampOf(fi)
		return nil
	})
}

// uploadFile sends one file and makes sure all of it arrived.
func (s *SFTPService) uploadFile(ctx context.Context, x *xfer, cl *sftp.Client, local, remote string) error {
	in, err := os.Open(local) //nolint:gosec // a file the user chose to upload
	if err != nil {
		return err
	}
	defer in.Close()
	fi, err := in.Stat()
	if err != nil {
		return err
	}

	// A file that is replaced keeps its permissions, and a link keeps pointing to it.
	var old fs.FileInfo
	if st, err := cl.Lstat(remote); err == nil {
		if st.Mode()&fs.ModeSymlink != 0 {
			if real, err := cl.RealPath(remote); err == nil {
				remote = real
			}
			st, err = cl.Stat(remote)
		}
		if err == nil {
			old = st
		}
	}
	if old != nil && old.IsDir() {
		return fmt.Errorf("%s is a folder on the server", remote)
	}

	if fi.Size() >= s.partMin {
		part := partName(remote, local, fi)
		out, off, err := s.openPart(cl, part, fi.Size())
		if err == nil {
			return s.uploadPart(ctx, x, cl, in, fi, out, off, part, remote, old)
		}
		// No right to create files in that folder: overwriting the file itself may still be allowed.
	}

	out, err := cl.OpenFile(remote, os.O_WRONLY|os.O_CREATE|os.O_TRUNC)
	if err != nil {
		return err
	}
	if err := s.send(ctx, x, out, in, fi.Size()); err != nil {
		out.Close()
		return err
	}
	if err := out.Close(); err != nil {
		return err
	}
	if old == nil {
		setMode(cl, remote, fi)
	}
	return checkArrived(cl, in, remote, fi)
}

// openPart opens the temporary file, and finds out from where to continue.
func (s *SFTPService) openPart(cl *sftp.Client, part string, size int64) (*sftp.File, int64, error) {
	var off int64
	flags := os.O_WRONLY | os.O_CREATE
	if st, err := cl.Stat(part); err == nil && st.Size() <= size {
		// The last chunk may have holes, because its writes can arrive in any order. Send it again.
		off = max(0, st.Size()-s.chunkMax)
	}
	if off == 0 {
		flags |= os.O_TRUNC
	}
	out, err := cl.OpenFile(part, flags)
	if err != nil {
		return nil, 0, err
	}
	if _, err := out.Seek(off, io.SeekStart); err != nil {
		out.Close()
		return nil, 0, err
	}
	return out, off, nil
}

func (s *SFTPService) uploadPart(ctx context.Context, x *xfer, cl *sftp.Client, in *os.File, fi fs.FileInfo, out *sftp.File, off int64, part, remote string, old fs.FileInfo) error {
	if !s.claim(part) {
		out.Close()
		return errors.New("this file is already being uploaded there")
	}
	defer s.unclaim(part)

	err := func() error {
		if _, err := in.Seek(off, io.SeekStart); err != nil {
			return err
		}
		x.done.Add(off)
		return s.send(ctx, x, out, in, fi.Size()-off)
	}()
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		if x.discard.Load() || errors.Is(err, errSourceChanged) {
			_ = cl.Remove(part)
		}
		return err
	}
	if err := checkArrived(cl, in, part, fi); err != nil {
		_ = cl.Remove(part)
		return err
	}
	if old != nil {
		_ = cl.Chmod(part, old.Mode().Perm())
	} else {
		setMode(cl, part, fi)
	}
	if err := cl.PosixRename(part, remote); err == nil {
		return nil
	}
	// Servers without that extension cannot rename onto an existing file.
	if old != nil {
		if err := cl.Remove(remote); err != nil {
			return fmt.Errorf("could not replace %s: %w", remote, err)
		}
	}
	return cl.Rename(part, remote)
}

// send copies n bytes, adapting the chunk size to the speed of the link.
func (s *SFTPService) send(ctx context.Context, x *xfer, out *sftp.File, in io.Reader, n int64) error {
	src := &progressReader{ctx: ctx, s: s, x: x, r: in, last: time.Now()}
	chunk := int64(chunkMin)
	for n > 0 {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		want := min(chunk, n)
		start := time.Now()
		got, err := out.ReadFrom(&io.LimitedReader{R: src, N: want})
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err != nil {
			return err
		}
		if got < want {
			return errSourceChanged
		}
		n -= got
		switch took := time.Since(start); {
		case took < 400*time.Millisecond:
			chunk = min(chunk*2, s.chunkMax)
		case took > 1500*time.Millisecond:
			chunk = max(chunk/2, chunkMin)
		}
	}
	return nil
}

// progressReader counts what is read for the progress bar and stops when the transfer is cancelled.
type progressReader struct {
	ctx  context.Context
	s    *SFTPService
	x    *xfer
	r    io.Reader
	last time.Time
}

func (p *progressReader) Read(b []byte) (int, error) {
	if p.ctx.Err() != nil {
		return 0, p.ctx.Err()
	}
	n, err := p.r.Read(b)
	p.x.done.Add(int64(n))
	if time.Since(p.last) > 120*time.Millisecond {
		p.last = time.Now()
		p.s.emit(p.x)
	}
	return n, err
}

// checkArrived compares sizes, and notices when the local file changed halfway.
func checkArrived(cl *sftp.Client, in *os.File, remote string, fi fs.FileInfo) error {
	if now, err := in.Stat(); err != nil || stampOf(now) != stampOf(fi) {
		return errSourceChanged
	}
	st, err := cl.Stat(remote)
	if err != nil {
		return fmt.Errorf("could not check the uploaded file: %w", err)
	}
	if st.Size() != fi.Size() {
		return fmt.Errorf("the upload is incomplete: the server has %d of %d bytes", st.Size(), fi.Size())
	}
	return nil
}

// setMode copies the permissions to a new file. Windows has none to copy (Go reports "anyone may
// write" there), so the server's own default applies.
func setMode(cl *sftp.Client, remote string, fi fs.FileInfo) {
	if runtime.GOOS != "windows" {
		_ = cl.Chmod(remote, fi.Mode().Perm())
	}
}

// claim reserves a temporary file, so that two uploads never write to the same one.
func (s *SFTPService) claim(part string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.parts[part] {
		return false
	}
	s.parts[part] = true
	return true
}

func (s *SFTPService) unclaim(part string) {
	s.mu.Lock()
	delete(s.parts, part)
	s.mu.Unlock()
}

// Retry runs a failed or stopped upload again; large files continue where they stopped. sftpID is the
// connection to use; if it is gone, it is opened again.
func (s *SFTPService) Retry(ctx context.Context, id, sftpID string) error {
	s.mu.Lock()
	x := s.xfs[id]
	s.mu.Unlock()
	if x == nil {
		return errors.New("that transfer is no longer in the list")
	}
	if x.snapshot().Direction != "upload" {
		return errors.New("only uploads can be resumed")
	}
	if !s.alive(sftpID) {
		if _, err := s.Open(ctx, sftpID, x.host); err != nil {
			return err
		}
	}
	ctx, ok := s.requeue(x, sftpID)
	if !ok {
		return errors.New("that upload is already running")
	}
	s.emit(x)
	go s.run(ctx, x)
	return nil
}

// alive reports whether an SFTP connection really answers. Right after a connection is lost, it can
// still be listed for a moment.
func (s *SFTPService) alive(id string) bool {
	s.mu.Lock()
	ss := s.sess[id]
	s.mu.Unlock()
	if ss == nil {
		return false
	}
	if _, err := ss.client.Getwd(); err == nil {
		return true
	}
	// Give the SSH connection below a moment to notice as well, or the pool would hand it out again.
	select {
	case <-ss.conn.Done():
	case <-time.After(2 * time.Second):
	}
	return false
}

func (s *SFTPService) requeue(x *xfer, sftpID string) (context.Context, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	x.mu.Lock()
	defer x.mu.Unlock()
	if x.t.State != "error" && x.t.State != "cancelled" {
		return nil, false
	}
	x.t.State, x.t.Error, x.t.SftpID = "queued", "", sftpID
	x.discard.Store(false)
	x.done.Store(0)
	ctx, cancel := context.WithCancel(context.Background())
	x.cancel = cancel
	return ctx, true
}

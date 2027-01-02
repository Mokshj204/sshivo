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
	"strings"
	"time"

	"github.com/pkg/sftp"
)

var errRemoteChanged = errors.New("the file changed on the server while it was being downloaded - download it again")

// downloadPart is where an unfinished download is kept, next to the finished file. It depends on the
// server and on the size and time of the file there, so a changed file never continues an old download.
func downloadPart(local string, x *xfer, remote string, fi fs.FileInfo) string {
	sum := sha256.Sum256(fmt.Appendf(nil, "%s\n%d\n%s\n%d\n%d", x.host.Address, hostPort(x.host), remote, fi.Size(), fi.ModTime().Unix()))
	dir, name := filepath.Split(local)
	if len(name) > 200 { // file systems allow about 255 bytes
		name = strings.ToValidUTF8(name[:200], "")
	}
	return dir + name + ".sshivo-" + hex.EncodeToString(sum[:4]) + ".part"
}

// ExistingLocal returns the names of the remote items that are already present in the local folder.
func ExistingLocal(remotes []string, localDir string) ([]string, error) {
	out := []string{}
	for _, r := range remotes {
		name := path.Base(r)
		if !filepath.IsLocal(name) { // Download refuses it
			continue
		}
		if _, err := os.Lstat(filepath.Join(localDir, name)); err == nil {
			out = append(out, name)
		} else if !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
	}
	return out, nil
}

func (s *SFTPService) runDownload(ctx context.Context, x *xfer) error {
	t := x.snapshot()
	cl, err := s.get(t.SftpID)
	if err != nil {
		return err
	}
	// Links inside a folder are skipped, but one that was picked by name is followed.
	source := t.Source
	if st, err := cl.Lstat(source); err == nil && st.Mode()&fs.ModeSymlink != 0 {
		if source, err = cl.RealPath(source); err != nil {
			return err
		}
		if st, err := cl.Lstat(source); err != nil || st.Mode()&fs.ModeSymlink != 0 {
			return fmt.Errorf("could not follow the link %s", t.Source)
		}
	}
	var total int64
	w := cl.Walk(source)
	for w.Step() {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if w.Err() == nil && w.Stat().Mode().IsRegular() {
			total += w.Stat().Size()
		}
	}
	x.update(func(t *Transfer) { t.Total = total })

	// File names come from the server, which may be hostile: on Windows even "..\..\x" is a single
	// name to it. Everything is written through root, which refuses to leave the chosen folder.
	parent := filepath.Dir(t.Target)
	if err := os.MkdirAll(parent, 0o755); err != nil { //nolint:gosec // the user's own folder, normal permissions
		return err
	}
	root, err := os.OpenRoot(parent)
	if err != nil {
		return err
	}
	defer root.Close()

	w = cl.Walk(source)
	for w.Step() {
		if err := w.Err(); err != nil {
			return err
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		rel := strings.TrimPrefix(strings.TrimPrefix(w.Path(), source), "/")
		local := filepath.Join(filepath.Base(t.Target), filepath.FromSlash(rel))
		if w.Stat().IsDir() {
			if err := root.MkdirAll(local, 0o755); err != nil {
				return err
			}
			continue
		}
		if !w.Stat().Mode().IsRegular() {
			continue
		}
		// Resuming a folder: skip what already arrived.
		stamp := stampOf(w.Stat())
		if got, ok := x.sent[w.Path()]; ok && got == stamp {
			if st, err := root.Stat(local); err == nil && st.Size() == stamp.size {
				x.done.Add(stamp.size)
				continue
			}
		}
		if err := root.MkdirAll(filepath.Dir(local), 0o755); err != nil {
			return err
		}
		if err := s.downloadFile(ctx, x, cl, root, w.Path(), local); err != nil {
			return err
		}
		x.sent[w.Path()] = stamp
	}
	return nil
}

// downloadFile fetches one file into a temporary ".part" file and renames it when it is complete, so a
// broken download never damages an older copy. The part of a large file is kept, to continue from.
func (s *SFTPService) downloadFile(ctx context.Context, x *xfer, cl *sftp.Client, root *os.Root, remote, local string) error {
	in, err := cl.Open(remote)
	if err != nil {
		return err
	}
	defer in.Close()
	fi, err := in.Stat()
	if err != nil {
		return err
	}
	old, err := root.Stat(local)
	if err == nil && old.IsDir() {
		return fmt.Errorf("%s is a folder on this computer", local)
	}
	if err != nil {
		old = nil
	}

	part := downloadPart(local, x, remote, fi)
	key := filepath.Join(root.Name(), part)
	if !s.claim(key) {
		return errors.New("this file is already being downloaded there")
	}
	defer s.unclaim(key)

	large := fi.Size() >= s.partMin
	var off int64
	flags := os.O_WRONLY | os.O_CREATE
	if large {
		if st, err := root.Lstat(part); err == nil && st.Mode().IsRegular() && st.Size() <= fi.Size() {
			// The end may not have reached the disk if the computer lost power. Fetch it again.
			off = max(0, st.Size()-s.chunkMax)
		}
	}
	if off == 0 {
		flags |= os.O_TRUNC
	}
	out, err := root.OpenFile(part, flags, 0o666)
	if err != nil {
		return err
	}
	if large {
		err = s.receive(ctx, x, out, in, fi, off)
	} else {
		if err = s.copyProgress(ctx, x, out, in); err == nil {
			var st fs.FileInfo
			if st, err = out.Stat(); err == nil && st.Size() < fi.Size() {
				err = endedEarly(in, fi.Size())
			}
		}
	}
	if err == nil && large {
		err = out.Sync()
	}
	if cerr := out.Close(); err == nil {
		err = cerr // a full disk may only show up here
	}
	if err != nil {
		if !large || x.discard.Load() || errors.Is(err, errRemoteChanged) {
			_ = root.Remove(part)
		}
		return err
	}
	if old != nil && runtime.GOOS != "windows" {
		_ = root.Chmod(part, old.Mode().Perm())
	}
	if err := root.Rename(part, local); err != nil {
		if !large {
			_ = root.Remove(part)
		}
		return fmt.Errorf("could not save %s (is it open in another program?): %w", local, err)
	}
	return nil
}

// endedEarly explains why a file ended before its size. A lost connection can look like the normal end
// of a file, and must not be taken for one.
func endedEarly(in *sftp.File, size int64) error {
	now, err := in.Stat()
	if err != nil {
		return fmt.Errorf("the connection was lost during the download: %w", err)
	}
	if now.Size() < size {
		return errRemoteChanged
	}
	return errors.New("the server stopped sending before the end of the file")
}

// receive fetches a large file from off on. Like send, it adapts the chunk size to the speed of the
// link. Chunks are written in order, so the part file never has holes.
func (s *SFTPService) receive(ctx context.Context, x *xfer, out *os.File, in *sftp.File, fi fs.FileInfo, off int64) error {
	if _, err := out.Seek(off, io.SeekStart); err != nil {
		return err
	}
	x.done.Add(off)
	chunk := min(int64(chunkMin), s.chunkMax)
	var buf []byte
	last := time.Now()
	for off < fi.Size() {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		want := min(chunk, fi.Size()-off)
		if int64(len(buf)) < want {
			buf = make([]byte, want)
		}
		start := time.Now()
		n, err := in.ReadAt(buf[:want], off)
		if int64(n) < want {
			if err == nil || errors.Is(err, io.EOF) {
				return endedEarly(in, fi.Size())
			}
			return err
		}
		if _, err := out.Write(buf[:want]); err != nil {
			return err
		}
		off += want
		x.done.Add(want)
		if time.Since(last) > 120*time.Millisecond {
			last = time.Now()
			s.emit(x)
		}
		switch took := time.Since(start); {
		case took < 400*time.Millisecond:
			chunk = min(chunk*2, s.chunkMax)
		case took > 1500*time.Millisecond:
			chunk = max(chunk/2, chunkMin)
		}
	}
	// A log that only grew is fine: this is how it was when the download started.
	now, err := in.Stat()
	if err != nil {
		return fmt.Errorf("could not check the downloaded file: %w", err)
	}
	if now.Size() < fi.Size() || (now.Size() == fi.Size() && !now.ModTime().Equal(fi.ModTime())) {
		return errRemoteChanged
	}
	return nil
}

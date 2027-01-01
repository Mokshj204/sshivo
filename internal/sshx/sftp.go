package sshx

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/pkg/sftp"

	"sshivo/internal/model"
	"sshivo/internal/store"
)

// FileEntry is one row in a file browser (local or remote).
type FileEntry struct {
	Name    string `json:"name"`
	Path    string `json:"path"`
	Size    int64  `json:"size"`
	Mode    string `json:"mode"`
	Perm    uint32 `json:"perm"`
	IsDir   bool   `json:"isDir"`
	IsLink  bool   `json:"isLink"`
	ModTime int64  `json:"modTime"` // unix seconds
}

// Transfer is one queued upload or download (a file or a whole folder).
type Transfer struct {
	ID        string `json:"id"`
	SftpID    string `json:"sftpId"`
	Direction string `json:"direction"` // upload | download
	Name      string `json:"name"`
	Source    string `json:"source"`
	Target    string `json:"target"`
	Done      int64  `json:"done"`
	Total     int64  `json:"total"`
	State     string `json:"state"` // queued | running | done | error | cancelled
	Error     string `json:"error"`
}

type sftpSession struct {
	conn    *Lease
	client  *sftp.Client
	host    model.Host
	closing bool // close once its transfers are done
}

type xfer struct {
	mu     sync.Mutex // guards the mutable fields of t (State, Error, Total)
	t      Transfer
	done   atomic.Int64
	cancel context.CancelFunc // guarded by SFTPService.mu

	host    model.Host           // to connect again when resuming
	sent    map[string]fileStamp // files of an upload that arrived; only its own goroutine uses it
	discard atomic.Bool          // the user cancelled: do not keep the unfinished file
}

func (x *xfer) update(fn func(t *Transfer)) {
	x.mu.Lock()
	fn(&x.t)
	x.mu.Unlock()
}

func (x *xfer) snapshot() Transfer {
	x.mu.Lock()
	t := x.t
	x.mu.Unlock()
	t.Done = x.done.Load()
	return t
}

func (x *xfer) total() int64 {
	x.mu.Lock()
	defer x.mu.Unlock()
	return x.t.Total
}

// SFTPService manages SFTP connections and the transfer queue.
type SFTPService struct {
	env  *Env
	mu   sync.Mutex
	sess map[string]*sftpSession
	xfs  map[string]*xfer
	sem  chan struct{}

	parts             map[string]bool // temporary files being written
	partMin, chunkMax int64           // see upload.go; smaller in tests
}

func NewSFTPService(env *Env) *SFTPService {
	return &SFTPService{env: env, sess: map[string]*sftpSession{}, xfs: map[string]*xfer{}, sem: make(chan struct{}, 3), parts: map[string]bool{}, partMin: defaultPartMin, chunkMax: defaultChunkMax}
}

// Open connects to a host and returns the remote home directory.
func (s *SFTPService) Open(ctx context.Context, id string, h model.Host) (string, error) {
	conn, err := s.env.Acquire(ctx, "sftp:"+id, h)
	if err != nil {
		return "", err
	}
	cl, err := sftp.NewClient(conn.Client, sftp.UseConcurrentWrites(true), sftp.MaxConcurrentRequestsPerFile(64))
	if err != nil {
		conn.Close()
		return "", fmt.Errorf("the server did not start an SFTP subsystem: %w", err)
	}
	s.mu.Lock()
	if old := s.sess[id]; old != nil {
		old.client.Close()
		old.conn.Close()
	}
	s.sess[id] = &sftpSession{conn: conn, client: cl, host: h}
	s.mu.Unlock()
	go func() {
		<-conn.Done()
		s.mu.Lock()
		if cur := s.sess[id]; cur != nil && cur.conn == conn {
			delete(s.sess, id)
			s.mu.Unlock()
			s.env.Emit("sftp:closed:"+id, nil)
			return
		}
		s.mu.Unlock()
	}()
	home, err := cl.Getwd()
	if err != nil || home == "" {
		home = "/"
	}
	return home, nil
}

func (s *SFTPService) get(id string) (*sftp.Client, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	ss := s.sess[id]
	if ss == nil {
		return nil, errors.New("the SFTP connection is closed")
	}
	return ss.client, nil
}

// Has reports whether an SFTP connection with this id is open.
func (s *SFTPService) Has(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.sess[id] != nil
}

// Close disconnects and cancels the transfers that belong to it.
func (s *SFTPService) Close(id string) {
	s.mu.Lock()
	ss := s.sess[id]
	delete(s.sess, id)
	for _, x := range s.xfs {
		if x.snapshot().SftpID == id {
			x.cancel()
		}
	}
	s.mu.Unlock()
	if ss != nil {
		ss.client.Close()
		ss.conn.Close()
	}
}

// Count is the number of open SFTP connections.
func (s *SFTPService) Count() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.sess)
}

func (s *SFTPService) CloseAll() {
	s.mu.Lock()
	ids := make([]string, 0, len(s.sess))
	for id := range s.sess {
		ids = append(ids, id)
	}
	s.mu.Unlock()
	for _, id := range ids {
		s.Close(id)
	}
}

func entryOf(dir string, fi fs.FileInfo, join func(...string) string) FileEntry {
	return FileEntry{
		Name: fi.Name(), Path: join(dir, fi.Name()), Size: fi.Size(),
		Mode: fi.Mode().String(), Perm: uint32(fi.Mode().Perm()),
		IsDir: fi.IsDir(), IsLink: fi.Mode()&fs.ModeSymlink != 0,
		ModTime: fi.ModTime().Unix(),
	}
}

func sortEntries(es []FileEntry) {
	sort.Slice(es, func(i, j int) bool {
		if es[i].IsDir != es[j].IsDir {
			return es[i].IsDir
		}
		return strings.ToLower(es[i].Name) < strings.ToLower(es[j].Name)
	})
}

// List returns a remote directory. Symlinks to folders are shown as folders.
func (s *SFTPService) List(id, dir string) ([]FileEntry, error) {
	cl, err := s.get(id)
	if err != nil {
		return nil, err
	}
	infos, err := cl.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	out := make([]FileEntry, 0, len(infos))
	for _, fi := range infos {
		e := entryOf(dir, fi, path.Join)
		if e.IsLink {
			if t, err := cl.Stat(e.Path); err == nil {
				e.IsDir, e.Size = t.IsDir(), t.Size()
			}
		}
		out = append(out, e)
	}
	sortEntries(out)
	return out, nil
}

// RealPath resolves "." / ".." / relative paths on the server.
func (s *SFTPService) RealPath(id, p string) (string, error) {
	cl, err := s.get(id)
	if err != nil {
		return "", err
	}
	return cl.RealPath(p)
}

func (s *SFTPService) Mkdir(id, p string) error {
	cl, err := s.get(id)
	if err != nil {
		return err
	}
	return cl.MkdirAll(p)
}

func (s *SFTPService) Rename(id, from, to string) error {
	cl, err := s.get(id)
	if err != nil {
		return err
	}
	if err := cl.PosixRename(from, to); err != nil {
		return cl.Rename(from, to)
	}
	return nil
}

func (s *SFTPService) Chmod(id, p string, mode uint32) error {
	cl, err := s.get(id)
	if err != nil {
		return err
	}
	return cl.Chmod(p, fs.FileMode(mode))
}

// Delete removes files and folders (folders recursively).
func (s *SFTPService) Delete(id string, paths []string) error {
	cl, err := s.get(id)
	if err != nil {
		return err
	}
	for _, p := range paths {
		if p == "" || p == "/" {
			return errors.New("refusing to delete the root folder")
		}
		if err := cl.RemoveAll(p); err != nil {
			return fmt.Errorf("%s: %w", p, err)
		}
	}
	return nil
}

// ReadText reads a small remote file for quick viewing/editing (max 2 MiB).
func (s *SFTPService) ReadText(id, p string) (string, error) {
	cl, err := s.get(id)
	if err != nil {
		return "", err
	}
	f, err := cl.Open(p)
	if err != nil {
		return "", err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, 2<<20+1))
	if err != nil {
		return "", err
	}
	if len(b) > 2<<20 {
		return "", errors.New("file is larger than 2 MiB - download it instead")
	}
	return string(b), nil
}

// WriteText replaces a remote file's content.
func (s *SFTPService) WriteText(id, p, content string) error {
	cl, err := s.get(id)
	if err != nil {
		return err
	}
	f, err := cl.OpenFile(p, os.O_WRONLY|os.O_CREATE|os.O_TRUNC)
	if err != nil {
		return err
	}
	if _, err := f.Write([]byte(content)); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

// ---- transfers ----

func (s *SFTPService) emit(x *xfer) {
	s.env.Emit("transfer:update", x.snapshot())
}

// Upload queues local files/folders to be sent into remoteDir.
func (s *SFTPService) Upload(id string, locals []string, remoteDir string) ([]string, error) {
	if _, err := s.get(id); err != nil {
		return nil, err
	}
	var ids []string
	for _, l := range locals {
		ids = append(ids, s.queue(id, "upload", l, path.Join(remoteDir, filepath.Base(l))))
	}
	return ids, nil
}

// Download queues remote files/folders to be saved into localDir.
func (s *SFTPService) Download(id string, remotes []string, localDir string) ([]string, error) {
	if _, err := s.get(id); err != nil {
		return nil, err
	}
	var ids []string
	for _, r := range remotes {
		name := path.Base(r)
		if name == "." || !filepath.IsLocal(name) { // the name comes from the server
			return ids, fmt.Errorf("%q is not a safe file name on this computer", name)
		}
		ids = append(ids, s.queue(id, "download", r, filepath.Join(localDir, name)))
	}
	return ids, nil
}

func (s *SFTPService) queue(sid, dir, src, dst string) string {
	ctx, cancel := context.WithCancel(context.Background())
	name := filepath.Base(src)
	if dir == "download" {
		name = path.Base(src)
	}
	x := &xfer{cancel: cancel, sent: map[string]fileStamp{}, t: Transfer{ID: store.NewID(), SftpID: sid, Direction: dir, Name: name, Source: src, Target: dst, State: "queued"}}
	s.mu.Lock()
	if ss := s.sess[sid]; ss != nil {
		x.host = ss.host
	}
	s.xfs[x.t.ID] = x
	s.mu.Unlock()
	s.emit(x)
	go s.run(ctx, x)
	return x.t.ID
}

// run waits for a free slot, does the transfer and reports how it ended.
func (s *SFTPService) run(ctx context.Context, x *xfer) {
	t := x.snapshot()
	defer s.closeIfIdle(t.SftpID)
	select {
	case s.sem <- struct{}{}:
	case <-ctx.Done():
		x.update(func(t *Transfer) { t.State = "cancelled" })
		s.emit(x)
		return
	}
	defer func() { <-s.sem }()
	x.update(func(t *Transfer) { t.State = "running" })
	s.emit(x)
	var err error
	if t.Direction == "upload" {
		err = s.runUpload(ctx, x)
	} else {
		err = s.runDownload(ctx, x)
	}
	switch {
	case ctx.Err() != nil:
		x.update(func(t *Transfer) { t.State = "cancelled" })
	case err != nil:
		x.update(func(t *Transfer) { t.State, t.Error = "error", err.Error() })
	default:
		x.done.Store(x.total())
		x.update(func(t *Transfer) { t.State = "done" })
	}
	s.emit(x)
}

// CancelTransfer stops a transfer for good: an unfinished upload is removed from the server.
func (s *SFTPService) CancelTransfer(id string) { s.stop(id, true) }

// StopTransfer stops a transfer but keeps what was uploaded, so that it can be resumed.
func (s *SFTPService) StopTransfer(id string) { s.stop(id, false) }

func (s *SFTPService) stop(id string, discard bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if x := s.xfs[id]; x != nil {
		x.discard.Store(discard)
		x.cancel()
	}
}

// Active counts the transfers that are waiting or running.
func (s *SFTPService) Active() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.activeLocked("")
}

// activeLocked counts unfinished transfers of one connection ("" for all). s.mu must be held.
func (s *SFTPService) activeLocked(sid string) (n int) {
	for _, x := range s.xfs {
		if t := x.snapshot(); (sid == "" || t.SftpID == sid) && (t.State == "queued" || t.State == "running") {
			n++
		}
	}
	return n
}

// CloseWhenIdle disconnects as soon as the transfers on it are done.
func (s *SFTPService) CloseWhenIdle(id string) {
	s.mu.Lock()
	if ss := s.sess[id]; ss != nil {
		ss.closing = true
	}
	s.mu.Unlock()
	s.closeIfIdle(id)
}

func (s *SFTPService) closeIfIdle(id string) {
	s.mu.Lock()
	ss := s.sess[id]
	idle := ss != nil && ss.closing && s.activeLocked(id) == 0
	s.mu.Unlock()
	if idle {
		s.Close(id)
	}
}

// ClearFinished forgets completed/failed transfers.
func (s *SFTPService) ClearFinished() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for id, x := range s.xfs {
		switch x.snapshot().State {
		case "done", "error", "cancelled":
			delete(s.xfs, id)
		}
	}
}

// Transfers lists everything in the queue (for when the panel opens).
func (s *SFTPService) Transfers() []Transfer {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Transfer, 0, len(s.xfs))
	for _, x := range s.xfs {
		out = append(out, x.snapshot())
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// copyProgress copies src to dst, honouring cancellation and reporting progress.
func (s *SFTPService) copyProgress(ctx context.Context, x *xfer, dst io.Writer, src io.Reader) error {
	buf := make([]byte, 256<<10)
	last := time.Now()
	for {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		n, err := src.Read(buf)
		if n > 0 {
			if _, werr := dst.Write(buf[:n]); werr != nil {
				return werr
			}
			x.done.Add(int64(n))
			if time.Since(last) > 120*time.Millisecond {
				last = time.Now()
				s.emit(x)
			}
		}
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
	}
}

func (s *SFTPService) runDownload(ctx context.Context, x *xfer) error {
	cl, err := s.get(x.t.SftpID)
	if err != nil {
		return err
	}
	var total int64
	w := cl.Walk(x.t.Source)
	for w.Step() {
		if w.Err() == nil && !w.Stat().IsDir() {
			total += w.Stat().Size()
		}
	}
	x.update(func(t *Transfer) { t.Total = total })

	// File names come from the server, which may be hostile: on Windows even "..\\..\\x" is a single
	// name to it. Everything is written through root, which refuses to leave the chosen folder.
	parent := filepath.Dir(x.t.Target)
	if err := os.MkdirAll(parent, 0o755); err != nil { //nolint:gosec // the user's own folder, normal permissions
		return err
	}
	root, err := os.OpenRoot(parent)
	if err != nil {
		return err
	}
	defer root.Close()

	w = cl.Walk(x.t.Source)
	for w.Step() {
		if err := w.Err(); err != nil {
			return err
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		rel := strings.TrimPrefix(strings.TrimPrefix(w.Path(), x.t.Source), "/")
		local := filepath.Join(filepath.Base(x.t.Target), filepath.FromSlash(rel))
		if w.Stat().IsDir() {
			if err := root.MkdirAll(local, 0o755); err != nil {
				return err
			}
			continue
		}
		if !w.Stat().Mode().IsRegular() {
			continue
		}
		if err := root.MkdirAll(filepath.Dir(local), 0o755); err != nil {
			return err
		}
		in, err := cl.Open(w.Path())
		if err != nil {
			return err
		}
		out, err := root.Create(local)
		if err != nil {
			in.Close()
			return err
		}
		err = s.copyProgress(ctx, x, out, in)
		in.Close()
		if cerr := out.Close(); err == nil {
			err = cerr // a full disk may only show up here
		}
		if err != nil {
			_ = root.Remove(local)
			return err
		}
	}
	return nil
}

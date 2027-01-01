package sshx

import (
	"bytes"
	"crypto/rand"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/pkg/sftp"
)

// gate sits in front of the in-memory files. It counts bytes and can cut the line halfway.
type gate struct {
	sftp.FileWriter
	mu    sync.Mutex
	bytes int64
	after int64 // call cut once this many bytes have arrived
	cut   func()
}

type gateFile struct {
	io.WriterAt
	g *gate
}

func (g *gate) Filewrite(r *sftp.Request) (io.WriterAt, error) {
	w, err := g.FileWriter.Filewrite(r)
	return gateFile{w, g}, err
}

func (f gateFile) WriteAt(p []byte, off int64) (int, error) {
	f.g.mu.Lock()
	f.g.bytes += int64(len(p))
	var cut func()
	if f.g.cut != nil && f.g.bytes >= f.g.after {
		cut, f.g.cut = f.g.cut, nil
	}
	f.g.mu.Unlock()
	if cut != nil {
		cut()
	}
	return f.WriterAt.WriteAt(p, off)
}

func (g *gate) reset(after int64, cut func()) int64 {
	g.mu.Lock()
	defer g.mu.Unlock()
	n := g.bytes
	g.bytes, g.after, g.cut = 0, after, cut
	return n
}

func gated(t *testing.T) (*fullServer, *SFTPService, *gate) {
	t.Helper()
	srv, s := openSFTP(t)
	s.partMin, s.chunkMax = defaultPartMin/16, defaultChunkMax/16
	s.Close("f")
	g := &gate{FileWriter: srv.files.FilePut}
	srv.snapshot(func() { srv.files.FilePut = g })
	if _, err := s.Open(testCtx(t), "f", srv.host("sftp", "password")); err != nil {
		t.Fatal(err)
	}
	return srv, s, g
}

func bigFile(t *testing.T, size int) (string, []byte) {
	t.Helper()
	b := make([]byte, size)
	_, _ = rand.Read(b)
	p := filepath.Join(t.TempDir(), "big.iso")
	if err := os.WriteFile(p, b, 0o600); err != nil {
		t.Fatal(err)
	}
	return p, b
}

func remoteFile(t *testing.T, s *SFTPService, id, p string) []byte {
	t.Helper()
	cl, err := s.get(id)
	if err != nil {
		t.Fatal(err)
	}
	f, err := cl.Open(p)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	b, err := io.ReadAll(f)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func names(t *testing.T, s *SFTPService, id, dir string) string {
	t.Helper()
	es, err := s.List(id, dir)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range es {
		out = append(out, e.Name)
	}
	return strings.Join(out, " ")
}

func upload(t *testing.T, s *SFTPService, p, dir string) string {
	t.Helper()
	ids, err := s.Upload("f", []string{p}, dir)
	if err != nil {
		t.Fatal(err)
	}
	return ids[0]
}

// unit stands for a megabyte: with the smaller limits set in gated, everything happens at 1/16 scale.
const unit = 64 << 10

func TestUploadResumesAfterALostConnection(t *testing.T) {
	srv, s, g := gated(t)
	p, want := bigFile(t, 40*unit)
	if err := s.WriteText("f", "/big.iso", "the old version"); err != nil {
		t.Fatal(err)
	}
	g.reset(30*unit, srv.dropAll)
	id := upload(t, s, p, "/")
	if x := finished(t, s, id); x.State != "error" {
		t.Fatalf("after losing the connection: %+v", x)
	}
	g.reset(0, nil)

	// The connection is opened again on its own.
	if err := s.Retry(testCtx(t), id, "f"); err != nil {
		t.Fatal(err)
	}
	if x := finished(t, s, id); x.State != "done" || x.Done != 40*unit {
		t.Fatalf("resumed: %+v", x)
	}
	if sent := g.reset(0, nil); sent > 25*unit {
		t.Errorf("sent %d units after resuming at about 30 of 40", sent/unit)
	}
	if !bytes.Equal(remoteFile(t, s, "f", "/big.iso"), want) {
		t.Error("the file on the server is not the same")
	}
	if got := names(t, s, "f", "/"); got != "big.iso" {
		t.Errorf("left on the server: %s", got)
	}
}

func TestOldFileStaysUntilTheUploadIsComplete(t *testing.T) {
	srv, s, g := gated(t)
	p, _ := bigFile(t, 20*unit)
	if err := s.WriteText("f", "/big.iso", "the old version"); err != nil {
		t.Fatal(err)
	}
	g.reset(10*unit, srv.dropAll)
	finished(t, s, upload(t, s, p, "/"))
	if _, err := s.Open(testCtx(t), "f", srv.host("sftp", "password")); err != nil {
		t.Fatal(err)
	}
	if got := string(remoteFile(t, s, "f", "/big.iso")); got != "the old version" {
		t.Errorf("a broken upload damaged the old file (%d bytes now)", len(got))
	}
}

// Dropping the same file again, for example after restarting Sshivo, continues too.
func TestSameFileAgainContinuesButAnEditedOneDoesNot(t *testing.T) {
	srv, s, g := gated(t)
	p, want := bigFile(t, 40*unit)
	again := func() {
		t.Helper()
		g.reset(30*unit, srv.dropAll)
		finished(t, s, upload(t, s, p, "/"))
		if _, err := s.Open(testCtx(t), "f", srv.host("sftp", "password")); err != nil {
			t.Fatal(err)
		}
		g.reset(0, nil)
	}
	again()
	if x := finished(t, s, upload(t, s, p, "/")); x.State != "done" {
		t.Fatalf("%+v", x)
	}
	if sent := g.reset(0, nil); sent > 25*unit {
		t.Errorf("started over: sent %d units", sent/unit)
	}

	again()
	want[0] ^= 0xff
	if err := os.WriteFile(p, want, 0o600); err != nil {
		t.Fatal(err)
	}
	later := time.Now().Add(time.Minute)
	if err := os.Chtimes(p, later, later); err != nil {
		t.Fatal(err)
	}
	if x := finished(t, s, upload(t, s, p, "/")); x.State != "done" {
		t.Fatalf("%+v", x)
	}
	if !bytes.Equal(remoteFile(t, s, "f", "/big.iso"), want) {
		t.Error("parts of two versions of the file were mixed")
	}
}

func TestResumingAFolderSkipsWhatArrived(t *testing.T) {
	srv, s, g := gated(t)
	dir := filepath.Join(t.TempDir(), "site")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, n := range []string{"a", "b", "c"} {
		if err := os.WriteFile(filepath.Join(dir, n), bytes.Repeat([]byte(n), 4*unit), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	g.reset(9*unit, srv.dropAll) // during the last file
	id := upload(t, s, dir, "/")
	if x := finished(t, s, id); x.State != "error" {
		t.Fatalf("%+v", x)
	}
	g.reset(0, nil)
	if err := s.Retry(testCtx(t), id, "f"); err != nil {
		t.Fatal(err)
	}
	if x := finished(t, s, id); x.State != "done" || x.Done != 12*unit {
		t.Fatalf("%+v", x)
	}
	if sent := g.reset(0, nil); sent != 4*unit {
		t.Errorf("sent %d bytes, want only the third file", sent)
	}
	for _, n := range []string{"a", "b", "c"} {
		if !bytes.Equal(remoteFile(t, s, "f", "/site/"+n), bytes.Repeat([]byte(n), 4*unit)) {
			t.Errorf("%s is wrong", n)
		}
	}
}

func TestCancelCleansUpAndStopKeeps(t *testing.T) {
	_, s, g := gated(t)
	p, _ := bigFile(t, 40*unit)
	for _, c := range []struct {
		stop func(string)
		want int
	}{{s.StopTransfer, 1}, {s.CancelTransfer, 0}} {
		hit := make(chan struct{})
		g.reset(12*unit, func() { close(hit); time.Sleep(50 * time.Millisecond) })
		id := upload(t, s, p, "/")
		<-hit
		c.stop(id)
		if x := finished(t, s, id); x.State != "cancelled" {
			t.Fatalf("%+v", x)
		}
		if got := strings.Count(names(t, s, "f", "/"), ".part"); got != c.want {
			t.Errorf("%d unfinished files on the server, want %d", got, c.want)
		}
	}
}

func TestExistingFilesAreReported(t *testing.T) {
	_, s, _ := gated(t)
	if err := s.Mkdir("f", "/d/site"); err != nil {
		t.Fatal(err)
	}
	if err := s.WriteText("f", "/d/a.txt", "x"); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	got, err := s.Existing("f", []string{filepath.Join(dir, "a.txt"), filepath.Join(dir, "new.txt"), filepath.Join(dir, "site")}, "/d")
	if err != nil || strings.Join(got, " ") != "a.txt site" {
		t.Fatalf("%v, %v", got, err)
	}
}

// Typing exit in the pane must not kill an upload that was started from it.
func TestCloseWhenIdleLetsTransfersFinish(t *testing.T) {
	_, s, g := gated(t)
	p, want := bigFile(t, 20*unit)
	hit, goOn := make(chan struct{}), make(chan struct{})
	g.reset(4*unit, func() { close(hit); <-goOn })
	id := upload(t, s, p, "/")
	<-hit
	s.CloseWhenIdle("f")
	if !s.Has("f") || s.Active() != 1 {
		t.Fatal("closed while an upload was running")
	}
	close(goOn)
	if x := finished(t, s, id); x.State != "done" || x.Done != int64(len(want)) {
		t.Fatalf("%+v", x)
	}
	waitFor(t, func() bool { return !s.Has("f") && s.env.OpenConnections() == 0 }, "the connection to close afterwards")
}

// shortServer claims to have stored less than it was sent, like a full disk on some servers.
type shortServer struct{ sftp.FileLister }

func (s shortServer) Filelist(r *sftp.Request) (sftp.ListerAt, error) {
	l, err := s.FileLister.Filelist(r)
	if err != nil || r.Method != "Stat" || !strings.Contains(r.Filepath, "big") {
		return l, err
	}
	return entries{evilFile{name: "big"}}, nil // 4 bytes
}

func TestIncompleteUploadIsNotReportedAsDone(t *testing.T) {
	srv, s, _ := gated(t)
	s.Close("f")
	srv.snapshot(func() { srv.files.FileList = shortServer{srv.files.FileList} })
	if _, err := s.Open(testCtx(t), "f", srv.host("sftp", "password")); err != nil {
		t.Fatal(err)
	}
	p, _ := bigFile(t, 10*unit)
	if x := finished(t, s, upload(t, s, p, "/")); x.State != "error" || !strings.Contains(x.Error, "incomplete") {
		t.Fatalf("%+v", x)
	}
}

func TestRetryRefusesWhatItCannotDo(t *testing.T) {
	_, s, _ := gated(t)
	p, _ := bigFile(t, 10)
	id := upload(t, s, p, "/")
	finished(t, s, id)
	if err := s.Retry(testCtx(t), id, "f"); err == nil {
		t.Error("a finished upload ran again")
	}
	if err := s.Retry(testCtx(t), "nope", "f"); err == nil {
		t.Error("an unknown transfer was accepted")
	}
}

func TestPartNameDependsOnTheFile(t *testing.T) {
	p, _ := bigFile(t, 10)
	fi, err := os.Stat(p)
	if err != nil {
		t.Fatal(err)
	}
	a := partName("/x/big.iso", p, fi)
	if !strings.HasPrefix(a, "/x/big.iso.sshivo-") || !strings.HasSuffix(a, ".part") || a != partName("/x/big.iso", p, fi) {
		t.Errorf("name %q", a)
	}
	if a == partName("/x/big.iso", p+"2", fi) {
		t.Error("another local file has the same part name")
	}
}

// silentLine forwards to addr until it is cut. After that it swallows everything without closing
// anything, like Wi-Fi that disappears.
func silentLine(t *testing.T, addr string) (proxy string, cut func()) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	var dead atomic.Bool
	pump := func(dst, src net.Conn) {
		b := make([]byte, 32<<10)
		for {
			n, err := src.Read(b)
			if dead.Load() {
				if err != nil {
					return
				}
				continue
			}
			if err != nil {
				dst.Close()
				return
			}
			_, _ = dst.Write(b[:n])
		}
	}
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			up, err := net.Dial("tcp", addr)
			if err != nil {
				c.Close()
				return
			}
			go pump(up, c)
			go pump(c, up)
		}
	}()
	return ln.Addr().String(), func() { dead.Store(true) }
}

func TestUploadEndsWhenTheNetworkGoesSilent(t *testing.T) {
	srv, s, g := gated(t)
	s.Close("f")
	s.env.patience = time.Second
	real := srv.addr
	proxy, cut := silentLine(t, real)
	srv.addr = proxy
	if _, err := s.Open(testCtx(t), "f", srv.host("sftp", "password")); err != nil {
		t.Fatal(err)
	}
	p, want := bigFile(t, 40*unit)
	g.reset(20*unit, cut)
	id := upload(t, s, p, "/")
	for start := time.Now(); s.Active() > 0; time.Sleep(20 * time.Millisecond) {
		if time.Since(start) > 20*time.Second { // about 5 s are expected
			t.Fatal("the upload hangs on a silent connection")
		}
	}
	if x := finished(t, s, id); x.State != "error" {
		t.Fatalf("%+v", x)
	}
	g.reset(0, nil)

	// The network is back.
	srv.addr = real
	if _, err := s.Open(testCtx(t), "g", srv.host("sftp2", "password")); err != nil {
		t.Fatal(err)
	}
	if err := s.Retry(testCtx(t), id, "g"); err != nil {
		t.Fatal(err)
	}
	if x := finished(t, s, id); x.State != "done" {
		t.Fatalf("%+v", x)
	}
	if !bytes.Equal(remoteFile(t, s, "g", "/big.iso"), want) {
		t.Error("the file on the server is not the same")
	}
}

// Pressing Resume the moment the line drops must not reuse the dead connection.
func TestRetryRightAfterTheDrop(t *testing.T) {
	for range 20 {
		srv, s, g := gated(t)
		p, _ := bigFile(t, 12*unit)
		g.reset(9*unit, srv.dropAll)
		id := upload(t, s, p, "/")
		for s.Active() > 0 {
			time.Sleep(time.Millisecond)
		}
		g.reset(0, nil)
		if err := s.Retry(testCtx(t), id, "f"); err != nil {
			t.Fatal(err)
		}
		if x := finished(t, s, id); x.State != "done" {
			t.Fatalf("%+v", x)
		}
	}
}

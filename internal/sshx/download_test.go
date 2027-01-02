package sshx

import (
	"bytes"
	"crypto/rand"
	"io"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/pkg/sftp"

	"sshivo/internal/model"
)

// readGate is gate for the other direction: it counts what is read from the in-memory files.
type readGate struct {
	sftp.FileReader
	gate
}

type readGateFile struct {
	io.ReaderAt
	g *gate
}

func (g *readGate) Fileread(r *sftp.Request) (io.ReaderAt, error) {
	f, err := g.FileReader.Fileread(r)
	return readGateFile{f, &g.gate}, err
}

func (f readGateFile) ReadAt(p []byte, off int64) (int, error) {
	n, err := f.ReaderAt.ReadAt(p, off)
	f.g.mu.Lock()
	f.g.bytes += int64(n)
	var cut func()
	if f.g.cut != nil && f.g.bytes >= f.g.after {
		cut, f.g.cut = f.g.cut, nil
	}
	f.g.mu.Unlock()
	if cut != nil {
		cut()
	}
	return n, err
}

// linkLister resolves links like a real server; the in-memory one does not.
type linkLister struct {
	sftp.FileLister
	links map[string]string
}

func (l linkLister) Lstat(r *sftp.Request) (sftp.ListerAt, error) {
	return l.FileLister.(sftp.LstatFileLister).Lstat(r)
}

func (l linkLister) RealPath(p string) (string, error) {
	if to, ok := l.links[p]; ok {
		return to, nil
	}
	return path.Clean("/" + p), nil
}

func readGated(t *testing.T) (*fullServer, *SFTPService, *readGate) {
	t.Helper()
	srv, s := openSFTP(t)
	s.partMin, s.chunkMax = defaultPartMin/16, defaultChunkMax/16
	s.Close("f")
	g := &readGate{FileReader: srv.files.FileGet}
	srv.snapshot(func() { srv.files.FileGet = g })
	reopen(t, srv, s)
	return srv, s, g
}

func reopen(t *testing.T, srv *fullServer, s *SFTPService) {
	t.Helper()
	if _, err := s.Open(testCtx(t), "f", srv.host("sftp", "password")); err != nil {
		t.Fatal(err)
	}
}

func putRemote(t *testing.T, s *SFTPService, p string, size int) []byte {
	t.Helper()
	b := make([]byte, size)
	_, _ = rand.Read(b)
	if err := s.WriteText("f", p, string(b)); err != nil {
		t.Fatal(err)
	}
	return b
}

func download(t *testing.T, s *SFTPService, remote, dir string) string {
	t.Helper()
	ids, err := s.Download("f", []string{remote}, dir)
	if err != nil {
		t.Fatal(err)
	}
	return ids[0]
}

func localNames(t *testing.T, dir string) string {
	t.Helper()
	es, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range es {
		out = append(out, e.Name())
	}
	return strings.Join(out, " ")
}

func sameFile(t *testing.T, p string, want []byte) {
	t.Helper()
	if got, err := os.ReadFile(p); err != nil || !bytes.Equal(got, want) {
		t.Errorf("%s: %d bytes, want %d, not the same (%v)", filepath.Base(p), len(got), len(want), err)
	}
}

func TestDownloadResumesAndKeepsTheOldCopyUntilThen(t *testing.T) {
	srv, s, g := readGated(t)
	want := putRemote(t, s, "/big.iso", 40*unit)
	dir := t.TempDir()
	p := filepath.Join(dir, "big.iso")
	if err := os.WriteFile(p, []byte("the old version"), 0o600); err != nil {
		t.Fatal(err)
	}
	g.reset(30*unit, srv.dropAll)
	id := download(t, s, "/big.iso", dir)
	if x := finished(t, s, id); x.State != "error" {
		t.Fatalf("after losing the connection: %+v", x)
	}
	sameFile(t, p, []byte("the old version"))
	g.reset(0, nil)

	// The connection is opened again on its own.
	if err := s.Retry(testCtx(t), id, "f"); err != nil {
		t.Fatal(err)
	}
	if x := finished(t, s, id); x.State != "done" || x.Done != 40*unit {
		t.Fatalf("resumed: %+v", x)
	}
	if got := g.reset(0, nil); got > 30*unit {
		t.Errorf("fetched %d units after resuming at about 20 to 30 of 40", got/unit)
	}
	sameFile(t, p, want)
	if got := localNames(t, dir); got != "big.iso" {
		t.Errorf("left in the folder: %s", got)
	}
}

// Downloading the same file again, for example after restarting SSHivo, continues too.
func TestDownloadAgainContinuesButNotAfterAChange(t *testing.T) {
	srv, s, g := readGated(t)
	want := putRemote(t, s, "/big.iso", 40*unit)
	dir := t.TempDir()
	broken := func() {
		t.Helper()
		g.reset(30*unit, srv.dropAll)
		if x := finished(t, s, download(t, s, "/big.iso", dir)); x.State != "error" {
			t.Fatalf("%+v", x)
		}
		reopen(t, srv, s)
		g.reset(0, nil)
	}
	broken()
	if x := finished(t, s, download(t, s, "/big.iso", dir)); x.State != "done" {
		t.Fatalf("%+v", x)
	}
	if got := g.reset(0, nil); got > 30*unit {
		t.Errorf("started over: fetched %d units", got/unit)
	}
	sameFile(t, filepath.Join(dir, "big.iso"), want)

	broken()
	want = putRemote(t, s, "/big.iso", 41*unit)
	if x := finished(t, s, download(t, s, "/big.iso", dir)); x.State != "done" {
		t.Fatalf("%+v", x)
	}
	sameFile(t, filepath.Join(dir, "big.iso"), want) // not a mix of two versions
}

// A lost connection can look like the end of the file.
func TestSmallFileIsNeverCutShort(t *testing.T) {
	srv, s, g := readGated(t)
	putRemote(t, s, "/small", 7*unit)
	dir := t.TempDir()
	g.reset(5*unit, srv.dropAll)
	if x := finished(t, s, download(t, s, "/small", dir)); x.State != "error" {
		t.Errorf("%+v", x)
	}
	if got := localNames(t, dir); got != "" {
		t.Errorf("left in the folder: %s", got)
	}
}

func TestResumingAFolderDownloadSkipsWhatArrived(t *testing.T) {
	srv, s, g := readGated(t)
	if err := s.Mkdir("f", "/site"); err != nil {
		t.Fatal(err)
	}
	want := map[string][]byte{}
	for _, n := range []string{"a", "b", "c"} {
		want[n] = putRemote(t, s, "/site/"+n, 4*unit)
	}
	dir := t.TempDir()
	g.reset(9*unit, srv.dropAll) // during the last file
	id := download(t, s, "/site", dir)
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
	if got := g.reset(0, nil); got != 4*unit {
		t.Errorf("fetched %d bytes, want only the third file", got)
	}
	for n, b := range want {
		sameFile(t, filepath.Join(dir, "site", n), b)
	}
}

func TestCancelledDownloadCleansUpAndStoppedKeeps(t *testing.T) {
	_, s, g := readGated(t)
	putRemote(t, s, "/big.iso", 40*unit)
	dir := t.TempDir()
	for _, c := range []struct {
		stop func(string)
		want int
	}{{s.StopTransfer, 1}, {s.CancelTransfer, 0}} {
		hit := make(chan struct{})
		g.reset(12*unit, func() { close(hit); time.Sleep(50 * time.Millisecond) })
		id := download(t, s, "/big.iso", dir)
		<-hit
		c.stop(id)
		if x := finished(t, s, id); x.State != "cancelled" {
			t.Fatalf("%+v", x)
		}
		if got := strings.Count(localNames(t, dir), ".part"); got != c.want {
			t.Errorf("%d unfinished files, want %d", got, c.want)
		}
	}
}

func TestDownloadFollowsAPickedLink(t *testing.T) {
	srv, s := openSFTP(t)
	want := putRemote(t, s, "/v2.txt", 100)
	cl, err := s.get("f")
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range []string{"/latest", "/broken"} {
		if err := cl.Symlink("/v2.txt", l); err != nil {
			t.Fatal(err)
		}
	}
	s.Close("f")
	srv.snapshot(func() {
		srv.files.FileList = linkLister{srv.files.FileList, map[string]string{"/latest": "/v2.txt"}}
	})
	reopen(t, srv, s)
	dir := t.TempDir()
	if x := finished(t, s, download(t, s, "/latest", dir)); x.State != "done" {
		t.Fatalf("%+v", x)
	}
	sameFile(t, filepath.Join(dir, "latest"), want)
	// Never "done" without a file.
	if x := finished(t, s, download(t, s, "/broken", dir)); x.State != "error" {
		t.Errorf("%+v", x)
	}
}

func TestExistingLocalFilesAreReported(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, "site"), 0o700); err != nil {
		t.Fatal(err)
	}
	got, err := ExistingLocal([]string{"/x/a.txt", "/x/new", "/x/site", "/x/.."}, dir)
	if err != nil || !slices.Equal(got, []string{"a.txt", "site"}) {
		t.Errorf("%v, %v", got, err)
	}
}

func TestScpDownloadCommand(t *testing.T) {
	e, _ := newTestEnv(t)
	h := model.Host{Address: "srv", Port: 2222, Username: "u"}
	got, err := e.ScpDownloadCommand(h, []string{"/var/log/a b.log", "/srv/ünï"}, true, "dl")
	want := "scp -r -P 2222 " + shQuote("u@srv:/var/log/a b.log") + " " + shQuote("u@srv:/srv/ünï") + " " + shQuote("dl")
	if err != nil || got != want {
		t.Errorf("got  %s (%v)\nwant %s", got, err, want)
	}
	if got, _ := e.ScpDownloadCommand(model.Host{Address: "::1", Port: 22}, []string{"/a"}, false, "."); got != "scp "+shQuote("[::1]:/a")+" "+shQuote(".") {
		t.Errorf("IPv6: %s", got)
	}
	// The names come from the server, and the user pastes this into a shell.
	const curlyQuote, rightToLeft = rune(0x201c), rune(0x202e)
	for _, bad := range []string{
		`/a" & calc & "`, "/a\nrm -rf ~", "/$(reboot)", "/`id`", "/%PATH%", "/a;b", "/a'b",
		"/a" + string(curlyQuote) + "; calc", "/a" + string(rightToLeft) + "b",
	} {
		if got, err := e.ScpDownloadCommand(h, []string{bad}, false, "."); err == nil {
			t.Errorf("%q ended up in a command: %s", bad, got)
		}
	}
}

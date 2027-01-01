package sshx

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func openSFTP(t *testing.T) (*fullServer, *SFTPService) {
	t.Helper()
	srv := startFull(t, serverOpts{password: "pw"})
	e, _ := newTestEnv(t)
	s := NewSFTPService(e)
	t.Cleanup(s.CloseAll)
	home, err := s.Open(testCtx(t), "f", srv.host("sftp", "password"))
	if err != nil {
		t.Fatal(err)
	}
	if home != "/" {
		t.Fatalf("home is %q", home)
	}
	return srv, s
}

// finished waits for a transfer to end and returns it.
func finished(t *testing.T, s *SFTPService, id string) (tr Transfer) {
	t.Helper()
	waitFor(t, func() bool {
		for _, x := range s.Transfers() {
			if x.ID == id {
				tr = x
			}
		}
		return tr.State == "done" || tr.State == "error" || tr.State == "cancelled"
	}, "the transfer to finish")
	return tr
}

func TestUploadAndDownloadFolder(t *testing.T) {
	_, s := openSFTP(t)
	src := filepath.Join(t.TempDir(), "site")
	big := bytes.Repeat([]byte("0123456789abcdef"), 40_000) // needs several reads
	files := map[string][]byte{"index.html": []byte("<h1>hi</h1>"), "empty": {}, "img/deep/big.bin": big}
	for name, b := range files {
		p := filepath.Join(src, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, b, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.Mkdir("f", "/var/www"); err != nil {
		t.Fatal(err)
	}
	ids, err := s.Upload("f", []string{src}, "/var/www")
	if err != nil || len(ids) != 1 {
		t.Fatal(ids, err)
	}
	up := finished(t, s, ids[0])
	if want := int64(len(big) + 11); up.State != "done" || up.Total != want || up.Done != want {
		t.Fatalf("upload: %+v, want %d bytes", up, want)
	}

	dst := t.TempDir()
	ids, err = s.Download("f", []string{"/var/www/site"}, dst)
	if err != nil {
		t.Fatal(err)
	}
	if down := finished(t, s, ids[0]); down.State != "done" {
		t.Fatalf("download: %+v", down)
	}
	for name, want := range files {
		got, err := os.ReadFile(filepath.Join(dst, "site", filepath.FromSlash(name)))
		if err != nil || !bytes.Equal(got, want) {
			t.Errorf("%s: %d bytes back, want %d (%v)", name, len(got), len(want), err)
		}
	}
	s.ClearFinished()
	if n := len(s.Transfers()); n != 0 {
		t.Errorf("%d transfers left after clearing", n)
	}
}

func TestRemoteFileOperations(t *testing.T) {
	_, s := openSFTP(t)
	for _, d := range []string{"/zdir", "/Adir/sub"} {
		if err := s.Mkdir("f", d); err != nil {
			t.Fatal(err)
		}
	}
	for _, f := range []string{"/b.txt", "/A.txt", "/Adir/sub/x"} {
		if err := s.WriteText("f", f, "text of "+f); err != nil {
			t.Fatal(err)
		}
	}
	list := func() string {
		es, err := s.List("f", "/")
		if err != nil {
			t.Fatal(err)
		}
		var names []string
		for _, e := range es {
			names = append(names, e.Name)
		}
		return strings.Join(names, " ")
	}
	if got := list(); got != "Adir zdir A.txt b.txt" {
		t.Fatalf("order: %s (want folders first, then by name ignoring case)", got)
	}
	// Saving shorter text must not leave the old ending behind.
	if err := s.WriteText("f", "/b.txt", "new"); err != nil {
		t.Fatal(err)
	}
	if got, err := s.ReadText("f", "/b.txt"); got != "new" || err != nil {
		t.Fatalf("read back %q, %v", got, err)
	}
	if err := s.Rename("f", "/b.txt", "/c.txt"); err != nil {
		t.Fatal(err)
	}
	if err := s.Delete("f", []string{"/Adir", "/A.txt"}); err != nil {
		t.Fatal(err)
	}
	if got := list(); got != "zdir c.txt" {
		t.Fatalf("after rename and delete: %s", got)
	}
	for _, p := range []string{"", "/"} {
		if err := s.Delete("f", []string{p}); err == nil {
			t.Fatalf("deleting %q was allowed", p)
		}
	}
	if err := s.WriteText("f", "/big", strings.Repeat("x", 2<<20+1)); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ReadText("f", "/big"); err == nil {
		t.Error("a file over 2 MiB opened in the text editor")
	}
}

func TestFailedAndCancelledTransfers(t *testing.T) {
	_, s := openSFTP(t)
	ids, err := s.Download("f", []string{"/missing"}, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if x := finished(t, s, ids[0]); x.State != "error" || x.Error == "" {
		t.Errorf("missing file: %+v", x)
	}

	// Fill every transfer slot so the next one has to wait, then cancel it.
	for range cap(s.sem) {
		s.sem <- struct{}{}
	}
	file := filepath.Join(t.TempDir(), "a")
	if err := os.WriteFile(file, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	ids, err = s.Upload("f", []string{file}, "/")
	if err != nil {
		t.Fatal(err)
	}
	s.CancelTransfer(ids[0])
	if x := finished(t, s, ids[0]); x.State != "cancelled" {
		t.Errorf("cancelled transfer: %+v", x)
	}
	if es, _ := s.List("f", "/"); len(es) != 0 {
		t.Errorf("the cancelled upload still arrived: %+v", es)
	}
}

func TestSFTPNoticesALostConnection(t *testing.T) {
	srv, s := openSFTP(t)
	srv.dropAll()
	waitFor(t, func() bool { return !s.Has("f") }, "the lost connection to be noticed")
	if _, err := s.List("f", "/"); err == nil {
		t.Error("listing worked on a closed connection")
	}
}

func TestSFTPRefusedByServer(t *testing.T) {
	srv := startServer(t)
	srv.mode = "noshell" // refuses every subsystem
	e, _ := newTestEnv(t)
	s := NewSFTPService(e)
	if _, err := s.Open(testCtx(t), "f", hostFor(srv)); err == nil {
		t.Fatal("expected an error")
	}
	waitFor(t, func() bool { return e.OpenConnections() == 0 }, "the connection to be released")
}

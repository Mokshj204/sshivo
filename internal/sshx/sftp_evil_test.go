package sshx

import (
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/pkg/sftp"
)

// evilFile is a directory entry whose name tries to climb out of the download folder.
type evilFile struct {
	name string
	dir  bool
}

func (f evilFile) Name() string { return f.name }
func (f evilFile) Size() int64  { return 4 }
func (f evilFile) Mode() fs.FileMode {
	if f.dir {
		return fs.ModeDir | 0o755
	}
	return 0o644
}
func (f evilFile) ModTime() time.Time { return time.Time{} }
func (f evilFile) IsDir() bool        { return f.dir }
func (f evilFile) Sys() any           { return nil }

type evilServer struct{ name string }

type entries []fs.FileInfo

func (e entries) ListAt(out []fs.FileInfo, off int64) (int, error) {
	if off >= int64(len(e)) {
		return 0, io.EOF
	}
	n := copy(out, e[off:])
	if n < len(out) {
		return n, io.EOF
	}
	return n, nil
}

func (s evilServer) Filelist(r *sftp.Request) (sftp.ListerAt, error) {
	if r.Method == "List" {
		return entries{evilFile{name: s.name}}, nil
	}
	return entries{evilFile{name: "loot", dir: r.Filepath == "/loot"}}, nil
}

func (s evilServer) Fileread(*sftp.Request) (io.ReaderAt, error) {
	return strings.NewReader("evil"), nil
}

// A hostile server must not be able to write outside the folder the user chose.
func TestDownloadStaysInItsFolder(t *testing.T) {
	for _, name := range []string{`..\..\evil.txt`, `..\evil.txt`, "../../evil.txt", `C:\evil-sshivo.txt`, "..", "ok.txt"} {
		srv, s := openSFTP(t)
		evil := evilServer{name}
		s.Close("f")
		srv.snapshot(func() { srv.files.FileList, srv.files.FileGet = evil, evil })
		if _, err := s.Open(testCtx(t), "f", srv.host("sftp", "password")); err != nil {
			t.Fatal(err)
		}
		outer := t.TempDir()
		chosen := filepath.Join(outer, "a", "chosen")
		if err := os.MkdirAll(chosen, 0o700); err != nil {
			t.Fatal(err)
		}
		// As a file inside a downloaded folder, and as the name of the download itself.
		for _, remote := range []string{"/loot", "/" + name} {
			ids, err := s.Download("f", []string{remote}, chosen)
			if err == nil {
				finished(t, s, ids[0])
			}
		}
		_ = filepath.WalkDir(outer, func(p string, d fs.DirEntry, _ error) error {
			if rel, _ := filepath.Rel(chosen, p); !d.IsDir() && !filepath.IsLocal(rel) {
				t.Errorf("a file named %q was written to %s, outside the chosen folder", name, p)
			}
			return nil
		})
		if name == "ok.txt" {
			if b, _ := os.ReadFile(filepath.Join(chosen, "loot", "ok.txt")); string(b) != "evil" {
				t.Error("a normal file was not downloaded")
			}
		}
	}
}

package update

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestReplaceBinary(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "sshivo-v0.2.0-linux-amd64")
	if err := os.Mkdir(src, 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "sshivo"), []byte("new"), 0o600); err != nil {
		t.Fatal(err)
	}
	archive := filepath.Join(dir, "u.tar.gz")
	if out, err := exec.Command("tar", "-C", dir, "-czf", archive, filepath.Base(src)).CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	exe := filepath.Join(dir, "installed")
	if err := os.WriteFile(exe, []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := replaceBinary(archive, exe); err != nil {
		t.Fatal(err)
	}
	st, err := os.Stat(exe)
	if b, _ := os.ReadFile(exe); err != nil || string(b) != "new" || st.Mode().Perm()&0o100 == 0 {
		t.Errorf("installed %q, %v, %v", b, st.Mode(), err)
	}
	// A broken archive must leave the program alone.
	if err := os.WriteFile(archive, []byte("rubbish"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := replaceBinary(archive, exe); err == nil {
		t.Error("accepted a broken archive")
	}
	if b, _ := os.ReadFile(exe); string(b) != "new" {
		t.Errorf("the program is now %q", b)
	}
}

package paths

import (
	"os"
	"path/filepath"
	"testing"
)

func TestReadSmall(t *testing.T) {
	p := filepath.Join(t.TempDir(), "f")
	if err := os.WriteFile(p, []byte("12345"), 0o600); err != nil {
		t.Fatal(err)
	}
	if b, err := ReadSmall(p, 5); err != nil || string(b) != "12345" {
		t.Errorf("at the limit: %q, %v", b, err)
	}
	if _, err := ReadSmall(p, 4); err == nil {
		t.Error("a file over the limit was read")
	}
	if _, err := ReadSmall(p+"x", 5); !os.IsNotExist(err) {
		t.Errorf("missing file: %v", err)
	}
}

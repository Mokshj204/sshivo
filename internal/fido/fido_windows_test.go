//go:build windows

package fido

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadAndList(t *testing.T) {
	SetDir(filepath.Join(os.TempDir(), "sshivo-fido-test"))
	if err := Available(); err != nil {
		t.Fatalf("load: %v", err)
	}
	ds, err := Devices()
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	t.Logf("%d device(s)", len(ds))
	for _, d := range ds {
		t.Logf("  %q %q %q", d.Path, d.Manufacturer, d.Product)
	}
	// With no matching key, asserting must fail cleanly, not crash.
	if len(ds) == 0 {
		if _, err := Assert(t.Context(), "", "ssh:", []byte("x"), make([]byte, 32), ""); err == nil {
			t.Fatal("expected an error with no key")
		}
	}
}

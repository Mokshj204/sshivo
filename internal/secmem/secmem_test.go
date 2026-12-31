package secmem

import (
	"bytes"
	"testing"
)

func TestBuf(t *testing.T) {
	b := New(32)
	defer b.Free()
	secret := bytes.Repeat([]byte{0x5A}, 32)
	if err := b.Use(func(k []byte) error { copy(k, secret); return nil }); err != nil {
		t.Fatal(err)
	}
	t.Logf("locked=%v encrypted=%v", b.Locked(), b.Encrypted())
	if b.Encrypted() && bytes.Contains(b.Raw(), secret[:16]) {
		t.Fatal("secret is readable in memory while idle")
	}
	var got []byte
	_ = b.Use(func(k []byte) error { got = append(got, k[:32]...); return nil })
	if !bytes.Equal(got, secret) {
		t.Fatal("secret did not survive a seal/open cycle")
	}
	b.Free()
	if b.Raw() != nil {
		t.Fatal("not freed")
	}
}

func TestHarden(t *testing.T) { t.Log(Harden()) }

func TestNestedUseKeepsData(t *testing.T) {
	b := New(32)
	defer b.Free()
	_ = b.Use(func(k []byte) error { copy(k, "0123456789abcdef0123456789abcdef"); return nil })
	_ = b.Use(func(k []byte) error {
		return b.Use(func(k2 []byte) error { return nil })
	})
	_ = b.Use(func(k []byte) error {
		if string(k[:32]) != "0123456789abcdef0123456789abcdef" {
			t.Fatalf("data corrupted by nested Use: %q", k[:32])
		}
		return nil
	})
}

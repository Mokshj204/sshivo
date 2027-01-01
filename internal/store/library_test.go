package store

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"sshivo/internal/model"
	"sshivo/internal/paths"
	"sshivo/internal/vault"
)

const secretHost = "db.internal.example.com"

// withVault makes a vault and a store that uses it.
func withVault(t *testing.T) (*Store, *vault.Vault) {
	t.Helper()
	s := fresh(t)
	t.Cleanup(func() { _ = os.Remove(paths.File("vault.json")) })
	_ = os.Remove(paths.File("vault.json"))
	v := vault.New()
	if err := v.Create("correct horse"); err != nil {
		t.Fatal(err)
	}
	return s, v
}

// onDisk fails when any file in the data folder contains text.
func onDisk(t *testing.T, text string) (files []string) {
	t.Helper()
	_ = filepath.WalkDir(paths.Root(), func(p string, d os.DirEntry, _ error) error {
		if !d.IsDir() {
			if b, _ := os.ReadFile(p); bytes.Contains(b, []byte(text)) {
				files = append(files, filepath.Base(p))
			}
		}
		return nil
	})
	return files
}

func TestHostsMoveIntoTheVault(t *testing.T) {
	s, v := withVault(t)
	h := must[model.Host](t)(s.SaveHost(model.Host{Address: secretHost, Username: "root-user", Notes: "rack 7 left"}))
	if err := s.EditKnownHosts(func(string) string { return secretHost + " ssh-ed25519 AAAA\n" }); err != nil {
		t.Fatal(err)
	}
	if len(onDisk(t, secretHost)) != 2 {
		t.Fatal("the test expects two plain files to start with")
	}
	if err := s.Unlock(v); err != nil {
		t.Fatal(err)
	}
	for _, text := range []string{secretHost, "root-user", "rack 7 left"} {
		if f := onDisk(t, text); f != nil {
			t.Errorf("%q is still readable in %v", text, f)
		}
	}

	// After a restart nothing is known until the vault is open.
	v.Lock()
	s = Open(true)
	if !s.Locked() || len(s.Data().Hosts) != 0 {
		t.Fatalf("locked, but shows %+v", s.Data())
	}
	if _, ok := s.KnownHosts(); ok {
		t.Error("claims to know the trusted keys while locked")
	}
	if err := s.Unlock(v); err == nil {
		t.Fatal("opened with a locked vault")
	}
	if err := v.Unlock("correct horse"); err != nil {
		t.Fatal(err)
	}
	if err := s.Unlock(v); err != nil {
		t.Fatal(err)
	}
	if got, ok := s.Host(h.ID); !ok || got.Address != secretHost || got.Notes != "rack 7 left" {
		t.Errorf("came back as %+v", got)
	}
	if k, _ := s.KnownHosts(); !strings.Contains(k, secretHost) {
		t.Error("the trusted keys are gone")
	}
	must[model.Host](t)(s.SaveHost(model.Host{Address: "second." + secretHost}))
	if f := onDisk(t, secretHost); f != nil {
		t.Errorf("a later change was written in clear to %v", f)
	}
}

func TestLockedLibraryRefusesChanges(t *testing.T) {
	s, v := withVault(t)
	jump := must[model.Host](t)(s.SaveHost(model.Host{Address: "gate"}))
	other := must[model.Host](t)(s.SaveHost(model.Host{Address: "other"}))
	if err := s.Unlock(v); err != nil {
		t.Fatal(err)
	}
	s.JumpHost(jump.ID)
	before, _ := os.ReadFile(encPath())
	s.Lock()
	_, e1 := s.SaveHost(model.Host{Address: "x"})
	_, e2 := s.SaveHosts([]model.Host{{Address: "x"}})
	_, e3 := s.SaveGroup(model.Group{Name: "x"})
	_, e4 := s.SaveSnippet(model.Snippet{Name: "x"})
	for i, err := range []error{e1, e2, e3, e4, s.DeleteHost(jump.ID), s.DeleteGroup("x"), s.DeleteSnippet("x"), s.EditKnownHosts(strings.ToUpper)} {
		if !errors.Is(err, ErrLocked) {
			t.Errorf("change %d while locked: %v", i, err)
		}
	}
	s.Touch(jump.ID)
	if after, _ := os.ReadFile(encPath()); !bytes.Equal(before, after) {
		t.Error("the library changed while locked")
	}
	if _, err := os.Stat(plainPath()); err == nil {
		t.Error("an unencrypted file appeared")
	}
	if _, ok := s.JumpHost(jump.ID); !ok {
		t.Error("an open connection could not find its jump host again")
	}
	if _, ok := s.JumpHost(other.ID); ok {
		t.Error("a host that was not in use is still available")
	}
}

func TestDamagedLibraryIsNeverOverwritten(t *testing.T) {
	s, v := withVault(t)
	must[model.Host](t)(s.SaveHost(model.Host{Address: "a"}))
	if err := s.Unlock(v); err != nil {
		t.Fatal(err)
	}
	good, _ := os.ReadFile(encPath())
	bad := bytes.Replace(good, []byte(`"data":"`), []byte(`"data":"AAAA`), 1)
	if err := os.WriteFile(encPath(), bad, 0o600); err != nil {
		t.Fatal(err)
	}
	s = Open(true)
	if err := s.Unlock(v); err == nil || !s.Locked() {
		t.Fatalf("opened a damaged library: %v", err)
	}
	if _, err := s.SaveHost(model.Host{Address: "b"}); !errors.Is(err, ErrLocked) {
		t.Errorf("saving after that: %v", err)
	}
	if now, _ := os.ReadFile(encPath()); !bytes.Equal(now, bad) {
		t.Error("the damaged file was overwritten, so it cannot be rescued")
	}
}

// Power loss between encrypting and deleting the old file must not duplicate or lose anything.
func TestInterruptedMoveIsFinished(t *testing.T) {
	s, v := withVault(t)
	h := must[model.Host](t)(s.SaveHost(model.Host{Address: "a"}))
	plain, _ := os.ReadFile(plainPath())
	if err := s.Unlock(v); err != nil {
		t.Fatal(err)
	}
	h.Label = "renamed since"
	must[model.Host](t)(s.SaveHost(h))
	if err := os.WriteFile(plainPath(), plain, 0o600); err != nil {
		t.Fatal(err)
	}
	s = Open(true)
	if err := s.Unlock(v); err != nil {
		t.Fatal(err)
	}
	if hs := s.Data().Hosts; len(hs) != 1 || hs[0].Label != "renamed since" {
		t.Errorf("hosts: %+v", hs)
	}
	if _, err := os.Stat(plainPath()); err == nil {
		t.Error("the unencrypted file is still there")
	}
}

func TestDamagedPlainFileIsKept(t *testing.T) {
	s, v := withVault(t)
	if err := os.WriteFile(plainPath(), []byte("{oops"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := s.Unlock(v); !errors.Is(err, ErrLeftover) || s.Locked() {
		t.Fatalf("got %v, locked %v", err, s.Locked())
	}
	if b, _ := os.ReadFile(plainPath()); string(b) != "{oops" {
		t.Error("the damaged file is gone")
	}
}

func TestDeletingTheVault(t *testing.T) {
	s, v := withVault(t)
	h := must[model.Host](t)(s.SaveHost(model.Host{Address: "a"}))
	if err := s.Unlock(v); err != nil {
		t.Fatal(err)
	}
	// Open: the hosts stay, unencrypted.
	if err := s.Detach(); err != nil {
		t.Fatal(err)
	}
	if _, ok := Open(false).Host(h.ID); !ok || exists(encPath()) {
		t.Error("deleting an open vault lost the hosts")
	}
	// Locked: nobody can read them, so they go.
	if err := s.Unlock(v); err != nil {
		t.Fatal(err)
	}
	s.Lock()
	if err := s.Detach(); err != nil {
		t.Fatal(err)
	}
	if s.Locked() || exists(encPath()) || len(s.Data().Hosts) != 0 {
		t.Error("deleting a locked vault left something behind")
	}
}

func TestLibraryOfAnotherVaultIsSetAside(t *testing.T) {
	s, v := withVault(t)
	if err := s.Unlock(v); err != nil {
		t.Fatal(err)
	}
	_ = os.Remove(paths.File("vault.json"))
	if err := SetAside(); err != nil {
		t.Fatal(err)
	}
	baks, _ := filepath.Glob(encPath() + ".*.bak")
	if len(baks) != 1 || exists(encPath()) {
		t.Errorf("backups %v", baks)
	}
	for _, b := range baks {
		_ = os.Remove(b)
	}
	other := vault.New()
	if err := other.Create("another one"); err != nil {
		t.Fatal(err)
	}
	sealed, err := v.SealFile("library", []byte("{}"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := other.OpenFile("library", sealed); !errors.Is(err, vault.ErrOtherVault) {
		t.Errorf("another vault's file: %v", err)
	}
	if sealed, err = other.SealFile("library", []byte("{}")); err != nil {
		t.Fatal(err)
	}
	if _, err := other.OpenFile("something else", sealed); err == nil {
		t.Error("a file was accepted as a different kind")
	}
}

func TestSavingManyReplacesExistingOnes(t *testing.T) {
	s := fresh(t)
	h := must[model.Host](t)(s.SaveHost(model.Host{Address: "a", Auth: "key"}))
	h.Auth = "auto"
	must[[]model.Host](t)(s.SaveHosts([]model.Host{h, {Address: "b"}}))
	if hs := s.Data().Hosts; len(hs) != 2 || hs[0].Auth != "auto" {
		t.Errorf("hosts: %+v", hs)
	}
}

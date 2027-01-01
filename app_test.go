package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zalando/go-keyring"

	"sshivo/internal/model"
	"sshivo/internal/paths"
	"sshivo/internal/store"
)

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "sshivo-app-test")
	if err != nil {
		panic(err)
	}
	_ = os.Setenv("SSHIVO_HOME", dir)
	keyring.MockInit() // never touch the real credential store
	code := m.Run()
	_ = os.RemoveAll(dir)
	os.Exit(code)
}

func TestHostsFollowTheVault(t *testing.T) {
	a := NewApp()
	h, err := a.SaveHost(model.Host{Address: "secret.example.com"})
	if err != nil {
		t.Fatal(err)
	}
	if err := a.CreateVault("master password"); err != nil {
		t.Fatal(err)
	}
	if st := a.GetState(); len(st.Data.Hosts) != 1 || !st.Vault.Unlocked {
		t.Fatalf("after creating the vault: %+v", st)
	}

	a = NewApp() // restart
	if st := a.GetState(); len(st.Data.Hosts) != 0 || st.Vault.Unlocked {
		t.Fatalf("visible without the master password: %+v", st.Data)
	}
	if _, err := a.savedHost(h.ID); !errors.Is(err, store.ErrLocked) {
		t.Errorf("connecting while locked: %v", err)
	}
	if err := a.UnlockVault("wrong password"); err == nil || len(a.GetState().Data.Hosts) != 0 {
		t.Errorf("a wrong password: %v", err)
	}
	if err := a.UnlockVault("master password"); err != nil {
		t.Fatal(err)
	}
	if got, err := a.savedHost(h.ID); err != nil || got.Address != "secret.example.com" {
		t.Errorf("%+v, %v", got, err)
	}
	a.LockVault()
	if len(a.GetState().Data.Hosts) != 0 || len(a.KnownHosts()) != 0 {
		t.Error("still visible after locking")
	}

	if err := a.UnlockVault("master password"); err != nil {
		t.Fatal(err)
	}
	if err := a.ResetVault(); err != nil {
		t.Fatal(err)
	}
	if st := NewApp().GetState(); len(st.Data.Hosts) != 1 || st.Vault.Exists {
		t.Errorf("deleting an open vault must keep the hosts: %+v", st)
	}
}

// The switch in Settings must really put the key into the credential store, and take it out again.
func TestRememberSwitch(t *testing.T) {
	a := NewApp()
	if err := a.CreateVault("master password"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = a.ResetVault() })
	stored := func() bool { _, err := keyring.Get(paths.AppID(), "vault-key"); return err == nil }
	flip := func(on bool) error {
		s := a.store.Settings()
		s.RememberVault = on
		return a.SaveSettings(s)
	}
	if err := flip(true); err != nil || !stored() {
		t.Errorf("turned on: %v, stored %v", err, stored())
	}
	if err := flip(false); err != nil || stored() {
		t.Errorf("turned off: %v, still stored %v", err, stored())
	}
	a.LockVault()
	if err := flip(true); err == nil || a.store.Settings().RememberVault {
		t.Error("turned on although the vault is locked")
	}
	if err := a.UnlockVault("master password"); err != nil {
		t.Fatal(err)
	}
}

// Moves everything to a "new computer" through an export file.
func TestExportAndImport(t *testing.T) {
	reset := func() *App {
		t.Helper()
		for _, f := range []string{"data.json", "library.enc", "vault.json", "known_hosts", "settings.json"} {
			_ = os.Remove(paths.File(f))
		}
		return NewApp()
	}
	a := reset()
	t.Cleanup(func() { reset() })
	g, err := a.SaveGroup(model.Group{Name: "Work"})
	if err != nil {
		t.Fatal(err)
	}
	if err := a.CreateVault("old master pw"); err != nil {
		t.Fatal(err)
	}
	k, err := a.GenerateKey("ed25519", 0, "main", "phrase")
	if err != nil {
		t.Fatal(err)
	}
	h, err := a.SaveHost(model.Host{Address: "srv", GroupID: g.ID, KeyID: k.ID})
	if err != nil {
		t.Fatal(err)
	}
	if err := a.SetHostPassword(h.ID, "host password"); err != nil {
		t.Fatal(err)
	}
	if err := a.store.EditKnownHosts(func(string) string { return "srv ssh-ed25519 OLDKEY\n" }); err != nil {
		t.Fatal(err)
	}
	s := a.store.Settings()
	s.TermFontSize, s.RememberVault = 21, true
	if err := a.SaveSettings(s); err != nil {
		t.Fatal(err)
	}
	if err := a.themes.Save("Mine", `{"base":"dark"}`); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(t.TempDir(), "x.sshivo")
	p, err := a.collectExport()
	if err != nil {
		t.Fatal(err)
	}
	if err := writeExport(file, "export password", p); err != nil {
		t.Fatal(err)
	}
	a.LockVault()
	if _, err := a.collectExport(); err == nil {
		t.Error("exported from a locked vault")
	}

	b := reset()
	if err := b.DeleteTheme("Mine"); err != nil {
		t.Fatal(err)
	}
	info, err := b.ReadExport(file, "export password")
	if err != nil || info.Hosts != 1 || info.Keys != 1 || info.Passwords != 1 || !info.NeedsVault {
		t.Fatalf("%+v, %v", info, err)
	}
	if _, err := b.ImportData(file, "export password", true); err == nil {
		t.Error("imported keys without a vault to keep them in")
	}
	if err := b.CreateVault("new master pw"); err != nil {
		t.Fatal(err)
	}
	// This computer already trusts another key for that server.
	if err := b.store.EditKnownHosts(func(string) string { return "srv ssh-ed25519 MYKEY\n" }); err != nil {
		t.Fatal(err)
	}
	got, err := b.ImportData(file, "export password", true)
	if err != nil || got.Hosts != 1 || got.Groups != 1 || got.Keys != 1 || got.Passwords != 1 || got.Themes != 1 {
		t.Fatalf("%+v, %v", got, err)
	}
	if h2, err := b.savedHost(h.ID); err != nil || h2.GroupID != g.ID || h2.KeyID != k.ID {
		t.Errorf("%+v, %v", h2, err)
	}
	if pw, _ := b.vault.Password(h.ID); string(pw) != "host password" {
		t.Errorf("password %q", pw)
	}
	if key, ok := b.vault.Key(k.ID); !ok || !strings.Contains(string(key.PrivatePEM), "PRIVATE KEY") || string(key.Passphrase) != "phrase" {
		t.Error("the key did not survive")
	}
	if st := b.store.Settings(); st.TermFontSize != 21 || st.RememberVault {
		t.Errorf("settings: font %d, remember %v", st.TermFontSize, st.RememberVault)
	}
	if known, _ := b.store.KnownHosts(); strings.Contains(known, "OLDKEY") || !strings.Contains(known, "MYKEY") {
		t.Errorf("the import changed which server key is trusted: %q", known)
	}

	again, err := b.ImportData(file, "export password", false)
	if err != nil || again.Hosts+again.Groups+again.Keys+again.Passwords+again.Themes != 0 || len(b.GetState().Data.Hosts) != 1 {
		t.Errorf("a second import added %+v, %v", again, err)
	}
}

func TestDevelopmentBuildsNeverUpdateThemselves(t *testing.T) {
	if ok, why := canUpdate(); ok || !strings.Contains(why, "development") {
		t.Fatalf("%v %q", ok, why)
	}
	a := NewApp()
	a.upd.state.Version, a.upd.state.File = "99.0.0", filepath.Join(a.upd.dir, "x")
	a.upd.relaunch = true
	a.installWaitingUpdate()
	if a.upd.state.Tries != 0 {
		t.Error("tried to install")
	}
	_ = os.Remove(paths.File("update.json"))
}

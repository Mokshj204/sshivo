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

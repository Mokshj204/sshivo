package main

import (
	"errors"
	"os"
	"runtime"
	"strings"

	"sshivo/internal/paths"
	"sshivo/internal/sshx"
	"sshivo/internal/store"
	"sshivo/internal/vault"

	wr "github.com/wailsapp/wails/v2/pkg/runtime"
)

func goos() string { return runtime.GOOS }

type VaultStatus struct {
	Exists      bool `json:"exists"`
	Unlocked    bool `json:"unlocked"`
	HasRecovery bool `json:"hasRecovery"`
}

func (a *App) VaultStatus() VaultStatus {
	return VaultStatus{Exists: a.vault.Exists(), Unlocked: a.vault.Unlocked(), HasRecovery: a.vault.HasRecovery()}
}

// openLibrary decrypts the hosts with the open vault. If that fails the vault is locked again, so that
// the app never works on, or saves over, a library it could not read.
func (a *App) openLibrary() error {
	err := a.store.Unlock(a.vault)
	if errors.Is(err, store.ErrLeftover) {
		a.notify(err.Error())
		return nil
	}
	if err != nil {
		a.vault.Lock()
	}
	return err
}

// CreateVault makes a vault and moves the hosts into it.
func (a *App) CreateVault(master string) error {
	a.touch()
	if !a.vault.Exists() {
		if err := store.SetAside(); err != nil {
			return err
		}
	}
	if err := a.vault.Create(master); err != nil {
		return err
	}
	if err := a.openLibrary(); err != nil {
		// Back to how it was: the hosts are still in their plain files.
		_ = a.vault.Wipe()
		return err
	}
	if a.store.Settings().RememberVault {
		_ = a.vault.Remember(true)
	}
	return nil
}

func (a *App) UnlockVault(master string) error {
	a.touch()
	if err := a.vault.Unlock(master); err != nil {
		if errors.Is(err, vault.ErrBadSecret) {
			return errors.New("wrong master password")
		}
		return err
	}
	if err := a.openLibrary(); err != nil {
		return err
	}
	if a.store.Settings().RememberVault {
		_ = a.vault.Remember(true)
	}
	return nil
}

// LockVault hides the hosts as well. Open connections keep running.
func (a *App) LockVault() {
	a.vault.Lock()
	a.store.Lock()
	a.emit("vault:locked", nil)
}

func (a *App) ChangeVaultPassword(oldPw, newPw string) error {
	return a.vault.ChangePassword(oldPw, newPw)
}

// RememberVault keeps the vault unlocked across restarts using the OS keychain.
func (a *App) RememberVault(on bool) error {
	if err := a.vault.Remember(on); err != nil {
		return err
	}
	s := a.store.Settings()
	s.RememberVault = on
	return a.store.SetSettings(s)
}

// ResetVault deletes the vault with its keys and passwords. The hosts go back to unencrypted files when
// the vault is open; when it is locked nothing can read them, and they are deleted too. The UI must
// confirm first.
func (a *App) ResetVault() error {
	if err := a.store.Detach(); err != nil {
		return err
	}
	return a.vault.Wipe()
}

// ---- keys ----

func (a *App) ListKeys() []vault.KeyInfo { return a.vault.Keys() }

func (a *App) GenerateKey(kind string, bits int, name, passphrase string) (vault.KeyInfo, error) {
	a.touch()
	if strings.TrimSpace(name) == "" {
		return vault.KeyInfo{}, errors.New("give the key a name")
	}
	k, err := sshx.GenerateKey(kind, bits, name, passphrase)
	if err != nil {
		return vault.KeyInfo{}, err
	}
	if err := a.vault.AddKey(k); err != nil {
		return vault.KeyInfo{}, err
	}
	return infoOf(k), nil
}

// ImportKey stores a private key from pasted text or a file on disk.
func (a *App) ImportKey(name, pemText, path, passphrase string) (vault.KeyInfo, error) {
	a.touch()
	if pemText == "" && path != "" {
		b, err := paths.ReadSmall(path, paths.MaxKeyFile)
		if err != nil {
			return vault.KeyInfo{}, err
		}
		pemText = string(b)
	}
	if strings.TrimSpace(name) == "" {
		name = "Imported key"
	}
	k, err := sshx.ParseKey(name, pemText, passphrase)
	if err != nil {
		return vault.KeyInfo{}, err
	}
	if err := a.vault.AddKey(k); err != nil {
		return vault.KeyInfo{}, err
	}
	return infoOf(k), nil
}

func infoOf(k vault.Key) vault.KeyInfo {
	return vault.KeyInfo{ID: k.ID, Name: k.Name, Type: k.Type, PublicKey: k.PublicKey, Fingerprint: k.Fingerprint, Created: k.Created, Encrypted: len(k.Passphrase) > 0, Hardware: k.SK != nil}
}

func (a *App) DeleteKey(id string) error       { return a.vault.DeleteKey(id) }
func (a *App) RenameKey(id, name string) error { return a.vault.RenameKey(id, name) }

func (a *App) PickKeyFile() (string, error) {
	home, _ := os.UserHomeDir()
	return wr.OpenFileDialog(a.ctx, wr.OpenDialogOptions{Title: "Choose a private key", DefaultDirectory: home + string(os.PathSeparator) + ".ssh"})
}

// DeployKey adds a stored key's public half to a host's authorized_keys.
func (a *App) DeployKey(keyID, hostID string) error {
	a.touch()
	k, ok := a.vault.Key(keyID)
	if !ok {
		return errors.New("key not found")
	}
	h, err := a.savedHost(hostID)
	if err != nil {
		return err
	}
	ctx, cancel := contextWithMinute(a)
	defer cancel()
	return a.env.DeployKey(ctx, h, k.PublicKey)
}

// ---- host passwords ----

func (a *App) SetHostPassword(hostID, pw string) error {
	a.touch()
	return a.vault.SetPassword(hostID, []byte(pw))
}
func (a *App) HasHostPassword(hostID string) bool { return a.vault.HasPassword(hostID) }

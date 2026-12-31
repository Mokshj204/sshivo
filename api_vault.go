package main

import (
	"errors"
	"os"
	"runtime"
	"strings"

	"sshivo/internal/sshx"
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

func (a *App) CreateVault(master string) error {
	a.touch()
	if err := a.vault.Create(master); err != nil {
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
	if a.store.Settings().RememberVault {
		_ = a.vault.Remember(true)
	}
	return nil
}

func (a *App) LockVault() { a.vault.Lock(); a.emit("vault:locked", nil) }

func (a *App) ChangeVaultPassword(oldPw, newPw string) error { return a.vault.ChangePassword(oldPw, newPw) }

// RememberVault keeps the vault unlocked across restarts using the OS keychain.
func (a *App) RememberVault(on bool) error {
	if err := a.vault.Remember(on); err != nil {
		return err
	}
	s := a.store.Settings()
	s.RememberVault = on
	return a.store.SetSettings(s)
}

// ResetVault deletes the vault and everything in it. The UI must confirm first.
func (a *App) ResetVault() error { return a.vault.Wipe() }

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
		b, err := os.ReadFile(path)
		if err != nil {
			return vault.KeyInfo{}, err
		}
		if len(b) > 1<<20 {
			return vault.KeyInfo{}, errors.New("that file is too large to be a key")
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

func (a *App) DeleteKey(id string) error           { return a.vault.DeleteKey(id) }
func (a *App) RenameKey(id, name string) error     { return a.vault.RenameKey(id, name) }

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
	h, ok := a.store.Host(hostID)
	if !ok {
		return errors.New("host not found")
	}
	ctx, cancel := contextWithMinute(a)
	defer cancel()
	return a.env.DeployKey(ctx, h, k.PublicKey)
}

// ---- host passwords ----

func (a *App) SetHostPassword(hostID, pw string) error { a.touch(); return a.vault.SetPassword(hostID, []byte(pw)) }
func (a *App) HasHostPassword(hostID string) bool       { return a.vault.HasPassword(hostID) }

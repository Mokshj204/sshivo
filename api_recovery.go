package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

	"sshivo/internal/drives"
	"sshivo/internal/paths"
	"sshivo/internal/vault"

	wr "github.com/wailsapp/wails/v2/pkg/runtime"
)

const recoveryFileName = "sshivo-recovery.key"
const maxRecoveryFile = 4096 // bytes

// RecoveryFile is a recovery file found on a drive.
type RecoveryFile struct {
	Path    string `json:"path"`
	Drive   string `json:"drive"`
	Matches bool   `json:"matches"` // belongs to this vault
}

// CreateRecoveryKey makes (or replaces) the recovery key and returns its code.
// The code is not stored; the UI must show it once and offer to save it.
func (a *App) CreateRecoveryKey() (string, error) {
	a.touch()
	return a.vault.AddRecovery()
}

func (a *App) RemoveRecoveryKey() error { return a.vault.RemoveRecovery() }

func (a *App) RemovableDrives() []drives.Drive {
	d := drives.Removable()
	if d == nil {
		d = []drives.Drive{}
	}
	return d
}

// SaveRecoveryFile writes sshivo-recovery.key into dir and returns its path.
func (a *App) SaveRecoveryFile(code, dir string) (string, error) {
	if _, err := vault.ParseCode(code); err != nil {
		return "", err
	}
	if fi, err := os.Stat(dir); err != nil || !fi.IsDir() {
		return "", errors.New("that folder does not exist")
	}
	p := filepath.Join(dir, recoveryFileName)
	if err := os.WriteFile(p, []byte(vault.RecoveryFileText(a.vault.ID(), code)), 0o600); err != nil {
		return "", err
	}
	return p, nil
}

// FindRecoveryFiles looks for recovery files on removable drives.
func (a *App) FindRecoveryFiles() []RecoveryFile {
	out := []RecoveryFile{}
	id := a.vault.ID()
	for _, d := range drives.Removable() {
		p := filepath.Join(d.Path, recoveryFileName)
		b, err := paths.ReadSmall(p, maxRecoveryFile)
		if err != nil {
			continue
		}
		vid, _, err := vault.ParseRecoveryFile(string(b))
		if err != nil {
			continue
		}
		out = append(out, RecoveryFile{Path: p, Drive: d.Name, Matches: vid == "" || vid == id})
	}
	return out
}

// ReadRecoveryFile returns the code stored in a recovery file.
func (a *App) ReadRecoveryFile(path string) (string, error) {
	b, err := paths.ReadSmall(path, maxRecoveryFile)
	if err != nil {
		return "", err
	}
	vid, code, err := vault.ParseRecoveryFile(string(b))
	if err != nil {
		return "", err
	}
	if vid != "" && vid != a.vault.ID() {
		return "", errors.New("that recovery file belongs to a different vault")
	}
	return code, nil
}

func (a *App) PickRecoveryFile() (string, error) {
	return wr.OpenFileDialog(a.ctx, wr.OpenDialogOptions{
		Title:   "Choose your SSHivo recovery file",
		Filters: []wr.FileFilter{{DisplayName: "Recovery key (*.key)", Pattern: "*.key"}, {DisplayName: "All files", Pattern: "*"}},
	})
}

// RecoverVault opens the vault with a recovery code and sets a new master password.
func (a *App) RecoverVault(code, newMaster string) error {
	a.touch()
	if err := a.vault.RecoverWithCode(strings.TrimSpace(code), newMaster); err != nil {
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

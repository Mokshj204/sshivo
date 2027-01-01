package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"

	wr "github.com/wailsapp/wails/v2/pkg/runtime"

	"sshivo/internal/backup"
	"sshivo/internal/model"
	"sshivo/internal/paths"
	"sshivo/internal/store"
)

// ExportInfo tells what an export file holds, before anything is imported.
type ExportInfo struct {
	Created     int64 `json:"created"` // unix seconds, 0 = unknown
	Hosts       int   `json:"hosts"`
	Groups      int   `json:"groups"`
	Snippets    int   `json:"snippets"`
	Keys        int   `json:"keys"`
	Passwords   int   `json:"passwords"`
	Themes      int   `json:"themes"`
	HasSettings bool  `json:"hasSettings"`
	NeedsVault  bool  `json:"needsVault"` // it has secrets, and there is no open vault to put them in
}

// ExportData asks where to save, and writes everything into one file protected by password. It returns
// the path, or "" when the user cancelled.
func (a *App) ExportData(password string) (string, error) {
	a.touch()
	if len(password) < backup.MinPassword {
		return "", errors.New("use at least 8 characters")
	}
	p, err := a.collectExport()
	if err != nil {
		return "", err
	}
	defer p.Wipe()
	path, err := wr.SaveFileDialog(a.ctx, wr.SaveDialogOptions{
		Title:           "Export SSHivo data",
		DefaultFilename: "sshivo-" + time.Now().Format("2006-01-02") + backup.Ext,
		Filters:         []wr.FileFilter{{DisplayName: "SSHivo export (*" + backup.Ext + ")", Pattern: "*" + backup.Ext}},
	})
	if err != nil || path == "" {
		return "", err
	}
	if filepath.Ext(path) == "" {
		path += backup.Ext
	}
	return path, writeExport(path, password, p)
}

func (a *App) collectExport() (p backup.Payload, err error) {
	if a.store.Locked() {
		return p, store.ErrLocked
	}
	p.Data = a.store.Data()
	p.KnownHosts, _ = a.store.KnownHosts()
	s := a.store.Settings()
	p.Settings = &s
	p.Themes = map[string]string{}
	for _, t := range a.themes.List() {
		if raw, err := a.themes.Raw(t.Name); err == nil && t.Error == "" {
			p.Themes[t.Name] = raw
		}
	}
	if a.vault.Exists() {
		p.Secrets, err = a.vault.Export()
	}
	return p, err
}

// writeExport checks that the file can be opened again before reporting success.
func writeExport(path, password string, p backup.Payload) error {
	b, err := backup.Seal(password, p)
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	back, err := paths.ReadSmall(tmp, backup.MaxBytes)
	if err == nil {
		var check backup.Payload
		check, err = backup.Open(password, back)
		check.Wipe()
	}
	if err == nil {
		err = os.Rename(tmp, path)
	}
	if err != nil {
		_ = os.Remove(tmp)
	}
	return err
}

// PickImportFile lets the user choose an export, or a data.json from an old data folder.
func (a *App) PickImportFile() (string, error) {
	return wr.OpenFileDialog(a.ctx, wr.OpenDialogOptions{
		Title:   "Import SSHivo data",
		Filters: []wr.FileFilter{{DisplayName: "SSHivo export or data.json", Pattern: "*" + backup.Ext + ";*.json"}},
	})
}

// ImportNeedsPassword reports whether the chosen file is encrypted.
func (a *App) ImportNeedsPassword(path string) (bool, error) {
	b, err := paths.ReadSmall(path, backup.MaxBytes)
	if err != nil {
		return false, err
	}
	return backup.Encrypted(b)
}

func openExport(path, password string) (backup.Payload, error) {
	b, err := paths.ReadSmall(path, backup.MaxBytes)
	if err != nil {
		return backup.Payload{}, err
	}
	return backup.Open(password, b)
}

// ReadExport opens the file and says what is in it. Nothing is changed.
func (a *App) ReadExport(path, password string) (ExportInfo, error) {
	a.touch()
	p, err := openExport(path, password)
	if err != nil {
		return ExportInfo{}, err
	}
	defer p.Wipe()
	return ExportInfo{
		Created: p.Created, Hosts: len(p.Data.Hosts), Groups: len(p.Data.Groups), Snippets: len(p.Data.Snippets),
		Keys: len(p.Secrets.Keys), Passwords: len(p.Secrets.Passwords), Themes: len(p.Themes), HasSettings: p.Settings != nil,
		NeedsVault: a.store.Locked() || (!p.Secrets.Empty() && !a.vault.Unlocked()),
	}, nil
}

// ImportData adds what is in the file and not here yet; nothing that exists is changed. With settings,
// the app's settings are replaced. The result counts what was added.
func (a *App) ImportData(path, password string, settings bool) (ExportInfo, error) {
	a.touch()
	p, err := openExport(path, password)
	if err != nil {
		return ExportInfo{}, err
	}
	defer p.Wipe()
	if a.store.Locked() || (!p.Secrets.Empty() && !a.vault.Unlocked()) {
		return ExportInfo{}, errors.New("unlock or create the vault first")
	}
	var done ExportInfo
	if !p.Secrets.Empty() {
		if done.Keys, done.Passwords, err = a.vault.Import(p.Secrets); err != nil {
			return done, err
		}
	}
	if done.Hosts, done.Groups, done.Snippets, err = a.store.Import(p.Data, p.KnownHosts); err != nil {
		return done, err
	}
	have := map[string]bool{}
	for _, t := range a.themes.List() {
		have[strings.ToLower(t.Name)] = true
	}
	for name, raw := range p.Themes {
		if !have[strings.ToLower(name)] && a.themes.Save(name, raw) == nil {
			done.Themes++
		}
	}
	if settings && p.Settings != nil {
		if err := a.applyImportedSettings(*p.Settings); err != nil {
			return done, err
		}
		done.HasSettings = true
	}
	return done, nil
}

// applyImportedSettings takes over everything except what belongs to this computer.
func (a *App) applyImportedSettings(s model.Settings) error {
	now := a.store.Settings()
	s.RememberVault = now.RememberVault // the key is in this computer's credential store, or not
	s.DefaultShell = now.DefaultShell
	return a.SaveSettings(s)
}

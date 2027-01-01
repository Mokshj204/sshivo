package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"

	"sshivo/internal/cloud"
	"sshivo/internal/model"
	"sshivo/internal/paths"
	"sshivo/internal/sshx"
	"sshivo/internal/store"
)

// State is everything the UI needs on startup.
type State struct {
	Data     model.Data     `json:"data"`
	Settings model.Settings `json:"settings"`
	Vault    VaultStatus    `json:"vault"`
	Version  string         `json:"version"`
	DataDir  string         `json:"dataDir"`
	Platform string         `json:"platform"`
	Notice   string         `json:"notice"` // a message to show once
}

func (a *App) GetState() State {
	version := appVersion
	if paths.Dev() {
		version += " (dev)"
	}
	a.mu.Lock()
	notice := a.notice
	a.notice = ""
	a.mu.Unlock()
	return State{Notice: notice, Data: a.store.Data(), Settings: a.store.Settings(), Vault: a.VaultStatus(), Version: version, DataDir: paths.Root(), Platform: goos()}
}

func (a *App) SaveSettings(s model.Settings) error {
	a.touch()
	if s.VerticalTabWidth < 140 {
		s.VerticalTabWidth = 140
	}
	if s.VerticalTabWidth > 420 {
		s.VerticalTabWidth = 420
	}
	if s.TabLayout != "vertical" {
		s.TabLayout = "horizontal"
	}
	if s.Scrollback < 500 {
		s.Scrollback = 500
	}
	if s.Scrollback > 200000 {
		s.Scrollback = 200000
	}
	// The switch also has to add or remove the key in the system's credential store.
	if on := s.RememberVault; on != a.store.Settings().RememberVault {
		if on && !a.vault.Unlocked() {
			return errors.New("unlock the vault first, then turn this on")
		}
		if err := a.vault.Remember(on); err != nil {
			return err
		}
	}
	return a.store.SetSettings(s)
}

// ---- hosts / groups / snippets ----

// savedHost looks a host up, and says so when the reason for not finding it is the locked vault.
func (a *App) savedHost(id string) (model.Host, error) {
	if h, ok := a.store.Host(id); ok {
		return h, nil
	}
	if a.store.Locked() {
		return model.Host{}, store.ErrLocked
	}
	return model.Host{}, errors.New("that host no longer exists")
}

func (a *App) SaveHost(h model.Host) (model.Host, error) { a.touch(); return a.store.SaveHost(h) }
func (a *App) DeleteHost(id string) error {
	a.touch()
	if h, ok := a.store.Host(id); ok {
		for _, f := range h.Forwards {
			a.fwd.Stop(id, f.ID)
		}
	}
	if a.vault.Unlocked() {
		_ = a.vault.SetPassword(id, nil)
	}
	return a.store.DeleteHost(id)
}
func (a *App) SaveGroup(g model.Group) (model.Group, error) { a.touch(); return a.store.SaveGroup(g) }
func (a *App) DeleteGroup(id string) error                  { a.touch(); return a.store.DeleteGroup(id) }
func (a *App) SaveSnippet(s model.Snippet) (model.Snippet, error) {
	a.touch()
	return a.store.SaveSnippet(s)
}
func (a *App) DeleteSnippet(id string) error { a.touch(); return a.store.DeleteSnippet(id) }

// DuplicateHost copies a host (the saved password is not copied).
func (a *App) DuplicateHost(id string) (model.Host, error) {
	h, err := a.savedHost(id)
	if err != nil {
		return model.Host{}, err
	}
	h.ID = ""
	h.Label += " copy"
	h.LastUsed = 0
	return a.store.SaveHost(h)
}

// TestHost connects, authenticates and disconnects.
func (a *App) TestHost(id string) (string, error) {
	h, err := a.savedHost(id)
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(a.ctx, 60*time.Second)
	defer cancel()
	return a.env.TestConnection(ctx, h)
}

// ---- known hosts ----

// CheckHosts runs static checks (no network) on every saved SSH host and returns the problems per host id.
func (a *App) CheckHosts() map[string][]sshx.HostIssue {
	var keys map[string]bool
	if a.vault.Unlocked() {
		keys = map[string]bool{}
		for _, k := range a.vault.Keys() {
			keys[k.ID] = true
		}
	}
	return sshx.CheckHosts(a.store.Data().Hosts, keys)
}

// RepairImportedHosts fixes hosts imported by an older version, which were all given the key file
// ~/.ssh/identity that ssh_config only names as a default. It returns how many hosts were changed.
func (a *App) RepairImportedHosts() (int, error) {
	var fix []model.Host
	for _, h := range a.store.Data().Hosts {
		if h.Source == "sshconfig" && h.Auth == "key" && h.KeyID == "" && h.KeyPath == "~/.ssh/identity" {
			if _, err := os.Stat(sshx.ExpandHome(h.KeyPath)); err != nil {
				h.Auth, h.KeyPath = "auto", ""
				fix = append(fix, h)
			}
		}
	}
	if len(fix) == 0 {
		return 0, nil
	}
	_, err := a.store.SaveHosts(fix)
	return len(fix), err
}

func (a *App) KnownHosts() []sshx.KnownHost { return a.env.ListKnownHosts() }
func (a *App) ForgetKnownHost(host string, port int) error {
	return a.env.ForgetHost(host, port)
}

// ---- ssh_config import ----

func (a *App) ImportSSHConfig(file string) (int, error) {
	hs, err := sshx.ImportSSHConfig(file)
	if err != nil {
		return 0, err
	}
	existing := map[string]bool{}
	for _, h := range a.store.Data().Hosts {
		existing[h.Label+"|"+h.Address] = true
	}
	var fresh []model.Host
	for _, h := range hs {
		if !existing[h.Label+"|"+h.Address] {
			fresh = append(fresh, h)
		}
	}
	if len(fresh) == 0 {
		return 0, nil
	}
	_, err = a.store.SaveHosts(fresh)
	return len(fresh), err
}

func (a *App) PickSSHConfig() (string, error) {
	home, _ := os.UserHomeDir()
	return runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{Title: "Choose an ssh config file", DefaultDirectory: filepath.Join(home, ".ssh")})
}

// ---- cloud import ----

// CloudCredentials returns what is saved for a provider (secrets included, vault must be unlocked).
func (a *App) CloudCredentials(provider string) map[string]string { return a.vault.Cloud(provider) }

// ListCloud fetches servers. When save is true the credentials go into the vault.
func (a *App) ListCloud(provider string, creds map[string]string, save bool) ([]cloud.Instance, error) {
	a.touch()
	if save {
		if err := a.vault.SetCloud(provider, creds); err != nil {
			return nil, err
		}
	}
	ctx, cancel := context.WithTimeout(a.ctx, 90*time.Second)
	defer cancel()
	switch provider {
	case "digitalocean":
		return cloud.DigitalOcean(ctx, creds["token"])
	case "aws":
		return cloud.AWS(ctx, creds["accessKey"], creds["secretKey"], creds["sessionToken"], creds["region"])
	case "azure":
		return cloud.Azure(ctx, creds["tenant"], creds["clientId"], creds["clientSecret"], creds["subscription"])
	}
	return nil, errors.New("unknown provider")
}

// ImportCloud turns the chosen servers into hosts (skipping ones already imported).
func (a *App) ImportCloud(list []cloud.Instance, username, groupID string) (int, error) {
	have := map[string]bool{}
	for _, h := range a.store.Data().Hosts {
		if h.Source != "" {
			have[h.Source+"|"+h.Address] = true
		}
	}
	var fresh []model.Host
	for _, in := range list {
		if in.Address == "" || have[in.Provider+"|"+in.Address] {
			continue
		}
		label := in.Name
		if label == "" {
			label = in.Address
		}
		fresh = append(fresh, model.Host{
			Label: label, Kind: "ssh", Address: in.Address, Port: 22, Username: username,
			Auth: "auto", GroupID: groupID, Tags: []string{in.Provider}, Source: in.Provider,
		})
	}
	if len(fresh) == 0 {
		return 0, nil
	}
	_, err := a.store.SaveHosts(fresh)
	return len(fresh), err
}

// ---- port forwarding ----

func (a *App) StartForward(hostID, fwdID string) error {
	a.touch()
	h, err := a.savedHost(hostID)
	if err != nil {
		return err
	}
	for _, f := range h.Forwards {
		if f.ID == fwdID {
			return a.fwd.Start(h, f)
		}
	}
	return errors.New("forward not found")
}

func (a *App) StopForward(hostID, fwdID string)  { a.fwd.Stop(hostID, fwdID) }
func (a *App) ListForwards() []sshx.ForwardState { return a.fwd.List() }

// ---- misc ----

func (a *App) OpenURL(u string) {
	if len(u) > 8 && (u[:8] == "https://" || u[:7] == "http://") {
		runtime.BrowserOpenURL(a.ctx, u)
	}
}

func (a *App) ClipboardGet() string  { s, _ := runtime.ClipboardGetText(a.ctx); return s }
func (a *App) ClipboardSet(s string) { _ = runtime.ClipboardSetText(a.ctx, s) }

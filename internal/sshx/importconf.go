package sshx

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/kevinburke/ssh_config"

	"sshivo/internal/model"
	"sshivo/internal/paths"
	"sshivo/internal/store"
)

// ImportSSHConfig reads ~/.ssh/config (or the given file) and returns hosts.
// Jump hosts (ProxyJump) are linked when they are defined in the same file.
func ImportSSHConfig(file string) ([]model.Host, error) {
	if file == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return nil, err
		}
		file = filepath.Join(home, ".ssh", "config")
	}
	b, err := paths.ReadSmall(file, 4<<20)
	if err != nil {
		return nil, err
	}
	cfg, err := ssh_config.Decode(bytes.NewReader(b))
	if err != nil {
		return nil, errors.New("could not read the ssh config: " + err.Error())
	}

	byAlias := map[string]*model.Host{}
	var order []string
	jumps := map[string]string{}
	now := time.Now().Unix()

	for _, block := range cfg.Hosts {
		for _, pat := range block.Patterns {
			alias := pat.String()
			if alias == "" || strings.ContainsAny(alias, "*?!") || byAlias[alias] != nil {
				continue
			}
			// Only values the file really sets: ssh_config.Get fills in defaults (notably IdentityFile
			// "~/.ssh/identity"), which would make every host look key-based with a key that does not exist.
			get := func(k string) string {
				if v, _ := cfg.GetAll(alias, k); len(v) > 0 {
					return strings.TrimSpace(v[0])
				}
				return ""
			}
			h := &model.Host{
				ID: store.NewID(), Label: alias, Kind: "ssh", Address: strings.ReplaceAll(get("HostName"), "%h", alias),
				Username: get("User"), Auth: "auto", Source: "sshconfig", Created: now,
				AgentForward: strings.EqualFold(get("ForwardAgent"), "yes"),
			}
			if h.Address == "" {
				h.Address = alias
			}
			if pc := get("ProxyCommand"); pc != "" && !strings.EqualFold(pc, "none") && get("ProxyJump") == "" {
				h.Notes = ProxyCommandNote + pc
			}
			if p, err := strconv.Atoi(get("Port")); err == nil && p > 0 {
				h.Port = p
			} else {
				h.Port = 22
			}
			if id := get("IdentityFile"); id != "" {
				h.KeyPath = expandTokens(id, alias, h.Address, h.Username)
				h.Auth = "key"
			}
			if n, err := strconv.Atoi(get("ServerAliveInterval")); err == nil {
				h.KeepAlive = n
			}
			if pj := get("ProxyJump"); pj != "" && !strings.EqualFold(pj, "none") {
				jumps[alias] = strings.TrimSpace(strings.Split(pj, ",")[0])
			}
			byAlias[alias] = h
			order = append(order, alias)
		}
	}
	out := make([]model.Host, 0, len(order))
	for _, a := range order {
		h := byAlias[a]
		if j, ok := jumps[a]; ok {
			if jh := byAlias[j]; jh != nil && jh != h {
				h.JumpHostID = jh.ID
			}
		}
		out = append(out, *h)
	}
	return out, nil
}

// ProxyCommandNote starts the notes of an imported host that relies on a ProxyCommand, which Sshivo cannot run.
const ProxyCommandNote = "ProxyCommand (not supported by Sshivo): "

// expandTokens resolves the ssh_config tokens that commonly appear in IdentityFile.
func expandTokens(v, alias, host, user string) string {
	home, _ := os.UserHomeDir()
	r := strings.NewReplacer("%d", home, "%h", host, "%n", alias, "%r", user, "%%", "%")
	return r.Replace(v)
}

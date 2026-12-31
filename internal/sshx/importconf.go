package sshx

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/kevinburke/ssh_config"

	"sshivo/internal/model"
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
	f, err := os.Open(file)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	cfg, err := ssh_config.Decode(f)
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
			get := func(k string) string { v, _ := cfg.Get(alias, k); return v }
			h := &model.Host{
				ID: store.NewID(), Label: alias, Kind: "ssh", Address: get("HostName"),
				Username: get("User"), Auth: "auto", Source: "sshconfig", Created: now,
				AgentForward: strings.EqualFold(get("ForwardAgent"), "yes"),
			}
			if h.Address == "" {
				h.Address = alias
			}
			if p, err := strconv.Atoi(get("Port")); err == nil && p > 0 {
				h.Port = p
			} else {
				h.Port = 22
			}
			if id := get("IdentityFile"); id != "" {
				h.KeyPath = id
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

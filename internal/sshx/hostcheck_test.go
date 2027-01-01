package sshx

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"sshivo/internal/model"
)

func TestImportDoesNotInventKeyFile(t *testing.T) {
	dir := t.TempDir()
	cfg := filepath.Join(dir, "config")
	os.WriteFile(cfg, []byte("Host plain\n  HostName 10.0.0.5\n  User root\n\nHost keyed\n  HostName example.com\n  IdentityFile ~/.ssh/mykey\n\nHost viapc\n  HostName 10.0.0.9\n  ProxyCommand ssh -W %h:%p bastion\n"), 0o600)
	hs, err := ImportSSHConfig(cfg)
	if err != nil {
		t.Fatal(err)
	}
	m := map[string]model.Host{}
	for _, h := range hs {
		m[h.Label] = h
	}
	if h := m["plain"]; h.KeyPath != "" || h.Auth != "auto" {
		t.Fatalf("plain host got key %q auth %q", h.KeyPath, h.Auth)
	}
	if h := m["keyed"]; h.KeyPath != "~/.ssh/mykey" || h.Auth != "key" {
		t.Fatalf("keyed host: %q %q", h.KeyPath, h.Auth)
	}
	if !strings.HasPrefix(m["viapc"].Notes, ProxyCommandNote) {
		t.Fatal("ProxyCommand not flagged")
	}
}

func TestCheckHosts(t *testing.T) {
	dir := t.TempDir()
	priv := filepath.Join(dir, "id")
	pub := filepath.Join(dir, "id.pub")
	os.WriteFile(priv, []byte("-----BEGIN OPENSSH PRIVATE KEY-----\nabc\n"), 0o600)
	os.WriteFile(pub, []byte("ssh-ed25519 AAAA test"), 0o600)
	hs := []model.Host{
		{ID: "ok", Kind: "ssh", Label: "ok", Address: "10.0.0.5", Username: "root", KeyPath: priv, Auth: "key"},
		{ID: "noaddr", Kind: "ssh", Label: "noaddr", Username: "u"},
		{ID: "badaddr", Kind: "ssh", Label: "badaddr", Address: "foo bar", Username: "u"},
		{ID: "wild", Kind: "ssh", Label: "wild", Address: "*.example.com", Username: "u"},
		{ID: "missing", Kind: "ssh", Label: "missing", Address: "a.com", Username: "u", Auth: "key", KeyPath: filepath.Join(dir, "nope")},
		{ID: "pub", Kind: "ssh", Label: "pub", Address: "a.com", Username: "u", Auth: "key", KeyPath: pub},
		{ID: "nouser", Kind: "ssh", Label: "nouser", Address: "a.com"},
		{ID: "jdead", Kind: "ssh", Label: "jdead", Address: "a.com", Username: "u", JumpHostID: "gone"},
		{ID: "j1", Kind: "ssh", Label: "j1", Address: "a.com", Username: "u", JumpHostID: "j2"},
		{ID: "j2", Kind: "ssh", Label: "j2", Address: "b.com", Username: "u", JumpHostID: "j1"},
		{ID: "viajbad", Kind: "ssh", Label: "viajbad", Address: "c.com", Username: "u", JumpHostID: "noaddr"},
		{ID: "ipv6", Kind: "ssh", Label: "ipv6", Address: "fe80::1", Username: "u"},
		{ID: "local", Kind: "local", Label: "local"},
	}
	got := CheckHosts(hs, nil)
	for _, id := range []string{"ok", "ipv6", "local"} {
		if len(got[id]) != 0 {
			t.Errorf("%s should be clean, got %v", id, got[id])
		}
	}
	for _, id := range []string{"noaddr", "badaddr", "wild", "missing", "pub", "jdead", "j1", "j2", "viajbad"} {
		errs := 0
		for _, i := range got[id] {
			if i.Level == "error" {
				errs++
			}
		}
		if errs == 0 {
			t.Errorf("%s should have an error, got %v", id, got[id])
		}
	}
	if is := got["nouser"]; len(is) != 1 || is[0].Level != "warn" {
		t.Errorf("nouser: %v", is)
	}
}

func TestParseTarget(t *testing.T) {
	ok := []struct {
		in   string
		want Target
	}{
		{"terminal.shop", Target{Address: "terminal.shop", Port: 22}},
		{"ssh terminal.shop", Target{Address: "terminal.shop", Port: 22}},
		{"  SSH   me@host.com ", Target{User: "me", Address: "host.com", Port: 22}},
		{"host:2222", Target{Address: "host", Port: 2222}},
		{"ssh -p 2200 -l bob host", Target{User: "bob", Address: "host", Port: 2200}},
		{"ssh -i ~/.ssh/k -A u@h", Target{User: "u", Address: "h", Port: 22, KeyPath: "~/.ssh/k", AgentForward: true}},
		{"ssh://u@h:2022/", Target{User: "u", Address: "h", Port: 2022}},
		{"[::1]:2222", Target{Address: "::1", Port: 2222}},
		{"fe80::1", Target{Address: "fe80::1", Port: 22}},
		{"ssh -tt host", Target{Address: "host", Port: 22}},
	}
	for _, c := range ok {
		got, err := ParseTarget(c.in)
		if err != nil || got != c.want {
			t.Errorf("%q: got %+v, %v; want %+v", c.in, got, err, c.want)
		}
	}
	for _, in := range []string{"", "ssh", "ssh -p", "ssh -p x host", "ssh -X host", "ssh host ls -la", "host:99999"} {
		if _, err := ParseTarget(in); err == nil {
			t.Errorf("%q should fail", in)
		}
	}
}

// Hosts imported before the name was written SSHivo have the old spelling in their notes.
func TestProxyCommandNoteWithOldSpelling(t *testing.T) {
	h := model.Host{ID: "x", Kind: "ssh", Label: "x", Address: "a.com", Username: "u", Notes: "ProxyCommand (not supported by Sshivo): ssh -W %h:%p gate"}
	if got := CheckHosts([]model.Host{h}, nil)["x"]; len(got) != 1 {
		t.Errorf("issues: %v", got)
	}
}

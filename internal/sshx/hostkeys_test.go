package sshx

import (
	"errors"
	"strings"
	"testing"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/knownhosts"

	"sshivo/internal/store"
)

func TestKnownHostsFormats(t *testing.T) {
	a, b := newSigner(t).PublicKey(), newSigner(t).PublicKey()
	line := func(hosts string, k ssh.PublicKey) string {
		return hosts + " " + strings.TrimSpace(string(ssh.MarshalAuthorizedKey(k))) + "\n"
	}
	for _, c := range []struct {
		name, text, host string
		trusted          bool
		others           int
	}{
		{"plain", line("srv", a), "srv:22", true, 0},
		{"other port", line("srv", a), "srv:2222", false, 0},
		{"bracketed port", line("[srv]:2222", a), "srv:2222", true, 0},
		{"several names", line("x,srv,y", a), "srv:22", true, 0},
		{"wildcard", line("*.example.com", a), "db.example.com:22", true, 0},
		{"wildcard with port", line("[*.example.com]:2222", a), "db.example.com:2222", true, 0},
		{"excluded", line("*.example.com,!db.example.com", a), "db.example.com:22", false, 0},
		{"hashed", line(knownhosts.HashHostname("srv"), a), "srv:22", true, 0},
		{"hashed, other host", line(knownhosts.HashHostname("other"), a), "srv:22", false, 0},
		{"different key", line("srv", b), "srv:22", false, 1},
		{"one of two", line("srv", b) + line("srv", a), "srv:22", true, 1},
		{"authority is no host key", "@cert-authority " + line("srv", a), "srv:22", false, 0},
		{"rubbish", "srv nonsense\n# srv\n\n", "srv:22", false, 0},
		{"IPv6", line("[fe80::1]:2222", a), "[fe80::1]:2222", true, 0},
	} {
		trusted, others, err := checkKnown(c.text, c.host, a)
		if err != nil || trusted != c.trusted || len(others) != c.others {
			t.Errorf("%s: trusted %v, %d others, %v", c.name, trusted, len(others), err)
		}
	}
	if _, _, err := checkKnown(line("srv", a)+"@revoked "+line("*", a), "srv:22", a); !errors.Is(err, errRevoked) {
		t.Errorf("a revoked key gave %v", err)
	}
	text := line("srv", a) + line("keep", a) + line(knownhosts.HashHostname("srv"), b)
	if got := withoutHost(text, "srv:22"); got != line("keep", a) {
		t.Errorf("after forgetting srv: %q", got)
	}
}

// With the trusted keys locked away, a swapped key must not pass as a new server.
func TestLockedLibraryRefusesUnknownServers(t *testing.T) {
	srv := startFull(t, serverOpts{password: "pw"})
	e, _ := newTestEnv(t)
	e.Store = store.Open(true)
	log := answer(e, nil)
	if _, err := e.TestConnection(testCtx(t), srv.host("locked", "password")); !errors.Is(err, store.ErrLocked) {
		t.Errorf("got %v", err)
	}
	if k := log.kinds(); len(k) != 0 {
		t.Errorf("asked %v although nothing could be checked", k)
	}
}

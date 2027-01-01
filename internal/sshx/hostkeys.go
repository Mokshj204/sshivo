package sshx

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha1" //nolint:gosec // OpenSSH's hashed host names are defined with SHA-1
	"encoding/base64"
	"errors"
	"fmt"
	"net"
	"path"
	"strings"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/knownhosts"

	"sshivo/internal/model"
	"sshivo/internal/store"
)

// knownLine is one entry of a known_hosts file.
type knownLine struct {
	marker string // "", "revoked" or "cert-authority"
	hosts  []string
	key    ssh.PublicKey
}

func parseKnownHosts(text string) []knownLine {
	var out []knownLine
	for line := range strings.SplitSeq(text, "\n") {
		if line = strings.TrimSpace(line); line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		marker, hosts, key, _, _, err := ssh.ParseKnownHosts([]byte(line))
		if err == nil {
			out = append(out, knownLine{strings.TrimPrefix(marker, "@"), hosts, key})
		}
	}
	return out
}

// matches reports whether the entry is for addr, which is normalised ("host" or "[host]:port").
func (l knownLine) matches(addr string) bool {
	hit := false
	for _, p := range l.hosts {
		if strings.HasPrefix(p, "|1|") {
			hit = hit || hashedMatch(p, addr)
			continue
		}
		p, not := strings.CutPrefix(p, "!")
		if knownhosts.Normalize(p) == addr || globMatch(p, addr) {
			if not {
				return false
			}
			hit = true
		}
	}
	return hit
}

// globMatch handles * and ? as known_hosts does. Brackets are plain characters there.
func globMatch(pattern, addr string) bool {
	if !strings.ContainsAny(pattern, "*?") {
		return false
	}
	ok, err := path.Match(strings.NewReplacer("\\", "\\\\", "[", "\\[", "]", "\\]").Replace(pattern), addr)
	return err == nil && ok
}

func hashedMatch(p, addr string) bool {
	f := strings.Split(p, "|") // "", "1", salt, hash
	if len(f) != 4 {
		return false
	}
	salt, err1 := base64.StdEncoding.DecodeString(f[2])
	want, err2 := base64.StdEncoding.DecodeString(f[3])
	if err1 != nil || err2 != nil {
		return false
	}
	m := hmac.New(sha1.New, salt)
	m.Write([]byte(addr))
	return hmac.Equal(m.Sum(nil), want)
}

var errRevoked = errors.New("the server's key has been revoked in your known hosts")

// checkKnown looks a host key up. trusted means it is listed for that address. Otherwise others has
// the keys that are listed for it, which is empty for a host that was never seen.
func checkKnown(text, hostname string, key ssh.PublicKey) (trusted bool, others []ssh.PublicKey, err error) {
	addr := knownhosts.Normalize(hostname)
	raw := key.Marshal()
	for _, l := range parseKnownHosts(text) {
		same := bytes.Equal(l.key.Marshal(), raw)
		switch {
		case l.marker == "revoked" && same:
			return false, nil, errRevoked
		case l.marker != "" || !l.matches(addr):
		case same:
			trusted = true
		default:
			others = append(others, l.key)
		}
	}
	return trusted, others, nil
}

// hostKeyCallback verifies against Sshivo's own known hosts and asks the
// user (trust on first use) when a host or key type has not been seen before.
func (e *Env) hostKeyCallback(ctx context.Context, sessionID string, h model.Host) ssh.HostKeyCallback {
	plain := func(hostname string, _ net.Addr, key ssh.PublicKey) error {
		text, ok := e.Store.KnownHosts()
		if !ok {
			return store.ErrLocked // without the list a swapped key would look like a new server
		}
		trusted, others, err := checkKnown(text, hostname, key)
		if err != nil || trusted {
			return err
		}
		if e.Store.Locked() {
			return store.ErrLocked // the answer could not be saved
		}
		changed := false
		var old []string
		for _, k := range others {
			// A different key *type* is not an attack, just a new algorithm.
			if k.Type() == key.Type() {
				changed = true
				old = append(old, ssh.FingerprintSHA256(k))
			}
		}
		p := Prompt{
			SessionID: sessionID, Kind: "hostkey", Host: hostname,
			KeyType: key.Type(), Fingerprint: ssh.FingerprintSHA256(key),
			Title:   "Unknown host",
			Message: fmt.Sprintf("The authenticity of %s can't be established. Trust this key and continue?", h.Label),
		}
		if changed {
			p.Kind = "hostkey-changed"
			p.Title = "HOST KEY HAS CHANGED"
			p.OldPrints = old
			p.Message = fmt.Sprintf("The key for %s is different from the one saved earlier. This can mean the server was reinstalled — or that someone is intercepting the connection.", h.Label)
		}
		ans, perr := e.Prompt(ctx, p)
		if perr != nil {
			return perr
		}
		if !ans.OK {
			return errors.New("host key was not accepted")
		}
		line := knownhosts.Line([]string{knownhosts.Normalize(hostname)}, key)
		return e.Store.EditKnownHosts(func(text string) string {
			if changed {
				text = withoutHost(text, hostname)
			}
			if text != "" && !strings.HasSuffix(text, "\n") {
				text += "\n"
			}
			return text + line + "\n"
		})
	}
	// Servers that show a certificate are checked against @cert-authority lines.
	checker := &ssh.CertChecker{
		HostKeyFallback: plain,
		IsHostAuthority: func(auth ssh.PublicKey, address string) bool {
			text, _ := e.Store.KnownHosts()
			for _, l := range parseKnownHosts(text) {
				if l.marker == "cert-authority" && bytes.Equal(l.key.Marshal(), auth.Marshal()) && l.matches(knownhosts.Normalize(address)) {
					return true
				}
			}
			return false
		},
		IsRevoked: func(cert *ssh.Certificate) bool {
			text, _ := e.Store.KnownHosts()
			for _, l := range parseKnownHosts(text) {
				if l.marker == "revoked" && (bytes.Equal(l.key.Marshal(), cert.Key.Marshal()) || bytes.Equal(l.key.Marshal(), cert.SignatureKey.Marshal())) {
					return true
				}
			}
			return false
		},
	}
	return checker.CheckHostKey
}

// withoutHost removes the entries that name exactly this host.
func withoutHost(text, hostname string) string {
	target := knownhosts.Normalize(hostname)
	var keep []string
	for line := range strings.SplitSeq(text, "\n") {
		fields := strings.Fields(line)
		drop := false
		if len(fields) > 0 && !strings.HasPrefix(fields[0], "#") && !strings.HasPrefix(fields[0], "@") {
			for h := range strings.SplitSeq(fields[0], ",") {
				if knownhosts.Normalize(h) == target || (strings.HasPrefix(h, "|1|") && hashedMatch(h, target)) {
					drop = true
				}
			}
		}
		if !drop && line != "" {
			keep = append(keep, line)
		}
	}
	if len(keep) == 0 {
		return ""
	}
	return strings.Join(keep, "\n") + "\n"
}

// ForgetHost removes a saved key (used by the UI's known-hosts manager).
func (e *Env) ForgetHost(host string, port int) error {
	if port == 0 {
		port = 22
	}
	return e.Store.EditKnownHosts(func(text string) string {
		return withoutHost(text, net.JoinHostPort(host, fmt.Sprint(port)))
	})
}

// KnownHost is a saved entry for display.
type KnownHost struct {
	Hosts       string `json:"hosts"`
	KeyType     string `json:"keyType"`
	Fingerprint string `json:"fingerprint"`
}

// ListKnownHosts returns the saved entries, or none while they are locked.
func (e *Env) ListKnownHosts() []KnownHost {
	out := []KnownHost{}
	if e.Store.Locked() {
		return out
	}
	text, _ := e.Store.KnownHosts()
	for _, l := range parseKnownHosts(text) {
		out = append(out, KnownHost{Hosts: strings.Join(l.hosts, ","), KeyType: l.key.Type(), Fingerprint: ssh.FingerprintSHA256(l.key)})
	}
	return out
}

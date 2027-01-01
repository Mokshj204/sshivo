package sshx

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"strings"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/knownhosts"

	"sshivo/internal/model"
	"sshivo/internal/paths"
)

func knownHostsPath() string {
	p := paths.File("known_hosts")
	if _, err := os.Stat(p); err != nil {
		_ = os.WriteFile(p, nil, 0o600)
	}
	return p
}

// hostKeyCallback verifies against Sshivo's own known_hosts file and asks the
// user (trust on first use) when a host or key type has not been seen before.
func (e *Env) hostKeyCallback(ctx context.Context, sessionID string, h model.Host) ssh.HostKeyCallback {
	return func(hostname string, remote net.Addr, key ssh.PublicKey) error {
		path := knownHostsPath()
		cb, err := knownhosts.New(path)
		if err != nil {
			return err
		}
		err = cb(hostname, remote, key)
		if err == nil {
			return nil
		}
		var ke *knownhosts.KeyError
		if !errors.As(err, &ke) {
			return err
		}
		changed := false
		var old []string
		for _, w := range ke.Want {
			// A different key *type* is not an attack, just a new algorithm.
			if w.Key.Type() == key.Type() {
				changed = true
				old = append(old, ssh.FingerprintSHA256(w.Key))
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
		if changed {
			removeKnownHost(path, hostname)
		}
		line := knownhosts.Line([]string{knownhosts.Normalize(hostname)}, key)
		f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY|os.O_CREATE, 0o600) //nolint:gosec // our own known_hosts
		if err != nil {
			return err
		}
		_, err = f.WriteString(line + "\n")
		if cerr := f.Close(); err == nil {
			err = cerr // otherwise the key would silently not be remembered
		}
		return err
	}
}

func removeKnownHost(path, hostname string) {
	b, err := os.ReadFile(path) //nolint:gosec // our own known_hosts
	if err != nil {
		return
	}
	target := knownhosts.Normalize(hostname)
	var keep []string
	for ln := range strings.SplitSeq(string(b), "\n") {
		fields := strings.Fields(ln)
		drop := false
		if len(fields) > 0 && !strings.HasPrefix(fields[0], "#") && !strings.HasPrefix(fields[0], "|") {
			for h := range strings.SplitSeq(fields[0], ",") {
				if knownhosts.Normalize(h) == target {
					drop = true
				}
			}
		}
		if !drop && ln != "" {
			keep = append(keep, ln)
		}
	}
	_ = os.WriteFile(path, []byte(strings.Join(keep, "\n")+"\n"), 0o600)
}

// ForgetHost removes a saved key (used by the UI's known-hosts manager).
func ForgetHost(host string, port int) {
	if port == 0 {
		port = 22
	}
	removeKnownHost(knownHostsPath(), net.JoinHostPort(host, fmt.Sprint(port)))
}

// KnownHosts lists the saved entries for display.
type KnownHost struct {
	Hosts       string `json:"hosts"`
	KeyType     string `json:"keyType"`
	Fingerprint string `json:"fingerprint"`
}

func ListKnownHosts() []KnownHost {
	out := []KnownHost{}
	b, err := os.ReadFile(knownHostsPath())
	if err != nil {
		return out
	}
	for ln := range strings.SplitSeq(string(b), "\n") {
		ln = strings.TrimSpace(ln)
		if ln == "" || strings.HasPrefix(ln, "#") {
			continue
		}
		_, hosts, pub, _, _, err := ssh.ParseKnownHosts([]byte(ln))
		if err != nil {
			continue
		}
		out = append(out, KnownHost{Hosts: strings.Join(hosts, ","), KeyType: pub.Type(), Fingerprint: ssh.FingerprintSHA256(pub)})
	}
	return out
}

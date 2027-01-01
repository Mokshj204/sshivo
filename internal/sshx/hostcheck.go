package sshx

import (
	"fmt"
	"net"
	"os"
	"regexp"
	"strings"

	"sshivo/internal/model"
)

// HostIssue is one problem found by CheckHosts without touching the network.
type HostIssue struct {
	Level string `json:"level"` // "error": it cannot connect as saved; "warn": it may not
	Msg   string `json:"msg"`
}

var hostLabel = regexp.MustCompile(`^[A-Za-z0-9_]([A-Za-z0-9_-]{0,61}[A-Za-z0-9_])?$`)

// validAddress reports whether s could be a host name or an IP address.
func validAddress(s string) (bool, string) {
	if s == "" {
		return false, "has no address"
	}
	if strings.ContainsAny(s, " \t*?%@/\\") || strings.Contains(s, "://") {
		return false, fmt.Sprintf("the address %q is not a host name or IP address", s)
	}
	t := strings.Trim(s, "[]")
	if ip := net.ParseIP(t); ip != nil {
		if ip.IsUnspecified() {
			return false, fmt.Sprintf("%s is not an address you can connect to", s)
		}
		return true, ""
	}
	if strings.Contains(t, ":") {
		return false, fmt.Sprintf("the address %q is not a valid IPv6 address (put the port in the Port box)", s)
	}
	t = strings.TrimSuffix(t, ".")
	if len(t) > 253 {
		return false, "the address is too long"
	}
	for l := range strings.SplitSeq(t, ".") {
		if !hostLabel.MatchString(l) {
			return false, fmt.Sprintf("the address %q is not a valid host name", s)
		}
	}
	return true, ""
}

// checkKeyFile looks at a private key file path.
func checkKeyFile(path string) *HostIssue {
	p := expandHome(path)
	st, err := os.Stat(p)
	if err != nil {
		return &HostIssue{"error", fmt.Sprintf("key file not found: %s", path)}
	}
	if st.IsDir() {
		return &HostIssue{"error", fmt.Sprintf("the key path is a folder, not a file: %s", path)}
	}
	f, err := os.Open(p) //nolint:gosec // the key file the user set for this host; only its start is read
	if err != nil {
		return &HostIssue{"error", fmt.Sprintf("cannot read key file: %s", path)}
	}
	defer f.Close()
	buf := make([]byte, 4096)
	n, _ := f.Read(buf)
	head := string(buf[:n])
	switch {
	case strings.HasPrefix(head, "ssh-") || strings.HasPrefix(head, "ecdsa-") || strings.Contains(head, "PUBLIC KEY"):
		return &HostIssue{"error", fmt.Sprintf("this is a public key, not the private key: %s", path)}
	case !strings.Contains(head, "PRIVATE KEY"):
		return &HostIssue{"warn", fmt.Sprintf("this does not look like a private key file: %s", path)}
	}
	return nil
}

// CheckHosts runs static checks on every SSH host and returns the problems per host id. It never connects
// anywhere, so it can only prove a host is misconfigured, not that it is reachable. vaultKeys is the set of key
// ids in the vault, or nil when the vault is locked (stored keys cannot be verified then).
func CheckHosts(hosts []model.Host, vaultKeys map[string]bool) map[string][]HostIssue {
	byID := map[string]model.Host{}
	for _, h := range hosts {
		byID[h.ID] = h
	}
	out := map[string][]HostIssue{}
	for _, h := range hosts {
		if h.Kind != "ssh" && h.Kind != "" {
			continue
		}
		var is []HostIssue
		add := func(level, msg string) { is = append(is, HostIssue{level, msg}) }

		if ok, why := validAddress(strings.TrimSpace(h.Address)); !ok {
			if h.Address == "" {
				add("error", "Has no address.")
			} else {
				add("error", strings.ToUpper(why[:1])+why[1:]+".")
			}
		}
		if h.Port < 0 || h.Port > 65535 {
			add("error", fmt.Sprintf("Port %d is out of range (1-65535).", h.Port))
		}
		if strings.TrimSpace(h.Username) == "" {
			add("warn", "No username: your local user name will be used, which is rarely what the server expects.")
		}
		if len(h.Notes) >= len(ProxyCommandNote) && strings.EqualFold(h.Notes[:len(ProxyCommandNote)], ProxyCommandNote) {
			add("error", "Uses an ssh_config ProxyCommand, which SSHivo cannot run. Use a jump host instead.")
		}
		switch {
		case h.Auth == "key" && h.KeyID == "" && strings.TrimSpace(h.KeyPath) == "":
			add("error", "Key authentication is selected but no key is chosen.")
		case h.KeyID != "":
			if vaultKeys != nil && !vaultKeys[h.KeyID] {
				add("error", "The vault key assigned to this host no longer exists.")
			}
		case strings.TrimSpace(h.KeyPath) != "":
			if iss := checkKeyFile(h.KeyPath); iss != nil {
				add(iss.Level, iss.Msg)
			}
		}
		if h.JumpHostID != "" {
			seen := map[string]bool{h.ID: true}
			cur, depth := h.JumpHostID, 0
			for cur != "" {
				j, ok := byID[cur]
				if !ok {
					add("error", "Its jump host was deleted.")
					break
				}
				if seen[cur] {
					add("error", "The jump hosts loop back on themselves.")
					break
				}
				seen[cur] = true
				if depth++; depth > 8 {
					add("error", "Too many chained jump hosts (limit 8).")
					break
				}
				if j.Kind != "ssh" && j.Kind != "" {
					add("error", fmt.Sprintf("Its jump host %q is not an SSH host.", j.Label))
					break
				}
				cur = j.JumpHostID
			}
		}
		if len(is) > 0 {
			out[h.ID] = is
		}
	}
	// A host whose jump host is itself broken cannot connect either.
	for _, h := range hosts {
		if h.JumpHostID == "" {
			continue
		}
		if j, ok := out[h.JumpHostID]; ok {
			for _, x := range j {
				if x.Level == "error" {
					out[h.ID] = append(out[h.ID], HostIssue{"error", fmt.Sprintf("Its jump host %q has a problem: %s", byID[h.JumpHostID].Label, x.Msg)})
					break
				}
			}
		}
	}
	return out
}

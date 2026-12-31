package sshx

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// Target is what a quick-connect line resolves to.
type Target struct {
	User, Address string
	Port          int
	KeyPath       string
	AgentForward  bool
}

// ParseTarget understands what people type or paste into the quick-connect box: a bare
// "host", "user@host", "host:2222", "[::1]:22", or a whole ssh command such as
// "ssh -p 2222 -i ~/.ssh/key user@host". Only options that map to a saved-host setting are accepted.
func ParseTarget(in string) (Target, error) {
	f := strings.Fields(strings.TrimSpace(in))
	if len(f) == 0 {
		return Target{}, errors.New("type something like user@server or server:2222")
	}
	t := Target{Port: 22}
	if strings.EqualFold(f[0], "ssh") {
		f = f[1:]
	}
	var dest string
	for i := 0; i < len(f); i++ {
		a := f[i]
		next := func() (string, error) {
			if i+1 >= len(f) {
				return "", fmt.Errorf("option %s needs a value", a)
			}
			i++
			return f[i], nil
		}
		switch {
		case a == "-p":
			v, err := next()
			if err != nil {
				return t, err
			}
			p, err := strconv.Atoi(v)
			if err != nil || p < 1 || p > 65535 {
				return t, fmt.Errorf("invalid port %q", v)
			}
			t.Port = p
		case a == "-l":
			v, err := next()
			if err != nil {
				return t, err
			}
			t.User = v
		case a == "-i":
			v, err := next()
			if err != nil {
				return t, err
			}
			t.KeyPath = v
		case a == "-A":
			t.AgentForward = true
		case a == "-t" || a == "-tt" || a == "-T" || a == "-q" || a == "-v" || a == "-4" || a == "-6" || a == "-C":
			// harmless here: the shell always gets a terminal when the server allows one
		case strings.HasPrefix(a, "-"):
			return t, fmt.Errorf("Sshivo cannot use the ssh option %s from this box. Save the server as a host to set it up.", a)
		case dest == "":
			dest = a
		default:
			return t, errors.New("type only the server here. Commands after the host name are not supported")
		}
	}
	if dest == "" {
		return t, errors.New("missing server address")
	}
	if strings.HasPrefix(strings.ToLower(dest), "ssh://") {
		dest = dest[len("ssh://"):]
		dest = strings.TrimSuffix(dest, "/")
	}
	if i := strings.LastIndex(dest, "@"); i >= 0 {
		t.User, dest = dest[:i], dest[i+1:]
	}
	// host:port, but not a bare IPv6 address
	if strings.HasPrefix(dest, "[") {
		if j := strings.Index(dest, "]"); j > 0 {
			rest := dest[j+1:]
			dest = dest[1:j]
			if strings.HasPrefix(rest, ":") {
				p, err := strconv.Atoi(rest[1:])
				if err != nil || p < 1 || p > 65535 {
					return t, errors.New("invalid port")
				}
				t.Port = p
			}
		}
	} else if strings.Count(dest, ":") == 1 {
		i := strings.LastIndex(dest, ":")
		p, err := strconv.Atoi(dest[i+1:])
		if err != nil || p < 1 || p > 65535 {
			return t, errors.New("invalid port")
		}
		t.Port, dest = p, dest[:i]
	}
	t.Address = dest
	if t.Address == "" {
		return t, errors.New("missing server address")
	}
	return t, nil
}

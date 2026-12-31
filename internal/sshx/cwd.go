package sshx

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// paneEnv is set on every shell session. Many servers accept LC_* variables
// (AcceptEnv LC_*), and a process inherits it, so the shell can later be found
// by its environment and its working directory read from /proc.
const paneEnv = "LC_SSHIVO_PANE"

// Where a detected directory came from, best first.
const (
	CwdSession    = "session"    // found this pane's own shell
	CwdConnection = "connection" // found a shell on this connection (may be another pane)
)

var safeID = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

// Runs on the server under sh. $1 = pane id, $2 = our local TCP port or "0".
// Prints "S:<dir>" (exact), "C:<dir>" (guess from the connection) or nothing.
// Linux only (/proc); on other systems it prints nothing and the caller falls back.
const cwdScript = `
pids=$(ls /proc 2>/dev/null | grep -E '^[0-9]+$' | sort -n)
for pid in $pids; do
  [ -r /proc/$pid/environ ] || continue
  if tr '\0' '\n' < /proc/$pid/environ 2>/dev/null | grep -qx "LC_SSHIVO_PANE=$1"; then
    d=$(readlink /proc/$pid/cwd 2>/dev/null) && [ -n "$d" ] && { echo "S:$d"; exit 0; }
  fi
done
[ "$2" = 0 ] && exit 0
for pid in $pids; do
  [ -r /proc/$pid/environ ] || continue
  if tr '\0' '\n' < /proc/$pid/environ 2>/dev/null | grep -Eq "^SSH_CONNECTION=[^ ]+ $2 "; then
    d=$(readlink /proc/$pid/cwd 2>/dev/null) && [ -n "$d" ] && { echo "C:$d"; exit 0; }
  fi
done
`

// Cwd asks the server for this pane's current directory. ok is false when it
// could not be determined (non-Linux server, hardened /proc, env refused, ...).
func (s *Session) Cwd(ctx context.Context) (dir, source string, ok bool) {
	s.mu.Lock()
	lease := s.conn
	s.mu.Unlock()
	if lease == nil || !safeID.MatchString(s.id) {
		return "", "", false
	}
	port := 0
	if s.host.JumpHostID == "" { // behind a jump host the local port means nothing to the server
		if la := lease.Client.LocalAddr(); la != nil {
			if _, p, err := splitHostPort(la.String()); err == nil {
				port, _ = strconv.Atoi(p)
			}
		}
	}
	sess, err := lease.Client.NewSession()
	if err != nil {
		return "", "", false
	}
	defer sess.Close()
	type res struct {
		out []byte
		err error
	}
	ch := make(chan res, 1)
	cmd := fmt.Sprintf("sh -c '%s' sh %s %d", strings.ReplaceAll(cwdScript, "'", ""), s.id, port)
	go func() { o, e := sess.Output(cmd); ch <- res{o, e} }()
	select {
	case r := <-ch:
		line := strings.TrimSpace(string(r.out))
		switch {
		case strings.HasPrefix(line, "S:"):
			return strings.TrimPrefix(line, "S:"), CwdSession, true
		case strings.HasPrefix(line, "C:"):
			return strings.TrimPrefix(line, "C:"), CwdConnection, true
		}
	case <-time.After(6 * time.Second):
	case <-ctx.Done():
	}
	return "", "", false
}

func splitHostPort(s string) (string, string, error) {
	i := strings.LastIndex(s, ":")
	if i < 0 {
		return "", "", errors.New("no port")
	}
	return s[:i], s[i+1:], nil
}

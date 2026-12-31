//go:build windows

package sshx

import (
	"net"
	"os"
	"time"

	"github.com/Microsoft/go-winio"
)

// dialAgent talks to the Windows OpenSSH agent (or any agent exposing a pipe
// via SSH_AUTH_SOCK). This is also how hardware keys (FIDO2) held by the agent work.
func dialAgent() (net.Conn, error) {
	pipe := `\\.\pipe\openssh-ssh-agent`
	if v := os.Getenv("SSH_AUTH_SOCK"); len(v) > 4 && v[:4] == `\\.\` {
		pipe = v
	}
	t := 2 * time.Second
	return winio.DialPipe(pipe, &t)
}

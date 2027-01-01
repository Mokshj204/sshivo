//go:build !windows

package sshx

import (
	"errors"
	"net"
	"os"
)

func dialAgent() (net.Conn, error) {
	sock := os.Getenv("SSH_AUTH_SOCK")
	if sock == "" {
		return nil, errors.New("SSH_AUTH_SOCK is not set")
	}
	return net.Dial("unix", sock) //nolint:gosec // the standard way to find the user's ssh-agent
}

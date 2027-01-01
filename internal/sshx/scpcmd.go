package sshx

import (
	"fmt"
	"os"
	"runtime"
	"strings"

	"sshivo/internal/model"
)

func shQuote(s string) string {
	if runtime.GOOS == "windows" {
		return `"` + strings.ReplaceAll(s, `"`, `\"`) + `"`
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// ScpCommand is the OpenSSH `scp` command that would do the same upload. SSHivo
// does not run it; it is shown so people can copy it into scripts.
func (e *Env) ScpCommand(h model.Host, locals []string, remoteDir string) string {
	parts := []string{"scp"}
	for _, l := range locals {
		if st, err := os.Stat(l); err == nil && st.IsDir() {
			parts = append(parts, "-r")
			break
		}
	}
	if p := hostPort(h); p != 22 {
		parts = append(parts, "-P", fmt.Sprint(p))
	}
	if h.KeyPath != "" {
		parts = append(parts, "-i", shQuote(h.KeyPath))
	}
	if h.JumpHostID != "" {
		if j, ok := e.Store.JumpHost(h.JumpHostID); ok {
			js := j.Address
			if j.Username != "" {
				js = j.Username + "@" + js
			}
			if jp := hostPort(j); jp != 22 {
				js += fmt.Sprintf(":%d", jp)
			}
			parts = append(parts, "-J", js)
		}
	}
	for _, l := range locals {
		parts = append(parts, shQuote(l))
	}
	dest := h.Address
	if h.Username != "" {
		dest = h.Username + "@" + dest
	}
	if remoteDir == "" {
		remoteDir = "~"
	}
	parts = append(parts, shQuote(dest+":"+strings.TrimSuffix(remoteDir, "/")+"/"))
	return strings.Join(parts, " ")
}

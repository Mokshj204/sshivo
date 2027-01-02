package sshx

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"unicode"

	"sshivo/internal/model"
)

func shQuote(s string) string {
	if runtime.GOOS == "windows" {
		return `"` + strings.ReplaceAll(s, `"`, `\"`) + `"`
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// scpOptions are the options that select the server: port, key and jump host.
func (e *Env) scpOptions(h model.Host) []string {
	var parts []string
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
	return parts
}

func scpHost(h model.Host) string {
	dest := h.Address
	if strings.Contains(dest, ":") && !strings.HasPrefix(dest, "[") { // IPv6
		dest = "[" + dest + "]"
	}
	if h.Username != "" {
		dest = h.Username + "@" + dest
	}
	return dest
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
	parts = append(parts, e.scpOptions(h)...)
	for _, l := range locals {
		parts = append(parts, shQuote(l))
	}
	if remoteDir == "" {
		remoteDir = "~"
	}
	parts = append(parts, shQuote(scpHost(h)+":"+strings.TrimSuffix(remoteDir, "/")+"/"))
	return strings.Join(parts, " ")
}

// safeInCommand reports whether a remote path means only itself in every shell. File names come from
// the server, so one like `a" & calc & "` must never end up in a command that the user pastes.
func safeInCommand(p string) bool {
	for _, r := range p {
		if !unicode.In(r, unicode.L, unicode.M, unicode.Nd) && !strings.ContainsRune("/._-+=@,:~ ()[]{}", r) {
			return false
		}
	}
	return true
}

// ScpDownloadCommand is the `scp` command that would download the same files.
func (e *Env) ScpDownloadCommand(h model.Host, remotes []string, folders bool, localDir string) (string, error) {
	parts := []string{"scp"}
	if folders {
		parts = append(parts, "-r")
	}
	parts = append(parts, e.scpOptions(h)...)
	for _, r := range remotes {
		if !safeInCommand(r) {
			return "", errors.New("a name has special characters that are not safe in a command - use Download instead")
		}
		parts = append(parts, shQuote(scpHost(h)+":"+r))
	}
	// Forward slashes, because a backslash before the closing quote would escape it.
	return strings.Join(append(parts, shQuote(filepath.ToSlash(localDir))), " "), nil
}

// scpLegacyExample is a command for servers without SFTP: -O makes scp use its old protocol.
func (e *Env) scpLegacyExample(h model.Host) string {
	parts := append([]string{"scp", "-O"}, e.scpOptions(h)...)
	return strings.Join(append(parts, shQuote(scpHost(h)+":/path/to/file"), "."), " ")
}

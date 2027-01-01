//go:build !windows

package termx

import (
	"bufio"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/creack/pty"
)

type unixPTY struct {
	f   *os.File
	cmd *exec.Cmd
}

func (u *unixPTY) Read(b []byte) (int, error)  { return u.f.Read(b) }
func (u *unixPTY) Write(b []byte) (int, error) { return u.f.Write(b) }
func (u *unixPTY) Kill() error {
	if u.cmd.Process != nil {
		return u.cmd.Process.Kill()
	}
	return nil
}
func (u *unixPTY) Close() error { return u.f.Close() }
func (u *unixPTY) Resize(cols, rows int) error {
	return pty.Setsize(u.f, winsize(cols, rows))
}
func (u *unixPTY) Wait() error { return u.cmd.Wait() }

func winsize(cols, rows int) *pty.Winsize {
	return &pty.Winsize{Cols: cells(cols), Rows: cells(rows)}
}

// cells fits a size into what the kernel takes, instead of letting it wrap around.
func cells(n int) uint16 {
	if n < 1 {
		return 1
	}
	if n > math.MaxUint16 {
		return math.MaxUint16
	}
	return uint16(n)
}

func startPTY(sh Shell, cwd string, env []string, cols, rows int) (ptyProc, error) {
	cmd := exec.Command(sh.Path, sh.Args...) //nolint:gosec // starting the shell the user picked is the point
	cmd.Env = append(os.Environ(), env...)
	if cwd == "" {
		cwd, _ = os.UserHomeDir()
	}
	cmd.Dir = cwd
	f, err := pty.StartWithSize(cmd, winsize(cols, rows))
	if err != nil {
		return nil, err
	}
	return &unixPTY{f: f, cmd: cmd}, nil
}

// ListShells reads $SHELL and /etc/shells.
func ListShells() []Shell {
	seen := map[string]bool{}
	var out []Shell
	add := func(p string) {
		if p == "" || seen[p] {
			return
		}
		if _, err := os.Stat(p); err != nil { //nolint:gosec // only checks that the shell exists
			return
		}
		seen[p] = true
		out = append(out, Shell{ID: p, Name: filepath.Base(p), Path: p, Args: []string{"-l"}})
	}
	add(os.Getenv("SHELL"))
	if f, err := os.Open("/etc/shells"); err == nil {
		defer f.Close()
		sc := bufio.NewScanner(f)
		for sc.Scan() {
			line := strings.TrimSpace(sc.Text())
			if strings.HasPrefix(line, "/") {
				add(line)
			}
		}
	}
	return out
}

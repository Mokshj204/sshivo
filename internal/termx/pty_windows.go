//go:build windows

package termx

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/UserExistsError/conpty"
	"golang.org/x/sys/windows"
)

var (
	shellsMu   sync.Mutex
	shellsAt   time.Time
	shellsList []Shell
)

// wslDistros lists installed WSL distributions. wsl.exe is a console program;
// started from this GUI app without CREATE_NO_WINDOW it flashes a black window
// every time, so it is hidden and bounded by a timeout.
func wslDistros(wslPath string) []string {
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, wslPath, "-l", "-q")
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
	b, err := cmd.Output()
	if err != nil {
		return nil
	}
	var out []string
	txt := strings.ReplaceAll(string(b), "\x00", "")
	for line := range strings.SplitSeq(txt, "\n") {
		d := strings.TrimSpace(strings.TrimPrefix(line, string(rune(0xFEFF))))
		// Docker Desktop's internal helper distros are not usable shells.
		if d != "" && !strings.HasPrefix(d, "docker-desktop") {
			out = append(out, d)
		}
	}
	return out
}

// winPTY wraps a ConPTY. conpty.ConPty.Close closes raw Windows handles and
// is NOT safe to call twice: a handle number freed by the first call can
// already belong to another terminal (or to WebView2) when the second call
// runs, which then closes someone else's handle and takes the whole app down.
// So Close is guarded by a Once and only the Wait goroutine calls it; closing a
// tab merely kills the process (Kill), which makes Wait return.
type winPTY struct {
	c         *conpty.ConPty
	mu        sync.Mutex
	exited    bool
	closeOnce sync.Once
	closeErr  error
}

func (w *winPTY) Read(b []byte) (int, error)  { return w.c.Read(b) }
func (w *winPTY) Write(b []byte) (int, error) { return w.c.Write(b) }
func (w *winPTY) Resize(cols, rows int) error { return w.c.Resize(cols, rows) }

func (w *winPTY) Wait() error {
	_, err := w.c.Wait(context.Background())
	w.mu.Lock()
	w.exited = true
	w.mu.Unlock()
	return err
}

// Kill ends the shell without releasing any handles.
func (w *winPTY) Kill() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.exited {
		return nil
	}
	h, err := windows.OpenProcess(windows.PROCESS_TERMINATE, false, uint32(w.c.Pid())) //nolint:gosec // Windows process IDs are 32-bit
	if err != nil {
		return err
	}
	defer func() { _ = windows.CloseHandle(h) }()
	return windows.TerminateProcess(h, 1)
}

// Close releases the pseudo console and handles, exactly once.
func (w *winPTY) Close() error {
	w.closeOnce.Do(func() { w.closeErr = w.c.Close() })
	return w.closeErr
}

func startPTY(sh Shell, cwd string, env []string, cols, rows int) (ptyProc, error) {
	parts := []string{syscall.EscapeArg(sh.Path)}
	for _, a := range sh.Args {
		parts = append(parts, syscall.EscapeArg(a))
	}
	opts := []conpty.ConPtyOption{
		conpty.ConPtyDimensions(cols, rows),
		conpty.ConPtyEnv(append(os.Environ(), env...)),
	}
	if cwd == "" {
		cwd, _ = os.UserHomeDir()
	}
	if cwd != "" {
		opts = append(opts, conpty.ConPtyWorkDir(cwd))
	}
	c, err := conpty.Start(strings.Join(parts, " "), opts...)
	if err != nil {
		return nil, err
	}
	return &winPTY{c: c}, nil
}

// ListShells finds the terminals available on this PC.
func ListShells() []Shell {
	shellsMu.Lock()
	defer shellsMu.Unlock()
	if shellsList != nil && time.Since(shellsAt) < 30*time.Second {
		return append([]Shell(nil), shellsList...)
	}
	shellsList = detectShells()
	shellsAt = time.Now()
	return append([]Shell(nil), shellsList...)
}

func detectShells() []Shell {
	var out []Shell
	add := func(id, name, path string, args ...string) {
		out = append(out, Shell{ID: id, Name: name, Path: path, Args: args})
	}
	if p, err := exec.LookPath("pwsh.exe"); err == nil {
		add("pwsh", "PowerShell 7", p, "-NoLogo")
	}
	if p, err := exec.LookPath("powershell.exe"); err == nil {
		add("powershell", "Windows PowerShell", p, "-NoLogo")
	}
	if p, err := exec.LookPath("cmd.exe"); err == nil {
		add("cmd", "Command Prompt", p)
	}
	for _, root := range []string{os.Getenv("ProgramFiles"), os.Getenv("ProgramFiles(x86)"), filepath.Join(os.Getenv("LOCALAPPDATA"), "Programs")} {
		if root == "" {
			continue
		}
		b := filepath.Join(root, "Git", "bin", "bash.exe")
		if _, err := os.Stat(b); err == nil { //nolint:gosec // only checks that Git Bash exists
			add("gitbash", "Git Bash", b, "--login", "-i")
			break
		}
	}
	if w, err := exec.LookPath("wsl.exe"); err == nil {
		for _, d := range wslDistros(w) {
			add("wsl:"+d, "WSL: "+d, w, "-d", d)
		}
	}
	return out
}

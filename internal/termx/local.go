package termx

import (
	"io"
	"sync"
	"time"
)

// Shell describes a program that can run in a local terminal tab.
type Shell struct {
	ID   string   `json:"id"`
	Name string   `json:"name"`
	Path string   `json:"path"`
	Args []string `json:"args"`
}

// ptyProc is the platform-specific pseudo-terminal behind a Local terminal.
type ptyProc interface {
	io.ReadWriteCloser
	Resize(cols, rows int) error
	Wait() error
	// Kill ends the process; it is safe to call at any time, any number of
	// times. Close releases the OS resources and is called once, after Wait.
	Kill() error
}

// Local is a shell running on this computer.
type Local struct {
	p    ptyProc
	once sync.Once
}

// StartLocal runs sh in a new PTY. Output goes to out; onExit fires once the
// process has ended and all output has been delivered.
func StartLocal(sh Shell, cwd string, env map[string]string, cols, rows int, out io.Writer, onExit func(error)) (*Local, error) {
	if cols <= 0 {
		cols = 80
	}
	if rows <= 0 {
		rows = 24
	}
	envList := []string{"TERM=xterm-256color", "COLORTERM=truecolor"}
	for k, v := range env {
		envList = append(envList, k+"="+v)
	}
	p, err := startPTY(sh, cwd, envList, cols, rows)
	if err != nil {
		return nil, err
	}
	l := &Local{p: p}
	readDone := make(chan struct{})
	go func() {
		_, _ = io.Copy(out, p)
		close(readDone)
	}()
	go func() {
		err := p.Wait()
		_ = p.Close()
		select {
		case <-readDone:
		case <-time.After(750 * time.Millisecond):
		}
		onExit(err)
	}()
	return l, nil
}

func (l *Local) Write(b []byte) (int, error) { return l.p.Write(b) }
func (l *Local) Resize(cols, rows int) error {
	if cols <= 0 || rows <= 0 {
		return nil
	}
	return l.p.Resize(cols, rows)
}
func (l *Local) Close() error {
	var err error
	l.once.Do(func() { err = l.p.Kill() })
	return err
}

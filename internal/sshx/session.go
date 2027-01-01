package sshx

import (
	"context"
	"errors"
	"fmt"
	"io"
	"sync"
	"time"

	"golang.org/x/crypto/ssh"

	"sshivo/internal/model"
	"sshivo/internal/termx"
)

// sessionNote is returned by once when the login worked but the server did not give a normal shell
// (GitHub, git-shell, SFTP-only accounts, forced commands). It is shown to the user as a plain
// message, never as a connection failure, and it never triggers a reconnect.
type sessionNote struct{ msg string }

func (n *sessionNote) Error() string { return n.msg }

// noShellHint is added when the server refuses or ends the shell straight after login.
const noShellHint = " This is normal for accounts that only allow Git or file transfer; for the latter, open Files (SFTP) instead."

// quickEnd is how long a shell may live, with nothing typed, before ending counts as "the server gave no shell".
const quickEnd = 10 * time.Second

// Session is an interactive shell on a remote host. It reconnects by itself
// when the network drops (if enabled) and implements termx.Terminal.
type Session struct {
	env  *Env
	id   string
	host model.Host

	onData  func([]byte)
	onState func(state, message string)

	mu         sync.Mutex
	cols, rows int
	stdin      io.WriteCloser
	sess       *ssh.Session
	conn       *Lease
	cancel     context.CancelFunc
	state      string
	ranStartup bool
	wrote      bool // the user (or the startup command) has sent something this connection
	sink       *termx.Sink
	tee        func([]byte)
	running    bool
}

// NewSession creates a session; call Start to connect.
// onData receives batched terminal output, onState gets
// connecting | connected | reconnecting | closed | error.
func (e *Env) NewSession(id string, h model.Host, cols, rows int, onData func([]byte), onState func(state, msg string), tee func([]byte)) *Session {
	if cols <= 0 {
		cols = 80
	}
	if rows <= 0 {
		rows = 24
	}
	s := &Session{env: e, id: id, host: h, cols: cols, rows: rows, onData: onData, onState: onState, tee: tee}
	s.sink = termx.NewSink(onData, tee)
	return s
}

func (s *Session) setState(state, msg string) {
	s.mu.Lock()
	s.state = state
	s.mu.Unlock()
	s.onState(state, msg)
}

// State returns the current state name.
func (s *Session) State() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.state
}

// Start connects in the background. Safe to call again after error/closed.
func (s *Session) Start() {
	s.mu.Lock()
	if s.running {
		s.mu.Unlock()
		return
	}
	s.running = true
	ctx, cancel := context.WithCancel(context.Background())
	s.cancel = cancel
	s.mu.Unlock()
	go s.run(ctx)
}

func (s *Session) run(ctx context.Context) {
	defer func() {
		s.mu.Lock()
		s.running = false
		s.mu.Unlock()
	}()
	attempt := 0
	for {
		if attempt == 0 {
			s.setState("connecting", "")
		}
		connected, err := s.once(ctx)
		s.sink.Flush()
		if ctx.Err() != nil {
			s.setState("closed", "")
			return
		}
		var note *sessionNote
		if errors.As(err, &note) {
			s.setState("closed", note.msg)
			return
		}
		if err == nil {
			s.setState("closed", "")
			return
		}
		if connected {
			attempt = 0
		}
		st := s.env.Store.Settings()
		if (connected || attempt > 0) && st.AutoReconnect && attempt < st.ReconnectMax && !errors.Is(err, ErrCancelled) {
			attempt++
			wait := time.Duration(1<<min(attempt, 5)) * time.Second
			s.setState("reconnecting", fmt.Sprintf("Connection lost (%v). Retry %d/%d in %ds", err, attempt, st.ReconnectMax, int(wait/time.Second)))
			select {
			case <-time.After(wait):
			case <-ctx.Done():
				s.setState("closed", "")
				return
			}
			s.setState("reconnecting", fmt.Sprintf("Reconnecting (attempt %d/%d)", attempt, st.ReconnectMax))
			continue
		}
		s.setState("error", err.Error())
		return
	}
}

// once runs a single connection. connected reports whether the shell started;
// err is nil only when the remote shell ended normally.
func (s *Session) once(ctx context.Context) (connected bool, err error) {
	conn, err := s.env.Acquire(ctx, s.id, s.host)
	if err != nil {
		return false, err
	}
	defer conn.Close()

	sess, err := conn.Client.NewSession()
	if err != nil {
		return false, &sessionNote{"Signed in, but the server would not open a session (" + err.Error() + ")." + noShellHint}
	}
	defer sess.Close()

	if s.host.AgentForward {
		conn.ForwardAgent(sess)
	}
	for k, v := range s.host.Env {
		_ = sess.Setenv(k, v) // many servers refuse; that is fine
	}
	_ = sess.Setenv(paneEnv, s.id) // lets Cwd find this pane's shell later

	s.mu.Lock()
	cols, rows := s.cols, s.rows
	s.mu.Unlock()
	modes := ssh.TerminalModes{ssh.ECHO: 1, ssh.TTY_OP_ISPEED: 38400, ssh.TTY_OP_OSPEED: 38400}
	sess.Stdout = s.sink
	sess.Stderr = s.sink
	// Like OpenSSH, carry on without a terminal when the server refuses one: GitHub does, and then
	// still prints its greeting through the shell request.
	if err := sess.RequestPty("xterm-256color", rows, cols, modes); err != nil {
		_, _ = s.sink.Write([]byte("\r\n[sshivo] The server refused a terminal (PTY); continuing without one.\r\n"))
	}
	stdin, err := sess.StdinPipe()
	if err != nil {
		return false, err
	}
	if err := sess.Shell(); err != nil {
		return false, &sessionNote{"Signed in, but the server refused to start a shell (" + err.Error() + ")." + noShellHint}
	}
	started := time.Now()

	s.mu.Lock()
	s.wrote = false
	s.stdin, s.sess, s.conn = stdin, sess, conn
	first := !s.ranStartup
	s.ranStartup = true
	s.mu.Unlock()
	s.env.Store.Touch(s.host.ID)
	s.setState("connected", "")

	if first && s.host.StartupCommand != "" {
		s.mu.Lock()
		s.wrote = true
		s.mu.Unlock()
		_, _ = stdin.Write([]byte(s.host.StartupCommand + "\n"))
	}

	waitErr := make(chan error, 1)
	go func() { waitErr <- sess.Wait() }()
	select {
	case <-ctx.Done():
		sess.Close() // the connection may be shared; only end our channel
		<-waitErr    //nolint:errcheck // the reason is already known
		return true, ctx.Err()
	case <-conn.Done():
		<-waitErr //nolint:errcheck // the reason is already known
		return true, errors.New("connection closed by the network or server")
	case werr := <-waitErr:
		s.mu.Lock()
		s.stdin, s.sess, s.conn = nil, nil, nil
		wrote := s.wrote
		s.mu.Unlock()
		var exit *ssh.ExitError
		if werr == nil || errors.As(werr, &exit) || errors.Is(werr, io.EOF) {
			if !wrote && time.Since(started) < quickEnd {
				// Signed in, then the server ended the session by itself before anything was typed.
				s.sink.Flush()
				m := "Signed in, but the server ended the session straight away, so there is no shell to use. What it said is shown above."
				if exit != nil {
					m = fmt.Sprintf("Signed in, but the server ended the session straight away (exit status %d), so there is no shell to use. What it said is shown above.", exit.ExitStatus())
				}
				return true, &sessionNote{m + noShellHint}
			}
			return true, nil
		}
		var missing *ssh.ExitMissingError
		if errors.As(werr, &missing) {
			return true, errors.New("connection dropped")
		}
		return true, werr
	}
}

// Write sends keystrokes to the remote shell.
func (s *Session) Write(p []byte) (int, error) {
	s.mu.Lock()
	in := s.stdin
	s.wrote = true
	s.mu.Unlock()
	if in == nil {
		return 0, errors.New("not connected")
	}
	return in.Write(p)
}

// Resize tells the remote PTY about the new window size.
func (s *Session) Resize(cols, rows int) error {
	if cols <= 0 || rows <= 0 {
		return nil
	}
	s.mu.Lock()
	s.cols, s.rows = cols, rows
	sess := s.sess
	s.mu.Unlock()
	if sess == nil {
		return nil
	}
	return sess.WindowChange(rows, cols)
}

// Close ends the session for good.
func (s *Session) Close() error {
	s.mu.Lock()
	cancel := s.cancel
	conn := s.conn
	s.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	if conn != nil {
		conn.Close()
	}
	return nil
}

// Client exposes the live SSH client (used to open SFTP/forwards on the same
// connection if wanted). Nil when not connected.
func (s *Session) Client() *ssh.Client {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.conn == nil {
		return nil
	}
	return s.conn.Client
}

package sshx

import (
	"strings"
	"sync"
	"testing"
	"time"

	"sshivo/internal/model"
)

// pane is a running session with its output and states recorded.
type pane struct {
	*Session
	mu     sync.Mutex
	out    strings.Builder
	states []string
	last   string
}

func openPane(t *testing.T, e *Env, h model.Host) *pane {
	t.Helper()
	p := &pane{}
	p.Session = e.NewSession("pane1", h, 100, 30,
		func(b []byte) { p.mu.Lock(); p.out.Write(b); p.mu.Unlock() },
		func(st, msg string) { p.mu.Lock(); p.states = append(p.states, st); p.last = msg; p.mu.Unlock() }, nil)
	p.Start()
	t.Cleanup(func() { _ = p.Close() })
	return p
}

func (p *pane) output() string { p.mu.Lock(); defer p.mu.Unlock(); return p.out.String() }

func (p *pane) count(state string) (n int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, s := range p.states {
		if s == state {
			n++
		}
	}
	return
}

func (p *pane) typed(t *testing.T, s string) {
	t.Helper()
	if _, err := p.Write([]byte(s)); err != nil {
		t.Fatal(err)
	}
}

func TestShellSession(t *testing.T) {
	srv := startFull(t, serverOpts{password: "pw"})
	e, _ := newTestEnv(t)
	h := srv.host("shell", "password")
	h.StartupCommand = "cd /srv"
	h.Env = map[string]string{"LC_TEST": "yes"}
	p := openPane(t, e, h)
	waitFor(t, func() bool { return strings.Contains(p.output(), "you said: cd /srv\n") }, "the startup command")
	p.typed(t, "hello\n")
	waitFor(t, func() bool { return strings.Contains(p.output(), "you said: hello\n") }, "the reply to what was typed")

	if err := p.Resize(132, 43); err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() (ok bool) {
		srv.snapshot(func() { ok = len(srv.sizes) == 2 && srv.sizes[1] == [2]uint32{132, 43} })
		return
	}, "the new window size")
	srv.snapshot(func() {
		if srv.sizes[0] != [2]uint32{100, 30} {
			t.Errorf("started at %v, want 100x30", srv.sizes[0])
		}
		if srv.env["LC_TEST"] != "yes" || srv.env[paneEnv] != "pane1" {
			t.Errorf("environment: %v", srv.env)
		}
	})

	p.typed(t, "exit\n")
	waitFor(t, func() bool { return p.State() == "closed" }, "the session to close")
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.last != "" { // a message would show a card instead of closing the pane
		t.Errorf("a normal exit left the message %q", p.last)
	}
}

func TestReconnectAfterDrop(t *testing.T) {
	srv := startFull(t, serverOpts{password: "pw"})
	e, _ := newTestEnv(t)
	h := srv.host("drop", "password")
	h.StartupCommand = "once"
	p := openPane(t, e, h)
	waitFor(t, func() bool { return strings.Contains(p.output(), "once") }, "the first connection")
	srv.dropAll()
	waitFor(t, func() bool { return p.count("connected") == 2 }, "the session to reconnect")
	if p.count("reconnecting") == 0 {
		t.Error("the user was not told about the reconnect")
	}
	p.typed(t, "back\n")
	waitFor(t, func() bool { return strings.Contains(p.output(), "you said: back\n") }, "the new shell to answer")
	if n := strings.Count(p.output(), "you said: once"); n != 1 {
		t.Errorf("the startup command ran %d times, want 1", n)
	}
}

func TestNoReconnectWhenTurnedOff(t *testing.T) {
	srv := startFull(t, serverOpts{password: "pw"})
	e, _ := newTestEnv(t)
	st := e.Store.Settings()
	off := st
	off.AutoReconnect = false
	if err := e.Store.SetSettings(off); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = e.Store.SetSettings(st) })
	p := openPane(t, e, srv.host("nore", "password"))
	waitFor(t, func() bool { return p.State() == "connected" }, "the connection")
	srv.dropAll()
	waitFor(t, func() bool { return p.State() == "error" }, "the drop to be reported")
	if p.count("reconnecting") != 0 {
		t.Error("reconnected although it is turned off")
	}
}

func TestClosingAPaneDoesNotReconnect(t *testing.T) {
	srv := startFull(t, serverOpts{password: "pw"})
	e, _ := newTestEnv(t)
	p := openPane(t, e, srv.host("close", "password"))
	waitFor(t, func() bool { return p.State() == "connected" }, "the connection")
	_ = p.Close()
	waitFor(t, func() bool { return p.State() == "closed" && e.OpenConnections() == 0 }, "everything to close")
	time.Sleep(50 * time.Millisecond)
	if p.count("reconnecting") != 0 || srv.loginCount() != 1 {
		t.Errorf("states %v, %d logins", p.states, srv.loginCount())
	}
}

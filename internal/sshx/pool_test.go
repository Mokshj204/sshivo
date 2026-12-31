package sshx

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"net"
	"os"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"

	"sshivo/internal/model"
	"sshivo/internal/store"
	"sshivo/internal/vault"
)

// paths caches its root on first use, so one data directory serves all tests.
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "sshivo-sshx-test")
	if err != nil {
		panic(err)
	}
	os.Setenv("SSHIVO_HOME", dir)
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

// testServer is a tiny in-process SSH server that accepts one password and
// lets clients open session channels.
type testServer struct {
	mode    string // "" accepts and ignores requests; "greet", "nopty-greet", "noshell" mimic Git hosts
	ln      net.Listener
	accepts atomic.Int32
	open    atomic.Int32
}

func startServer(t *testing.T) *testServer {
	t.Helper()
	_, priv, _ := ed25519.GenerateKey(rand.Reader)
	signer, _ := ssh.NewSignerFromKey(priv)
	cfg := &ssh.ServerConfig{PasswordCallback: func(c ssh.ConnMetadata, p []byte) (*ssh.Permissions, error) {
		if string(p) == "pw" {
			return nil, nil
		}
		return nil, ssh.ErrNoAuth
	}}
	cfg.AddHostKey(signer)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	s := &testServer{ln: ln}
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			s.accepts.Add(1)
			go func() {
				sc, chans, reqs, err := ssh.NewServerConn(c, cfg)
				if err != nil {
					return
				}
				s.open.Add(1)
				defer s.open.Add(-1)
				go ssh.DiscardRequests(reqs)
				go func() {
					for nc := range chans {
						ch, r, err := nc.Accept()
						if err == nil {
							if s.mode == "" {
								go ssh.DiscardRequests(r)
								_ = ch
							} else {
								go s.serveSession(ch, r)
							}
						}
					}
				}()
				_ = sc.Wait()
			}()
		}
	}()
	return s
}

// serveSession behaves like a Git host: it may refuse a terminal or a shell, or greet and hang up.
func (s *testServer) serveSession(ch ssh.Channel, reqs <-chan *ssh.Request) {
	for r := range reqs {
		switch r.Type {
		case "pty-req":
			_ = r.Reply(s.mode != "nopty-greet", nil)
		case "shell":
			if s.mode == "noshell" {
				_ = r.Reply(false, nil)
				continue
			}
			_ = r.Reply(true, nil)
			_, _ = ch.Write([]byte("Hi test! You've successfully authenticated, but this server does not provide shell access.\r\n"))
			_, _ = ch.SendRequest("exit-status", false, ssh.Marshal(struct{ C uint32 }{1}))
			_ = ch.Close()
		default:
			_ = r.Reply(false, nil)
		}
	}
}

func newTestEnv(t *testing.T) (*Env, *atomic.Int32) {
	var pwPrompts atomic.Int32
	e := &Env{Store: store.Open(), Vault: vault.New()}
	e.Prompt = func(ctx context.Context, p Prompt) (Answer, error) {
		switch p.Kind {
		case "password":
			pwPrompts.Add(1)
			return Answer{OK: true, Values: []string{"pw"}}, nil
		default: // host key
			return Answer{OK: true}, nil
		}
	}
	e.Emit = func(string, any) {}
	return e, &pwPrompts
}

func hostFor(s *testServer) model.Host {
	_, port, _ := net.SplitHostPort(s.ln.Addr().String())
	p, _ := strconv.Atoi(port)
	return model.Host{ID: "h1", Label: "t", Kind: "ssh", Address: "127.0.0.1", Port: p, Username: "u", Auth: "password"}
}

func TestPoolSharesOneConnection(t *testing.T) {
	srv := startServer(t)
	e, prompts := newTestEnv(t)
	h := hostFor(srv)

	var wg sync.WaitGroup
	leases := make([]*Lease, 5)
	for i := range leases {
		wg.Add(1)
		go func() {
			defer wg.Done()
			l, err := e.Acquire(context.Background(), "s"+strconv.Itoa(i), h)
			if err != nil {
				t.Error(err)
				return
			}
			leases[i] = l
		}()
	}
	wg.Wait()
	if t.Failed() {
		return
	}
	if n := srv.accepts.Load(); n != 1 {
		t.Fatalf("server saw %d connections, want 1", n)
	}
	if n := prompts.Load(); n != 1 {
		t.Fatalf("asked for the password %d times, want 1", n)
	}
	for _, l := range leases {
		s, err := l.Client.NewSession()
		if err != nil {
			t.Fatalf("channel on shared connection: %v", err)
		}
		s.Close()
	}
	// Releasing all but one keeps the connection alive.
	for _, l := range leases[:4] {
		l.Close()
		l.Close() // double close must not double-release
	}
	time.Sleep(100 * time.Millisecond)
	if srv.open.Load() != 1 {
		t.Fatal("connection closed while a lease was still held")
	}
	if s, err := leases[4].Client.NewSession(); err != nil {
		t.Fatalf("remaining lease unusable: %v", err)
	} else {
		s.Close()
	}
	leases[4].Close()
	waitFor(t, func() bool { return srv.open.Load() == 0 }, "connection to close after last lease")

	// A new acquire after everything closed dials fresh (and prompts again,
	// since nothing was saved).
	l, err := e.Acquire(context.Background(), "again", h)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	if srv.accepts.Load() != 2 || prompts.Load() != 2 {
		t.Fatalf("accepts=%d prompts=%d, want 2 and 2", srv.accepts.Load(), prompts.Load())
	}
}

func TestPoolRedialsAfterDrop(t *testing.T) {
	srv := startServer(t)
	e, _ := newTestEnv(t)
	h := hostFor(srv)
	l1, err := e.Acquire(context.Background(), "a", h)
	if err != nil {
		t.Fatal(err)
	}
	l1.p.conn.Close() // simulate the network dropping
	<-l1.Done()
	l2, err := e.Acquire(context.Background(), "b", h)
	if err != nil {
		t.Fatalf("acquire after drop: %v", err)
	}
	defer l2.Close()
	if l2.p == l1.p {
		t.Fatal("reused a dead connection")
	}
	if s, err := l2.Client.NewSession(); err != nil {
		t.Fatal(err)
	} else {
		s.Close()
	}
	l1.Close()
}

func TestPoolFailedDialIsNotCached(t *testing.T) {
	srv := startServer(t)
	e, _ := newTestEnv(t)
	h := hostFor(srv)
	e.Prompt = func(ctx context.Context, p Prompt) (Answer, error) {
		if p.Kind == "password" {
			return Answer{OK: false}, nil // user cancels
		}
		return Answer{OK: true}, nil
	}
	if _, err := e.Acquire(context.Background(), "a", h); err == nil {
		t.Fatal("expected cancel error")
	}
	e.poolMu.Lock()
	n := len(e.pool)
	e.poolMu.Unlock()
	if n != 0 {
		t.Fatalf("failed dial left %d pool entries", n)
	}
}

func waitFor(t *testing.T, f func() bool, what string) {
	t.Helper()
	for i := 0; i < 100; i++ {
		if f() {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}

// Several panes/SFTP sessions on one server are one connection, not several.
func TestOpenConnectionsCountsSharedOnce(t *testing.T) {
	srv := startServer(t)
	e, _ := newTestEnv(t)
	h := hostFor(srv)
	if n := e.OpenConnections(); n != 0 {
		t.Fatalf("got %d, want 0", n)
	}
	var ls []*Lease
	for i := 0; i < 3; i++ {
		l, err := e.Acquire(context.Background(), "x"+strconv.Itoa(i), h)
		if err != nil {
			t.Fatal(err)
		}
		ls = append(ls, l)
	}
	if n := e.OpenConnections(); n != 1 {
		t.Fatalf("3 leases on one server counted as %d connections, want 1", n)
	}
	for _, l := range ls {
		l.Close()
	}
	waitFor(t, func() bool { return e.OpenConnections() == 0 }, "count to drop to 0")
}

// runSession starts a shell on the test server and returns the output and the final state and message.
func runSession(t *testing.T, srv *testServer) (out, state, msg string) {
	t.Helper()
	e, _ := newTestEnv(t)
	var mu sync.Mutex
	var buf []byte
	done := make(chan [2]string, 8)
	sess := e.NewSession("sx", hostFor(srv), 80, 24,
		func(b []byte) { mu.Lock(); buf = append(buf, b...); mu.Unlock() },
		func(st, m string) {
			if st == "closed" || st == "error" {
				done <- [2]string{st, m}
			}
		}, nil)
	sess.Start()
	defer sess.Close()
	select {
	case r := <-done:
		mu.Lock()
		defer mu.Unlock()
		return string(buf), r[0], r[1]
	case <-time.After(10 * time.Second):
		t.Fatal("session never finished")
	}
	return
}

func TestGitHostWithoutPTYShowsGreetingNotFailure(t *testing.T) {
	srv := startServer(t)
	srv.mode = "nopty-greet"
	out, state, msg := runSession(t, srv)
	if state != "closed" || !strings.HasPrefix(msg, "Signed in") {
		t.Fatalf("state %q message %q, want closed + a Signed in note", state, msg)
	}
	if !strings.Contains(out, "does not provide shell access") {
		t.Fatalf("greeting missing from output: %q", out)
	}
	if !strings.Contains(out, "refused a terminal") {
		t.Fatalf("no notice about the refused PTY: %q", out)
	}
}

func TestShellRefusedIsNotAConnectionFailure(t *testing.T) {
	srv := startServer(t)
	srv.mode = "noshell"
	_, state, msg := runSession(t, srv)
	if state != "closed" || !strings.HasPrefix(msg, "Signed in, but the server refused to start a shell") {
		t.Fatalf("state %q message %q", state, msg)
	}
}

func TestGreetThenHangUpWithPTY(t *testing.T) {
	srv := startServer(t)
	srv.mode = "greet"
	_, state, msg := runSession(t, srv)
	if state != "closed" || !strings.Contains(msg, "ended the session straight away (exit status 1)") {
		t.Fatalf("state %q message %q", state, msg)
	}
}

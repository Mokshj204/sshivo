package sshx

import (
	"bufio"
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"io"
	"net"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"

	"sshivo/internal/model"
)

// fullServer is an in-process SSH server with the features real servers have: password, key and
// keyboard-interactive login, an echoing shell, exec, SFTP (in memory) and port forwarding.
type fullServer struct {
	addr string
	ln   net.Listener
	cfg  *ssh.ServerConfig

	mu     sync.Mutex
	conns  []net.Conn
	logins int
	execs  []string
	env    map[string]string
	sizes  [][2]uint32 // cols, rows: from the PTY request, then every resize
	dialed []string    // direct-tcpip targets
	files  sftp.Handlers
}

type serverOpts struct {
	addr     string // empty picks a free port
	hostKey  ssh.Signer
	password string        // empty refuses passwords
	key      ssh.PublicKey // nil refuses keys
	code     string        // keyboard-interactive answer; empty refuses it
}

func newSigner(t *testing.T) ssh.Signer {
	t.Helper()
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	s, err := ssh.NewSignerFromKey(priv)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func startFull(t *testing.T, o serverOpts) *fullServer {
	t.Helper()
	denied := errors.New("denied")
	cfg := &ssh.ServerConfig{}
	if o.password != "" {
		cfg.PasswordCallback = func(_ ssh.ConnMetadata, p []byte) (*ssh.Permissions, error) {
			if string(p) != o.password {
				return nil, denied
			}
			return nil, nil
		}
	}
	if o.key != nil {
		cfg.PublicKeyCallback = func(_ ssh.ConnMetadata, k ssh.PublicKey) (*ssh.Permissions, error) {
			if !bytes.Equal(k.Marshal(), o.key.Marshal()) {
				return nil, denied
			}
			return nil, nil
		}
	}
	if o.code != "" {
		cfg.KeyboardInteractiveCallback = func(_ ssh.ConnMetadata, ask ssh.KeyboardInteractiveChallenge) (*ssh.Permissions, error) {
			a, err := ask("Two-factor", "Enter your code", []string{"Code: "}, []bool{false})
			if err != nil || len(a) != 1 || a[0] != o.code {
				return nil, denied
			}
			return nil, nil
		}
	}
	if o.hostKey == nil {
		o.hostKey = newSigner(t)
	}
	cfg.AddHostKey(o.hostKey)
	if o.addr == "" {
		o.addr = "127.0.0.1:0"
	}
	ln, err := net.Listen("tcp", o.addr)
	if err != nil {
		t.Fatal(err)
	}
	s := &fullServer{addr: ln.Addr().String(), ln: ln, cfg: cfg, env: map[string]string{}, files: sftp.InMemHandler()}
	t.Cleanup(s.stop)
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go s.serve(c)
		}
	}()
	return s
}

// dropAll cuts every connection, like a network failure.
func (s *fullServer) dropAll() {
	s.mu.Lock()
	cs := s.conns
	s.conns = nil
	s.mu.Unlock()
	for _, c := range cs {
		c.Close()
	}
}

func (s *fullServer) stop() { s.ln.Close(); s.dropAll() }

func (s *fullServer) serve(c net.Conn) {
	sc, chans, reqs, err := ssh.NewServerConn(c, s.cfg)
	if err != nil {
		c.Close()
		return
	}
	s.mu.Lock()
	s.conns = append(s.conns, c)
	s.logins++
	s.mu.Unlock()
	go s.globalRequests(sc, reqs)
	for nc := range chans {
		switch nc.ChannelType() {
		case "session":
			if ch, r, err := nc.Accept(); err == nil {
				go s.session(ch, r)
			}
		case "direct-tcpip":
			go s.direct(nc)
		default:
			_ = nc.Reject(ssh.UnknownChannelType, "unsupported")
		}
	}
}

func (s *fullServer) direct(nc ssh.NewChannel) {
	var d struct {
		Host     string
		Port     uint32
		From     string
		FromPort uint32
	}
	if err := ssh.Unmarshal(nc.ExtraData(), &d); err != nil {
		_ = nc.Reject(ssh.ConnectionFailed, "bad request")
		return
	}
	target := net.JoinHostPort(d.Host, strconv.Itoa(int(d.Port)))
	s.mu.Lock()
	s.dialed = append(s.dialed, target)
	s.mu.Unlock()
	up, err := net.Dial("tcp", target)
	if err != nil {
		_ = nc.Reject(ssh.ConnectionFailed, err.Error())
		return
	}
	ch, r, err := nc.Accept()
	if err != nil {
		up.Close()
		return
	}
	go ssh.DiscardRequests(r)
	join(ch, up)
}

func join(ch ssh.Channel, c net.Conn) {
	var wg sync.WaitGroup
	wg.Add(2)
	go func() { defer wg.Done(); _, _ = io.Copy(ch, c); _ = ch.CloseWrite() }()
	go func() {
		defer wg.Done()
		_, _ = io.Copy(c, ch)
		if t, ok := c.(*net.TCPConn); ok {
			_ = t.CloseWrite()
		}
	}()
	wg.Wait()
	ch.Close()
	c.Close()
}

// globalRequests answers keepalives and remote forwards.
func (s *fullServer) globalRequests(sc *ssh.ServerConn, reqs <-chan *ssh.Request) {
	lns := map[string]net.Listener{}
	defer func() {
		for _, l := range lns {
			l.Close()
		}
	}()
	for r := range reqs {
		var f struct {
			Addr string
			Port uint32
		}
		switch r.Type {
		case "tcpip-forward":
			_ = ssh.Unmarshal(r.Payload, &f)
			key := net.JoinHostPort(f.Addr, strconv.Itoa(int(f.Port)))
			l, err := net.Listen("tcp", key)
			if err != nil {
				_ = r.Reply(false, nil)
				continue
			}
			lns[key] = l
			_ = r.Reply(true, nil)
			go func() {
				for {
					c, err := l.Accept()
					if err != nil {
						return
					}
					ch, rq, err := sc.OpenChannel("forwarded-tcpip", ssh.Marshal(struct {
						Addr     string
						Port     uint32
						From     string
						FromPort uint32
					}{f.Addr, f.Port, "127.0.0.1", 1}))
					if err != nil {
						c.Close()
						continue
					}
					go ssh.DiscardRequests(rq)
					go join(ch, c)
				}
			}()
		case "cancel-tcpip-forward":
			_ = ssh.Unmarshal(r.Payload, &f)
			key := net.JoinHostPort(f.Addr, strconv.Itoa(int(f.Port)))
			if l := lns[key]; l != nil {
				l.Close()
				delete(lns, key)
			}
			_ = r.Reply(true, nil)
		default: // keepalive@openssh.com gets a failure reply from OpenSSH too
			if r.WantReply {
				_ = r.Reply(false, nil)
			}
		}
	}
}

func (s *fullServer) session(ch ssh.Channel, reqs <-chan *ssh.Request) {
	exit := func(code uint32) {
		_, _ = ch.SendRequest("exit-status", false, ssh.Marshal(struct{ C uint32 }{code}))
		ch.Close()
	}
	for r := range reqs {
		switch r.Type {
		case "pty-req":
			var p struct {
				Term       string
				Cols, Rows uint32
				W, H       uint32
				Modes      string
			}
			_ = ssh.Unmarshal(r.Payload, &p)
			s.mu.Lock()
			s.sizes = append(s.sizes, [2]uint32{p.Cols, p.Rows})
			s.mu.Unlock()
			_ = r.Reply(true, nil)
		case "window-change":
			var p struct{ Cols, Rows, W, H uint32 }
			_ = ssh.Unmarshal(r.Payload, &p)
			s.mu.Lock()
			s.sizes = append(s.sizes, [2]uint32{p.Cols, p.Rows})
			s.mu.Unlock()
		case "env":
			var p struct{ K, V string }
			_ = ssh.Unmarshal(r.Payload, &p)
			s.mu.Lock()
			s.env[p.K] = p.V
			s.mu.Unlock()
			_ = r.Reply(true, nil)
		case "exec":
			var p struct{ Cmd string }
			_ = ssh.Unmarshal(r.Payload, &p)
			s.mu.Lock()
			s.execs = append(s.execs, p.Cmd)
			s.mu.Unlock()
			_ = r.Reply(true, nil)
			exit(0)
		case "subsystem":
			var p struct{ Name string }
			_ = ssh.Unmarshal(r.Payload, &p)
			_ = r.Reply(p.Name == "sftp", nil)
			if p.Name == "sftp" {
				go func() { _ = sftp.NewRequestServer(ch, s.files).Serve(); ch.Close() }()
			}
		case "shell":
			_ = r.Reply(true, nil)
			go func() {
				in := bufio.NewReader(ch)
				for {
					line, err := in.ReadString('\n')
					if err != nil {
						ch.Close()
						return
					}
					if line == "exit\n" {
						exit(0)
						return
					}
					_, _ = io.WriteString(ch, "you said: "+line)
				}
			}()
		default:
			_ = r.Reply(false, nil)
		}
	}
}

// snapshot runs f while holding the server's lock.
func (s *fullServer) snapshot(f func()) { s.mu.Lock(); defer s.mu.Unlock(); f() }

func (s *fullServer) loginCount() (n int) { s.snapshot(func() { n = s.logins }); return }

// host describes the server as a saved host would.
func (s *fullServer) host(id, auth string) model.Host {
	h, port, _ := net.SplitHostPort(s.addr)
	p, _ := strconv.Atoi(port)
	// Check the connection every second: macOS sometimes does not tell the client that the server
	// closed it, and then only the keepalive notices.
	return model.Host{ID: id, Label: id, Kind: "ssh", Address: h, Port: p, Username: "u", Auth: auth, KeepAlive: 1}
}

// promptLog answers prompts with f (host keys are accepted when f is nil) and remembers them.
type promptLog struct {
	mu   sync.Mutex
	seen []Prompt
}

func (l *promptLog) kinds() (ks []string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, p := range l.seen {
		ks = append(ks, p.Kind)
	}
	return
}

func (l *promptLog) count(kind string) (n int) {
	for _, k := range l.kinds() {
		if k == kind {
			n++
		}
	}
	return
}

func answer(e *Env, f func(Prompt) Answer) *promptLog {
	l := &promptLog{}
	e.Prompt = func(_ context.Context, p Prompt) (Answer, error) {
		l.mu.Lock()
		l.seen = append(l.seen, p)
		l.mu.Unlock()
		if p.Kind == "hostkey" && f == nil {
			return Answer{OK: true}, nil
		}
		if f == nil {
			return Answer{}, nil
		}
		return f(p), nil
	}
	return l
}

func testCtx(t *testing.T) context.Context {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	t.Cleanup(cancel)
	return ctx
}

func saveHost(t *testing.T, e *Env, h model.Host) {
	t.Helper()
	if _, err := e.Store.SaveHost(h); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = e.Store.DeleteHost(h.ID) })
}

func freePort(t *testing.T) int {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port
}

// echoTCP is a plain TCP server that sends back what it gets, prefixed with its name.
func echoTCP(t *testing.T, name string) (host string, port int) {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			go func() {
				defer c.Close()
				b, _ := io.ReadAll(c)
				_, _ = c.Write(append([]byte(name+":"), b...))
			}()
		}
	}()
	return "127.0.0.1", l.Addr().(*net.TCPAddr).Port
}

package sshx

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os/user"
	"slices"
	"strconv"
	"sync"
	"time"

	"golang.org/x/crypto/ssh"

	"sshivo/internal/model"
)

// Conn is an established SSH connection, possibly through a chain of jump hosts.
type Conn struct {
	Client *ssh.Client

	chain    []*ssh.Client
	cleanups []func()
	done     chan struct{}
	once     sync.Once

	mu        sync.Mutex // guards cleanups added after Dial and the agent state
	agentDone bool
	agentOK   bool
}

// Done is closed when the connection is gone for any reason.
func (c *Conn) Done() <-chan struct{} { return c.done }

// Close tears down the whole chain, innermost connection first.
func (c *Conn) Close() {
	c.once.Do(func() {
		close(c.done)
		for _, v := range slices.Backward(c.chain) {
			v.Close()
		}
		c.mu.Lock()
		fs := append([]func(){}, c.cleanups...)
		c.mu.Unlock()
		for _, f := range fs {
			f()
		}
	})
}

func hostPort(h model.Host) int {
	if h.Port > 0 {
		return h.Port
	}
	return 22
}

// chainFor expands JumpHostID links into [outermost jump, ..., target].
func (e *Env) chainFor(h model.Host) ([]model.Host, error) {
	chain := []model.Host{h}
	seen := map[string]bool{}
	if h.ID != "" {
		seen[h.ID] = true
	}
	cur := h
	for cur.JumpHostID != "" {
		if seen[cur.JumpHostID] {
			return nil, errors.New("jump hosts form a loop")
		}
		j, ok := e.Store.JumpHost(cur.JumpHostID)
		if !ok {
			return nil, errors.New("the jump host for this host no longer exists")
		}
		if j.Kind != "" && j.Kind != "ssh" {
			return nil, fmt.Errorf("jump host %q is not an SSH host", j.Label)
		}
		seen[j.ID] = true
		chain = append([]model.Host{j}, chain...)
		if len(chain) > 8 {
			return nil, errors.New("too many jump hosts in a row")
		}
		cur = j
	}
	return chain, nil
}

func (e *Env) clientConfig(ctx context.Context, sid string, h model.Host) (*ssh.ClientConfig, func(), error) {
	methods, cleanup, err := e.authMethods(ctx, sid, h)
	if err != nil {
		return nil, nil, err
	}
	name := h.Username
	if name == "" {
		if u, err := user.Current(); err == nil {
			name = u.Username
			if i := lastIndexByte(name, '\\'); i >= 0 {
				name = name[i+1:]
			}
		}
	}
	return &ssh.ClientConfig{
		User:            name,
		Auth:            methods,
		HostKeyCallback: e.hostKeyCallback(ctx, sid, h),
		ClientVersion:   "SSH-2.0-Sshivo",
	}, cleanup, nil
}

func lastIndexByte(s string, c byte) int {
	for i := len(s) - 1; i >= 0; i-- {
		if s[i] == c {
			return i
		}
	}
	return -1
}

// Dial connects to h, going through its jump hosts when it has any.
func (e *Env) Dial(ctx context.Context, sid string, h model.Host) (*Conn, error) {
	chain, err := e.chainFor(h)
	if err != nil {
		return nil, err
	}
	c := &Conn{done: make(chan struct{})}
	var prev *ssh.Client

	for _, hop := range chain {
		cfg, cleanup, err := e.clientConfig(ctx, sid, hop)
		if err != nil {
			c.Close()
			return nil, err
		}
		c.cleanups = append(c.cleanups, cleanup)

		addr := net.JoinHostPort(hop.Address, strconv.Itoa(hostPort(hop)))
		var nc net.Conn
		if prev == nil {
			d := net.Dialer{Timeout: 15 * time.Second, KeepAlive: 30 * time.Second}
			nc, err = d.DialContext(ctx, "tcp", addr)
		} else {
			nc, err = prev.Dial("tcp", addr)
		}
		if err != nil {
			c.Close()
			return nil, fmt.Errorf("cannot reach %s: %w", addr, err)
		}

		// Abort a stuck handshake when the caller cancels.
		stop := context.AfterFunc(ctx, func() { nc.Close() })
		sc, chans, reqs, err := ssh.NewClientConn(nc, addr, cfg)
		stop()
		if err != nil {
			nc.Close()
			c.Close()
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			return nil, err
		}
		cl := ssh.NewClient(sc, chans, reqs)
		c.chain = append(c.chain, cl)
		prev = cl
	}

	c.Client = prev
	go func() {
		_ = prev.Wait()
		c.Close()
	}()

	last := chain[len(chain)-1]
	interval := last.KeepAlive
	if interval <= 0 {
		interval = e.Store.Settings().KeepAlive
	}
	if interval > 0 {
		patience := e.patience
		if patience == 0 {
			patience = 30 * time.Second
		}
		go c.keepAlive(time.Duration(interval)*time.Second, patience)
	}
	return c, nil
}

// keepAlive closes the connection when the server stops answering. During a large upload over a slow
// line an answer can take long because it queues behind the data, so there is one question at a time
// and plenty of patience for it. This is also what ends transfers when the network dies silently,
// because then the operating system may never report the connection as closed.
func (c *Conn) keepAlive(every, patience time.Duration) {
	t := time.NewTicker(every)
	defer t.Stop()
	limit := 2*every + patience
	answered := make(chan struct{}, 1)
	var asked time.Time // zero: nothing to wait for
	for {
		select {
		case <-c.done:
			return
		case <-answered:
			asked = time.Time{}
		case <-t.C:
			if !asked.IsZero() {
				if time.Since(asked) > limit {
					c.Close()
					return
				}
				continue
			}
			asked = time.Now()
			go func() {
				// Any reply, even a refusal, shows that the server is there. An error means the
				// connection is gone, which Dial notices too.
				if _, _, err := c.Client.SendRequest("keepalive@openssh.com", true, nil); err == nil {
					answered <- struct{}{}
				}
			}()
		}
	}
}

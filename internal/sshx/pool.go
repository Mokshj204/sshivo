package sshx

import (
	"context"
	"errors"
	"fmt"
	"sync"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/agent"

	"sshivo/internal/model"
)

// A pooled connection is shared by every terminal pane, SFTP tab and port
// forward that targets the same account on the same server (like OpenSSH's
// ControlMaster). The first user connects and answers any prompts; the rest
// just open another channel on it, so a split pane never asks again.
type pooled struct {
	key   string
	ready chan struct{} // closed once the dial finished
	conn  *Conn
	err   error
	refs  int
}

// Lease is one user's hold on a shared connection. Closing it releases the
// hold; the connection itself closes when the last lease is released.
type Lease struct {
	Client *ssh.Client

	env  *Env
	p    *pooled
	once sync.Once
}

// Done is closed when the underlying connection is gone.
func (l *Lease) Done() <-chan struct{} { return l.p.conn.Done() }

// Close releases this lease.
func (l *Lease) Close() { l.once.Do(func() { l.env.release(l.p) }) }

// ForwardAgent makes the local ssh-agent available to remote programs. It is
// set up once per connection; every session on it can then request it.
func (l *Lease) ForwardAgent(sess *ssh.Session) {
	c := l.p.conn
	c.mu.Lock()
	if !c.agentDone {
		c.agentDone = true
		if ac, err := dialAgent(); err == nil {
			if agent.ForwardToAgent(c.Client, agent.NewClient(ac)) == nil {
				c.agentOK = true
				c.cleanups = append(c.cleanups, func() { ac.Close() })
			} else {
				ac.Close()
			}
		}
	}
	ok := c.agentOK
	c.mu.Unlock()
	if ok {
		_ = agent.RequestAgentForwarding(sess)
	}
}

func poolKey(h model.Host) string {
	return fmt.Sprintf("%s@%s:%d|%s|%s|%s|%s|%t", h.Username, h.Address, hostPort(h), h.Auth, h.KeyID, h.KeyPath, h.JumpHostID, h.AgentForward)
}

// Acquire returns a lease on a connection to h, dialling only when no live
// connection exists. Simultaneous callers wait for the same dial, so prompts
// (host key, password) appear once.
func (e *Env) Acquire(ctx context.Context, sid string, h model.Host) (*Lease, error) {
	key := poolKey(h)
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		e.poolMu.Lock()
		if e.pool == nil {
			e.pool = map[string]*pooled{}
		}
		p := e.pool[key]
		if p == nil {
			p = &pooled{key: key, ready: make(chan struct{}), refs: 1}
			e.pool[key] = p
			e.poolMu.Unlock()
			return e.dialPooled(ctx, sid, h, p)
		}
		p.refs++
		e.poolMu.Unlock()

		select {
		case <-p.ready:
		case <-ctx.Done():
			e.release(p)
			return nil, ctx.Err()
		}
		if p.err != nil {
			e.release(p)
			if errors.Is(p.err, context.Canceled) && ctx.Err() == nil {
				continue // the pane that was dialling gave up; try ourselves
			}
			return nil, p.err
		}
		select {
		case <-p.conn.Done(): // died before we could use it
			e.release(p)
			e.poolMu.Lock()
			if e.pool[key] == p {
				delete(e.pool, key)
			}
			e.poolMu.Unlock()
			continue
		default:
		}
		return &Lease{Client: p.conn.Client, env: e, p: p}, nil
	}
}

func (e *Env) dialPooled(ctx context.Context, sid string, h model.Host, p *pooled) (*Lease, error) {
	conn, err := e.Dial(ctx, sid, h)
	e.poolMu.Lock()
	p.conn, p.err = conn, err
	if err != nil && e.pool[p.key] == p {
		delete(e.pool, p.key)
	}
	e.poolMu.Unlock()
	close(p.ready)
	if err != nil {
		e.release(p)
		return nil, err
	}
	go func() {
		<-conn.Done()
		e.poolMu.Lock()
		if e.pool[p.key] == p {
			delete(e.pool, p.key)
		}
		e.poolMu.Unlock()
	}()
	return &Lease{Client: conn.Client, env: e, p: p}, nil
}

func (e *Env) release(p *pooled) {
	e.poolMu.Lock()
	p.refs--
	last := p.refs <= 0
	if last && e.pool[p.key] == p {
		delete(e.pool, p.key)
	}
	e.poolMu.Unlock()
	if last && p.conn != nil {
		p.conn.Close()
	}
}

// OpenConnections is the number of live SSH connections (terminals, SFTP and
// forwards to the same server share one).
func (e *Env) OpenConnections() int {
	e.poolMu.Lock()
	defer e.poolMu.Unlock()
	n := 0
	for _, p := range e.pool {
		select {
		case <-p.ready:
			if p.conn != nil && p.err == nil {
				select {
				case <-p.conn.Done():
				default:
					n++
				}
			}
		default:
			n++ // still connecting
		}
	}
	return n
}

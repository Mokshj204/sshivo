package sshx

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"sshivo/internal/model"
)

// ForwardState is what the UI shows for each running forward.
type ForwardState struct {
	HostID      string `json:"hostId"`
	ForwardID   string `json:"forwardId"`
	State       string `json:"state"` // connecting | active | reconnecting | error
	Message     string `json:"message"`
	Connections int64  `json:"connections"`
}

// ForwardService runs saved port-forwarding rules, each over its own SSH
// connection so they keep working when terminal tabs are closed.
type ForwardService struct {
	env *Env
	mu  sync.Mutex
	run map[string]*activeFwd
}

type activeFwd struct {
	key    string
	host   model.Host
	f      model.Forward
	cancel context.CancelFunc
	conns  atomic.Int64
	state  string
	msg    string
}

func NewForwardService(env *Env) *ForwardService {
	return &ForwardService{env: env, run: map[string]*activeFwd{}}
}

func fwdKey(hostID, fwdID string) string { return hostID + "/" + fwdID }

func (a *activeFwd) snapshot() ForwardState {
	return ForwardState{HostID: a.host.ID, ForwardID: a.f.ID, State: a.state, Message: a.msg, Connections: a.conns.Load()}
}

func (s *ForwardService) set(a *activeFwd, state, msg string) {
	s.mu.Lock()
	a.state, a.msg = state, msg
	snap := a.snapshot()
	s.mu.Unlock()
	s.env.Emit("forward:state", snap)
}

// Start begins (or restarts) a forward.
func (s *ForwardService) Start(h model.Host, f model.Forward) error {
	if f.BindPort <= 0 || f.BindPort > 65535 {
		return errors.New("choose a bind port between 1 and 65535")
	}
	if f.Type != "dynamic" && (f.DestHost == "" || f.DestPort <= 0) {
		return errors.New("a destination host and port are required")
	}
	if f.Type != "local" && f.Type != "remote" && f.Type != "dynamic" {
		return errors.New("unknown forward type")
	}
	s.Stop(h.ID, f.ID)
	ctx, cancel := context.WithCancel(context.Background())
	a := &activeFwd{key: fwdKey(h.ID, f.ID), host: h, f: f, cancel: cancel, state: "connecting"}
	s.mu.Lock()
	s.run[a.key] = a
	s.mu.Unlock()
	s.env.Emit("forward:state", a.snapshot())
	go s.loop(ctx, a)
	return nil
}

// Stop ends a forward and frees its port.
func (s *ForwardService) Stop(hostID, fwdID string) {
	s.mu.Lock()
	a := s.run[fwdKey(hostID, fwdID)]
	delete(s.run, fwdKey(hostID, fwdID))
	s.mu.Unlock()
	if a != nil {
		a.cancel()
		s.env.Emit("forward:state", ForwardState{HostID: hostID, ForwardID: fwdID, State: "stopped"})
	}
}

// StopAll is called on shutdown.
func (s *ForwardService) StopAll() {
	s.mu.Lock()
	all := make([]*activeFwd, 0, len(s.run))
	for _, a := range s.run {
		all = append(all, a)
	}
	s.run = map[string]*activeFwd{}
	s.mu.Unlock()
	for _, a := range all {
		a.cancel()
	}
}

// List returns the state of every running forward.
func (s *ForwardService) List() []ForwardState {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]ForwardState, 0, len(s.run))
	for _, a := range s.run {
		out = append(out, a.snapshot())
	}
	return out
}

func (s *ForwardService) loop(ctx context.Context, a *activeFwd) {
	attempt := 0
	for {
		conn, err := s.env.Acquire(ctx, "fwd:"+a.key, a.host)
		bound := false
		if err == nil {
			s.set(a, "active", "")
			bound, err = s.serve(ctx, conn, a)
			conn.Close()
		}
		if ctx.Err() != nil {
			return
		}
		st := s.env.Store.Settings()
		if bound {
			attempt = 0
		}
		if (bound || attempt > 0) && st.AutoReconnect && attempt < st.ReconnectMax {
			attempt++
			s.set(a, "reconnecting", fmt.Sprintf("%v - retry %d/%d", err, attempt, st.ReconnectMax))
			select {
			case <-time.After(time.Duration(1<<min(attempt, 5)) * time.Second):
				continue
			case <-ctx.Done():
				return
			}
		}
		if err == nil {
			err = errors.New("connection closed")
		}
		s.set(a, "error", err.Error())
		return
	}
}

// serve runs until the connection or context ends. bound reports whether the
// listener was set up (so the caller knows a retry makes sense).
func (s *ForwardService) serve(ctx context.Context, conn *Lease, a *activeFwd) (bool, error) {
	bindHost := a.f.BindHost
	if bindHost == "" {
		bindHost = "127.0.0.1"
	}
	bind := net.JoinHostPort(bindHost, strconv.Itoa(a.f.BindPort))

	var ln net.Listener
	var err error
	if a.f.Type == "remote" {
		ln, err = conn.Client.Listen("tcp", bind)
	} else {
		ln, err = net.Listen("tcp", bind)
	}
	if err != nil {
		return false, fmt.Errorf("cannot listen on %s: %w", bind, err)
	}
	go func() {
		select {
		case <-ctx.Done():
		case <-conn.Done():
		}
		ln.Close()
	}()

	dest := net.JoinHostPort(a.f.DestHost, strconv.Itoa(a.f.DestPort))
	for {
		c, err := ln.Accept()
		if err != nil {
			if ctx.Err() != nil {
				return true, nil
			}
			return true, errors.New("connection to the server was lost")
		}
		a.conns.Add(1)
		go func() {
			defer a.conns.Add(-1)
			switch a.f.Type {
			case "local":
				r, err := conn.Client.Dial("tcp", dest)
				if err != nil {
					c.Close()
					return
				}
				pipe(c, r)
			case "remote":
				r, err := net.DialTimeout("tcp", dest, 10*time.Second)
				if err != nil {
					c.Close()
					return
				}
				pipe(c, r)
			case "dynamic":
				socks5(c, func(addr string) (net.Conn, error) { return conn.Client.Dial("tcp", addr) })
			}
		}()
	}
}

// pipe copies both directions and closes both ends when either side finishes.
func pipe(a, b net.Conn) {
	done := make(chan struct{}, 2)
	cp := func(dst, src net.Conn) {
		_, _ = io.Copy(dst, src)
		if cw, ok := dst.(interface{ CloseWrite() error }); ok {
			_ = cw.CloseWrite()
		}
		done <- struct{}{}
	}
	go cp(a, b)
	go cp(b, a)
	<-done
	<-done
	a.Close()
	b.Close()
}

// socks5 implements the small part of SOCKS5 browsers need: no auth, CONNECT.
func socks5(c net.Conn, dial func(addr string) (net.Conn, error)) {
	reply := func(code byte) { _, _ = c.Write([]byte{5, code, 0, 1, 0, 0, 0, 0, 0, 0}) }
	_ = c.SetDeadline(time.Now().Add(15 * time.Second))
	buf := make([]byte, 262)
	if _, err := io.ReadFull(c, buf[:2]); err != nil || buf[0] != 5 {
		c.Close()
		return
	}
	if _, err := io.ReadFull(c, buf[:int(buf[1])]); err != nil {
		c.Close()
		return
	}
	_, _ = c.Write([]byte{5, 0})

	if _, err := io.ReadFull(c, buf[:4]); err != nil || buf[0] != 5 {
		c.Close()
		return
	}
	cmd := buf[1]
	var host string
	switch buf[3] {
	case 1:
		if _, err := io.ReadFull(c, buf[:4]); err != nil {
			c.Close()
			return
		}
		host = net.IP(append([]byte(nil), buf[:4]...)).String()
	case 3:
		if _, err := io.ReadFull(c, buf[:1]); err != nil {
			c.Close()
			return
		}
		n := int(buf[0])
		if _, err := io.ReadFull(c, buf[:n]); err != nil {
			c.Close()
			return
		}
		host = string(buf[:n])
	case 4:
		if _, err := io.ReadFull(c, buf[:16]); err != nil {
			c.Close()
			return
		}
		host = net.IP(append([]byte(nil), buf[:16]...)).String()
	default:
		reply(8)
		c.Close()
		return
	}
	if _, err := io.ReadFull(c, buf[:2]); err != nil {
		c.Close()
		return
	}
	port := int(buf[0])<<8 | int(buf[1])
	// Refuse only after reading the whole request: closing with unread data can lose the reply.
	if cmd != 1 {
		reply(7)
		c.Close()
		return
	}

	r, err := dial(net.JoinHostPort(host, strconv.Itoa(port)))
	if err != nil {
		reply(5)
		c.Close()
		return
	}
	reply(0)
	_ = c.SetDeadline(time.Time{})
	pipe(c, r)
}

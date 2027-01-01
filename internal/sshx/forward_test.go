package sshx

import (
	"fmt"
	"io"
	"net"
	"strconv"
	"testing"
	"time"

	"sshivo/internal/model"
)

// talk sends text, closes its sending side and returns the whole reply.
func talk(c net.Conn, text string) (string, error) {
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(10 * time.Second))
	if _, err := io.WriteString(c, text); err != nil {
		return "", err
	}
	_ = c.(*net.TCPConn).CloseWrite()
	b, err := io.ReadAll(c)
	return string(b), err
}

// dialUp connects to a forward's port, which opens shortly after Start returns.
func dialUp(t *testing.T, port int) net.Conn {
	t.Helper()
	var c net.Conn
	waitFor(t, func() bool {
		var err error
		c, err = net.Dial("tcp", "127.0.0.1:"+strconv.Itoa(port))
		return err == nil
	}, "the forwarded port to open")
	return c
}

func startForward(t *testing.T, f model.Forward) (*fullServer, *ForwardService, model.Host) {
	t.Helper()
	srv := startFull(t, serverOpts{password: "pw"})
	e, _ := newTestEnv(t)
	s := NewForwardService(e)
	t.Cleanup(s.StopAll)
	h := srv.host("fwd", "password")
	if err := s.Start(h, f); err != nil {
		t.Fatal(err)
	}
	return srv, s, h
}

func TestLocalForward(t *testing.T) {
	host, port := echoTCP(t, "web")
	bind := freePort(t)
	srv, s, h := startForward(t, model.Forward{ID: "f", Type: "local", BindPort: bind, DestHost: host, DestPort: port})
	if got, err := talk(dialUp(t, bind), "hello"); got != "web:hello" {
		t.Fatalf("got %q, %v", got, err)
	}
	srv.snapshot(func() {
		if len(srv.dialed) == 0 || srv.dialed[0] != net.JoinHostPort(host, strconv.Itoa(port)) {
			t.Errorf("the traffic did not go through the server: %v", srv.dialed)
		}
	})
	if l := s.List(); len(l) != 1 || l[0].State != "active" {
		t.Errorf("state: %+v", l)
	}

	s.Stop(h.ID, "f")
	waitFor(t, func() bool {
		l, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", bind))
		if err == nil {
			l.Close()
		}
		return err == nil
	}, "the port to be free after stopping")
	if len(s.List()) != 0 {
		t.Error("a stopped forward is still listed")
	}
}

func TestRemoteForward(t *testing.T) {
	host, port := echoTCP(t, "mypc")
	bind := freePort(t) // opened by the server side
	startForward(t, model.Forward{ID: "f", Type: "remote", BindPort: bind, DestHost: host, DestPort: port})
	if got, err := talk(dialUp(t, bind), "ping"); got != "mypc:ping" {
		t.Fatalf("got %q, %v", got, err)
	}
}

func TestDynamicForward(t *testing.T) {
	_, port := echoTCP(t, "site")
	bind := freePort(t)
	startForward(t, model.Forward{ID: "f", Type: "dynamic", BindPort: bind})
	pb := []byte{byte(port >> 8), byte(port)}
	for name, addr := range map[string][]byte{
		"by name": append([]byte{3, 9}, "127.0.0.1"...),
		"by IPv4": {1, 127, 0, 0, 1},
	} {
		c := dialUp(t, bind)
		_ = c.SetDeadline(time.Now().Add(10 * time.Second))
		_, _ = c.Write([]byte{5, 1, 0})
		_, _ = c.Write(append(append([]byte{5, 1, 0}, addr...), pb...))
		r := make([]byte, 12)
		if _, err := io.ReadFull(c, r); err != nil || r[1] != 0 || r[3] != 0 {
			t.Fatalf("%s: SOCKS reply %v, %v", name, r, err)
		}
		if got, err := talk(c, "x"); got != "site:x" {
			t.Fatalf("%s: got %q, %v", name, got, err)
		}
	}

	// BIND (2) is not supported and must be refused properly, not ignored.
	c := dialUp(t, bind)
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(10 * time.Second))
	_, _ = c.Write([]byte{5, 1, 0, 5, 2, 0, 1, 127, 0, 0, 1, 0, 80})
	r := make([]byte, 12)
	if _, err := io.ReadFull(c, r); err != nil || r[3] != 7 {
		t.Fatalf("unsupported command: reply %v, %v", r, err)
	}
}

func TestForwardPortInUse(t *testing.T) {
	_, busy := echoTCP(t, "busy")
	_, s, _ := startForward(t, model.Forward{ID: "f", Type: "local", BindPort: busy, DestHost: "x", DestPort: 1})
	waitFor(t, func() bool { l := s.List(); return len(l) == 1 && l[0].State == "error" && l[0].Message != "" }, "an error about the busy port")
}

func TestForwardValidation(t *testing.T) {
	e, _ := newTestEnv(t)
	s := NewForwardService(e)
	for _, f := range []model.Forward{
		{Type: "local", DestHost: "a", DestPort: 1},
		{Type: "local", BindPort: 70000, DestHost: "a", DestPort: 1},
		{Type: "local", BindPort: 8080},
		{Type: "remote", BindPort: 8080, DestHost: "a"},
		{Type: "sideways", BindPort: 8080, DestHost: "a", DestPort: 1},
	} {
		if err := s.Start(model.Host{ID: "h"}, f); err == nil {
			t.Errorf("accepted %+v", f)
		}
	}
	if len(s.List()) != 0 {
		t.Error("an invalid forward is listed")
	}
}

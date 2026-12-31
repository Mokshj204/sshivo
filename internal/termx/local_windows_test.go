//go:build windows

package termx

import (
	"bytes"
	"os/exec"
	"strings"
	"sync"
	"testing"
	"time"
)

type safeBuf struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *safeBuf) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *safeBuf) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

func cmdShell(t *testing.T) Shell {
	p, err := exec.LookPath("cmd.exe")
	if err != nil {
		t.Skip("no cmd.exe")
	}
	return Shell{ID: "cmd", Name: "cmd", Path: p}
}

// A shell that exits by itself must report the exit once and its output must
// arrive first.
func TestLocalExitsAndReports(t *testing.T) {
	out := &safeBuf{}
	exited := make(chan error, 4)
	l, err := StartLocal(cmdShell(t), "", nil, 100, 30, out, func(err error) { exited <- err })
	if err != nil {
		t.Fatal(err)
	}
	if _, err := l.Write([]byte("echo sshivo-ok\r\nexit\r\n")); err != nil {
		t.Fatal(err)
	}
	select {
	case <-exited:
	case <-time.After(10 * time.Second):
		t.Fatal("shell never reported exit")
	}
	if !strings.Contains(out.String(), "sshivo-ok") {
		t.Fatalf("output missing: %q", out.String())
	}
	// Closing a terminal that already exited must be harmless, and repeatedly.
	_ = l.Close()
	_ = l.Close()
}

// Closing one terminal must not disturb another one that is running, and the
// exit callback of the closed one must fire exactly once.
func TestCloseOneLeavesOtherAlone(t *testing.T) {
	sh := cmdShell(t)
	outA, outB := &safeBuf{}, &safeBuf{}
	var mu sync.Mutex
	exitsA, exitsB := 0, 0
	doneA := make(chan struct{}, 4)

	a, err := StartLocal(sh, "", nil, 80, 24, outA, func(error) { mu.Lock(); exitsA++; mu.Unlock(); doneA <- struct{}{} })
	if err != nil {
		t.Fatal(err)
	}
	b, err := StartLocal(sh, "", nil, 80, 24, outB, func(error) { mu.Lock(); exitsB++; mu.Unlock() })
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()

	for i := 0; i < 3; i++ {
		_ = a.Close()
	}
	select {
	case <-doneA:
	case <-time.After(10 * time.Second):
		t.Fatal("closed terminal never reported exit")
	}
	time.Sleep(2500 * time.Millisecond) // let any stray second close happen

	// B must still work after A is gone.
	if _, err := b.Write([]byte("echo still-alive\r\n")); err != nil {
		t.Fatalf("terminal B broke after A closed: %v", err)
	}
	deadline := time.Now().Add(8 * time.Second)
	for !strings.Contains(outB.String(), "still-alive") && time.Now().Before(deadline) {
		time.Sleep(100 * time.Millisecond)
	}
	if !strings.Contains(outB.String(), "still-alive") {
		t.Fatalf("terminal B stopped responding: %q", outB.String())
	}
	if err := b.Resize(120, 40); err != nil {
		t.Fatalf("resize B: %v", err)
	}
	mu.Lock()
	defer mu.Unlock()
	if exitsA != 1 || exitsB != 0 {
		t.Fatalf("exit callbacks: A=%d (want 1) B=%d (want 0)", exitsA, exitsB)
	}
}

// Every shell we offer must actually start and print something.
func TestEveryListedShellStarts(t *testing.T) {
	for _, sh := range ListShells() {
		sh := sh
		t.Run(sh.ID, func(t *testing.T) {
			out := &safeBuf{}
			exited := make(chan struct{}, 2)
			l, err := StartLocal(sh, "", nil, 100, 30, out, func(error) { exited <- struct{}{} })
			if err != nil {
				t.Fatal(err)
			}
			defer l.Close()
			deadline := time.Now().Add(8 * time.Second)
			for len(out.String()) == 0 && time.Now().Before(deadline) {
				select {
				case <-exited:
					t.Fatalf("%s exited immediately; output %q", sh.Name, out.String())
				case <-time.After(100 * time.Millisecond):
				}
			}
			if len(out.String()) == 0 {
				t.Fatalf("%s printed nothing", sh.Name)
			}
			select {
			case <-exited:
				t.Fatalf("%s exited on its own; output %q", sh.Name, out.String())
			case <-time.After(1500 * time.Millisecond):
			}
		})
	}
}

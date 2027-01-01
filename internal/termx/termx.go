// Package termx has the pieces shared by every kind of terminal session.
package termx

import (
	"sync"
	"time"
)

// Terminal is anything the UI can type into: SSH shell, local PTY, serial port.
type Terminal interface {
	Write(p []byte) (int, error)
	Resize(cols, rows int) error
	Close() error
}

// Sink batches output so the UI receives a few large events instead of
// thousands of tiny ones while a command floods the terminal.
type Sink struct {
	out   sync.Mutex // held while sending, so chunks leave in the order they were written
	emit  func([]byte)
	mu    sync.Mutex
	buf   []byte
	timer *time.Timer
	tee   func([]byte)
}

func NewSink(emit func([]byte), tee func([]byte)) *Sink {
	return &Sink{emit: emit, tee: tee}
}

const flushAfter = 4 * time.Millisecond
const flushSize = 128 << 10

func (s *Sink) Write(p []byte) (int, error) {
	s.mu.Lock()
	s.buf = append(s.buf, p...)
	if len(s.buf) >= flushSize {
		s.mu.Unlock()
		s.flush()
		return len(p), nil
	}
	if s.timer == nil {
		s.timer = time.AfterFunc(flushAfter, s.flush)
	}
	s.mu.Unlock()
	return len(p), nil
}

func (s *Sink) take() []byte {
	out := s.buf
	s.buf = nil
	if s.timer != nil {
		s.timer.Stop()
		s.timer = nil
	}
	return out
}

func (s *Sink) flush() {
	s.out.Lock()
	defer s.out.Unlock()
	s.mu.Lock()
	out := s.take()
	s.mu.Unlock()
	s.send(out)
}

func (s *Sink) send(b []byte) {
	if len(b) == 0 {
		return
	}
	if s.tee != nil {
		s.tee(b)
	}
	s.emit(b)
}

// Flush pushes out anything still buffered (call before announcing "closed").
func (s *Sink) Flush() { s.flush() }

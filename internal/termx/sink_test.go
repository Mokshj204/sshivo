package termx

import (
	"bytes"
	"fmt"
	"sync"
	"testing"
	"time"
)

func TestSinkBatchesAndTees(t *testing.T) {
	var mu sync.Mutex
	var got, tee bytes.Buffer
	calls := 0
	s := NewSink(func(b []byte) { mu.Lock(); got.Write(b); calls++; mu.Unlock() },
		func(b []byte) { mu.Lock(); tee.Write(b); mu.Unlock() })
	var want bytes.Buffer
	for i := range 500 {
		line := fmt.Sprintf("line %d\n", i)
		want.WriteString(line)
		_, _ = s.Write([]byte(line))
	}
	s.Flush()
	mu.Lock()
	defer mu.Unlock()
	if got.String() != want.String() || tee.String() != want.String() {
		t.Fatal("output was lost or changed")
	}
	if calls >= 500 {
		t.Errorf("%d events for 500 small writes: nothing was batched", calls)
	}
}

// A slow receiver must not let a later chunk overtake an earlier one: that garbles the terminal.
func TestSinkKeepsOrderWithASlowReceiver(t *testing.T) {
	var mu sync.Mutex
	var order []byte
	started := make(chan struct{})
	var once sync.Once
	s := NewSink(func(b []byte) {
		if b[0] == 'a' {
			once.Do(func() { close(started) })
			time.Sleep(100 * time.Millisecond)
		}
		mu.Lock()
		order = append(order, b[0])
		mu.Unlock()
	}, nil)
	_, _ = s.Write([]byte("a")) // sent by the timer
	<-started
	_, _ = s.Write(bytes.Repeat([]byte("b"), flushSize)) // large enough to be sent at once
	s.Flush()
	deadline := time.Now().Add(2 * time.Second)
	for {
		mu.Lock()
		got := string(order)
		mu.Unlock()
		if len(got) == 2 {
			if got != "ab" {
				t.Fatalf("chunks arrived as %q", got)
			}
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("only got %q", got)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

package terminal

import (
	"errors"
	"sync"
	"testing"
	"time"
)

const inputWait = 10 * time.Second

func awaitInput(t *testing.T, done func() bool) {
	t.Helper()
	for deadline := time.Now().Add(inputWait); !done(); time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("the writer took nothing")
		}
	}
}

// gatedWriter keeps what is written, once it is let.
type gatedWriter struct {
	gate chan struct{}
	err  error

	mu  sync.Mutex
	got []byte
}

func (w *gatedWriter) Write(p []byte) (int, error) {
	<-w.gate
	w.mu.Lock()
	defer w.mu.Unlock()
	w.got = append(w.got, p...)
	return len(p), w.err
}

func (w *gatedWriter) written() string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return string(w.got)
}

func TestInputQueueBound(t *testing.T) {
	tests := []struct {
		name string
		// waiting is queued behind a write that does not return.
		waiting, next int
		want          bool
	}{
		{"nothing waits, a large paste", 0, MaxWaitingInput + 1, true},
		{"up to the bound", MaxWaitingInput - 1, 1, true},
		{"past the bound", MaxWaitingInput, 1, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			terminal := &gatedWriter{gate: make(chan struct{})}
			q := StartInput(terminal)
			q.Add([]byte("a"))
			awaitInput(t, func() bool {
				q.mu.Lock()
				defer q.mu.Unlock()
				return len(q.waiting) == 0
			})
			if tt.waiting > 0 {
				q.Add(make([]byte, tt.waiting))
			}
			if got := q.Add(make([]byte, tt.next)); got != tt.want {
				t.Errorf("Add() = %v, want %v", got, tt.want)
			}
			close(terminal.gate)
			q.Finish(inputWait)
			q.Wait()
		})
	}
}

func TestInputQueueFinish(t *testing.T) {
	terminal := &gatedWriter{gate: make(chan struct{})}
	q := StartInput(terminal)
	q.Add([]byte("one "))
	q.Add([]byte("two"))
	// A terminal that takes nothing is not waited for.
	q.Finish(time.Millisecond)
	close(terminal.gate)
	q.Wait()
	if got := terminal.written(); got != "one two" {
		t.Errorf("written = %q", got)
	}
}

func TestInputQueueStopsAtAFailedWrite(t *testing.T) {
	terminal := &gatedWriter{gate: make(chan struct{}), err: errors.New("closed")}
	close(terminal.gate)
	q := StartInput(terminal)
	q.Add([]byte("one"))
	q.Wait()
	if !q.Add(make([]byte, 2*MaxWaitingInput)) || !q.Add([]byte("two")) {
		t.Error("input for a failed terminal overflowed")
	}
	if got := terminal.written(); got != "one" {
		t.Errorf("written = %q", got)
	}
}

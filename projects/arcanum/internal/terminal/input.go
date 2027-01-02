package terminal

// Input for a terminal. A write to a terminal blocks while its program does not
// read, so input is written from a goroutine of its own: the close of the socket
// is always read, and the session ends with it. Input is written as it came,
// with nothing left out of its middle: when too much waits, the session is over.

import (
	"io"
	"sync"
	"time"
)

const (
	// MaxWaitingInput is how many bytes of input may wait for a program that
	// does not read, besides what is being written.
	MaxWaitingInput = 4 << 20

	// MaxInputMessage is the largest message that is read from the socket. It is
	// far above MaxWaitingInput, so that a large paste, which is one message, is
	// taken by a program that reads.
	MaxInputMessage = 16 << 20

	// InputDrainGrace is how long waiting input is still written once the socket
	// has closed.
	InputDrainGrace = 250 * time.Millisecond
)

// Input holds the input that waits to be written to a terminal.
type Input struct {
	mu      sync.Mutex // Guards waiting, closed and failed.
	waiting []byte
	closed  bool // No more input comes.
	failed  bool // A write failed: nothing more is written.

	wake    chan struct{} // Holds a value once there is something to do.
	written chan struct{} // Closed once the writer has ended.
}

// StartInput returns a queue whose input is written to terminal.
func StartInput(terminal io.Writer) *Input {
	q := &Input{wake: make(chan struct{}, 1), written: make(chan struct{})}
	go q.write(terminal)
	return q
}

// Add queues data. It reports false, and queues nothing, if too much would wait.
// What finds the queue empty is taken whatever its size.
func (q *Input) Add(data []byte) bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.failed {
		return true
	}
	if len(q.waiting) > 0 && len(q.waiting)+len(data) > MaxWaitingInput {
		return false
	}
	q.waiting = append(q.waiting, data...)
	q.signal()
	return true
}

// Finish says that no more input comes, and waits for what is queued to be
// written, but no longer than grace.
func (q *Input) Finish(grace time.Duration) {
	q.mu.Lock()
	q.closed = true
	q.signal()
	q.mu.Unlock()

	select {
	case <-q.written:
	case <-time.After(grace):
	}
}

// Wait returns once the writer has ended. A write that the program does not take
// ends only when the terminal is closed.
func (q *Input) Wait() { <-q.written }

func (q *Input) signal() {
	select {
	case q.wake <- struct{}{}:
	default:
		// The writer is already told.
	}
}

// take removes and returns what is queued, and whether no more comes.
func (q *Input) take() ([]byte, bool) {
	q.mu.Lock()
	defer q.mu.Unlock()
	data := q.waiting
	q.waiting = nil
	return data, q.closed
}

func (q *Input) write(terminal io.Writer) {
	defer close(q.written)
	for {
		data, closed := q.take()
		switch {
		case len(data) > 0:
			if _, err := terminal.Write(data); err != nil {
				q.fail()
				return
			}
		case closed:
			return
		default:
			<-q.wake
		}
	}
}

// fail drops what waits, and all that comes: after a write that failed, the
// terminal gets no more.
func (q *Input) fail() {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.failed = true
	q.waiting = nil
}

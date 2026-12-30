package server

import (
	"io"
	"os"
	"sync"
	"time"

	"udit.ca/arcanum/internal/boundedexec"
)

var (
	// commandBacklog is how many bytes of output may wait for a client that
	// reads more slowly than the command writes. It is a variable only for
	// tests.
	commandBacklog = 16 << 20
	// readerStall is how long a command waits, once that much waits, for a
	// client that takes nothing, before lines are cut instead. It is long
	// because a client that reads steadily is served in bursts, as HTTP/2 and
	// TCP flow control let data through, with seconds between them. It is a
	// variable only for tests.
	readerStall = 30 * time.Second
)

const (
	// lineOverhead is what a waiting line costs beyond its text, so that empty
	// lines count against commandBacklog too.
	lineOverhead = 32
	// cutLinesNote tells the reader of a command's output that it is not whole.
	cutLinesNote = "Lines of output cut because they were read too slowly: %d"
)

// outputQueue holds the output of a command that has not been taken yet.
//
// While the command runs, a full queue makes it wait, for as long as the reader
// takes lines. Lines are cut, the oldest first, only when the reader has taken
// nothing for stall, and then counted.
type outputQueue struct {
	mu      sync.Mutex
	lines   []taggedLine
	size    int
	limit   int
	stall   time.Duration
	cut     int
	stalled bool // the reader took nothing for stall: writers no longer wait
	ended   bool // the command has ended: writers no longer wait
	closed  bool
	added   chan struct{} // holds one signal for the reader
	freed   chan struct{} // closed when waiting writers may go on; nil while none waits
}

// newOutputQueue returns an empty queue for up to limit bytes.
func newOutputQueue(limit int, stall time.Duration) *outputQueue {
	return &outputQueue{limit: limit, stall: stall, added: make(chan struct{}, 1)}
}

func (l taggedLine) cost() int { return len(l.text) + lineOverhead }

// add queues line, first waiting for room if there is none. The newest line is
// kept even when it alone is over the limit.
func (q *outputQueue) add(line taggedLine) {
	q.mu.Lock()
	for q.full(line.cost()) {
		q.awaitRoom()
	}
	q.lines = append(q.lines, line)
	q.size += line.cost()
	q.cutOldest()
	q.mu.Unlock()
	q.signal()
}

// full reports whether a writer has to wait before it adds cost bytes.
func (q *outputQueue) full(cost int) bool {
	return !q.ended && !q.stalled && len(q.lines) > 0 && q.size+cost > q.limit
}

// awaitRoom waits until a line is taken or the command ends, and gives up on the
// reader after stall. q.mu is held, and is released meanwhile.
func (q *outputQueue) awaitRoom() {
	if q.freed == nil {
		q.freed = make(chan struct{})
	}
	freed := q.freed
	q.mu.Unlock()
	timer := time.NewTimer(q.stall)
	defer timer.Stop()
	select {
	case <-freed:
	case <-timer.C:
	}
	q.mu.Lock()
	if q.freed == freed { // nothing was taken while it waited
		q.stalled = true
		q.release()
	}
}

// release lets the writers that wait look again. q.mu is held.
func (q *outputQueue) release() {
	if q.freed != nil {
		close(q.freed)
		q.freed = nil
	}
}

// pop removes the oldest line. q.mu is held, and there is a line.
func (q *outputQueue) pop() taggedLine {
	line := q.lines[0]
	q.lines[0] = taggedLine{}
	q.lines = q.lines[1:]
	q.size -= line.cost()
	return line
}

// cutOldest brings the queue back within its limit. q.mu is held.
func (q *outputQueue) cutOldest() {
	limit := q.limit
	if q.ended {
		limit *= 2 // room for what the pipes of an ended command still hold
	}
	for q.size > limit && len(q.lines) > 1 {
		q.pop()
		q.cut++
	}
}

// commandEnded says that the command runs no more, so that what is left of its
// output is read without waiting for the reader.
func (q *outputQueue) commandEnded() {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.ended = true
	q.release()
}

// close says that no more lines will be added.
func (q *outputQueue) close() {
	q.mu.Lock()
	q.closed = true
	q.mu.Unlock()
	q.signal()
}

func (q *outputQueue) signal() {
	select {
	case q.added <- struct{}{}:
	default: // a signal is waiting already
	}
}

// next waits for a line and takes it. It reports false once the queue is closed
// and empty. Only one goroutine may take.
func (q *outputQueue) next() (taggedLine, bool) {
	for {
		q.mu.Lock()
		if len(q.lines) > 0 {
			line := q.pop()
			q.stalled = false
			q.release()
			q.mu.Unlock()
			return line, true
		}
		closed := q.closed
		q.mu.Unlock()
		if closed {
			return taggedLine{}, false
		}
		<-q.added
	}
}

// all yields the lines in order until the queue is closed and empty.
func (q *outputQueue) all(yield func(taggedLine) bool) {
	for line, ok := q.next(); ok; line, ok = q.next() {
		if !yield(line) {
			return
		}
	}
}

// cutLines is how many lines were cut so far.
func (q *outputQueue) cutLines() int {
	q.mu.Lock()
	defer q.mu.Unlock()
	return q.cut
}

// startReading starts cmd and passes each line of its output to add. wait, for
// after cmd.Wait, returns once the output is read.
//
// The pipes are read here and not by os/exec, whose Wait does not return before
// all is read: add has to be told that the command has ended while it may still
// be holding the command's output back.
func startReading(cmd *boundedexec.Cmd, add func(taggedLine)) (wait func(), err error) {
	stdout, stdoutEnd, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	stderr, stderrEnd, err := os.Pipe()
	if err != nil {
		closeFiles(stdout, stdoutEnd)
		return nil, err
	}
	cmd.Stdout, cmd.Stderr = stdoutEnd, stderrEnd
	err = cmd.Start()
	closeFiles(stdoutEnd, stderrEnd) // the command has its own
	if err != nil {
		closeFiles(stdout, stderr)
		return nil, err
	}

	var reading sync.WaitGroup
	reading.Go(func() { readLines(stdout, streamStdout, add) })
	reading.Go(func() { readLines(stderr, streamStderr, add) })
	return func() {
		// What the command left running can hold the pipes for as long as it likes.
		deadline := time.AfterFunc(cmd.WaitDelay, func() { closeFiles(stdout, stderr) })
		defer deadline.Stop()
		reading.Wait()
		closeFiles(stdout, stderr)
	}, nil
}

// readLines passes what pipe gives to add, line by line, until the pipe ends or
// is closed.
func readLines(pipe io.Reader, stream string, add func(taggedLine)) {
	lines := boundedexec.NewLineWriter(maxCommandLine, func(line string) {
		add(taggedLine{text: line, stream: stream})
	})
	_, _ = io.Copy(lines, pipe) // an error means that the pipe was closed
	lines.Flush()
}

// closeFiles closes the ends of pipes. One that is closed already is left so.
func closeFiles(files ...*os.File) {
	for _, file := range files {
		_ = file.Close()
	}
}

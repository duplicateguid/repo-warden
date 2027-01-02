package terminal

import (
	"io"
	"os"
	"sync"
	"time"
)

// browserTerm is the terminal that the dashboard's xterm.js behaves as.
const browserTerm = "xterm-256color"

// Command is a program that a session runs in place of the user's shell. It is
// started as it is: no shell reads any part of it.
type Command struct {
	// Path is the program, as an absolute path: a relative one would be looked
	// for in the session's directory.
	Path string
	Args []string
	// Env is the environment. TERM is set for the browser terminal, and PWD to
	// the session's directory.
	Env []string
}

// Session represents an interactive terminal session backed by a PTY.
type Session struct {
	ID       string
	RepoPath string
	Cols     uint16
	Rows     uint16

	pty    io.ReadWriteCloser
	pid    int
	ended  <-chan struct{} // closed once the shell or command has ended
	exit   *exit
	mu     sync.Mutex // Guards Cols, Rows and closed.
	closed bool

	// lastUsed has a lock of its own, never held across PTY I/O, so output can
	// be recorded while a write is pending.
	usedMu   sync.Mutex
	lastUsed time.Time
}

// exit is how the process of a session ended. It is written before Session.ended
// is closed.
type exit struct {
	state *os.ProcessState
	err   error
}

// PID is the number of the session's process, which leads a process group of its
// own. It is 0 for a session without a process.
func (s *Session) PID() int { return s.pid }

// Exit is how the session's process ended, and the error that exec.Cmd.Wait
// returned. Call it only once Ended is closed.
func (s *Session) Exit() (*os.ProcessState, error) { return s.exit.state, s.exit.err }

// Size is that of the terminal.
func (s *Session) Size() (cols, rows uint16) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.Cols, s.Rows
}

// Write sends data to the PTY stdin. It holds no lock while writing: the write
// blocks for as long as the shell does not read, and Close must still work.
func (s *Session) Write(p []byte) (int, error) {
	s.touch()
	if s.IsClosed() {
		return 0, io.ErrClosedPipe
	}
	return s.pty.Write(p)
}

// Read reads data from the PTY stdout.
func (s *Session) Read(p []byte) (int, error) {
	n, err := s.pty.Read(p)
	if n > 0 {
		s.touch()
	}
	return n, err
}

// Resize changes the PTY window size. A closed session returns io.ErrClosedPipe:
// its descriptor may be released at any moment by the pending read.
func (s *Session) Resize(cols, rows uint16) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return io.ErrClosedPipe
	}
	s.Cols = cols
	s.Rows = rows
	return s.resize(cols, rows)
}

// Close terminates the session.
func (s *Session) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return nil
	}
	s.closed = true
	return s.pty.Close()
}

// IsClosed returns whether the session is terminated.
func (s *Session) IsClosed() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.closed
}

// Ended is closed once the session's process has ended, which can be some time
// after Close. It is nil for a session without a process.
func (s *Session) Ended() <-chan struct{} { return s.ended }

// LastUsed returns the time of the last input or output.
func (s *Session) LastUsed() time.Time {
	s.usedMu.Lock()
	defer s.usedMu.Unlock()
	return s.lastUsed
}

func (s *Session) touch() {
	s.usedMu.Lock()
	defer s.usedMu.Unlock()
	s.lastUsed = time.Now()
}

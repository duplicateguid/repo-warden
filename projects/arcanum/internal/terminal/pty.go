package terminal

import (
	"io"
	"sync"
	"time"
)

// Session represents an interactive terminal session backed by a PTY.
type Session struct {
	ID       string
	RepoPath string
	Cols     uint16
	Rows     uint16

	pty    io.ReadWriteCloser
	ended  <-chan struct{} // closed once the shell has ended
	mu     sync.Mutex      // Guards Cols, Rows and closed.
	closed bool

	// lastUsed has a lock of its own, never held across PTY I/O, so output can
	// be recorded while a write is pending.
	usedMu   sync.Mutex
	lastUsed time.Time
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

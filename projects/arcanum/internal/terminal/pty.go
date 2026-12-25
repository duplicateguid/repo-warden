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

	pty      io.ReadWriteCloser
	mu       sync.Mutex
	closed   bool
	lastUsed time.Time
}

// Write sends data to the PTY stdin.
func (s *Session) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.lastUsed = time.Now()
	if s.closed {
		return 0, io.ErrClosedPipe
	}
	return s.pty.Write(p)
}

// Read reads data from the PTY stdout.
func (s *Session) Read(p []byte) (int, error) {
	return s.pty.Read(p)
}

// Resize changes the PTY window size.
func (s *Session) Resize(cols, rows uint16) error {
	s.mu.Lock()
	defer s.mu.Unlock()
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

// LastUsed returns the time of last activity.
func (s *Session) LastUsed() time.Time {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.lastUsed
}

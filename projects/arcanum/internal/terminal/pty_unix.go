//go:build !windows

package terminal

import (
	"crypto/rand"
	"encoding/hex"
	"os"
	"os/exec"
	"time"

	"github.com/creack/pty"
)

// NewSession starts a new PTY session with a login shell in the given directory.
func NewSession(repoPath string, cols, rows uint16) (*Session, error) {
	shell := os.Getenv("SHELL")
	if shell == "" {
		shell = "/bin/bash"
	}

	cmd := exec.Command(shell, "-l")
	cmd.Dir = repoPath
	cmd.Env = os.Environ()

	ptmx, err := pty.StartWithSize(cmd, &pty.Winsize{Cols: cols, Rows: rows})
	if err != nil {
		return nil, err
	}

	id := generateID()

	return &Session{
		ID:       id,
		RepoPath: repoPath,
		Cols:     cols,
		Rows:     rows,
		pty:      ptmx,
		lastUsed: time.Now(),
	}, nil
}

func (s *Session) resize(cols, rows uint16) error {
	if f, ok := s.pty.(*os.File); ok {
		return pty.Setsize(f, &pty.Winsize{Cols: cols, Rows: rows})
	}
	return nil
}

func generateID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

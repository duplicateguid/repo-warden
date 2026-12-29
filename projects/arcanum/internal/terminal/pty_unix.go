//go:build !windows

package terminal

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"syscall"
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
	// Collect the shell's exit status however it ends, so it never stays a zombie.
	ended := make(chan struct{})
	go func() {
		defer close(ended)
		_ = cmd.Wait()
	}()

	master, err := interruptible(ptmx)
	if err != nil {
		return nil, err
	}

	id := generateID()

	return &Session{
		ID:       id,
		RepoPath: repoPath,
		Cols:     cols,
		Rows:     rows,
		pty:      master,
		ended:    ended,
		lastUsed: time.Now(),
	}, nil
}

// interruptible replaces the PTY master with a non-blocking duplicate, so that
// Close ends a pending Read and hangs up the shell. pty.StartWithSize leaves the
// master in blocking mode, where Close takes effect only after the read returns.
// The argument is closed in every case.
func interruptible(master *os.File) (*os.File, error) {
	defer func() { _ = master.Close() }()

	// The lock keeps another shell from inheriting the duplicate, which would
	// hold this terminal open.
	syscall.ForkLock.RLock()
	fd, err := syscall.Dup(int(master.Fd()))
	if err == nil {
		syscall.CloseOnExec(fd)
	}
	syscall.ForkLock.RUnlock()
	if err != nil {
		return nil, fmt.Errorf("duplicate pty master: %w", err)
	}

	if err := syscall.SetNonblock(fd, true); err != nil {
		_ = syscall.Close(fd)
		return nil, fmt.Errorf("set pty master non-blocking: %w", err)
	}
	// NewFile registers a non-blocking descriptor with the runtime poller, and
	// leaves it non-blocking when resize later calls Fd.
	return os.NewFile(uintptr(fd), master.Name()), nil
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

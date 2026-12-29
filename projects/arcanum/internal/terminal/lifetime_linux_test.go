//go:build linux

package terminal

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

const (
	testShell      = "/bin/sh"
	shellEndBudget = 5 * time.Second
	pollInterval   = 10 * time.Millisecond
	readerSettle   = 200 * time.Millisecond
)

// childPIDs returns the processes this test binary has started and not yet
// reaped, zombies included.
func childPIDs(t *testing.T) map[int]bool {
	t.Helper()
	stats, err := filepath.Glob("/proc/[0-9]*/stat")
	if err != nil {
		t.Fatalf("glob /proc: %v", err)
	}
	children := map[int]bool{}
	for _, path := range stats {
		data, err := os.ReadFile(path)
		if err != nil {
			continue // The process ended while we were listing.
		}
		// "pid (comm) state ppid ...", where comm may itself hold spaces.
		fields := bytes.Fields(data[bytes.LastIndexByte(data, ')')+1:])
		if len(fields) < 2 || string(fields[1]) != strconv.Itoa(os.Getpid()) {
			continue
		}
		pid, err := strconv.Atoi(filepath.Base(filepath.Dir(path)))
		if err != nil {
			t.Fatalf("parse pid from %s: %v", path, err)
		}
		children[pid] = true
	}
	return children
}

// startShell creates a session and returns it with the pid of its shell.
func startShell(t *testing.T, m *Manager) (*Session, int) {
	t.Helper()
	t.Setenv("SHELL", testShell)
	before := childPIDs(t)
	sess, err := m.Create(t.TempDir(), 80, 24)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	for pid := range childPIDs(t) {
		if !before[pid] {
			return sess, pid
		}
	}
	t.Fatal("Create started no child process")
	return nil, 0
}

// drain reads the session until it fails, as the WebSocket handler does.
func drain(sess *Session) <-chan struct{} {
	done := make(chan struct{})
	go func() {
		defer close(done)
		_, _ = io.Copy(io.Discard, sess)
	}()
	// Let the reader consume the prompt and block on the next read.
	time.Sleep(readerSettle)
	return done
}

func waitForReap(t *testing.T, pid int) {
	t.Helper()
	deadline := time.Now().Add(shellEndBudget)
	for childPIDs(t)[pid] {
		if time.Now().After(deadline) {
			status, _ := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
			t.Fatalf("shell %d was not ended and reaped: %s", pid, status)
		}
		time.Sleep(pollInterval)
	}
}

func waitForReader(t *testing.T, done <-chan struct{}) {
	t.Helper()
	select {
	case <-done:
	case <-time.After(shellEndBudget):
		t.Fatal("Read did not return after the session was closed")
	}
}

func TestClosingSessionEndsAndReapsShell(t *testing.T) {
	tests := []struct {
		name   string
		reader bool
		resize bool
		second bool   // Another shell starts while this one is open.
		input  string // Typed into the shell before it is closed.
		close  func(m *Manager, sess *Session)
	}{
		{name: "removed without a reader", close: func(m *Manager, s *Session) { m.Remove(s.ID) }},
		{name: "removed while a read is pending", reader: true, close: func(m *Manager, s *Session) { m.Remove(s.ID) }},
		{name: "removed after a resize", reader: true, resize: true, close: func(m *Manager, s *Session) { m.Remove(s.ID) }},
		{name: "removed while another shell runs", reader: true, second: true, close: func(m *Manager, s *Session) { m.Remove(s.ID) }},
		{name: "removed while a command runs", reader: true, input: "sleep 60\n", close: func(m *Manager, s *Session) { m.Remove(s.ID) }},
		{name: "reaped as idle while silent", reader: true, close: func(m *Manager, _ *Session) {
			m.maxIdle = 0
			m.reapIdle()
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := NewManager(time.Hour)
			defer m.CloseAll()
			sess, pid := startShell(t, m)

			var done <-chan struct{}
			if tt.reader {
				done = drain(sess)
			}
			if tt.second {
				startShell(t, m)
			}
			if tt.resize {
				if err := sess.Resize(100, 30); err != nil {
					t.Fatalf("Resize: %v", err)
				}
				// The shell redraws its prompt; let the reader start the
				// next read with the descriptor as resize left it.
				time.Sleep(readerSettle)
			}
			if tt.input != "" {
				if _, err := sess.Write([]byte(tt.input)); err != nil {
					t.Fatalf("Write: %v", err)
				}
				time.Sleep(readerSettle)
			}
			tt.close(m, sess)

			if done != nil {
				waitForReader(t, done)
			}
			waitForReap(t, pid)
		})
	}
}

func TestShellThatExitsIsReaped(t *testing.T) {
	m := NewManager(time.Hour)
	defer m.CloseAll()
	sess, pid := startShell(t, m)
	done := drain(sess)

	if _, err := sess.Write([]byte("exit\n")); err != nil {
		t.Fatalf("Write: %v", err)
	}

	waitForReader(t, done)
	waitForReap(t, pid)
}

func TestInterruptibleRejectsClosedMaster(t *testing.T) {
	master, err := os.CreateTemp(t.TempDir(), "master")
	if err != nil {
		t.Fatalf("CreateTemp: %v", err)
	}
	if err := master.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	if f, err := interruptible(master); err == nil {
		t.Fatalf("interruptible(closed file) = %v, want an error", f)
	}
}

func TestCloseAllWaitsForTheShells(t *testing.T) {
	m := NewManager(time.Minute)
	_, first := startShell(t, m)
	_, second := startShell(t, m)
	m.CloseAll()
	children := childPIDs(t)
	if children[first] || children[second] {
		t.Errorf("shells %d and %d: still there after CloseAll among %v", first, second, children)
	}
}

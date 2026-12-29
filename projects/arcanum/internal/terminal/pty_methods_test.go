package terminal

import (
	"bytes"
	"errors"
	"io"
	"runtime"
	"testing"
	"time"
)

type fakePTY struct {
	readBuf  *bytes.Buffer
	writeBuf bytes.Buffer
	closed   bool
}

func newFakePTY(output string) *fakePTY {
	return &fakePTY{readBuf: bytes.NewBufferString(output)}
}

func (f *fakePTY) Read(p []byte) (int, error) {
	return f.readBuf.Read(p)
}

func (f *fakePTY) Write(p []byte) (int, error) {
	if f.closed {
		return 0, io.ErrClosedPipe
	}
	return f.writeBuf.Write(p)
}

func (f *fakePTY) Close() error {
	f.closed = true
	return nil
}

func TestSessionPTYMethods(t *testing.T) {
	pty := newFakePTY("ready")
	sess := &Session{ID: "s1", pty: pty, Cols: 80, Rows: 24, lastUsed: time.Now().Add(-time.Hour)}

	beforeWrite := sess.LastUsed()
	n, err := sess.Write([]byte("hello"))
	if err != nil {
		t.Fatalf("Write() error = %v", err)
	}
	if n != len("hello") || pty.writeBuf.String() != "hello" {
		t.Fatalf("Write() = (%d, %q), want full write", n, pty.writeBuf.String())
	}
	if !sess.LastUsed().After(beforeWrite) {
		t.Fatalf("LastUsed() was not updated by Write")
	}

	buf := make([]byte, 5)
	n, err = sess.Read(buf)
	if err != nil {
		t.Fatalf("Read() error = %v", err)
	}
	if string(buf[:n]) != "ready" {
		t.Fatalf("Read() = %q, want ready", string(buf[:n]))
	}

	resizeErr := sess.Resize(120, 40)
	if runtime.GOOS == "windows" {
		if resizeErr == nil {
			t.Fatal("Resize() expected an error on Windows")
		}
	} else if resizeErr != nil {
		t.Fatalf("Resize() error = %v", resizeErr)
	}
	if sess.Cols != 120 || sess.Rows != 40 {
		t.Fatalf("Resize() set size to %dx%d, want 120x40", sess.Cols, sess.Rows)
	}

	if sess.IsClosed() {
		t.Fatalf("IsClosed() = true before Close")
	}
	if err := sess.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}
	if !sess.IsClosed() {
		t.Fatalf("IsClosed() = false after Close")
	}
	if _, err := sess.Write([]byte("again")); !errors.Is(err, io.ErrClosedPipe) {
		t.Fatalf("Write() after Close error = %v, want io.ErrClosedPipe", err)
	}
	if err := sess.Resize(100, 30); !errors.Is(err, io.ErrClosedPipe) {
		t.Fatalf("Resize() after Close error = %v, want io.ErrClosedPipe", err)
	}
	if sess.Cols != 120 || sess.Rows != 40 {
		t.Fatalf("Resize() after Close changed the size to %dx%d", sess.Cols, sess.Rows)
	}
}

func TestManagerReapIdle(t *testing.T) {
	active := &Session{ID: "active", pty: newFakePTY(""), lastUsed: time.Now()}
	idle := &Session{ID: "idle", pty: newFakePTY(""), lastUsed: time.Now().Add(-time.Hour)}
	closed := &Session{ID: "closed", pty: newFakePTY("")}
	if err := closed.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}

	m := &Manager{
		sessions: map[string]*Session{
			active.ID: active,
			idle.ID:   idle,
			closed.ID: closed,
		},
		maxIdle: 5 * time.Minute,
		stopCh:  make(chan struct{}),
	}
	m.reapIdle()

	if m.Get(active.ID) != active {
		t.Fatalf("active session was reaped")
	}
	if m.Get(idle.ID) != nil {
		t.Fatalf("idle session was not reaped")
	}
	if m.Get(closed.ID) != nil {
		t.Fatalf("closed session was not reaped")
	}
}

func TestReadRefreshesIdleTimer(t *testing.T) {
	tests := []struct {
		name          string
		output        string
		wantRefreshed bool
	}{
		{name: "output keeps the session alive", output: "building...", wantRefreshed: true},
		{name: "a read without output does not", output: "", wantRefreshed: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sess := &Session{ID: "s1", pty: newFakePTY(tt.output), lastUsed: time.Now().Add(-time.Hour)}
			m := &Manager{sessions: map[string]*Session{sess.ID: sess}, maxIdle: 5 * time.Minute}

			_, _ = sess.Read(make([]byte, 64))
			m.reapIdle()

			if got := m.Get(sess.ID) != nil; got != tt.wantRefreshed {
				t.Fatalf("session kept = %v, want %v", got, tt.wantRefreshed)
			}
		})
	}
}

// stuckPTY is a PTY whose input buffer is full: Write blocks until Close.
type stuckPTY struct {
	writing chan struct{}
	closed  chan struct{}
}

func (p *stuckPTY) Read([]byte) (int, error) { return 1, nil }

func (p *stuckPTY) Write([]byte) (int, error) {
	close(p.writing)
	<-p.closed
	return 0, io.ErrClosedPipe
}

func (p *stuckPTY) Close() error {
	close(p.closed)
	return nil
}

func TestPendingWriteDoesNotBlockSession(t *testing.T) {
	tests := []struct {
		name string
		call func(s *Session)
	}{
		{name: "output is still read", call: func(s *Session) { _, _ = s.Read(make([]byte, 1)) }},
		{name: "the idle reaper can inspect it", call: func(s *Session) { s.IsClosed(); s.LastUsed() }},
		{name: "it can be closed", call: func(s *Session) { _ = s.Close() }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			stuck := &stuckPTY{writing: make(chan struct{}), closed: make(chan struct{})}
			sess := &Session{ID: "s1", pty: stuck, lastUsed: time.Now()}
			go func() { _, _ = sess.Write([]byte("paste")) }()
			<-stuck.writing

			done := make(chan struct{})
			go func() {
				defer close(done)
				tt.call(sess)
			}()

			select {
			case <-done:
			case <-time.After(2 * time.Second):
				t.Fatal("blocked behind a pending write")
			}
		})
	}
}

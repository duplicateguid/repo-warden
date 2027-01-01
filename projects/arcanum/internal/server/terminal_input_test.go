//go:build !windows

package server

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

const (
	shellInputEnv = "SHELL_INPUT"
	// readyShell stands in for the user's shell: it takes input as it is, and
	// says when it does.
	readyShell = "#!/bin/sh\nstty raw -echo\n: > \"$SHELL_INPUT.ready\"\n"
	// lateShell reads once the terminal has 123 columns, which says that the
	// server has taken all that was sent before.
	lateShell = readyShell + `while [ "$(stty size)" != "24 123" ]; do sleep 0.05; done
head -c "$SHELL_INPUT_BYTES" > "$SHELL_INPUT.part"
mv "$SHELL_INPUT.part" "$SHELL_INPUT"
while :; do sleep 1; done
`
	// slowShell starts to read after its socket has closed, and ignores that.
	slowShell = "#!/bin/sh\ntrap '' HUP\n" + "stty raw -echo\n: > \"$SHELL_INPUT.ready\"\nsleep 0.05\nexec cat > \"$SHELL_INPUT\"\n"
	// deafShell reads nothing.
	deafShell = readyShell + "kill -STOP $$\n"
)

// openShell starts the browser terminal with script for a shell. It returns the
// socket, once the shell takes input, and the file that the script may write to.
func openShell(t *testing.T, script string) (*websocket.Conn, string) {
	t.Helper()
	repo := resolvedTempDir(t)
	record := filepath.Join(t.TempDir(), "input")
	shell := t.TempDir()
	writeExecutable(t, shell, "shell", script)
	t.Setenv("SHELL", filepath.Join(shell, "shell"))
	t.Setenv(shellInputEnv, record)

	ts := newTerminalTestServer(t, "", []string{repo})
	t.Cleanup(ts.Close)
	conn, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(ts.URL, "http")+"/ws/terminal?repo="+repo, nil)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	sessionID(t, conn)
	eventually(t, "the shell was not started", func() bool {
		_, err := os.Stat(record + ".ready")
		return err == nil
	})
	if err := conn.SetWriteDeadline(time.Now().Add(famWait)); err != nil {
		t.Fatal(err)
	}
	return conn, record
}

func send(t *testing.T, conn *websocket.Conn, data []byte) {
	t.Helper()
	if err := conn.WriteMessage(websocket.BinaryMessage, data); err != nil {
		t.Fatal(err)
	}
}

func TestTerminalInputArrivesWholeAndInOrder(t *testing.T) {
	var want bytes.Buffer
	var messages [][]byte
	for i := range 5000 {
		message := fmt.Appendf(nil, "%07d\n", i)
		messages = append(messages, message)
		want.Write(message)
	}
	t.Setenv("SHELL_INPUT_BYTES", fmt.Sprint(want.Len()))
	conn, record := openShell(t, lateShell)
	for _, message := range messages {
		send(t, conn, message)
	}
	if err := conn.WriteJSON(wsMessage{Type: "resize", Data: json.RawMessage(`{"cols":123,"rows":24}`)}); err != nil {
		t.Fatal(err)
	}
	var got []byte
	eventually(t, "the input did not all arrive", func() bool {
		var err error
		got, err = os.ReadFile(record)
		return err == nil
	})
	if !bytes.Equal(got, want.Bytes()) {
		t.Error("the input arrived changed")
	}
}

func TestTerminalInputSentBeforeTheCloseIsWritten(t *testing.T) {
	// What the terminal holds unread is lost with it.
	const size, unread = 512 << 10, 64 << 10
	conn, record := openShell(t, slowShell)
	send(t, conn, bytes.Repeat([]byte("x"), size))
	_ = conn.Close()

	eventually(t, "the input was not written", func() bool {
		info, err := os.Stat(record)
		return err == nil && info.Size() >= size-unread
	})
}

func TestTerminalInputOverflowEndsTheSession(t *testing.T) {
	conn, _ := openShell(t, deafShell)
	// One message is being written and the rest wait.
	message := make([]byte, 1<<20)
	for range 3 * maxWaitingInput / len(message) {
		send(t, conn, message)
	}

	last := readMessage(t, conn)
	var text string
	if err := json.Unmarshal(last.Data, &text); err != nil || last.Type != "error" || text != errInputOverflow {
		t.Fatalf("message = %+v", last)
	}
	_, _, err := conn.ReadMessage()
	if !websocket.IsCloseError(err, websocket.CloseMessageTooBig) {
		t.Errorf("read error = %v, want the close", err)
	}
}

func eventually(t *testing.T, failure string, done func() bool) {
	t.Helper()
	for deadline := time.Now().Add(2 * famWait); !done(); time.Sleep(10 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal(failure)
		}
	}
}

func readMessage(t *testing.T, conn *websocket.Conn) wsMessage {
	t.Helper()
	if err := conn.SetReadDeadline(time.Now().Add(famWait)); err != nil {
		t.Fatal(err)
	}
	var msg wsMessage
	if err := conn.ReadJSON(&msg); err != nil {
		t.Fatalf("read: %v", err)
	}
	return msg
}

// sessionID reads the first message, which names the session.
func sessionID(t *testing.T, conn *websocket.Conn) string {
	t.Helper()
	msg := readMessage(t, conn)
	var id string
	if err := json.Unmarshal(msg.Data, &id); err != nil || msg.Type != "session" {
		t.Fatalf("first message = %+v", msg)
	}
	return id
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
		{"nothing waits, a large paste", 0, maxWaitingInput + 1, true},
		{"up to the bound", maxWaitingInput - 1, 1, true},
		{"past the bound", maxWaitingInput, 1, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			terminal := &gatedWriter{gate: make(chan struct{})}
			q := startInput(terminal)
			q.add([]byte("a"))
			eventually(t, "the writer took nothing", func() bool {
				q.mu.Lock()
				defer q.mu.Unlock()
				return len(q.waiting) == 0
			})
			if tt.waiting > 0 {
				q.add(make([]byte, tt.waiting))
			}
			if got := q.add(make([]byte, tt.next)); got != tt.want {
				t.Errorf("add() = %v, want %v", got, tt.want)
			}
			close(terminal.gate)
			q.finish(famWait)
			q.wait()
		})
	}
}

func TestInputQueueFinish(t *testing.T) {
	terminal := &gatedWriter{gate: make(chan struct{})}
	q := startInput(terminal)
	q.add([]byte("one "))
	q.add([]byte("two"))
	// A terminal that takes nothing is not waited for.
	q.finish(time.Millisecond)
	close(terminal.gate)
	q.wait()
	if got := terminal.written(); got != "one two" {
		t.Errorf("written = %q", got)
	}
}

func TestInputQueueStopsAtAFailedWrite(t *testing.T) {
	terminal := &gatedWriter{gate: make(chan struct{}), err: errors.New("closed")}
	close(terminal.gate)
	q := startInput(terminal)
	q.add([]byte("one"))
	q.wait()
	if !q.add(make([]byte, 2*maxWaitingInput)) || !q.add([]byte("two")) {
		t.Error("input for a failed terminal overflowed")
	}
	if got := terminal.written(); got != "one" {
		t.Errorf("written = %q", got)
	}
}

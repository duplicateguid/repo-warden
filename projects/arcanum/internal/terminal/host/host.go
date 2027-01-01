// Package host keeps a terminal session that outlives the pages that show it. It
// serves the session on a socket, in the messages of the browser terminal, to one
// page at a time: a page that attaches gets the end of what was printed, and takes
// the session over from the one before.
//
// The session ends with its program, never for lack of a page.
//
// Entry points: New, then Serve in a goroutine and Finish once the program has
// ended. Dial is the other side.
package host

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/gorilla/websocket"

	"udit.ca/arcanum/internal/background"
	"udit.ca/arcanum/internal/terminal"
)

const (
	// WriteTimeout is how long a page may take for one message. The program waits
	// that long too, so a page that is stuck is let go of after it.
	WriteTimeout = 10 * time.Second

	// repaintPause is between the two changes of size that have a program draw
	// itself again. It would see none if they came at once.
	repaintPause = 100 * time.Millisecond
	// drainGrace is how long the last output is read for after the program ended.
	drainGrace = time.Second
	// firstPage is how long a program that ended before any page came is kept for
	// one, to show what it printed.
	firstPage = 5 * time.Second

	headerTimeout = 5 * time.Second
	readSize      = 32 << 10

	takenOverText = "This session is now shown in another window."
	overflowText  = "Too much input waited for a program that does not read it. The last of it was left out."
)

// Host is one session with the page that is attached to it, if one is.
type Host struct {
	sess   *terminal.Session
	input  *terminal.Input
	server *http.Server
	// drained is closed once there is no more output.
	drained chan struct{}
	// shown is closed once a page has attached.
	shown chan struct{}

	// mu guards what is below, and is held for every write to a page, so that
	// what one gets is in order.
	mu   sync.Mutex
	kept kept
	page *websocket.Conn
	over bool
}

// New returns the Host of a session whose program runs, and starts to read what
// it prints.
func New(sess *terminal.Session) *Host {
	h := &Host{
		sess: sess, input: terminal.StartInput(sess),
		drained: make(chan struct{}), shown: make(chan struct{}),
	}
	h.server = &http.Server{Handler: h, ReadHeaderTimeout: headerTimeout}
	go h.readOutput()
	return h
}

// Serve takes pages on listener, which it closes, until Finish.
func (h *Host) Serve(listener net.Listener) error {
	if err := h.server.Serve(listener); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

// Finish closes the session, whose program has ended, tells the page, and stops
// Serve. If no page has come yet, it gives one a moment to, unless ctx ends.
func (h *Host) Finish(ctx context.Context) {
	draining, cancel := context.WithTimeout(ctx, drainGrace)
	defer cancel()
	background.Wait(draining, h.drained)
	_ = h.sess.Close() // ends the read, if a process that was left holds the terminal
	<-h.drained
	h.input.Finish(0)

	waiting, cancel := context.WithTimeout(ctx, firstPage)
	defer cancel()
	background.Wait(waiting, h.shown)

	h.mu.Lock()
	h.over = true
	h.release(terminal.Message{Type: terminal.MessageExit})
	h.mu.Unlock()
	_ = h.server.Close()
}

func (h *Host) readOutput() {
	defer close(h.drained)
	buf := make([]byte, readSize)
	for {
		n, err := h.sess.Read(buf)
		if n > 0 {
			h.print(buf[:n])
		}
		if err != nil {
			return
		}
	}
}

// print keeps output and sends it to the page.
func (h *Host) print(output []byte) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.kept.add(output)
	if h.page != nil && write(h.page, websocket.BinaryMessage, output) != nil {
		_ = h.page.Close()
		h.page = nil
	}
}

// release sends the page its last message, and lets go of it. h.mu is held.
func (h *Host) release(last terminal.Message) {
	if h.page == nil {
		return
	}
	_ = writeMessage(h.page, last) // it is gone either way
	_ = h.page.Close()
	h.page = nil
}

// ServeHTTP attaches a page, until it leaves or the session goes on elsewhere.
func (h *Host) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	upgrader := websocket.Upgrader{}
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		return // it has been answered
	}
	defer func() { _ = conn.Close() }()
	conn.SetReadLimit(terminal.MaxInputMessage)
	if h.attach(conn) {
		h.receive(conn)
		h.detach(conn)
	}
}

// attach brings a page up to date and has it get what is printed from now on, in
// place of the page before.
func (h *Host) attach(conn *websocket.Conn) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.release(terminal.TextMessage(terminal.MessageTakenOver, takenOverText))
	answered := isClosed(h.shown)
	err := writeMessage(conn, terminal.TextMessage(terminal.MessageSession, h.sess.ID))
	if err == nil {
		err = write(conn, websocket.BinaryMessage, h.kept.replay(answered))
	}
	if err != nil {
		return false
	}
	if !answered {
		close(h.shown)
	}
	h.page = conn
	if h.over {
		h.release(terminal.Message{Type: terminal.MessageExit})
		return false
	}
	return true
}

func (h *Host) detach(conn *websocket.Conn) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.page == conn {
		h.page = nil
	}
}

// receive passes what a page sends to the terminal, until the page is gone.
func (h *Host) receive(conn *websocket.Conn) {
	sized := false
	for {
		kind, data, err := conn.ReadMessage()
		if err != nil {
			return
		}
		if kind == websocket.BinaryMessage {
			if !h.input.Add(data) {
				h.refuse(conn)
				return
			}
			continue
		}
		var message terminal.Message
		if json.Unmarshal(data, &message) != nil {
			continue
		}
		if cols, rows, ok := message.Size(); ok {
			h.resize(cols, rows, !sized)
			sized = true
		}
	}
}

// refuse lets go of a page whose input is not taken.
func (h *Host) refuse(conn *websocket.Conn) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.page == conn {
		h.release(terminal.ErrorMessage(overflowText))
	}
}

// resize gives the terminal the size of the page. With repaint the program is to
// draw itself again also if that is the size it has.
func (h *Host) resize(cols, rows uint16, repaint bool) {
	oldCols, oldRows := h.sess.Size()
	if repaint && cols == oldCols && rows == oldRows {
		other := rows - 1
		if other == 0 {
			other = rows + 1
		}
		_ = h.sess.Resize(cols, other) // as below
		time.Sleep(repaintPause)
	}
	_ = h.sess.Resize(cols, rows) // a session that has closed has no size
}

func write(conn *websocket.Conn, kind int, data []byte) error {
	if err := conn.SetWriteDeadline(time.Now().Add(WriteTimeout)); err != nil {
		return err
	}
	return conn.WriteMessage(kind, data)
}

func writeMessage(conn *websocket.Conn, message terminal.Message) error {
	data, err := json.Marshal(message)
	if err != nil {
		return err
	}
	return write(conn, websocket.TextMessage, data)
}

func isClosed(c <-chan struct{}) bool {
	select {
	case <-c:
		return true
	default:
		return false
	}
}

// Dial attaches to the session that is served on the socket at path.
func Dial(ctx context.Context, path string) (*websocket.Conn, error) {
	dialer := websocket.Dialer{
		HandshakeTimeout: headerTimeout,
		NetDialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			var d net.Dialer
			return d.DialContext(ctx, "unix", path)
		},
	}
	conn, resp, err := dialer.DialContext(ctx, "ws://session/", nil)
	if resp != nil && err != nil {
		_ = resp.Body.Close()
	}
	return conn, err
}

package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sync/atomic"
	"time"

	"github.com/gorilla/websocket"
	"udit.ca/arcanum/internal/git"
	"udit.ca/arcanum/internal/terminal"
)

const (
	errNoTerminals = "terminal not available"

	// The size of a terminal until the page sends its own.
	terminalCols = 80
	terminalRows = 24

	// overflowGrace is how long each step of ending a session whose input
	// overflowed may take.
	overflowGrace = 2 * time.Second

	errInputOverflow = "the session was ended: too much input waited for a program that does not read it"
)

// wsMessage is a control message of a terminal's socket.
type wsMessage = terminal.Message

func (s *Server) handleTerminalWS(w http.ResponseWriter, r *http.Request) {
	if s.terminals == nil {
		http.Error(w, errNoTerminals, http.StatusServiceUnavailable)
		return
	}

	repoPath := r.URL.Query().Get("repo")
	if repoPath == "" {
		http.Error(w, "repo parameter required", http.StatusBadRequest)
		return
	}

	// Validate repo exists
	repoID := git.PathToID(repoPath)
	resolved := s.findRepoByID(repoID)
	if resolved == "" {
		http.Error(w, errRepoNotFound, http.StatusNotFound)
		return
	}

	s.serveTerminal(w, r, func() (*terminal.Session, error) {
		return s.terminals.Create(resolved, terminalCols, terminalRows)
	})
}

// serveTerminal upgrades the request to a WebSocket and connects it to the
// session that start returns, until the socket closes or too much input waits:
// the session is then closed, and returned. It is nil if there was none. The
// reason that start fails is sent on the socket, since a page cannot read why an
// upgrade was refused.
func (s *Server) serveTerminal(w http.ResponseWriter, r *http.Request, start func() (*terminal.Session, error)) *terminal.Session {
	conn, err := s.wsUpgrader.Upgrade(w, r, nil)
	if err != nil {
		_, _ = fmt.Fprintf(s.logWriter, "ws upgrade: %v\n", err)
		return nil
	}
	defer func() { _ = conn.Close() }()
	conn.SetReadLimit(terminal.MaxInputMessage)

	sess, err := start()
	if err != nil {
		_ = conn.WriteJSON(terminal.ErrorMessage(err.Error()))
		return nil
	}
	defer s.terminals.Remove(sess.ID)

	// Send session ID to client
	_ = conn.WriteJSON(terminal.TextMessage(terminal.MessageSession, sess.ID))

	// PTY stdout → WebSocket
	var overflowed atomic.Bool
	sent := make(chan struct{})
	go func() {
		defer close(sent)
		s.ptyToWS(sess, conn, &overflowed)
	}()

	// WebSocket → PTY stdin (or control messages)
	input := terminal.StartInput(sess)
	grace := terminal.InputDrainGrace
	if !s.wsTopty(sess, conn, input) {
		overflowed.Store(true)
		grace = 0
	}
	input.Finish(grace)
	// Closing the session ends a write that the program does not take.
	s.terminals.Remove(sess.ID)
	input.Wait()
	if overflowed.Load() {
		closeOverflowed(conn, sent)
	}
	return sess
}

// ptyToWS sends the terminal's output, and once it ends the last message: that
// the program ended, or why the session was ended. It alone writes messages.
func (s *Server) ptyToWS(sess interface{ Read([]byte) (int, error) }, conn *websocket.Conn, overflowed *atomic.Bool) {
	buf := make([]byte, 4096)
	for {
		n, readErr := sess.Read(buf)
		if n > 0 {
			if conn.WriteMessage(websocket.BinaryMessage, buf[:n]) != nil {
				return
			}
		}
		if readErr != nil {
			last := wsMessage{Type: terminal.MessageExit}
			if overflowed.Load() {
				last = terminal.ErrorMessage(errInputOverflow)
			}
			_ = conn.WriteJSON(last)
			return
		}
	}
}

// closeOverflowed closes the socket of a session that was ended while the page
// was still sending, once the reason is sent. What still arrives is read and
// thrown away: a socket that is closed with input unread is reset, and the page
// could then lose the reason.
func closeOverflowed(conn *websocket.Conn, sent <-chan struct{}) {
	select {
	case <-sent:
	case <-time.After(overflowGrace):
		return
	}
	deadline := time.Now().Add(overflowGrace)
	_ = conn.WriteControl(websocket.CloseMessage,
		websocket.FormatCloseMessage(websocket.CloseMessageTooBig, ""), deadline)
	_ = conn.SetReadDeadline(deadline)
	for {
		if _, _, err := conn.NextReader(); err != nil {
			return
		}
	}
}

// wsTopty passes what the socket sends to the terminal, until the socket closes.
// It returns false if it stopped because too much input waits.
func (s *Server) wsTopty(sess terminal.Resizer, conn *websocket.Conn, input *terminal.Input) bool {
	for {
		msgType, msg, readErr := conn.ReadMessage()
		if readErr != nil {
			return true
		}

		switch msgType {
		case websocket.TextMessage:
			var m wsMessage
			if json.Unmarshal(msg, &m) == nil {
				terminal.HandleControl(sess, &m)
			}
		case websocket.BinaryMessage:
			if !input.Add(msg) {
				return false
			}
		default:
			// Ignore other message types
		}
	}
}

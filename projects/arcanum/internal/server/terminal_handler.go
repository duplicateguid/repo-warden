package server

import (
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/gorilla/websocket"
	"udit.ca/arcanum/internal/git"
)

type wsMessage struct {
	Type string          `json:"type"`
	Data json.RawMessage `json:"data,omitempty"`
}

type resizeData struct {
	Cols uint16 `json:"cols"`
	Rows uint16 `json:"rows"`
}

// resizer is satisfied by terminal.Session (avoids tight coupling in control handler).
type resizer interface {
	Resize(cols, rows uint16) error
}

func (s *Server) handleTerminalWS(w http.ResponseWriter, r *http.Request) {
	if s.terminals == nil {
		http.Error(w, "terminal not available", http.StatusServiceUnavailable)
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
		http.Error(w, "repository not found", http.StatusNotFound)
		return
	}

	conn, err := s.wsUpgrader.Upgrade(w, r, nil)
	if err != nil {
		_, _ = fmt.Fprintf(s.logWriter, "ws upgrade: %v\n", err)
		return
	}
	defer func() { _ = conn.Close() }()

	sess, err := s.terminals.Create(resolved, 80, 24)
	if err != nil {
		data, _ := json.Marshal(err.Error())
		msg := wsMessage{Type: jsonKeyError, Data: json.RawMessage(data)}
		_ = conn.WriteJSON(msg)
		return
	}
	defer s.terminals.Remove(sess.ID)

	// Send session ID to client
	_ = conn.WriteJSON(wsMessage{Type: "session", Data: json.RawMessage(fmt.Sprintf(`"%s"`, sess.ID))})

	// PTY stdout → WebSocket
	go s.ptyToWS(sess, conn)

	// WebSocket → PTY stdin (or control messages)
	s.wsTopty(sess, conn)
}

func (s *Server) ptyToWS(sess interface{ Read([]byte) (int, error) }, conn *websocket.Conn) {
	buf := make([]byte, 4096)
	for {
		n, readErr := sess.Read(buf)
		if n > 0 {
			if conn.WriteMessage(websocket.BinaryMessage, buf[:n]) != nil {
				return
			}
		}
		if readErr != nil {
			_ = conn.WriteJSON(wsMessage{Type: "exit"})
			return
		}
	}
}

func (s *Server) wsTopty(sess interface {
	Write([]byte) (int, error)
	resizer
}, conn *websocket.Conn) {
	for {
		msgType, msg, readErr := conn.ReadMessage()
		if readErr != nil {
			return
		}

		switch msgType {
		case websocket.TextMessage:
			var m wsMessage
			if json.Unmarshal(msg, &m) == nil {
				handleWSControl(sess, &m)
			}
		case websocket.BinaryMessage:
			_, _ = sess.Write(msg)
		default:
			// Ignore other message types
		}
	}
}

func handleWSControl(sess resizer, m *wsMessage) {
	switch m.Type {
	case "resize":
		var rd resizeData
		if json.Unmarshal(m.Data, &rd) == nil && rd.Cols > 0 && rd.Rows > 0 {
			_ = sess.Resize(rd.Cols, rd.Rows)
		}
	default:
		// Unknown message type — ignore
	}
}

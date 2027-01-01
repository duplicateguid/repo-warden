package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"udit.ca/arcanum/internal/config"
	"udit.ca/arcanum/internal/git"
	"udit.ca/arcanum/internal/terminal"
)

func newTerminalTestServer(t *testing.T, authToken string, repoPaths []string) *httptest.Server {
	t.Helper()
	entries := make([]config.RepoEntry, len(repoPaths))
	for i, p := range repoPaths {
		entries[i] = config.RepoEntry{Path: p}
	}
	cfg := &config.Config{Repos: entries}
	g := &mockGit{
		getRepoInfo: func(p string) (*git.RepoInfo, error) {
			return &git.RepoInfo{ID: git.PathToID(p), Name: "test", Path: p, Branch: "main", Status: "clean"}, nil
		},
	}
	sc := &mockScanner{scan: func(string) ([]string, error) { return nil, nil }}
	tm := terminal.NewManager(30 * time.Minute)
	srv := NewWithDeps(cfg, g, sc, func(*config.Config) error { return nil },
		WithTestAuthToken(authToken),
		WithTestTerminals(tm),
	)
	t.Cleanup(func() { srv.Close() })
	return httptest.NewServer(srv.Handler())
}

func TestTerminalWS_MissingAuthToken(t *testing.T) {
	dir := t.TempDir()
	ts := newTerminalTestServer(t, "secret123", []string{dir})
	defer ts.Close()

	wsURL := "ws" + strings.TrimPrefix(ts.URL, "http") + "/ws/terminal?repo=" + dir
	_, resp, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err == nil {
		t.Fatal("expected error for missing auth token")
	}
	if resp != nil && resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("status = %d, want %d", resp.StatusCode, http.StatusUnauthorized)
	}
}

func TestTerminalWS_WrongAuthToken(t *testing.T) {
	dir := t.TempDir()
	ts := newTerminalTestServer(t, "secret123", []string{dir})
	defer ts.Close()

	wsURL := "ws" + strings.TrimPrefix(ts.URL, "http") + "/ws/terminal?repo=" + dir + "&token=wrong"
	_, resp, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err == nil {
		t.Fatal("expected error for wrong auth token")
	}
	if resp != nil && resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("status = %d, want %d", resp.StatusCode, http.StatusUnauthorized)
	}
}

func TestTerminalWS_MissingRepoParam(t *testing.T) {
	ts := newTerminalTestServer(t, "", nil)
	defer ts.Close()

	wsURL := "ws" + strings.TrimPrefix(ts.URL, "http") + "/ws/terminal"
	_, resp, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err == nil {
		t.Fatal("expected error for missing repo param")
	}
	if resp != nil && resp.StatusCode != http.StatusBadRequest {
		t.Errorf("status = %d, want %d", resp.StatusCode, http.StatusBadRequest)
	}
}

func TestTerminalWS_InvalidRepo(t *testing.T) {
	ts := newTerminalTestServer(t, "", []string{"/some/known/repo"})
	defer ts.Close()

	wsURL := "ws" + strings.TrimPrefix(ts.URL, "http") + "/ws/terminal?repo=/unknown/repo"
	_, resp, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err == nil {
		t.Fatal("expected error for invalid repo")
	}
	if resp != nil && resp.StatusCode != http.StatusNotFound {
		t.Errorf("status = %d, want %d", resp.StatusCode, http.StatusNotFound)
	}
}

func TestTerminalWS_NoAuthRequired(t *testing.T) {
	dir := t.TempDir()
	ts := newTerminalTestServer(t, "", []string{dir})
	defer ts.Close()

	wsURL := "ws" + strings.TrimPrefix(ts.URL, "http") + "/ws/terminal?repo=" + dir
	conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer func() { _ = conn.Close() }()

	// Should receive a session message
	var msg wsMessage
	if readErr := conn.ReadJSON(&msg); readErr != nil {
		t.Fatalf("read session msg: %v", readErr)
	}
	if msg.Type != "session" {
		t.Errorf("msg.Type = %q, want %q", msg.Type, "session")
	}
}

func TestTerminalWS_ValidAuth(t *testing.T) {
	dir := t.TempDir()
	ts := newTerminalTestServer(t, "tok", []string{dir})
	defer ts.Close()

	wsURL := "ws" + strings.TrimPrefix(ts.URL, "http") + "/ws/terminal?repo=" + dir + "&token=tok"
	conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer func() { _ = conn.Close() }()

	var msg wsMessage
	if readErr := conn.ReadJSON(&msg); readErr != nil {
		t.Fatalf("read session msg: %v", readErr)
	}
	if msg.Type != "session" {
		t.Errorf("msg.Type = %q, want %q", msg.Type, "session")
	}
}

func TestTerminalWS_NilTerminals(t *testing.T) {
	// Server without terminal manager should return 503
	cfg := &config.Config{}
	g := &mockGit{
		getRepoInfo: func(string) (*git.RepoInfo, error) { return nil, nil },
	}
	sc := &mockScanner{scan: func(string) ([]string, error) { return nil, nil }}
	srv := NewWithDeps(cfg, g, sc, func(*config.Config) error { return nil })
	// terminals is nil by default when not using WithTestTerminals

	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	wsURL := "ws" + strings.TrimPrefix(ts.URL, "http") + "/ws/terminal?repo=/test"
	_, resp, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err == nil {
		t.Fatal("expected error when terminals is nil")
	}
	if resp != nil && resp.StatusCode != http.StatusServiceUnavailable {
		t.Errorf("status = %d, want %d", resp.StatusCode, http.StatusServiceUnavailable)
	}
}

type fakeResizeSession struct {
	cols uint16
	rows uint16
}

func (f *fakeResizeSession) Resize(cols, rows uint16) error {
	f.cols = cols
	f.rows = rows
	return nil
}

func TestHandleWSControl(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		message  wsMessage
		wantCols uint16
		wantRows uint16
	}{
		{name: "valid resize", message: wsMessage{Type: "resize", Data: json.RawMessage(`{"cols":120,"rows":40}`)}, wantCols: 120, wantRows: 40},
		{name: "zero resize ignored", message: wsMessage{Type: "resize", Data: json.RawMessage(`{"cols":0,"rows":40}`)}},
		{name: "invalid json ignored", message: wsMessage{Type: "resize", Data: json.RawMessage(`{`)}},
		{name: "unknown ignored", message: wsMessage{Type: "noop", Data: json.RawMessage(`{}`)}},
	}
	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			sess := &fakeResizeSession{}
			terminal.HandleControl(sess, &tt.message)
			if sess.cols != tt.wantCols || sess.rows != tt.wantRows {
				t.Fatalf("resize = %dx%d, want %dx%d", sess.cols, sess.rows, tt.wantCols, tt.wantRows)
			}
		})
	}
}

type fakeTerminalSession struct {
	writes [][]byte
	fakeResizeSession
}

func (f *fakeTerminalSession) Write(p []byte) (int, error) {
	f.writes = append(f.writes, append([]byte(nil), p...))
	return len(p), nil
}

func TestWSToptyBinaryAndText(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := (&websocket.Upgrader{}).Upgrade(w, r, nil)
		if err != nil {
			t.Errorf("upgrade: %v", err)
			return
		}
		defer func() { _ = conn.Close() }()
		sess := &fakeTerminalSession{}
		input := terminal.StartInput(sess)
		if !(&Server{}).wsTopty(sess, conn, input) {
			t.Error("the input overflowed")
		}
		input.Finish(famWait)
		input.Wait()
		if len(sess.writes) != 1 || !bytes.Equal(sess.writes[0], []byte("input")) {
			t.Errorf("writes = %q, want input", sess.writes)
		}
		if sess.cols != 90 || sess.rows != 30 {
			t.Errorf("resize = %dx%d, want 90x30", sess.cols, sess.rows)
		}
	}))
	defer server.Close()

	url := "ws" + strings.TrimPrefix(server.URL, "http")
	conn, _, err := websocket.DefaultDialer.Dial(url, nil)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	if testErr := conn.WriteMessage(websocket.TextMessage, []byte(`{"type":"resize","data":{"cols":90,"rows":30}}`)); testErr != nil {
		t.Fatalf("write text: %v", testErr)
	}
	if testErr := conn.WriteMessage(websocket.BinaryMessage, []byte("input")); testErr != nil {
		t.Fatalf("write binary: %v", testErr)
	}
	_ = conn.Close()
}

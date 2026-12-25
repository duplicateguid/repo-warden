package server

import (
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

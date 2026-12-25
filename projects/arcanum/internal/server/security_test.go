package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"udit.ca/arcanum/internal/config"
	"udit.ca/arcanum/internal/git"
	"udit.ca/arcanum/internal/security"
)

func TestSecurityHeadersMiddleware(t *testing.T) {
	okHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	tests := []struct{ name, target string }{
		{"over TLS", "https://arcanum/"},
		{"over plain HTTP", "http://localhost/"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mw := securityHeadersMiddleware(okHandler)
			req := httptest.NewRequest(http.MethodGet, tt.target, nil)
			w := httptest.NewRecorder()
			mw.ServeHTTP(w, req)

			// Always-present headers
			headers := map[string]string{
				"X-Frame-Options":         "DENY",
				"X-Content-Type-Options":  "nosniff",
				"Referrer-Policy":         "strict-origin-when-cross-origin",
				"Content-Security-Policy": cspPolicy,
			}
			for key, want := range headers {
				got := w.Header().Get(key)
				if got != want {
					t.Errorf("%s = %q, want %q", key, got, want)
				}
			}

			if hsts := w.Header().Get("Strict-Transport-Security"); hsts != "" {
				t.Errorf("unexpected Strict-Transport-Security header: %q", hsts)
			}
		})
	}
}

func TestSetSSEHeaders(t *testing.T) {
	header := http.Header{}
	setSSEHeaders(header)

	tests := []struct {
		key  string
		want string
	}{
		{key: headerContentType, want: "text/event-stream"},
		{key: "Cache-Control", want: "no-cache"},
		{key: "Connection", want: "keep-alive"},
		{key: "X-Accel-Buffering", want: "no"},
	}
	for _, tt := range tests {
		t.Run(tt.key, func(t *testing.T) {
			if got := header.Get(tt.key); got != tt.want {
				t.Errorf("header %s = %q, want %q", tt.key, got, tt.want)
			}
		})
	}
}

func TestHandleGetSecurityFixState_NoState(t *testing.T) {
	repoPath := "/home/user/test-repo"
	id := git.PathToID(repoPath)
	cfg := &config.Config{
		Repos: []config.RepoEntry{{Path: repoPath}},
	}
	mg := &mockGit{
		getRepoInfo: func(p string) (*git.RepoInfo, error) {
			return &git.RepoInfo{ID: git.PathToID(p), Name: "test-repo"}, nil
		},
	}
	srv := NewWithDeps(cfg, mg, &mockScanner{}, nil, WithSecurityDir(t.TempDir()))
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	resp, err := http.Get(ts.URL + "/api/repos/" + id + "/security/fix/state")
	if err != nil {
		t.Fatalf("GET fix state error: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}

	var result map[string]string
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		t.Fatalf("decode error: %v", err)
	}
	if result[jsonKeyStatus] != "idle" {
		t.Fatalf("expected idle status, got %q", result[jsonKeyStatus])
	}
}

func TestHandleGetSecurityFixState_NotFound(t *testing.T) {
	cfg := &config.Config{}
	mg := &mockGit{
		getRepoInfo: func(p string) (*git.RepoInfo, error) {
			return nil, nil
		},
	}
	ts := newTestServer(cfg, mg, &mockScanner{}, nil)
	defer ts.Close()

	resp, err := http.Get(ts.URL + "/api/repos/nonexistent/security/fix/state")
	if err != nil {
		t.Fatalf("GET fix state error: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", resp.StatusCode)
	}
}

func TestHandleGetSecurityFixState_PersistedState(t *testing.T) {
	repoPath := "/home/user/test-repo"
	id := git.PathToID(repoPath)
	cfg := &config.Config{
		Repos: []config.RepoEntry{{Path: repoPath}},
	}
	mg := &mockGit{
		getRepoInfo: func(p string) (*git.RepoInfo, error) {
			return &git.RepoInfo{ID: git.PathToID(p), Name: "test-repo"}, nil
		},
	}

	srv := NewWithDeps(cfg, mg, &mockScanner{}, func(*config.Config) error { return nil }, WithSecurityDir(t.TempDir()))

	// Persist a fix state directly via the store.
	state := &security.FixJobState{
		RepoID: id,
		Status: security.FixDone,
		Step:   6,
		Output: []string{"line1", "✅ Fix complete"},
		PRURL:  "https://github.com/org/repo/pull/42",
	}
	if err := srv.securityStore.SaveFixState(state); err != nil {
		t.Fatalf("SaveFixState error: %v", err)
	}

	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	resp, err := http.Get(ts.URL + "/api/repos/" + id + "/security/fix/state")
	if err != nil {
		t.Fatalf("GET fix state error: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}

	var result security.FixJobState
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		t.Fatalf("decode error: %v", err)
	}
	if result.Status != security.FixDone {
		t.Fatalf("expected done status, got %q", result.Status)
	}
	if result.PRURL != "https://github.com/org/repo/pull/42" {
		t.Fatalf("expected PR URL, got %q", result.PRURL)
	}
	if len(result.Output) != 2 {
		t.Fatalf("expected 2 output lines, got %d", len(result.Output))
	}
}

package server

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"udit.ca/arcanum/internal/auth"
	"udit.ca/arcanum/internal/config"
	"udit.ca/arcanum/internal/terminal"
)

const (
	testDevOrigin   = "http://localhost:5173"
	testOtherOrigin = "http://evil.example.com"
	testOriginToken = "secret123"
	headerOrigin    = "Origin"
	headerACAO      = "Access-Control-Allow-Origin"
)

// newLocalRequest is httptest.NewRequest with a Host the daemon answers to;
// httptest's own default, example.com, is rejected by the Host check.
func newLocalRequest(method, target string, body io.Reader) *http.Request {
	req := httptest.NewRequest(method, target, body)
	req.Host = "localhost"
	return req
}

func TestServer_RejectsForeignHost(t *testing.T) {
	srv := NewWithDeps(&config.Config{}, &mockGit{}, &mockScanner{}, nil, WithTestAuthToken(testOriginToken))
	t.Cleanup(srv.Close)

	for _, path := range []string{"/", "/api/health", "/api/repos", "/ws/terminal", "/ws/notifications"} {
		t.Run(path, func(t *testing.T) {
			req := newLocalRequest(http.MethodGet, path, nil)
			req.Host = "evil.example.com:8420"
			rec := httptest.NewRecorder()
			srv.Handler().ServeHTTP(rec, req)
			if rec.Code != http.StatusMisdirectedRequest {
				t.Errorf("status = %d, want %d", rec.Code, http.StatusMisdirectedRequest)
			}
			if strings.Contains(rec.Body.String(), testOriginToken) {
				t.Error("rejected response contains the auth token")
			}
		})
	}
}

func TestServer_CORSOrigins(t *testing.T) {
	const configured = "https://dash.example.com"
	tests := []struct {
		name, devOrigin, origin string
		allowed                 bool
	}{
		{"configured origin", "", configured, true},
		{"dev origin while disabled", "", testDevOrigin, false},
		{"dev origin while enabled", testDevOrigin, testDevOrigin, true},
		{"other origin while dev enabled", testDevOrigin, testOtherOrigin, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			next := http.HandlerFunc(func(http.ResponseWriter, *http.Request) {})
			req := newLocalRequest(http.MethodGet, "/", nil)
			req.Header.Set(headerOrigin, tc.origin)
			rec := httptest.NewRecorder()
			corsMiddleware([]string{configured}, tc.devOrigin)(next).ServeHTTP(rec, req)

			want := ""
			if tc.allowed {
				want = tc.origin
			}
			if got := rec.Header().Get(headerACAO); got != want {
				t.Errorf("%s = %q, want %q", headerACAO, got, want)
			}
		})
	}
}

func TestServer_DevOriginWarning(t *testing.T) {
	for _, devOrigin := range []string{"", testDevOrigin} {
		t.Run("origin="+devOrigin, func(t *testing.T) {
			t.Setenv(auth.DevOriginEnv, devOrigin)
			srv := NewWithDeps(&config.Config{}, &mockGit{}, &mockScanner{}, nil)
			t.Cleanup(srv.Close)
			var log bytes.Buffer
			srv.logWriter = &log
			srv.setupRoutes()
			if got := strings.Contains(log.String(), auth.DevOriginEnv); got != (devOrigin != "") {
				t.Errorf("warned = %v, log %q", got, log.String())
			}
		})
	}
}

func TestWebSockets_Origin(t *testing.T) {
	tests := []struct {
		name, devOrigin, origin string
		wantStatus              int
	}{
		{"no origin", "", "", http.StatusSwitchingProtocols},
		{"dev origin while disabled", "", testDevOrigin, http.StatusForbidden},
		{"dev origin while enabled", testDevOrigin, testDevOrigin, http.StatusSwitchingProtocols},
		{"other origin", testDevOrigin, testOtherOrigin, http.StatusForbidden},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv(auth.DevOriginEnv, tc.devOrigin)
			dir := t.TempDir()
			ts := newTerminalTestServer(t, testOriginToken, []string{dir})
			defer ts.Close()
			base := "ws" + strings.TrimPrefix(ts.URL, "http")
			query := "?token=" + testOriginToken + "&repo=" + url.QueryEscape(dir)

			for _, path := range []string{"/ws/terminal", "/ws/notifications"} {
				assertDialStatus(t, base+path+query, tc.origin, tc.wantStatus)
			}
		})
	}
}

func assertDialStatus(t *testing.T, target, origin string, want int) {
	t.Helper()
	header := http.Header{}
	if origin != "" {
		header.Set(headerOrigin, origin)
	}
	conn, resp, err := websocket.DefaultDialer.Dial(target, header)
	if conn != nil {
		defer func() { _ = conn.Close() }()
	}
	if resp == nil {
		t.Fatalf("dial %s: no response: %v", target, err)
	}
	if resp.StatusCode != want {
		t.Errorf("dial %s with origin %q: status = %d, want %d", target, origin, resp.StatusCode, want)
	}
}

func TestServer_ConfiguredOrigins(t *testing.T) {
	const configured = "https://dash.example.com"
	tests := []struct {
		name, host, origin string
		wantStatus         int
	}{
		{"configured host and origin", "dash.example.com", configured, http.StatusSwitchingProtocols},
		{"configured host, no origin", "dash.example.com:8420", "", http.StatusSwitchingProtocols},
		{"configured origin on localhost", "localhost", configured, http.StatusSwitchingProtocols},
		{"other origin", "localhost", testOtherOrigin, http.StatusForbidden},
		{"other host", "evil.example.com", testOtherOrigin, http.StatusMisdirectedRequest},
	}
	dir := t.TempDir()
	srv := NewWithDeps(&config.Config{Repos: []config.RepoEntry{{Path: dir}}}, &mockGit{}, &mockScanner{}, nil,
		WithTestAuthToken(testOriginToken), WithTestTerminals(terminal.NewManager(time.Minute)))
	t.Cleanup(srv.Close)
	WithAllowedOrigins([]string{configured})(srv)
	srv.setupRoutes()
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()
	base := "ws" + strings.TrimPrefix(ts.URL, "http")
	query := "?token=" + testOriginToken + "&repo=" + url.QueryEscape(dir)

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			for _, path := range []string{"/ws/terminal", "/ws/notifications"} {
				header := http.Header{"Host": {tc.host}}
				if tc.origin != "" {
					header.Set(headerOrigin, tc.origin)
				}
				conn, resp, err := websocket.DefaultDialer.Dial(base+path+query, header)
				if conn != nil {
					_ = conn.Close()
				}
				if resp == nil || resp.StatusCode != tc.wantStatus {
					t.Errorf("%s: response = %v, error = %v; want status %d", path, resp, err, tc.wantStatus)
				}
			}
		})
	}
}

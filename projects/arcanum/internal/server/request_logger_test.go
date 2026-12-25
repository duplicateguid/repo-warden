package server

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// The request log is a file on disk, so the auth token carried by WebSocket
// URLs must never be written to it.
func TestRequestLoggerRedactsToken(t *testing.T) {
	const secret = "s3cr3t-token"
	var log bytes.Buffer
	s := &Server{logWriter: &log}
	handler := s.requestLogger(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))

	r := httptest.NewRequest(http.MethodGet, "/ws/terminal?repo=x&token="+secret, nil)
	handler.ServeHTTP(httptest.NewRecorder(), r)

	line := log.String()
	if strings.Contains(line, secret) {
		t.Fatalf("request log leaks the token: %q", line)
	}
	for _, want := range []string{"/ws/terminal?", "repo=x", "token=REDACTED", "204"} {
		if !strings.Contains(line, want) {
			t.Fatalf("request log = %q, want it to contain %q", line, want)
		}
	}
}

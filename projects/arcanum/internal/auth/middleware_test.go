package auth

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAuthMiddleware(t *testing.T) {
	const validToken = "abc123def456"

	okHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})

	mw := AuthMiddleware(validToken)(okHandler)

	tests := []struct {
		name       string
		path       string
		header     string
		query      string
		cookie     string
		wantStatus int
	}{
		{
			name:       "valid bearer token",
			path:       "/api/repos",
			header:     "Bearer " + validToken,
			wantStatus: http.StatusOK,
		},
		{
			name:       "valid query param token",
			path:       "/api/repos",
			query:      validToken,
			wantStatus: http.StatusOK,
		},
		{
			name:       "cookie token is not read",
			path:       "/api/repos",
			cookie:     validToken,
			wantStatus: http.StatusUnauthorized,
		},
		{
			name:       "invalid token",
			path:       "/api/repos",
			header:     "Bearer wrong-token",
			wantStatus: http.StatusUnauthorized,
		},
		{
			name:       "missing token",
			path:       "/api/repos",
			wantStatus: http.StatusUnauthorized,
		},
		{
			name:       "health endpoint exempt",
			path:       "/api/health",
			wantStatus: http.StatusOK,
		},
		{
			name:       "version endpoint exempt",
			path:       "/api/version",
			wantStatus: http.StatusOK,
		},
		{
			name:       "version changelog gated",
			path:       "/api/version/changelog",
			wantStatus: http.StatusUnauthorized,
		},
		{
			name:       "version trailing slash gated",
			path:       "/api/version/",
			wantStatus: http.StatusUnauthorized,
		},
		{
			name:       "empty bearer prefix",
			path:       "/api/repos",
			header:     "Basic " + validToken,
			wantStatus: http.StatusUnauthorized,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			url := tt.path
			if tt.query != "" {
				url += "?token=" + tt.query
			}
			req := httptest.NewRequest(http.MethodGet, url, nil)
			if tt.header != "" {
				req.Header.Set("Authorization", tt.header)
			}
			if tt.cookie != "" {
				req.AddCookie(&http.Cookie{Name: "arc-token", Value: tt.cookie})
			}

			w := httptest.NewRecorder()
			mw.ServeHTTP(w, req)

			if w.Code != tt.wantStatus {
				t.Errorf("status = %d, want %d", w.Code, tt.wantStatus)
			}

			if tt.wantStatus == http.StatusUnauthorized {
				var body map[string]string
				if err := json.NewDecoder(w.Body).Decode(&body); err != nil {
					t.Fatalf("failed to decode error body: %v", err)
					return
				}
				if body["error"] != "unauthorized" {
					t.Errorf("error body = %v, want unauthorized", body)
				}
			}
		})
	}
}

func TestRedactedRequestURI(t *testing.T) {
	const secret = "s3cr3t-token"
	tests := []struct {
		name   string
		target string
		want   string
	}{
		{name: "no query", target: "/api/repos", want: "/api/repos"},
		{name: "query without a token is kept as sent", target: "/api/repos?b=2&a=1", want: "/api/repos?b=2&a=1"},
		{name: "token only", target: "/ws/terminal?token=" + secret, want: "/ws/terminal?token=REDACTED"},
		{name: "token among others", target: "/ws/terminal?repo=x&token=" + secret, want: "/ws/terminal?repo=x&token=REDACTED"},
		{name: "repeated token", target: "/ws/events?token=" + secret + "&token=" + secret, want: "/ws/events?token=REDACTED"},
		{name: "unparseable query is dropped", target: "/ws/events?token=" + secret + "&bad=%zz", want: "/ws/events?REDACTED"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodGet, tt.target, nil)
			got := RedactedRequestURI(r)
			if got != tt.want {
				t.Fatalf("RedactedRequestURI() = %q, want %q", got, tt.want)
			}
			if strings.Contains(got, secret) {
				t.Fatalf("RedactedRequestURI() = %q leaks the token", got)
			}
		})
	}
}

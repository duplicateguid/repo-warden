package cmd

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"udit.ca/arcanum/internal/config"
	"udit.ca/arcanum/internal/health"
)

// TestArcanumHealthOK covers the discrimination the bare-URL probe exists for:
// only this daemon's health payload counts as "arcanum is answering here".
func TestArcanumHealthOK(t *testing.T) {
	tests := []struct {
		name    string
		status  int
		body    string
		want    bool
		badHost bool
	}{
		{name: "arcanum answers", status: http.StatusOK, body: `{"status":"ok"}`, want: true},
		{name: "another service returns 200", status: http.StatusOK, body: `<html>nginx</html>`},
		{name: "another service returns other json", status: http.StatusOK, body: `{"status":"nope"}`},
		{name: "error status", status: http.StatusServiceUnavailable, body: `{"status":"ok"}`},
		{name: "nothing listening", badHost: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			url := "http://127.0.0.1:1/api/health"
			if !tc.badHost {
				srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
					w.WriteHeader(tc.status)
					_, _ = w.Write([]byte(tc.body))
				}))
				t.Cleanup(srv.Close)
				url = srv.URL + "/api/health"
			}

			client := &http.Client{Timeout: time.Second}
			if got := health.OK(client, url); got != tc.want {
				t.Fatalf("health.OK() = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestProbeArcanumSucceedsAndGivesUp(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	}))
	t.Cleanup(srv.Close)

	if !probeArcanum(&config.Config{}, srv.URL) {
		t.Error("probeArcanum() = false for a healthy arcanum, want true")
	}
	// A closed port fails every attempt, so the probe must give up within its
	// budget rather than blocking the install indefinitely.
	start := time.Now()
	if probeArcanum(&config.Config{}, "http://127.0.0.1:1") {
		t.Error("probeArcanum() = true for a dead address, want false")
	}
	if elapsed := time.Since(start); elapsed > 30*time.Second {
		t.Errorf("probeArcanum() took %s, want it to give up promptly", elapsed)
	}
}

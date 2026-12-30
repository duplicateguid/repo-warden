//go:build unix

package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"udit.ca/arcanum/internal/config"
)

// hangingCantrip starts a child, records its ID in the file it is given, and
// waits for it.
func hangingCantrip(child string) config.Cantrip {
	return config.Cantrip{Run: "sleep 60 & echo $! > '" + child + "'; wait", Scope: "single"}
}

// TestDrainStopsCantrips drains while a request waits for a cantrip, or for its
// condition. The stop ends it with all that it started, and waits for that.
func TestDrainStopsCantrips(t *testing.T) {
	tests := []struct {
		name string
		path string
		// define makes the cantrip that hangs.
		define func(child string) config.Cantrip
		// want is part of the answer.
		want string
	}{
		{name: "run", path: "/api/cantrips/hang/run", define: hangingCantrip, want: "stopped: " + errStopping.Error()},
		{
			name: "condition of a check",
			path: "/api/cantrips/hang/check",
			define: func(child string) config.Cantrip {
				return config.Cantrip{Run: "true", Scope: "single", Condition: hangingCantrip(child).Run}
			},
			want: `"available":false`,
		},
		{
			name: "conditions of the availability",
			path: "/api/cantrips/availability",
			define: func(child string) config.Cantrip {
				return config.Cantrip{Run: "true", Scope: "single", Condition: hangingCantrip(child).Run}
			},
			want: `"hang":false`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := t.TempDir()
			child := filepath.Join(t.TempDir(), "child")
			srv, _ := newDrainServer(t, newSlowSync(), repo)
			srv.cfg.Cantrips = map[string]config.Cantrip{"hang": tt.define(child)}
			body, err := json.Marshal(map[string]string{"repo": repo})
			if err != nil {
				t.Fatal(err)
			}
			answer := inBackground(func() *httptest.ResponseRecorder {
				return serveRecorder(srv, http.MethodPost, tt.path, string(body))
			})
			pid := childOf(t, child)

			if !srv.Drain(t.Context(), time.Hour, drainBudget) {
				t.Error("Drain() = false")
			}
			within(t, srv.Close)
			assertEnded(t, pid)
			rr := awaitFrom(t, "answer", answer)
			requireStatus(t, rr, http.StatusOK)
			if !strings.Contains(rr.Body.String(), tt.want) {
				t.Errorf("body = %s, want %q", rr.Body.String(), tt.want)
			}
		})
	}
}

// TestCantripGoesOnWhenItsClientLeaves covers a page closed during a cantrip.
func TestCantripGoesOnWhenItsClientLeaves(t *testing.T) {
	repo := t.TempDir()
	done := filepath.Join(t.TempDir(), "done")
	started := filepath.Join(t.TempDir(), "started")
	srv := newBoundServer(t)
	srv.cfg.Cantrips = map[string]config.Cantrip{"slow": {Run: ": > '" + started + "'; sleep 1; : > '" + done + "'", Scope: "single"}}
	body, err := json.Marshal(map[string]string{"repo": repo})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	req := newLocalRequest(http.MethodPost, "/api/cantrips/slow/run", strings.NewReader(string(body))).WithContext(ctx)
	served := make(chan struct{})
	go func() { defer close(served); srv.Handler().ServeHTTP(httptest.NewRecorder(), req) }()
	awaitPath(t, started)
	cancel()
	within(t, func() { <-served })
	awaitPath(t, done)
}

func TestCantripsOnceClosed(t *testing.T) {
	repo := t.TempDir()
	srv := newBoundServer(t)
	srv.cfg.Cantrips = map[string]config.Cantrip{"hi": {Run: "echo hi", Scope: "single"}}
	srv.Close()
	body, err := json.Marshal(map[string]string{"repo": repo})
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"/api/cantrips/hi/run", "/api/cantrips/hi/check", "/api/cantrips/availability"} {
		t.Run(path, func(t *testing.T) {
			requireStatus(t, serveRecorder(srv, http.MethodPost, path, string(body)), http.StatusServiceUnavailable)
		})
	}
}

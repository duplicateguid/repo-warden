package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"udit.ca/arcanum/internal/codex"

	"udit.ca/arcanum/internal/config"
)

func TestHandleListAspects(t *testing.T) {
	cfg := &config.Config{ServerPort: 8420}
	saver := func(*config.Config) error { return nil }
	srv := NewWithDeps(cfg, &mockGit{}, &mockScanner{}, saver, WithPluginDirs(t.TempDir(), t.TempDir()))

	req := newLocalRequest("GET", "/api/aspects", nil)
	rr := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("status = %d, want %d", rr.Code, http.StatusOK)
	}

	var body map[string]any
	if err := json.Unmarshal(rr.Body.Bytes(), &body); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}

	aspects, ok := body["aspects"].([]any)
	if !ok {
		t.Fatal("expected 'aspects' array in response")
	}
	// Core aspects from the codex registry are always included even when the
	// aspect directory is empty.
	if len(aspects) < 1 {
		t.Errorf("expected at least 1 aspect (core), got %d", len(aspects))
	}

	// Verify the optional clusters aspect is listed but neither locked nor on.
	found := false
	for _, a := range aspects {
		entry, _ := a.(map[string]any)
		if entry["name"] == "clusters" {
			found = true
			if entry["locked"] != false || entry["enabled"] != false || entry["core"] != false {
				t.Errorf("expected clusters to be an optional, disabled aspect, got %v", entry)
			}
			if entry["bundled"] != true {
				t.Error("expected clusters to be marked bundled")
			}
			break
		}
	}
	if !found {
		t.Error("expected the bundled clusters aspect to be listed")
	}
}

func TestHandleDisableAspect_LockedRejected(t *testing.T) {
	cfg := &config.Config{ServerPort: 8420}
	saver := func(*config.Config) error { return nil }
	srv := NewWithDeps(cfg, &mockGit{}, &mockScanner{}, saver, WithPluginDirs(t.TempDir(), t.TempDir()))

	req := newLocalRequest("POST", "/api/aspects/pull-requests/disable", nil)
	rr := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rr, req)

	if rr.Code != http.StatusForbidden {
		t.Errorf("status = %d, want %d", rr.Code, http.StatusForbidden)
	}

	var body map[string]string
	if err := json.Unmarshal(rr.Body.Bytes(), &body); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}
	if body[jsonKeyError] == "" {
		t.Error("expected error message in response")
	}
}

func TestHandleGetAspect_NotFound(t *testing.T) {
	cfg := &config.Config{ServerPort: 8420}
	saver := func(*config.Config) error { return nil }
	srv := NewWithDeps(cfg, &mockGit{}, &mockScanner{}, saver, WithPluginDirs(t.TempDir(), t.TempDir()))

	req := newLocalRequest("GET", "/api/aspects/nonexistent", nil)
	rr := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rr, req)

	if rr.Code != http.StatusNotFound {
		t.Errorf("status = %d, want %d", rr.Code, http.StatusNotFound)
	}
}

// TestBundledAspectCanBeToggled covers the bundled aspects that are not locked:
// they can be turned off and on, but not removed.
func TestBundledAspectCanBeToggled(t *testing.T) {
	tests := []struct {
		name         string
		shipsEnabled bool
		steps        []string
	}{
		{"clusters", false, []string{"enable", "disable"}},
		{"achievements", true, []string{"disable", "enable"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			aspectRoot := t.TempDir()
			if err := codex.EnsureCoreAspects(aspectRoot); err != nil {
				t.Fatalf("seeding bundled aspects: %v", err)
			}
			srv := NewWithDeps(&config.Config{}, &mockGit{}, &mockScanner{}, nil, WithPluginDirs(t.TempDir(), aspectRoot))
			t.Cleanup(func() { srv.Close() })

			enabled := func() bool {
				t.Helper()
				a, err := srv.aspectManager.Get(tt.name)
				if err != nil {
					t.Fatalf("%s aspect not discovered: %v", tt.name, err)
				}
				return a.Manifest.IsEnabled()
			}
			call := func(method, path string) *httptest.ResponseRecorder {
				rr := httptest.NewRecorder()
				srv.Handler().ServeHTTP(rr, newLocalRequest(method, "/api/aspects/"+tt.name+path, nil))
				return rr
			}

			if enabled() != tt.shipsEnabled {
				t.Fatalf("%s ships enabled = %v, want %v", tt.name, enabled(), tt.shipsEnabled)
			}
			for _, action := range tt.steps {
				rr := call(http.MethodPost, "/"+action)
				if rr.Code != http.StatusOK {
					t.Fatalf("%s status = %d, body=%s", action, rr.Code, rr.Body.String())
				}
				if got, want := enabled(), action == "enable"; got != want {
					t.Errorf("after %s: enabled = %v, want %v", action, got, want)
				}
			}
			if rr := call(http.MethodDelete, ""); rr.Code != http.StatusForbidden {
				t.Errorf("remove status = %d, want %d", rr.Code, http.StatusForbidden)
			}
		})
	}
}

package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"udit.ca/arcanum/internal/config"
)

func TestHandleListRunes(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg := &config.Config{ServerPort: 8420}
	saver := func(*config.Config) error { return nil }
	srv := NewWithDeps(cfg, &mockGit{}, &mockScanner{}, saver, WithPluginDirs(t.TempDir(), t.TempDir()))

	req := newLocalRequest("GET", "/api/runes", nil)
	rr := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("status = %d, want %d", rr.Code, http.StatusOK)
	}

	var body map[string]any
	if err := json.Unmarshal(rr.Body.Bytes(), &body); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}

	runes, ok := body["runes"].([]any)
	if !ok {
		t.Fatal("expected 'runes' array in response")
	}
	// Core runes from the codex registry are always included even when the
	// plugin directory is empty.
	if len(runes) < 1 {
		t.Errorf("expected at least 1 rune (core), got %d", len(runes))
	}

	// Verify the golem core rune is present.
	found := false
	for _, r := range runes {
		entry, _ := r.(map[string]any)
		if entry["name"] == "golem" {
			found = true
			break
		}
	}
	if !found {
		t.Error("expected golem core rune to be listed")
	}
}

func TestHandleGetRune_NotFound(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg := &config.Config{ServerPort: 8420}
	saver := func(*config.Config) error { return nil }
	srv := NewWithDeps(cfg, &mockGit{}, &mockScanner{}, saver, WithPluginDirs(t.TempDir(), t.TempDir()))

	req := newLocalRequest("GET", "/api/runes/nonexistent", nil)
	rr := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rr, req)

	if rr.Code != http.StatusNotFound {
		t.Errorf("status = %d, want %d", rr.Code, http.StatusNotFound)
	}
}

func TestHandleDisableRune_LockedRejected(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg := &config.Config{ServerPort: 8420}
	saver := func(*config.Config) error { return nil }
	srv := NewWithDeps(cfg, &mockGit{}, &mockScanner{}, saver, WithPluginDirs(t.TempDir(), t.TempDir()))

	req := newLocalRequest("POST", "/api/runes/golem/disable", nil)
	rr := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rr, req)

	if rr.Code != http.StatusForbidden {
		t.Errorf("status = %d, want %d", rr.Code, http.StatusForbidden)
	}

	var body map[string]any
	if err := json.Unmarshal(rr.Body.Bytes(), &body); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}
	if msg, _ := body[jsonKeyError].(string); msg == "" {
		t.Error("expected error message in response")
	}
}

func TestHandleListRunes_LockedField(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg := &config.Config{ServerPort: 8420}
	saver := func(*config.Config) error { return nil }
	srv := NewWithDeps(cfg, &mockGit{}, &mockScanner{}, saver, WithPluginDirs(t.TempDir(), t.TempDir()))

	req := newLocalRequest("GET", "/api/runes", nil)
	rr := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rr.Code, http.StatusOK)
	}

	var body map[string]any
	if err := json.Unmarshal(rr.Body.Bytes(), &body); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}

	runes, _ := body["runes"].([]any)
	for _, r := range runes {
		entry, _ := r.(map[string]any)
		if entry["name"] == "golem" {
			locked, ok := entry["locked"].(bool)
			if !ok || !locked {
				t.Errorf("expected golem rune to have locked=true, got %v", entry["locked"])
			}
			return
		}
	}
	t.Error("golem rune not found in list")
}

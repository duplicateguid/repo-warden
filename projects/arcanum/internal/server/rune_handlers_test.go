package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"udit.ca/arcanum/internal/config"
	"udit.ca/arcanum/internal/plugin"
	"udit.ca/arcanum/internal/plugin/plugintest"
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

func TestRuneHandlersSuccessBranches(t *testing.T) {
	runeRoot := t.TempDir()
	runeDir := filepath.Join(runeRoot, "toggle-rune")
	if testErr := os.MkdirAll(runeDir, 0o755); testErr != nil {
		t.Fatalf("mkdir rune: %v", testErr)
	}
	binPath := filepath.Join(runeDir, "toggle.sh")
	if testErr := os.WriteFile(binPath, []byte("#!/bin/sh\nexit 0\n"), 0o755); testErr != nil {
		t.Fatalf("write rune command: %v", testErr)
	}
	manifest := strings.Join([]string{
		"apiVersion: arcanum.dev/v1",
		"name: toggle-rune",
		"version: 1.0.0",
		"shortDescription: Toggle",
		"command: toggle.sh",
		"",
	}, "\n")
	if testErr := os.WriteFile(filepath.Join(runeDir, "rune.yaml"), []byte(manifest), 0o644); testErr != nil {
		t.Fatalf("write rune manifest: %v", testErr)
	}
	srv := NewWithDeps(&config.Config{}, &mockGit{}, &mockScanner{}, nil, WithPluginDirs(runeRoot, t.TempDir()))
	t.Cleanup(func() { srv.Close() })

	tests := []struct {
		name   string
		method string
		path   string
		want   int
	}{
		{name: "disable rune", method: http.MethodPost, path: "/api/runes/toggle-rune/disable", want: http.StatusOK},
		{name: "enable rune", method: http.MethodPost, path: "/api/runes/toggle-rune/enable", want: http.StatusOK},
		{name: "remove rune", method: http.MethodDelete, path: "/api/runes/toggle-rune", want: http.StatusOK},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			requireStatus(t, serveRecorder(srv, tt.method, tt.path, ""), tt.want)
		})
	}
}

func TestRuneHandlersCoverageSI7(t *testing.T) {
	srv := &Server{runeManager: plugin.NewManager(t.TempDir())}

	t.Run("list returns empty set", func(t *testing.T) {
		req := newLocalRequest(http.MethodGet, "/api/runes", nil)
		rr := httptest.NewRecorder()
		srv.handleListRunes(rr, req)
		if rr.Code != http.StatusOK {
			t.Fatalf("list status = %d, want 200", rr.Code)
		}
		var body map[string]any
		if json.Unmarshal(rr.Body.Bytes(), &body) != nil {
			t.Fatalf("list body not JSON: %s", rr.Body.String())
		}
		if _, ok := body["runes"]; !ok {
			t.Errorf("list body missing 'runes' key: %s", rr.Body.String())
		}
	})

	t.Run("get unknown rune is 404", func(t *testing.T) {
		req := newLocalRequest(http.MethodGet, "/api/runes/ghost", nil)
		req = req.WithContext(chiRouteContext(req, "name", "ghost"))
		rr := httptest.NewRecorder()
		srv.handleGetRune(rr, req)
		if rr.Code != http.StatusNotFound {
			t.Fatalf("get status = %d, want 404", rr.Code)
		}
	})

	t.Run("enable unknown rune errors", func(t *testing.T) {
		req := newLocalRequest(http.MethodPost, "/api/runes/ghost/enable", nil)
		req = req.WithContext(chiRouteContext(req, "name", "ghost"))
		rr := httptest.NewRecorder()
		srv.handleEnableRune(rr, req)
		if rr.Code != http.StatusInternalServerError {
			t.Fatalf("enable status = %d, want 500", rr.Code)
		}
	})

	t.Run("disable locked rune is forbidden", func(t *testing.T) {
		req := newLocalRequest(http.MethodPost, "/api/runes/golem/disable", nil)
		req = req.WithContext(chiRouteContext(req, "name", "golem"))
		rr := httptest.NewRecorder()
		srv.handleDisableRune(rr, req)
		if rr.Code != http.StatusForbidden {
			t.Fatalf("disable-locked status = %d, want 403", rr.Code)
		}
	})

	t.Run("disable unknown rune errors", func(t *testing.T) {
		req := newLocalRequest(http.MethodPost, "/api/runes/ghost/disable", nil)
		req = req.WithContext(chiRouteContext(req, "name", "ghost"))
		rr := httptest.NewRecorder()
		srv.handleDisableRune(rr, req)
		if rr.Code != http.StatusInternalServerError {
			t.Fatalf("disable-unknown status = %d, want 500", rr.Code)
		}
	})
}

func TestRuneGetSuccessCoverageSI7(t *testing.T) {
	dir := t.TempDir()
	runeDir := filepath.Join(dir, "demo-rune")
	if os.MkdirAll(runeDir, 0o755) != nil {
		t.Fatal("mkdir rune dir")
	}
	manifest := &plugin.PluginManifest{
		APIVersion:       plugin.SupportedAPIVersion,
		Name:             "demo-rune",
		Version:          "1.0.0",
		ShortDescription: "demo rune",
		LongDescription:  "a seeded demo rune",
		Command:          "demo-rune",
		Author:           "Test",
		Examples:         []string{"arc demo-rune"},
	}
	if plugintest.WriteManifest(filepath.Join(runeDir, plugin.ManifestFileName), manifest) != nil {
		t.Fatal("write manifest")
	}
	if os.WriteFile(filepath.Join(runeDir, "demo-rune"), []byte("#!/bin/sh\nexit 0\n"), 0o755) != nil {
		t.Fatal("write script")
	}

	srv := &Server{runeManager: plugin.NewManager(dir)}
	req := newLocalRequest(http.MethodGet, "/api/runes/demo-rune", nil)
	req = req.WithContext(chiRouteContext(req, "name", "demo-rune"))
	rr := httptest.NewRecorder()
	srv.handleGetRune(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("get-existing status = %d, want 200; body=%s", rr.Code, rr.Body.String())
	}
	if !strings.Contains(rr.Body.String(), "demo-rune") {
		t.Errorf("expected rune name in body: %s", rr.Body.String())
	}
}

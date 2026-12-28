package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"udit.ca/arcanum/internal/codex"
	"udit.ca/arcanum/internal/config"
	"udit.ca/arcanum/internal/plugin"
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

func TestAspectRuneEntryHelpers(t *testing.T) {
	t.Parallel()
	disabled := false
	aspect := &plugin.DiscoveredAspect{Manifest: &plugin.AspectManifest{
		Name: "custom-aspect", Version: "1.2.3", ShortDescription: "short", LongDescription: "long", Author: "me",
		Homepage: "https://example.test", Enabled: &disabled, Type: plugin.AspectTypeDetailPane, Entrypoint: "dist/index.js",
		Condition: "test -f go.mod", Tabs: []plugin.AspectTab{{ID: "tab", Label: "Tab"}}, Examples: []string{"ex"},
		Source: &plugin.SourceInfo{Type: "git", URL: "https://example.test/a.git"},
	}, Dir: "/repo/aspect", EntryFile: "/repo/aspect/dist/index.js"}
	aspectEntry := toAspectDetailEntry(aspect)
	if aspectEntry.Enabled || aspectEntry.Source == nil || aspectEntry.Source.URL == "" || len(aspectEntry.Tabs) != 1 {
		t.Fatalf("unexpected aspect entry: %+v", aspectEntry)
	}

	runePlugin := &plugin.DiscoveredPlugin{Manifest: &plugin.PluginManifest{
		Name: "rune", Version: "2.0.0", ShortDescription: "short", LongDescription: "long", Command: "echo hi",
		Author: "me", Homepage: "https://example.test", Parent: "repo", Examples: []string{"rune ex"},
		Platforms: []plugin.Platform{{OS: "linux", Arch: "amd64"}}, Subcommands: []plugin.Subcommand{{Name: "sub"}},
		Source: &plugin.SourceInfo{Type: "release", URL: "https://example.test/r"},
	}, Dir: "/repo/rune", BinaryPath: "/repo/rune/bin"}
	runeEntry := toRuneDetailEntry(runePlugin)
	if !runeEntry.Enabled || runeEntry.Source == nil || len(runeEntry.Subcommands) != 1 || len(runeEntry.Platforms) != 1 {
		t.Fatalf("unexpected rune entry: %+v", runeEntry)
	}
}

func TestAspectAndRuneHandlerValidation(t *testing.T) {
	srv := NewWithDeps(&config.Config{}, &mockGit{}, &mockScanner{}, nil, WithPluginDirs(t.TempDir(), t.TempDir()))
	t.Cleanup(func() { srv.Close() })
	tests := []struct {
		name   string
		method string
		path   string
		body   string
		want   int
	}{
		{name: "aspect install invalid json", method: http.MethodPost, path: "/api/aspects/install", body: "{", want: http.StatusBadRequest},
		{name: "aspect install missing source", method: http.MethodPost, path: "/api/aspects/install", body: `{}`, want: http.StatusBadRequest},
		{name: "aspect install source error", method: http.MethodPost, path: "/api/aspects/install", body: `{"source":"` + filepath.Join(t.TempDir(), "missing-aspect") + `","force":true,"from_source":"local","branch":"main"}`, want: http.StatusInternalServerError},
		{name: "aspect enable missing", method: http.MethodPost, path: "/api/aspects/missing/enable", want: http.StatusInternalServerError},
		{name: "aspect disable missing", method: http.MethodPost, path: "/api/aspects/missing/disable", want: http.StatusInternalServerError},
		{name: "aspect remove missing", method: http.MethodDelete, path: "/api/aspects/missing", want: http.StatusInternalServerError},
		{name: "aspect update missing", method: http.MethodPost, path: "/api/aspects/missing/update", want: http.StatusInternalServerError},
		{name: "rune install invalid json", method: http.MethodPost, path: "/api/runes/install", body: "{", want: http.StatusBadRequest},
		{name: "rune install missing source", method: http.MethodPost, path: "/api/runes/install", body: `{}`, want: http.StatusBadRequest},
		{name: "rune install source error", method: http.MethodPost, path: "/api/runes/install", body: `{"source":"` + filepath.Join(t.TempDir(), "missing-rune") + `","force":true,"from_source":"local","branch":"main"}`, want: http.StatusInternalServerError},
		{name: "rune enable missing", method: http.MethodPost, path: "/api/runes/missing/enable", want: http.StatusInternalServerError},
		{name: "rune disable locked", method: http.MethodPost, path: "/api/runes/golem/disable", want: http.StatusForbidden},
		{name: "rune disable missing", method: http.MethodPost, path: "/api/runes/missing/disable", want: http.StatusInternalServerError},
		{name: "rune remove missing", method: http.MethodDelete, path: "/api/runes/missing", want: http.StatusInternalServerError},
		{name: "rune update missing", method: http.MethodPost, path: "/api/runes/missing/update", want: http.StatusInternalServerError},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			requireStatus(t, serveRecorder(srv, tt.method, tt.path, tt.body), tt.want)
		})
	}
}

func TestAspectBundleAndAssetHandlers(t *testing.T) {
	aspectRoot := t.TempDir()
	aspectDir := filepath.Join(aspectRoot, "custom")
	if testErr := os.MkdirAll(filepath.Join(aspectDir, "dist"), 0o755); testErr != nil {
		t.Fatalf("mkdir aspect: %v", testErr)
	}
	manifest := strings.Join([]string{
		"apiVersion: arcanum.dev/v1",
		"name: custom",
		"version: 1.0.0",
		"shortDescription: Custom",
		"type: detail-pane",
		"entrypoint: dist/bundle.js",
		"",
	}, "\n")
	if testErr := os.WriteFile(filepath.Join(aspectDir, "aspect.yaml"), []byte(manifest), 0o644); testErr != nil {
		t.Fatalf("write manifest: %v", testErr)
	}
	if testErr := os.WriteFile(filepath.Join(aspectDir, "dist", "bundle.js"), []byte("console.log('ok')"), 0o644); testErr != nil {
		t.Fatalf("write bundle: %v", testErr)
	}
	if testErr := os.WriteFile(filepath.Join(aspectDir, "dist", "asset.txt"), []byte("asset"), 0o644); testErr != nil {
		t.Fatalf("write asset: %v", testErr)
	}
	srv := NewWithDeps(&config.Config{}, &mockGit{}, &mockScanner{}, nil, WithPluginDirs(t.TempDir(), aspectRoot))
	t.Cleanup(func() { srv.Close() })

	tests := []struct {
		name string
		path string
		want int
	}{
		{name: "bundle", path: "/api/aspects/custom/bundle", want: http.StatusOK},
		{name: "asset", path: "/api/aspects/custom/assets/dist/asset.txt", want: http.StatusOK},
		{name: "missing aspect bundle", path: "/api/aspects/missing/bundle", want: http.StatusNotFound},
		{name: "missing aspect asset", path: "/api/aspects/missing/assets/dist/asset.txt", want: http.StatusNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			requireStatus(t, serveRecorder(srv, http.MethodGet, tt.path, ""), tt.want)
		})
	}

	inlineDir := filepath.Join(aspectRoot, "inline")
	if testErr := os.MkdirAll(inlineDir, 0o755); testErr != nil {
		t.Fatalf("mkdir inline aspect: %v", testErr)
	}
	inlineManifest := strings.ReplaceAll(manifest, "name: custom", "name: inline")
	inlineManifest = strings.ReplaceAll(inlineManifest, "entrypoint: dist/bundle.js", "entrypoint: inline")
	if testErr := os.WriteFile(filepath.Join(inlineDir, "aspect.yaml"), []byte(inlineManifest), 0o644); testErr != nil {
		t.Fatalf("write inline manifest: %v", testErr)
	}
	srv.aspectManager.Refresh()
	requireStatus(t, serveRecorder(srv, http.MethodGet, "/api/aspects/inline/bundle", ""), http.StatusNotFound)

	req := newLocalRequest(http.MethodGet, "/api/aspects/custom/assets/../aspect.yaml", nil)
	req = req.WithContext(chiRouteContext(req, "name", "custom"))
	chi.RouteContext(req.Context()).URLParams.Add("*", "../aspect.yaml")
	rr := httptest.NewRecorder()
	srv.handleAspectAsset(rr, req)
	requireStatus(t, rr, http.StatusNotFound)
}

func TestAspectHandlersSuccessBranches(t *testing.T) {
	aspectRoot := t.TempDir()
	aspectDir := filepath.Join(aspectRoot, "toggle")
	if testErr := os.MkdirAll(aspectDir, 0o755); testErr != nil {
		t.Fatalf("mkdir aspect: %v", testErr)
	}
	manifest := strings.Join([]string{
		"apiVersion: arcanum.dev/v1",
		"name: toggle",
		"version: 1.0.0",
		"shortDescription: Toggle",
		"type: detail-pane",
		"entrypoint: inline",
		"",
	}, "\n")
	if testErr := os.WriteFile(filepath.Join(aspectDir, "aspect.yaml"), []byte(manifest), 0o644); testErr != nil {
		t.Fatalf("write aspect manifest: %v", testErr)
	}
	srv := NewWithDeps(&config.Config{}, &mockGit{}, &mockScanner{}, nil, WithPluginDirs(t.TempDir(), aspectRoot))
	t.Cleanup(func() { srv.Close() })

	tests := []struct {
		name   string
		method string
		path   string
		want   int
	}{
		{name: "get aspect", method: http.MethodGet, path: "/api/aspects/toggle", want: http.StatusOK},
		{name: "disable aspect", method: http.MethodPost, path: "/api/aspects/toggle/disable", want: http.StatusOK},
		{name: "enable aspect", method: http.MethodPost, path: "/api/aspects/toggle/enable", want: http.StatusOK},
		{name: "remove aspect", method: http.MethodDelete, path: "/api/aspects/toggle", want: http.StatusOK},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			requireStatus(t, serveRecorder(srv, tt.method, tt.path, ""), tt.want)
		})
	}
}

func TestAspectRemoveBundledDiscoveredForbidden(t *testing.T) {
	aspectRoot := t.TempDir()
	aspectDir := filepath.Join(aspectRoot, "clusters")
	testErr := os.MkdirAll(aspectDir, 0o755)
	if testErr != nil {
		t.Fatalf("mkdir core aspect: %v", testErr)
	}
	manifest := strings.Join([]string{
		"apiVersion: arcanum.dev/v1",
		"name: clusters",
		"version: 1.0.0",
		"shortDescription: Core",
		"type: detail-pane",
		"entrypoint: inline",
		"",
	}, "\n")
	testErr = os.WriteFile(filepath.Join(aspectDir, "aspect.yaml"), []byte(manifest), 0o644)
	if testErr != nil {
		t.Fatalf("write core aspect manifest: %v", testErr)
	}
	srv := NewWithDeps(&config.Config{}, &mockGit{}, &mockScanner{}, nil, WithPluginDirs(t.TempDir(), aspectRoot))
	t.Cleanup(func() { srv.Close() })
	requireStatus(t, serveRecorder(srv, http.MethodDelete, "/api/aspects/clusters", ""), http.StatusForbidden)
}

func TestAspectHandlersCoverageSI7(t *testing.T) {
	srv := &Server{aspectManager: plugin.NewAspectManager(t.TempDir())}

	t.Run("list returns empty set", func(t *testing.T) {
		req := newLocalRequest(http.MethodGet, "/api/aspects", nil)
		rr := httptest.NewRecorder()
		srv.handleListAspects(rr, req)
		if rr.Code != http.StatusOK {
			t.Fatalf("list status = %d, want 200", rr.Code)
		}
		if !strings.Contains(rr.Body.String(), "aspects") {
			t.Errorf("list body missing 'aspects' key: %s", rr.Body.String())
		}
	})

	t.Run("get unknown aspect is 404", func(t *testing.T) {
		req := newLocalRequest(http.MethodGet, "/api/aspects/ghost", nil)
		req = req.WithContext(chiRouteContext(req, "name", "ghost"))
		rr := httptest.NewRecorder()
		srv.handleGetAspect(rr, req)
		if rr.Code != http.StatusNotFound {
			t.Fatalf("get status = %d, want 404", rr.Code)
		}
	})

	t.Run("enable unknown aspect errors", func(t *testing.T) {
		req := newLocalRequest(http.MethodPost, "/api/aspects/ghost/enable", nil)
		req = req.WithContext(chiRouteContext(req, "name", "ghost"))
		rr := httptest.NewRecorder()
		srv.handleEnableAspect(rr, req)
		if rr.Code != http.StatusInternalServerError {
			t.Fatalf("enable status = %d, want 500", rr.Code)
		}
	})

	t.Run("disable locked aspect is forbidden", func(t *testing.T) {
		req := newLocalRequest(http.MethodPost, "/api/aspects/pull-requests/disable", nil)
		req = req.WithContext(chiRouteContext(req, "name", "pull-requests"))
		rr := httptest.NewRecorder()
		srv.handleDisableAspect(rr, req)
		if rr.Code != http.StatusForbidden {
			t.Fatalf("disable-locked status = %d, want 403", rr.Code)
		}
	})

	t.Run("disable unknown aspect errors", func(t *testing.T) {
		req := newLocalRequest(http.MethodPost, "/api/aspects/ghost/disable", nil)
		req = req.WithContext(chiRouteContext(req, "name", "ghost"))
		rr := httptest.NewRecorder()
		srv.handleDisableAspect(rr, req)
		if rr.Code != http.StatusInternalServerError {
			t.Fatalf("disable-unknown status = %d, want 500", rr.Code)
		}
	})
}

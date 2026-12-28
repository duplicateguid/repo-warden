package server

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"udit.ca/arcanum/internal/cantrip"
	"udit.ca/arcanum/internal/config"
)

func TestHandleListCantrips(t *testing.T) {
	cfg := &config.Config{
		ServerPort: 8420,
		Cantrips: map[string]config.Cantrip{
			"lint": {Description: "Run linters", Run: "make lint", Scope: "all"},
		},
	}
	saver := func(*config.Config) error { return nil }
	srv := NewWithDeps(cfg, &mockGit{}, &mockScanner{}, saver)

	req := newLocalRequest("GET", "/api/cantrips", nil)
	rr := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("status = %d, want %d", rr.Code, http.StatusOK)
	}

	// Response is a flat map: {"lint": {...}, "open-remote": {...}, ...}
	var body map[string]any
	if err := json.Unmarshal(rr.Body.Bytes(), &body); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}
	if len(body) < 1 {
		t.Errorf("expected at least 1 cantrip (user + core), got %d", len(body))
	}
	// Verify the user cantrip is present in the merged map.
	if _, ok := body["lint"]; !ok {
		t.Error("user cantrip 'lint' not found in merged map")
	}
}

func TestHandleListCantrips_Empty(t *testing.T) {
	cfg := &config.Config{ServerPort: 8420}
	saver := func(*config.Config) error { return nil }
	srv := NewWithDeps(cfg, &mockGit{}, &mockScanner{}, saver)

	req := newLocalRequest("GET", "/api/cantrips", nil)
	rr := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("status = %d, want %d", rr.Code, http.StatusOK)
	}
}

func TestHandleCheckCantrip_NotFound(t *testing.T) {
	cfg := &config.Config{ServerPort: 8420}
	saver := func(*config.Config) error { return nil }
	srv := NewWithDeps(cfg, &mockGit{}, &mockScanner{}, saver)

	body := bytes.NewBufferString(`{"repo":"/tmp/repo"}`)
	req := newLocalRequest("POST", "/api/cantrips/nonexistent/check", body)
	rr := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rr, req)

	if rr.Code != http.StatusNotFound {
		t.Errorf("status = %d, want %d", rr.Code, http.StatusNotFound)
	}
}

func TestHandleAddCantrip(t *testing.T) {
	cfg := &config.Config{ServerPort: 8420}
	saver := func(*config.Config) error { return nil }
	srv := NewWithDeps(cfg, &mockGit{}, &mockScanner{}, saver)

	body := bytes.NewBufferString(`{"name":"lint","run":"make lint","scope":"all","description":"Run linters"}`)
	req := newLocalRequest("POST", "/api/cantrips/add", body)
	rr := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rr, req)

	if rr.Code != http.StatusCreated {
		t.Errorf("status = %d, want %d; body = %s", rr.Code, http.StatusCreated, rr.Body.String())
	}

	if _, exists := cfg.Cantrips["lint"]; !exists {
		t.Error("cantrip 'lint' not added to config")
	}
}

func TestHandleAddCantrip_Duplicate(t *testing.T) {
	cfg := &config.Config{
		ServerPort: 8420,
		Cantrips: map[string]config.Cantrip{
			"lint": {Run: "make lint", Scope: "all"},
		},
	}
	saver := func(*config.Config) error { return nil }
	srv := NewWithDeps(cfg, &mockGit{}, &mockScanner{}, saver)

	body := bytes.NewBufferString(`{"name":"lint","run":"make lint"}`)
	req := newLocalRequest("POST", "/api/cantrips/add", body)
	rr := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rr, req)

	if rr.Code != http.StatusConflict {
		t.Errorf("status = %d, want %d", rr.Code, http.StatusConflict)
	}
}

func TestHandleAddCantrip_QuotedPlaceholder(t *testing.T) {
	cfg := &config.Config{ServerPort: 8420}
	srv := NewWithDeps(cfg, &mockGit{}, &mockScanner{}, func(*config.Config) error { return nil })

	body := bytes.NewBufferString(`{"name":"bad","run":"echo '{repo.name}'"}`)
	rr := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rr, newLocalRequest("POST", "/api/cantrips/add", body))

	if rr.Code != http.StatusBadRequest || !strings.Contains(rr.Body.String(), "is inside quotes") {
		t.Errorf("status = %d, body = %s, want a 400 naming the quoting", rr.Code, rr.Body.String())
	}
	if _, exists := cfg.Cantrips["bad"]; exists {
		t.Error("refused cantrip was saved")
	}
}

func TestHandleRemoveCantrip(t *testing.T) {
	cfg := &config.Config{
		ServerPort: 8420,
		Cantrips: map[string]config.Cantrip{
			"lint": {Run: "make lint", Scope: "all"},
		},
	}
	saver := func(*config.Config) error { return nil }
	srv := NewWithDeps(cfg, &mockGit{}, &mockScanner{}, saver)

	req := newLocalRequest("DELETE", "/api/cantrips/lint", nil)
	rr := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("status = %d, want %d", rr.Code, http.StatusOK)
	}

	if _, exists := cfg.Cantrips["lint"]; exists {
		t.Error("cantrip 'lint' should have been removed")
	}
}

func TestHandleRemoveCantrip_NotFound(t *testing.T) {
	cfg := &config.Config{ServerPort: 8420}
	saver := func(*config.Config) error { return nil }
	srv := NewWithDeps(cfg, &mockGit{}, &mockScanner{}, saver)

	req := newLocalRequest("DELETE", "/api/cantrips/nonexistent", nil)
	rr := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rr, req)

	if rr.Code != http.StatusNotFound {
		t.Errorf("status = %d, want %d", rr.Code, http.StatusNotFound)
	}
}

func TestCantripHandlersAdditionalBranches(t *testing.T) {
	repo := t.TempDir()
	srv := NewWithDeps(&config.Config{Repos: []config.RepoEntry{{Path: repo}}, Cantrips: map[string]config.Cantrip{
		"hello": {Run: "printf hello", Scope: "single", Repos: "*"},
		"all":   {Run: "printf all", Scope: "all", Repos: "*"},
	}}, &mockGit{}, &mockScanner{}, func(*config.Config) error { return nil }, WithPluginDirs(t.TempDir(), t.TempDir()))
	t.Cleanup(func() { srv.Close() })

	tests := []struct {
		name   string
		method string
		path   string
		body   string
		want   int
	}{
		{name: "check missing cantrip", method: http.MethodPost, path: "/api/cantrips/missing/check", body: `{}`, want: http.StatusNotFound},
		{name: "check repo required", method: http.MethodPost, path: "/api/cantrips/hello/check", body: `{}`, want: http.StatusBadRequest},
		{name: "check available", method: http.MethodPost, path: "/api/cantrips/hello/check", body: `{"repo":"` + repo + `"}`, want: http.StatusOK},
		{name: "run missing", method: http.MethodPost, path: "/api/cantrips/missing/run", body: `{}`, want: http.StatusNotFound},
		{name: "run invalid json", method: http.MethodPost, path: "/api/cantrips/hello/run", body: `{`, want: http.StatusBadRequest},
		{name: "run single repo required", method: http.MethodPost, path: "/api/cantrips/hello/run", body: `{}`, want: http.StatusBadRequest},
		{name: "run all", method: http.MethodPost, path: "/api/cantrips/all/run", body: `{}`, want: http.StatusOK},
		{name: "availability repo required", method: http.MethodPost, path: "/api/cantrips/availability", body: `{}`, want: http.StatusBadRequest},
		{name: "availability ok", method: http.MethodPost, path: "/api/cantrips/availability", body: `{"repo":"` + repo + `"}`, want: http.StatusOK},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			requireStatus(t, serveRecorder(srv, tt.method, tt.path, tt.body), tt.want)
		})
	}
}

func TestCantripAddRemoveSaveFailures(t *testing.T) {
	saveErr := errors.New("save failed")
	srv := NewWithDeps(&config.Config{Cantrips: map[string]config.Cantrip{"user": {Run: "printf user"}}}, &mockGit{}, &mockScanner{}, func(*config.Config) error { return saveErr }, WithPluginDirs(t.TempDir(), t.TempDir()))
	t.Cleanup(func() { srv.Close() })
	coreName := ""
	for name := range cantrip.CoreCantrips() {
		coreName = name
		break
	}
	tests := []struct {
		name   string
		method string
		path   string
		body   string
		want   int
	}{
		{name: "add invalid json", method: http.MethodPost, path: "/api/cantrips/add", body: `{`, want: http.StatusBadRequest},
		{name: "add missing fields", method: http.MethodPost, path: "/api/cantrips/add", body: `{"name":"x"}`, want: http.StatusBadRequest},
		{name: "add name spaces", method: http.MethodPost, path: "/api/cantrips/add", body: `{"name":"bad name","run":"printf x"}`, want: http.StatusBadRequest},
		{name: "add conflict", method: http.MethodPost, path: "/api/cantrips/add", body: `{"name":"user","run":"printf x"}`, want: http.StatusConflict},
		{name: "add save failure", method: http.MethodPost, path: "/api/cantrips/add", body: `{"name":"new","run":"printf x"}`, want: http.StatusInternalServerError},
		{name: "remove core forbidden", method: http.MethodDelete, path: "/api/cantrips/" + coreName, want: http.StatusForbidden},
		{name: "remove save failure", method: http.MethodDelete, path: "/api/cantrips/user", want: http.StatusInternalServerError},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			requireStatus(t, serveRecorder(srv, tt.method, tt.path, tt.body), tt.want)
		})
	}
}

func TestRemoveCantripHandlerCoverageSI7(t *testing.T) {
	t.Run("not found when name absent from non-nil map", func(t *testing.T) {
		srv := &Server{cfg: &config.Config{Cantrips: map[string]config.Cantrip{}}}
		req := newLocalRequest(http.MethodDelete, "/api/cantrips/ghost-absent-xyz", nil)
		req = req.WithContext(chiRouteContext(req, "name", "ghost-absent-xyz"))
		rr := httptest.NewRecorder()
		srv.handleRemoveCantrip(rr, req)
		if rr.Code != http.StatusNotFound {
			t.Fatalf("remove-absent status = %d, want 404", rr.Code)
		}
		if !strings.Contains(rr.Body.String(), "not") && rr.Body.Len() == 0 {
			t.Errorf("expected error body, got empty")
		}
	})

	t.Run("forbidden when removing a core cantrip", func(t *testing.T) {
		var coreName string
		for name, c := range cantrip.CoreCantrips() {
			if c.Core {
				coreName = name
				break
			}
		}
		if coreName == "" {
			t.Skip("no core cantrips embedded; nothing to assert")
		}
		srv := &Server{cfg: &config.Config{Cantrips: map[string]config.Cantrip{}}}
		req := newLocalRequest(http.MethodDelete, "/api/cantrips/"+coreName, nil)
		req = req.WithContext(chiRouteContext(req, "name", coreName))
		rr := httptest.NewRecorder()
		srv.handleRemoveCantrip(rr, req)
		if rr.Code != http.StatusForbidden {
			t.Fatalf("remove-core status = %d, want 403", rr.Code)
		}
	})
}

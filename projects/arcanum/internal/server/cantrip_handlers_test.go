package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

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

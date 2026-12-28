package server

import (
	"net/http"
	"testing"

	"udit.ca/arcanum/internal/config"
)

func TestCodexHandlers(t *testing.T) {
	srv := NewWithDeps(&config.Config{}, &mockGit{}, &mockScanner{}, nil, WithPluginDirs(t.TempDir(), t.TempDir()))
	t.Cleanup(func() { srv.Close() })
	tests := []struct {
		name   string
		method string
		path   string
	}{
		{name: "list", method: http.MethodGet, path: "/api/codex"},
		{name: "search", method: http.MethodGet, path: "/api/codex/search?q=pull-requests"},
		{name: "refresh", method: http.MethodPost, path: "/api/codex/refresh"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			requireStatus(t, serveRecorder(srv, tt.method, tt.path, ""), http.StatusOK)
		})
	}
}

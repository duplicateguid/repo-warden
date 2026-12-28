package server

import (
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"udit.ca/arcanum/internal/config"
	"udit.ca/arcanum/internal/notification"
)

func TestNotificationNilStoreBranches(t *testing.T) {
	srv := NewWithDeps(&config.Config{NotificationPrefs: notification.DefaultPreferences()}, &mockGit{}, &mockScanner{}, nil, WithPluginDirs(t.TempDir(), t.TempDir()))
	t.Cleanup(func() { srv.Close() })
	srv.notifStore = nil
	tests := []struct {
		name   string
		method string
		path   string
		body   string
		want   int
	}{
		{name: "list nil store", method: http.MethodGet, path: "/api/notifications", want: http.StatusOK},
		{name: "mark read nil store", method: http.MethodPost, path: "/api/notifications/read", body: `{"ids":["x"]}`, want: http.StatusNoContent},
		{name: "mark all nil store", method: http.MethodPost, path: "/api/notifications/read-all", want: http.StatusNoContent},
		{name: "delete nil store", method: http.MethodDelete, path: "/api/notifications", body: `{"ids":["x"]}`, want: http.StatusNoContent},
		{name: "unread nil store", method: http.MethodGet, path: "/api/notifications/unread-count", want: http.StatusOK},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			requireStatus(t, serveRecorder(srv, tt.method, tt.path, tt.body), tt.want)
		})
	}
}

func TestNotificationStoreErrorBranches(t *testing.T) {
	configFile := filepath.Join(t.TempDir(), "not-a-dir")
	testErr := os.WriteFile(configFile, []byte("x"), 0o644)
	if testErr != nil {
		t.Fatalf("write notification config sentinel: %v", testErr)
	}
	srv := NewWithDeps(&config.Config{NotificationPrefs: notification.DefaultPreferences()}, &mockGit{}, &mockScanner{}, nil, WithPluginDirs(t.TempDir(), t.TempDir()))
	t.Cleanup(func() { srv.Close() })
	srv.notifStore = notification.NewStore(configFile)

	tests := []struct {
		name   string
		method string
		path   string
		body   string
		want   int
	}{
		{name: "list store error", method: http.MethodGet, path: "/api/notifications", want: http.StatusInternalServerError},
		{name: "mark read store error", method: http.MethodPost, path: "/api/notifications/read", body: `{"ids":["x"]}`, want: http.StatusInternalServerError},
		{name: "mark all store error", method: http.MethodPost, path: "/api/notifications/read-all", want: http.StatusInternalServerError},
		{name: "delete store error", method: http.MethodDelete, path: "/api/notifications", body: `{"ids":["x"]}`, want: http.StatusInternalServerError},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			requireStatus(t, serveRecorder(srv, tt.method, tt.path, tt.body), tt.want)
		})
	}
}

package server

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"udit.ca/arcanum/internal/config"
	"udit.ca/arcanum/internal/familiar"
	"udit.ca/arcanum/internal/notification"
	"udit.ca/arcanum/internal/security"
	"udit.ca/arcanum/internal/session"
	"udit.ca/arcanum/internal/syncstate"
)

func TestNotificationStoreLogsToTheServerLog(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "notifications.json"), []byte("{"), 0o600); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	var log bytes.Buffer
	s := newServer(serverDeps{
		cfg:              &config.Config{},
		logWriter:        &log,
		runesDir:         t.TempDir(),
		aspectsDir:       t.TempDir(),
		notificationsDir: dir,
		sessions:         session.NewStoreWithDir(t.TempDir(), 0),
		securityStore:    security.NewStoreWithDir(t.TempDir()),
		syncStates:       syncstate.NewStoreWithDir(t.TempDir()),
	})
	s.initFamiliars(noSessions{}, familiar.LineageDirs{}, nil)
	t.Cleanup(s.Close)

	if _, _, err := s.notifStore.List(notification.ListFilter{}); err != nil {
		t.Fatalf("List: %v", err)
	}
	if got := log.String(); !strings.HasPrefix(got, "notifications: parsing ") {
		t.Errorf("log = %q, want the store's line", got)
	}
}

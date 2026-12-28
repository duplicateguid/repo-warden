package server

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"udit.ca/arcanum/internal/config"
	"udit.ca/arcanum/internal/git"
	"udit.ca/arcanum/internal/notification"
)

// TestSyncsNotifyOfUnrestoredChanges checks every endpoint that syncs.
func TestSyncsNotifyOfUnrestoredChanges(t *testing.T) {
	const (
		repo   = "/home/user/repo-a"
		detail = "fast-forwarded main, but your uncommitted changes are not all back"
	)
	id := git.PathToID(repo)
	for _, path := range []string{"/api/refresh", "/api/sync", "/api/repos/" + id + "/sync"} {
		t.Run(path, func(t *testing.T) {
			g := &mockGit{
				getRepoInfo: func(p string) (*git.RepoInfo, error) { return &git.RepoInfo{ID: id, Path: p}, nil },
				syncRepo: func(string) (*git.SyncResult, error) {
					return &git.SyncResult{Status: git.SyncStatusUnrestored, Detail: detail}, nil
				},
			}
			srv := NewWithDeps(&config.Config{Repos: []config.RepoEntry{{Path: repo}}}, g, &mockScanner{}, func(*config.Config) error { return nil })
			bus := notification.NewEventBus()
			got := make(chan notification.Notification, 10)
			defer bus.Subscribe(notification.SubscribeFilter{
				EventTypes: []notification.EventType{notification.EventRefreshUnrestored},
			}, func(e notification.Event) { got <- e.Notification })()
			srv.SetEventBus(bus)
			ts := httptest.NewServer(srv.Handler())
			defer ts.Close()

			resp, err := http.Post(ts.URL+path, "application/json", nil)
			if err != nil {
				t.Fatal(err)
			}
			_ = resp.Body.Close()
			if resp.StatusCode != http.StatusOK {
				t.Fatalf("status = %d", resp.StatusCode)
			}

			if n := <-got; n.RepoID != id || n.Detail != detail || n.Severity != notification.SeverityError {
				t.Errorf("notification = %+v", n)
			}
		})
	}
}

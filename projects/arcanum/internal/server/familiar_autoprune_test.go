package server

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"udit.ca/arcanum/internal/familiar"
	"udit.ca/arcanum/internal/notification"
)

func TestAutoPruneWorktrees(t *testing.T) {
	tests := []struct {
		name     string
		enabled  bool
		fail     bool
		removals []string
		wantLog  string
		events   int
	}{
		{name: "off by default"},
		{name: "on removes what the plan allows", enabled: true,
			removals: []string{pruneLanded, pruneGone, pruneBusy, pruneRefused},
			wantLog:  "app: kept " + pruneParked, events: 1},
		{name: "registry unreadable skips", enabled: true, fail: true,
			wantLog: errPruneSessionsUnknown},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			g := newPruneGit(pruneWorktrees()...)
			source := &fakeSource{}
			if tt.fail {
				source.fail()
			}
			s := newFamServer(t, g, source)
			var log bytes.Buffer
			s.logWriter = &log
			s.eventBus = notification.NewEventBus()
			events := make(chan struct{}, 4)
			filter := notification.SubscribeFilter{EventTypes: []notification.EventType{familiar.EventFamiliarChanged}}
			defer s.eventBus.Subscribe(filter, func(notification.Event) { events <- struct{}{} })()
			s.cfg.WorktreeAutoPrune = tt.enabled

			s.autoPruneWorktrees(t.Context(), []string{famRepo}, nil)

			if !slices.Equal(g.removals, tt.removals) {
				t.Errorf("removals = %v, want %v", g.removals, tt.removals)
			}
			if g.forced {
				t.Error("a removal was forced")
			}
			if !strings.Contains(log.String(), tt.wantLog) {
				t.Errorf("log = %q, want %q", log.String(), tt.wantLog)
			}
			for range tt.events {
				<-events
			}
			if len(events) != 0 {
				t.Errorf("%d events too many", len(events))
			}
		})
	}
}

func TestUpdateConfigSetsWorktreeAutoPrune(t *testing.T) {
	s := newFamServer(t, newPruneGit(), &fakeSource{})
	for _, want := range []bool{true, false} {
		body := `{"worktree_auto_prune":false}`
		if want {
			body = `{"worktree_auto_prune":true}`
		}
		rec := httptest.NewRecorder()
		s.handleUpdateConfig(rec, httptest.NewRequest(http.MethodPut, "/api/config", strings.NewReader(body)))
		if rec.Code != http.StatusOK || s.cfg.WorktreeAutoPrune != want {
			t.Fatalf("status %d, value %v, want %v", rec.Code, s.cfg.WorktreeAutoPrune, want)
		}
	}
}

func TestAutoPruneWorktreesLeavesFailedSyncsAlone(t *testing.T) {
	g := newPruneGit(pruneWorktrees()...)
	s := newFamServer(t, g, &fakeSource{})
	var log bytes.Buffer
	s.logWriter = &log
	s.cfg.WorktreeAutoPrune = true

	s.autoPruneWorktrees(t.Context(), nil, []string{famRepo})

	if len(g.removals) != 0 {
		t.Errorf("removals = %v", g.removals)
	}
	if want := "app: not pruned, because its sync failed"; !strings.Contains(log.String(), want) {
		t.Errorf("log = %q, want %q", log.String(), want)
	}
}

package server

import (
	"context"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"udit.ca/arcanum/internal/codex"
	"udit.ca/arcanum/internal/config"
	"udit.ca/arcanum/internal/familiar"
	"udit.ca/arcanum/internal/git"
	"udit.ca/arcanum/internal/notification"
	"udit.ca/arcanum/internal/plugin"
)

const (
	aspectsRoute         = "/api/aspects"
	disableFamiliarsPath = aspectsRoute + "/" + codex.FamiliarsAspectName + "/disable"
	enableFamiliarsPath  = aspectsRoute + "/" + codex.FamiliarsAspectName + "/enable"
)

// newToggleServer is a server with the bundled aspects seeded, and the
// directory they are in.
func newToggleServer(t *testing.T, g GitService, source familiar.Source) (*Server, string) {
	t.Helper()
	aspects := t.TempDir()
	if err := codex.EnsureCoreAspects(aspects); err != nil {
		t.Fatal(err)
	}
	cfg := &config.Config{Repos: []config.RepoEntry{{Path: famRepo}}}
	s := NewWithDeps(cfg, g, &mockScanner{}, func(*config.Config) error { return nil },
		WithSessionDir(t.TempDir()), WithSecurityDir(t.TempDir()), WithPluginDirs(t.TempDir(), aspects),
		WithTestSessionSource(source))
	s.logWriter = io.Discard
	t.Cleanup(s.Close)
	return s, aspects
}

// disableOnDisk changes the manifest as `arc aspect disable` does.
func disableOnDisk(t *testing.T, aspects string, enabled bool) {
	t.Helper()
	if err := plugin.SetAspectEnabled(aspects, codex.FamiliarsAspectName, enabled); err != nil {
		t.Fatal(err)
	}
}

func polling(s *Server) bool {
	s.familiars.runMu.Lock()
	defer s.familiars.runMu.Unlock()
	return s.familiars.stopPolling != nil
}

func awaitPolling(t *testing.T, s *Server, want bool) {
	t.Helper()
	deadline := time.Now().Add(famWait)
	for polling(s) != want {
		if time.Now().After(deadline) {
			t.Fatalf("polling stayed %t", !want)
		}
		time.Sleep(time.Millisecond)
	}
}

func TestFamiliarsEnabledAndDisabled(t *testing.T) {
	tests := []struct {
		name          string
		enabled       bool
		wantAvailable bool
		wantRows      int
		wantState     familiar.WorktreeState
		wantResume    int
	}{
		{"enabled", true, true, 1, familiar.StateNeedsYou, http.StatusConflict},
		{"disabled", false, false, 0, familiar.StateParked, http.StatusNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			source := &fakeSource{}
			source.set(famSession(resumeID, famTree, familiar.StatusWaiting))
			g := newFamGit()
			s, aspects := newToggleServer(t, g, source)
			disableOnDisk(t, aspects, tt.enabled)

			var list familiar.ListResponse
			if status := serve(t, s, http.MethodGet, "/api/familiars", "", &list); status != http.StatusOK {
				t.Fatalf("status %d", status)
			}
			if list.Available != tt.wantAvailable || len(list.Rows) != tt.wantRows || list.Rows == nil || list.Unattached == nil {
				t.Errorf("list = %+v", list)
			}
			if got := list.Counts[familiar.StateNeedsYou]; got != tt.wantRows {
				t.Errorf("waiting = %d, want %d", got, tt.wantRows)
			}

			views := s.worktreeViews(famRepo, famWorktrees())
			if views[1].State != tt.wantState || (views[1].Session != nil) != tt.enabled {
				t.Errorf("view = %+v", views[1])
			}
			s.loadMissingWorktrees(t.Context(), s.RepoPaths())
			if got := s.worktreeStates(s.RepoPaths())[famTree]; got != tt.wantState {
				t.Errorf("card state = %q, want %q", got, tt.wantState)
			}
			if status := serve(t, s, http.MethodPost, resumePath(resumeID), "", nil); status != tt.wantResume {
				t.Errorf("resume status %d, want %d", status, tt.wantResume)
			}
		})
	}
}

// Disabled, with a watcher that never ran, a removal and a prune still keep a
// worktree with a live session in it.
func TestDisabledFamiliarsStillGuardWorktrees(t *testing.T) {
	g := newPruneGit(pruneWorktrees()...)
	source := &fakeSource{}
	source.set(famSession("one", pruneBusy, familiar.StatusIdle))
	s, aspects := newToggleServer(t, g, source)
	disableOnDisk(t, aspects, false)

	for _, force := range []bool{false, true} {
		status := serve(t, s, http.MethodDelete, removePath, removeBody(pruneBusy, force), nil)
		if status != http.StatusConflict {
			t.Errorf("remove with force %t: status %d, want 409", force, status)
		}
	}
	var got familiar.PruneResponse
	if status := serve(t, s, http.MethodPost, prunePath, "", &got); status != http.StatusOK {
		t.Fatalf("status %d", status)
	}
	if slices.Contains(g.removals, pruneBusy) {
		t.Errorf("removed the busy worktree: %v", g.removals)
	}
	want := familiar.PruneSkip{Path: pruneBusy, Reason: familiar.PruneSkipSession}
	if !slices.Contains(got.Skipped, want) {
		t.Errorf("skipped = %+v", got.Skipped)
	}
}

// The watcher stops and starts with the setting, through the API, and forgets
// what it held.
func TestFamiliarsToggleThroughAPI(t *testing.T) {
	source := &fakeSource{}
	source.set(famSession("one", pruneBusy, familiar.StatusBusy))
	g := newPruneGit(pruneWorktrees()...)
	s, _ := newToggleServer(t, g, source)
	s.cfg.FamiliarPollInterval = 1
	s.StartFamiliarWatcher(context.Background())
	if !polling(s) {
		t.Fatal("not polling")
	}
	s.familiars.watcher.Load().Poll()
	source.set()

	for _, step := range []struct {
		path string
		want bool
	}{{disableFamiliarsPath, false}, {disableFamiliarsPath, false}, {enableFamiliarsPath, true}, {disableFamiliarsPath, false}} {
		if status := serve(t, s, http.MethodPost, step.path, "", nil); status != http.StatusOK {
			t.Fatalf("%s: status %d", step.path, status)
		}
		if polling(s) != step.want {
			t.Errorf("after %s, polling %t", step.path, !step.want)
		}
	}
	// The session ended while the watcher held it: nothing keeps its worktree.
	if status := serve(t, s, http.MethodDelete, removePath, removeBody(pruneBusy, false), nil); status != http.StatusOK {
		t.Errorf("remove status %d", status)
	}
	s.Close()
	if polling(s) {
		t.Error("polling after Close")
	}
	s.syncFamiliarWatcher()
	if polling(s) {
		t.Error("a closed server started polling")
	}
}

// A change made by `arc aspect` is picked up without a restart, and nothing is
// announced while the aspect is disabled.
func TestFamiliarsToggleOnDisk(t *testing.T) {
	source := &fakeSource{}
	s, aspects := newToggleServer(t, newFamGit(), source)
	s.cfg.FamiliarPollInterval = 1
	s.familiars.superviseEvery = func() time.Duration { return time.Millisecond }
	disableOnDisk(t, aspects, false)

	published := make(chan notification.EventType, 16)
	filter := notification.SubscribeFilter{EventTypes: []notification.EventType{
		familiar.EventSessionWaiting, familiar.EventFamiliarChanged,
	}}
	unsubscribe := s.eventBus.Subscribe(filter, func(e notification.Event) { published <- e.Notification.Type })
	defer unsubscribe()

	s.StartFamiliarWatcher(context.Background())
	if polling(s) {
		t.Fatal("polling while disabled")
	}
	// Polls of a watcher that outlived the change announce nothing.
	watcher := s.familiars.watcher.Load()
	watcher.Poll()
	source.set(famSession("one", famTree, familiar.StatusWaiting))
	watcher.Poll()
	select {
	case got := <-published:
		t.Errorf("published %q while disabled", got)
	case <-time.After(50 * time.Millisecond):
	}

	disableOnDisk(t, aspects, true)
	awaitPolling(t, s, true)
	disableOnDisk(t, aspects, false)
	awaitPolling(t, s, false)
}

// An unreadable manifest keeps the last answer.
func TestFamiliarsEnabledKeepsLastAnswer(t *testing.T) {
	s, aspects := newToggleServer(t, newFamGit(), &fakeSource{})
	disableOnDisk(t, aspects, false)
	if s.familiarsEnabled() {
		t.Fatal("still enabled")
	}
	if err := os.RemoveAll(filepath.Join(aspects, codex.FamiliarsAspectName)); err != nil {
		t.Fatal(err)
	}
	if s.familiarsEnabled() {
		t.Error("forgot that it was disabled")
	}
}

// The aspect list follows `arc aspect`, and Familiars may be disabled.
func TestListAspectsFamiliars(t *testing.T) {
	tests := []struct {
		name    string
		prepare func(t *testing.T, aspects string)
		want    bool
	}{
		{"shipped", func(*testing.T, string) {}, true},
		{"disabled by another process", func(t *testing.T, aspects string) { disableOnDisk(t, aspects, false) }, false},
		{"not on disk", func(t *testing.T, aspects string) {
			if err := os.RemoveAll(filepath.Join(aspects, codex.FamiliarsAspectName)); err != nil {
				t.Fatal(err)
			}
		}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s, aspects := newToggleServer(t, &mockGit{listWorktrees: func(string) ([]git.WorktreeInfo, error) { return nil, nil }}, &fakeSource{})
			tt.prepare(t, aspects)
			var got struct {
				Aspects []aspectListEntry `json:"aspects"`
			}
			if status := serve(t, s, http.MethodGet, aspectsRoute, "", &got); status != http.StatusOK {
				t.Fatalf("status %d", status)
			}
			i := slices.IndexFunc(got.Aspects, func(a aspectListEntry) bool { return a.Name == codex.FamiliarsAspectName })
			if i < 0 {
				t.Fatalf("aspects = %+v", got.Aspects)
			}
			if a := got.Aspects[i]; a.Enabled != tt.want || !a.Core || a.Locked || !a.Bundled {
				t.Errorf("familiars = %+v", a)
			}
		})
	}
}

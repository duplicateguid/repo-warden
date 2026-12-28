package server

import (
	"io"
	"net/http"
	"slices"
	"testing"

	"udit.ca/arcanum/internal/familiar"
	"udit.ca/arcanum/internal/git"
)

const (
	prunePushed        = "/srv/demo/app-pushed"
	includeParkedBody  = `{"includeParked":true}`
	excludedParkedBody = `{"includeParked":false}`
)

func pushedWorktrees() []git.WorktreeInfo {
	return []git.WorktreeInfo{
		{Path: famRepo, Branch: "main", IsMain: true},
		{Path: prunePushed, Branch: "feature", HasUpstream: true, LastCommitAt: famCommit},
	}
}

func TestHandlePruneWorktrees_IncludeParked(t *testing.T) {
	tests := []struct {
		name    string
		body    string
		status  int
		removed []string
	}{
		{name: "no body", status: http.StatusOK},
		{name: "not asked", body: excludedParkedBody, status: http.StatusOK},
		{name: "asked", body: includeParkedBody, status: http.StatusOK, removed: []string{prunePushed}},
		{name: "malformed body", body: `{"includeParked":`, status: http.StatusBadRequest},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			g := newPruneGit(pushedWorktrees()...)
			s := newFamServer(t, g, &fakeSource{})
			if status := serve(t, s, http.MethodPost, prunePath, tt.body, nil); status != tt.status {
				t.Fatalf("status %d, want %d", status, tt.status)
			}
			if !slices.Equal(g.removals, tt.removed) {
				t.Errorf("removals = %v, want %v", g.removals, tt.removed)
			}
			if g.forced {
				t.Error("a removal was forced")
			}
		})
	}
}

func TestScheduledPruneLeavesParkedWorktrees(t *testing.T) {
	g := newPruneGit(pushedWorktrees()...)
	s := newFamServer(t, g, &fakeSource{})
	s.logWriter = io.Discard
	s.cfg.WorktreeAutoPrune = true

	s.autoPruneWorktrees(t.Context(), []string{famRepo}, nil)

	if len(g.removals) != 0 {
		t.Errorf("removals = %v", g.removals)
	}
}

// With the aspect off the sessions are not considered, so no worktree can be
// said to be free of one.
func TestListWorktreesMarksNothingToLoseOnlyWithSessions(t *testing.T) {
	s, aspects := newToggleServer(t, newPruneGit(pushedWorktrees()...), &fakeSource{})
	for _, enabled := range []bool{false, true} {
		disableOnDisk(t, aspects, enabled)
		var got struct {
			Worktrees []familiar.Worktree `json:"worktrees"`
		}
		if status := serve(t, s, http.MethodGet, removePath, "", &got); status != http.StatusOK {
			t.Fatalf("status %d", status)
		}
		if len(got.Worktrees) != 2 || got.Worktrees[1].State != familiar.StateParked || got.Worktrees[1].NothingToLose != enabled {
			t.Errorf("enabled %t: worktrees = %+v", enabled, got.Worktrees)
		}
	}
}

func TestListWorktreesMarksNothingToLose(t *testing.T) {
	s := newFamServer(t, newPruneGit(pushedWorktrees()...), &fakeSource{})
	var got struct {
		Worktrees []familiar.Worktree `json:"worktrees"`
	}
	if status := serve(t, s, http.MethodGet, removePath, "", &got); status != http.StatusOK {
		t.Fatalf("status %d", status)
	}
	if len(got.Worktrees) != 2 || got.Worktrees[0].NothingToLose || !got.Worktrees[1].NothingToLose {
		t.Errorf("worktrees = %+v", got.Worktrees)
	}
}

package server

import (
	"maps"
	"net/http"
	"testing"
	"time"

	"udit.ca/arcanum/internal/familiar"
	"udit.ca/arcanum/internal/git"
	gh "udit.ca/arcanum/internal/github"
)

const (
	pruneOuter  = "/srv/demo/app-outer"
	pruneNested = "/srv/demo/app-outer/inner"
	routeList   = "/api/familiars"
)

// listedCleanups are the clean-up decisions of the rows that have one, by path.
func listedCleanups(t *testing.T, s *Server) map[string]familiar.Cleanup {
	t.Helper()
	var resp familiar.ListResponse
	if status := serve(t, s, http.MethodGet, routeList, "", &resp); status != http.StatusOK {
		t.Fatalf("status %d", status)
	}
	cleanups := map[string]familiar.Cleanup{}
	for _, row := range resp.Rows {
		if row.Cleanup != nil {
			cleanups[row.Worktree.Path] = *row.Cleanup
		}
	}
	return cleanups
}

func TestFamiliarCleanupMatchesThePrune(t *testing.T) {
	g := newPruneGit(append(pruneWorktrees(),
		git.WorktreeInfo{Path: pruneOuter, Merged: true},
		git.WorktreeInfo{Path: pruneNested, Locked: true},
	)...)
	source := &fakeSource{}
	source.set(famSession("one", pruneBusy, familiar.StatusIdle), famSession("two", famRepo, familiar.StatusBusy))
	s := newFamServer(t, g, source)

	shown := listedCleanups(t, s)
	if _, ok := shown[famRepo]; ok {
		t.Errorf("the main checkout has a clean-up decision: %+v", shown[famRepo])
	}

	var pruned familiar.PruneResponse
	if status := serve(t, s, http.MethodPost, prunePath, "", &pruned); status != http.StatusOK {
		t.Fatalf("status %d", status)
	}
	want := map[string]familiar.Cleanup{}
	for _, path := range pruned.Removed {
		want[path] = familiar.Cleanup{WouldRemove: true}
	}
	for _, skip := range pruned.Skipped {
		want[skip.Path] = familiar.Cleanup{KeptReason: skip.Reason}
	}
	// Only git knows that it will refuse a removal.
	want[pruneRefused] = familiar.Cleanup{WouldRemove: true}
	if !maps.Equal(shown, want) {
		t.Errorf("cleanup = %+v\nthe prune did %+v", shown, want)
	}
}

func TestFamiliarCleanupWithSessionsPartlyUnknown(t *testing.T) {
	source := &fakeSource{skipped: 1}
	s := newFamServer(t, newPruneGit(pruneWorktrees()...), source)

	got := listedCleanups(t, s)[pruneLanded]

	want := familiar.PruneNothing + familiar.PruneRefusal(familiar.Snapshot{Skipped: 1}, nil, "")
	if got != (familiar.Cleanup{KeptReason: want}) {
		t.Errorf("cleanup = %+v, want kept because %q", got, want)
	}
}

func TestFamiliarPullRequestDetails(t *testing.T) {
	useGitHubRunner(t)
	cached := gh.SearchPRInfo{Number: 7, URL: famPRURL, State: "OPEN", RepoFullName: "test/repo",
		HeadBranch: famBranch, BaseBranch: "main"}
	detailed := cached
	detailed.Title, detailed.CheckStatus, detailed.ReviewDecision = "Add a thing", "fail", "CHANGES_REQUESTED"

	tests := []struct {
		name   string
		cached gh.SearchPRInfo
		want   familiar.PRRef
	}{
		{"held by the list", detailed, familiar.PRRef{Number: 7, URL: famPRURL, State: "OPEN",
			Title: "Add a thing", Checks: "fail", Review: "CHANGES_REQUESTED"}},
		{"not held", cached, familiar.PRRef{Number: 7, URL: famPRURL, State: "OPEN"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := newFamServer(t, newFamGit(), &fakeSource{})
			s.prCache = []prItem{{SearchPRInfo: tt.cached}}
			s.prCacheTime = time.Now()

			var resp familiar.ListResponse
			if status := serve(t, s, http.MethodGet, routeList, "", &resp); status != http.StatusOK {
				t.Fatalf("status %d", status)
			}
			if len(resp.Rows) != 1 || resp.Rows[0].PR == nil || *resp.Rows[0].PR != tt.want {
				t.Errorf("rows = %+v, want PR %+v", resp.Rows, tt.want)
			}
		})
	}
}

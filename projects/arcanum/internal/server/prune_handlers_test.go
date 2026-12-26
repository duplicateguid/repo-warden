package server

import (
	"errors"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"udit.ca/arcanum/internal/familiar"
	"udit.ca/arcanum/internal/git"
)

const (
	pruneLanded  = "/srv/demo/app-landed"
	pruneGone    = "/srv/demo/app-gone"
	pruneParked  = "/srv/demo/app-parked"
	pruneBusy    = "/srv/demo/app-busy"
	pruneLocked  = "/srv/demo/app-locked"
	pruneDirty   = "/srv/demo/app-dirty"
	pruneRefused = "/srv/demo/app-refused"
	pruneRegDir  = "/srv/demo/sessions"
)

var prunePath = "/api/repos/" + git.PathToID(famRepo) + "/worktrees/prune"

// locatedSource is a session source that says where it reads from.
type locatedSource struct {
	*fakeSource
	dir string
}

func (l locatedSource) Dir() string { return l.dir }

// pruneGit lists worktrees, drops the ones removed from later listings and
// records every removal it is asked for.
type pruneGit struct {
	mockGit
	mu       sync.Mutex
	listed   []git.WorktreeInfo
	removals []string
	forced   bool
}

func newPruneGit(worktrees ...git.WorktreeInfo) *pruneGit {
	g := &pruneGit{listed: worktrees}
	g.listWorktrees = func(string) ([]git.WorktreeInfo, error) {
		g.mu.Lock()
		defer g.mu.Unlock()
		return slices.Clone(g.listed), nil
	}
	g.removeWorktree = func(_, path string, force bool) error {
		g.mu.Lock()
		defer g.mu.Unlock()
		g.removals = append(g.removals, path)
		g.forced = g.forced || force
		if path == pruneRefused {
			return errors.New("removing worktree: contains modified or untracked files")
		}
		g.listed = slices.DeleteFunc(g.listed, func(wt git.WorktreeInfo) bool { return wt.Path == path })
		return nil
	}
	return g
}

func pruneWorktrees() []git.WorktreeInfo {
	return []git.WorktreeInfo{
		{Path: famRepo, Branch: "main", IsMain: true},
		{Path: pruneLanded, Merged: true},
		{Path: pruneGone, Prunable: true},
		{Path: pruneParked, LastCommitAt: famCommit},
		{Path: pruneBusy, Merged: true},
		{Path: pruneLocked, Merged: true, Locked: true},
		{Path: pruneDirty, Merged: true, UncommittedChanges: 2},
		{Path: pruneRefused, Merged: true},
	}
}

func TestHandlePruneWorktrees(t *testing.T) {
	g := newPruneGit(pruneWorktrees()...)
	source := &fakeSource{}
	s := newFamServer(t, g, source)
	source.set(famSession("one", filepath.Join(pruneBusy, "pkg"), familiar.StatusIdle))

	var got familiar.PruneResponse
	if status := serve(t, s, http.MethodPost, prunePath, "", &got); status != http.StatusOK {
		t.Fatalf("status %d", status)
	}

	if want := []string{pruneLanded, pruneGone}; !slices.Equal(got.Removed, want) {
		t.Errorf("removed = %v, want %v", got.Removed, want)
	}
	reasons := map[string]string{}
	for _, skip := range got.Skipped {
		reasons[skip.Path] = skip.Reason
	}
	wantReasons := map[string]string{
		pruneParked:  "it is parked, not landed or orphaned",
		pruneBusy:    familiar.PruneSkipSession,
		pruneLocked:  familiar.PruneSkipLocked,
		pruneDirty:   familiar.PruneSkipDirty,
		pruneRefused: "removing worktree: contains modified or untracked files",
	}
	if len(got.Skipped) != len(wantReasons) {
		t.Errorf("skipped = %+v", got.Skipped)
	}
	for path, want := range wantReasons {
		if reasons[path] != want {
			t.Errorf("reason for %s = %q, want %q", path, reasons[path], want)
		}
	}
	if want := []string{pruneLanded, pruneGone, pruneRefused}; !slices.Equal(g.removals, want) {
		t.Errorf("git was asked to remove %v, want %v", g.removals, want)
	}
	if g.forced {
		t.Error("a removal was forced")
	}
	if len(got.Worktrees) != len(pruneWorktrees())-2 {
		t.Errorf("worktrees = %+v", got.Worktrees)
	}
	for _, wt := range got.Worktrees {
		if wt.Path == pruneBusy && (wt.Session == nil || wt.State != familiar.StateResting) {
			t.Errorf("the worktree with the session came back as %+v", wt)
		}
	}
}

// The dashboard reads the length of both lists, so neither may be null.
func TestHandlePruneWorktrees_NothingToDo(t *testing.T) {
	s := newFamServer(t, newPruneGit(pruneWorktrees()[:1]...), &fakeSource{})
	var raw map[string]any
	if status := serve(t, s, http.MethodPost, prunePath, "", &raw); status != http.StatusOK {
		t.Fatalf("status %d", status)
	}
	for _, key := range []string{"removed", "skipped"} {
		if list, ok := raw[key].([]any); !ok || len(list) != 0 {
			t.Errorf("%s = %#v, want an empty list", key, raw[key])
		}
	}
}

func TestHandlePruneWorktrees_Refused(t *testing.T) {
	tests := []struct {
		name     string
		source   func(*fakeSource) familiar.Source
		wantText []string
	}{
		{
			name:     "sessions unreadable",
			source:   func(f *fakeSource) familiar.Source { f.fail(); return f },
			wantText: []string{"could not be read", errRegistry.Error()},
		},
		{
			name: "registry files skipped",
			source: func(f *fakeSource) familiar.Source {
				f.skipped = 2
				return locatedSource{fakeSource: f, dir: pruneRegDir}
			},
			wantText: []string{"2 session registry file(s) in " + pruneRegDir + " could not be read"},
		},
		{
			name:     "registry files skipped by a source without a directory",
			source:   func(f *fakeSource) familiar.Source { f.skipped = 1; return f },
			wantText: []string{"1 session registry file(s) in " + unknownRegistryDir + " could not be read"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			g := newPruneGit(pruneWorktrees()...)
			s := newFamServer(t, g, tt.source(&fakeSource{}))

			var body map[string]string
			if status := serve(t, s, http.MethodPost, prunePath, "", &body); status != http.StatusConflict {
				t.Fatalf("status %d, want 409", status)
			}
			for _, want := range tt.wantText {
				if !strings.Contains(body[jsonKeyError], want) {
					t.Errorf("error %q does not say %q", body[jsonKeyError], want)
				}
			}
			if len(g.removals) != 0 {
				t.Errorf("git was asked to remove %v", g.removals)
			}
		})
	}
}

func TestHandlePruneWorktrees_Errors(t *testing.T) {
	boom := errors.New("boom")
	listings := 0
	tests := []struct {
		name string
		path string
		list func(string) ([]git.WorktreeInfo, error)
		want int
	}{
		{name: "unknown repository", path: "/api/repos/missing/worktrees/prune", want: http.StatusNotFound},
		{name: "listing fails", path: prunePath, want: http.StatusInternalServerError,
			list: func(string) ([]git.WorktreeInfo, error) { return nil, boom }},
		{name: "listing fails after the prune", path: prunePath, want: http.StatusInternalServerError,
			list: func(string) ([]git.WorktreeInfo, error) {
				listings++
				if listings > 1 {
					return nil, boom
				}
				return pruneWorktrees()[:2], nil
			}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			g := newPruneGit()
			if tt.list != nil {
				g.listWorktrees = tt.list
			}
			s := newFamServer(t, g, &fakeSource{})
			if status := serve(t, s, http.MethodPost, tt.path, "", nil); status != tt.want {
				t.Errorf("status %d, want %d", status, tt.want)
			}
		})
	}
}

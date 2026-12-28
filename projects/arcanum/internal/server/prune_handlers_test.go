package server

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"udit.ca/arcanum/internal/config"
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
	// afterRemove, when set, runs after each removal that succeeds.
	afterRemove func()
}

func newPruneGit(worktrees ...git.WorktreeInfo) *pruneGit {
	g := &pruneGit{listed: slices.Clone(worktrees)}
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
		if g.afterRemove != nil {
			g.afterRemove()
		}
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
			wantText: []string{errPruneNothing, "could not be read", errRegistry.Error()},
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

// A removal can take long. What happens to the sessions meanwhile must count
// for the worktrees still to be removed.
func TestHandlePruneWorktrees_ReadsSessionsBeforeEachRemoval(t *testing.T) {
	second := pruneLanded + "-two"
	third := filepath.Join(famRepo, ".claude", "worktrees", "agent-a1b2c3")
	fourth := pruneLanded + "-four"
	worktrees := []git.WorktreeInfo{
		{Path: famRepo, IsMain: true},
		{Path: pruneLanded, Merged: true},
		{Path: second, Merged: true},
		{Path: third, Merged: true},
		{Path: fourth, Merged: true},
	}

	tests := []struct {
		name string
		// change is what happens to the sessions during the first removal.
		change      func(*fakeSource)
		wantRemoved []string
		wantReasons map[string]string
	}{
		{
			name:        "nothing changes",
			change:      func(*fakeSource) {},
			wantRemoved: []string{pruneLanded, second, third, fourth},
			wantReasons: map[string]string{},
		},
		{
			name: "a session starts in the next worktree",
			change: func(f *fakeSource) {
				f.set(famSession("late", filepath.Join(second, "pkg"), familiar.StatusBusy))
			},
			wantRemoved: []string{pruneLanded, fourth},
			wantReasons: map[string]string{second: familiar.PruneSkipSession, third: familiar.PruneSkipSubagent},
		},
		{
			name:        "the sessions become unreadable",
			change:      func(f *fakeSource) { f.fail() },
			wantRemoved: []string{pruneLanded},
			wantReasons: map[string]string{
				second: pruneKeptBecause + errPruneSessionsUnknown + errRegistry.Error(),
				third:  pruneKeptBecause + errPruneSessionsUnknown + errRegistry.Error(),
				fourth: pruneKeptBecause + errPruneSessionsUnknown + errRegistry.Error(),
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			g := newPruneGit(worktrees...)
			source := &fakeSource{}
			s := newFamServer(t, g, source)
			changed := false
			g.afterRemove = func() {
				if !changed {
					changed = true
					tt.change(source)
				}
			}

			var got familiar.PruneResponse
			if status := serve(t, s, http.MethodPost, prunePath, "", &got); status != http.StatusOK {
				t.Fatalf("status %d", status)
			}
			if !slices.Equal(got.Removed, tt.wantRemoved) {
				t.Errorf("removed = %v, want %v", got.Removed, tt.wantRemoved)
			}
			if !slices.Equal(g.removals, tt.wantRemoved) {
				t.Errorf("git was asked to remove %v, want %v", g.removals, tt.wantRemoved)
			}
			reasons := map[string]string{}
			for _, skip := range got.Skipped {
				reasons[skip.Path] = skip.Reason
			}
			if len(reasons) != len(tt.wantReasons) {
				t.Errorf("skipped = %+v", got.Skipped)
			}
			for path, want := range tt.wantReasons {
				if reasons[path] != want {
					t.Errorf("reason for %s = %q, want %q", path, reasons[path], want)
				}
			}
		})
	}
}

// Another tracked repository, or one of its worktrees, may sit in a directory
// the worktree ignores. Git would delete it with the worktree.
func TestHandlePruneWorktrees_KeepsWorktreesHoldingOtherRepositories(t *testing.T) {
	const (
		otherRepo  = pruneLanded + "/vendor/clone"
		otherTree  = pruneGone + "/tmp/clone-feature"
		apart      = "/srv/demo/apart"
		apartOther = pruneLanded + "-other"
	)
	g := newPruneGit()
	g.listWorktrees = func(path string) ([]git.WorktreeInfo, error) {
		switch path {
		case otherRepo:
			return []git.WorktreeInfo{{Path: otherRepo, IsMain: true}, {Path: otherTree}}, nil
		case apart:
			return []git.WorktreeInfo{{Path: apart, IsMain: true}}, nil
		}
		return []git.WorktreeInfo{
			{Path: famRepo, IsMain: true},
			{Path: pruneLanded, Merged: true},
			{Path: pruneGone, Merged: true},
			{Path: apartOther, Merged: true},
		}, nil
	}
	cfg := &config.Config{Repos: []config.RepoEntry{{Path: famRepo}, {Path: otherRepo}, {Path: apart}}}
	s := NewWithDeps(cfg, g, &mockScanner{}, func(*config.Config) error { return nil },
		WithSessionDir(t.TempDir()), WithSecurityDir(t.TempDir()), WithPluginDirs(t.TempDir(), t.TempDir()),
		WithTestSessionSource(&fakeSource{}))
	s.logWriter = io.Discard
	t.Cleanup(s.Close)

	var got familiar.PruneResponse
	if status := serve(t, s, http.MethodPost, prunePath, "", &got); status != http.StatusOK {
		t.Fatalf("status %d", status)
	}
	if want := []string{apartOther}; !slices.Equal(got.Removed, want) || !slices.Equal(g.removals, want) {
		t.Errorf("removed = %v, git asked for %v, want %v", got.Removed, g.removals, want)
	}
	want := []familiar.PruneSkip{
		{Path: pruneLanded, Reason: familiar.PruneSkipNested},
		{Path: pruneGone, Reason: familiar.PruneSkipNested},
	}
	if !slices.Equal(got.Skipped, want) {
		t.Errorf("skipped = %+v, want %+v", got.Skipped, want)
	}
}

// TestPruneNeedsTheWorktreesOfEveryRepository has another tracked repository
// that cannot be listed. One of its worktrees may be inside a landed one.
func TestPruneNeedsTheWorktreesOfEveryRepository(t *testing.T) {
	broken := t.TempDir()
	const reason = "could not be listed"
	g := newPruneGit()
	g.listWorktrees = func(path string) ([]git.WorktreeInfo, error) {
		if path == broken {
			return nil, errors.New("git worktree: stopped after 30s")
		}
		return []git.WorktreeInfo{{Path: famRepo, IsMain: true}, {Path: pruneLanded, Merged: true}}, nil
	}
	s := newFamServer(t, g, &fakeSource{})
	s.cfg.Repos = append(s.cfg.Repos, config.RepoEntry{Path: broken})
	s.cfg.WorktreeAutoPrune = true
	var log bytes.Buffer
	s.logWriter = &log

	var refusal map[string]string
	if status := serve(t, s, http.MethodPost, prunePath, "", &refusal); status != http.StatusConflict || !strings.Contains(refusal["error"], reason) {
		t.Errorf("prune answered %d %v", status, refusal)
	}
	s.autoPruneWorktrees(t.Context(), []string{famRepo}, nil)
	if !strings.Contains(log.String(), reason) {
		t.Errorf("log = %q, want the reason", log.String())
	}
	if len(g.removals) != 0 {
		t.Errorf("removed %v", g.removals)
	}

	// The preview knows of it too, once the listing was tried.
	s.loadMissingWorktrees(t.Context(), s.RepoPaths())
	if _, err := s.lastKnownRepoDirs(famRepo); !errors.Is(err, errNotListed) {
		t.Errorf("lastKnownRepoDirs() error = %v", err)
	}
	if dirs, err := s.lastKnownRepoDirs(broken); err != nil || !slices.Equal(dirs, []string{famRepo, famRepo, pruneLanded}) {
		t.Errorf("lastKnownRepoDirs() = %v, %v", dirs, err)
	}
}

var removePath = strings.TrimSuffix(prunePath, "/prune")

func removeBody(path string, force bool) string {
	return fmt.Sprintf(`{"path":%q,"force":%t}`, path, force)
}

// A worktree an agent is working in is not removed, forced or not, and neither
// is any worktree while the sessions are not all known.
func TestHandleRemoveWorktree_RefusedForSessions(t *testing.T) {
	inBusy := famSession("one", filepath.Join(pruneBusy, "pkg"), familiar.StatusIdle)
	tests := []struct {
		name     string
		source   func(*fakeSource) familiar.Source
		path     string
		wantText []string
	}{
		{
			name:     "a session below the worktree",
			source:   func(f *fakeSource) familiar.Source { f.set(inBusy); return f },
			path:     pruneBusy,
			wantText: []string{errRemoveRefused, familiar.PruneSkipSession, removeEndSession},
		},
		{
			name: "a session whose directory is unknown",
			source: func(f *fakeSource) familiar.Source {
				f.set(famSession("two", "", familiar.StatusBusy))
				return f
			},
			path:     pruneLanded,
			wantText: []string{familiar.PruneSkipSession},
		},
		{
			name:     "sessions unreadable",
			source:   func(f *fakeSource) familiar.Source { f.fail(); return f },
			path:     pruneLanded,
			wantText: []string{errRemoveRefused, errPruneSessionsUnknown, errRegistry.Error()},
		},
		{
			name: "registry files skipped",
			source: func(f *fakeSource) familiar.Source {
				f.skipped = 2
				return locatedSource{fakeSource: f, dir: pruneRegDir}
			},
			path:     pruneLanded,
			wantText: []string{"2 session registry file(s) in " + pruneRegDir + " could not be read"},
		},
	}
	for _, tt := range tests {
		for _, force := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s, force %t", tt.name, force), func(t *testing.T) {
				g := newPruneGit(pruneWorktrees()...)
				s := newFamServer(t, g, tt.source(&fakeSource{}))

				var body map[string]string
				status := serve(t, s, http.MethodDelete, removePath, removeBody(tt.path, force), &body)
				if status != http.StatusConflict {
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
}

// A session elsewhere, in a sibling worktree or in one whose name merely
// starts the same, keeps nothing but its own worktree.
func TestHandleRemoveWorktree_RemovesAWorktreeWithoutASession(t *testing.T) {
	for _, force := range []bool{false, true} {
		t.Run(fmt.Sprintf("force %t", force), func(t *testing.T) {
			g := newPruneGit(pruneWorktrees()...)
			source := &fakeSource{}
			s := newFamServer(t, g, source)
			source.set(
				famSession("one", pruneBusy, familiar.StatusBusy),
				famSession("two", pruneLanded+"-other", familiar.StatusIdle),
			)

			var got struct {
				Worktrees []git.WorktreeInfo `json:"worktrees"`
			}
			status := serve(t, s, http.MethodDelete, removePath, removeBody(pruneLanded, force), &got)
			if status != http.StatusOK {
				t.Fatalf("status %d", status)
			}
			if want := []string{pruneLanded}; !slices.Equal(g.removals, want) {
				t.Errorf("git was asked to remove %v, want %v", g.removals, want)
			}
			if g.forced != force {
				t.Errorf("forced = %t, want %t", g.forced, force)
			}
			if len(got.Worktrees) != len(pruneWorktrees())-1 {
				t.Errorf("worktrees = %+v", got.Worktrees)
			}
		})
	}
}

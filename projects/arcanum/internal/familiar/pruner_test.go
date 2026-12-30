package familiar

import (
	"bytes"
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"udit.ca/arcanum/internal/git"
)

const (
	prunerRepo    = "/srv/p/app"
	prunerLanded  = "/srv/p/app-landed"
	prunerDirty   = "/srv/p/app-dirty"
	prunerRefuses = "/srv/p/app-refuses"
)

var errPrunerBoom = errors.New("boom")

// testPruner prunes a fixed list, recording what git is asked to remove. reads
// are the answers to successive session reads; the last repeats.
func testPruner(removals *[]string, reads ...func() (Snapshot, error)) Pruner {
	call := 0
	return Pruner{
		ListWorktrees: func(context.Context, string) ([]git.WorktreeInfo, error) {
			return []git.WorktreeInfo{
				{Path: prunerRepo, IsMain: true},
				{Path: prunerLanded, Merged: true},
				{Path: prunerDirty, Merged: true, UncommittedChanges: 1},
				{Path: prunerRefuses, Merged: true},
			}, nil
		},
		RemoveWorktree: func(_ context.Context, _, path string) error {
			*removals = append(*removals, path)
			if path == prunerRefuses {
				return errPrunerBoom
			}
			return nil
		},
		Sessions: func() (Snapshot, error) {
			read := reads[min(call, len(reads)-1)]
			call++
			return read()
		},
		Protected:  func(string) ([]string, error) { return nil, nil },
		StaleAfter: time.Hour,
	}
}

func readOK() (Snapshot, error)      { return Snapshot{}, nil }
func readFails() (Snapshot, error)   { return Snapshot{}, errPrunerBoom }
func readSkipped() (Snapshot, error) { return Snapshot{Skipped: 1}, nil }
func readBusy() (Snapshot, error) {
	return Snapshot{Sessions: []Session{{Cwd: prunerLanded}}}, nil
}

func TestPrunerPrune(t *testing.T) {
	tests := []struct {
		name    string
		reads   []func() (Snapshot, error)
		removed []string
		asked   []string
		refused bool
	}{
		{name: "removes what the plan allows", reads: []func() (Snapshot, error){readOK},
			removed: []string{prunerLanded}, asked: []string{prunerLanded, prunerRefuses}},
		{name: "sessions unreadable", reads: []func() (Snapshot, error){readFails}, refused: true},
		{name: "registry file skipped", reads: []func() (Snapshot, error){readSkipped}, refused: true},
		{name: "read fails before a removal", reads: []func() (Snapshot, error){readOK, readFails},
			removed: []string{}},
		{name: "session appears before a removal", reads: []func() (Snapshot, error){readOK, readBusy, readOK},
			removed: []string{}, asked: []string{prunerRefuses}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var asked []string
			removed, skipped, err := testPruner(&asked, tt.reads...).Prune(t.Context(), prunerRepo)
			var refused *PruneRefusedError
			if errors.As(err, &refused) != tt.refused {
				t.Fatalf("err = %v, want refused %v", err, tt.refused)
			}
			if tt.refused && !strings.HasPrefix(err.Error(), PruneNothing) {
				t.Errorf("err = %q", err)
			}
			if !slices.Equal(removed, tt.removed) {
				t.Errorf("removed = %v, want %v", removed, tt.removed)
			}
			if !slices.Equal(asked, tt.asked) {
				t.Errorf("asked = %v, want %v", asked, tt.asked)
			}
			if !tt.refused && len(removed)+len(skipped) != 3 {
				t.Errorf("skipped = %v", skipped)
			}
		})
	}
}

func TestPrunerReportPrune(t *testing.T) {
	var asked []string
	var out bytes.Buffer
	if got := testPruner(&asked, readOK).ReportPrune(t.Context(), &out, prunerRepo); got != 1 {
		t.Errorf("removed count = %d", got)
	}
	for _, want := range []string{
		"app: removed " + prunerLanded,
		"app: kept " + prunerDirty + ": " + PruneSkipDirty,
		"app: kept " + prunerRefuses + ": boom",
	} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("output %q lacks %q", out.String(), want)
		}
	}

	out.Reset()
	p := testPruner(&asked, readOK)
	p.ListWorktrees = func(context.Context, string) ([]git.WorktreeInfo, error) { return nil, errPrunerBoom }
	if got := p.ReportPrune(t.Context(), &out, prunerRepo); got != 0 || !strings.Contains(out.String(), "app: boom") {
		t.Errorf("count %d, output %q", got, out.String())
	}
}

func TestProtectedDirs(t *testing.T) {
	got, err := ProtectedDirs([]string{"/a", "/b"}, "/a", func(path string) ([]string, error) {
		return []string{path + "-tree"}, nil
	})
	if want := []string{"/b", "/b-tree"}; err != nil || !slices.Equal(got, want) {
		t.Errorf("got %v, %v, want %v", got, err, want)
	}
	_, err = ProtectedDirs([]string{"/a", "/b"}, "/a", func(string) ([]string, error) { return nil, errPrunerBoom })
	if !errors.Is(err, errPrunerBoom) || !strings.Contains(err.Error(), "/b") {
		t.Errorf("error %v, want one that names the repository", err)
	}
}

// TestPruneNeedsAllProtectedDirs has another repository whose worktrees are not
// known: one of them may be inside what would be removed.
func TestPruneNeedsAllProtectedDirs(t *testing.T) {
	var asked []string
	p := testPruner(&asked, readOK)
	p.Protected = func(string) ([]string, error) { return nil, errPrunerBoom }

	_, _, err := p.Prune(t.Context(), prunerRepo)
	var refused *PruneRefusedError
	if !errors.As(err, &refused) || len(asked) != 0 {
		t.Errorf("Prune() = %v after removing %v, want a refusal", err, asked)
	}

	worktrees, _ := p.ListWorktrees(t.Context(), prunerRepo)
	decision := p.Preview(prunerRepo, worktrees, Snapshot{}, nil)[prunerLanded]
	if decision.WouldRemove || !strings.Contains(decision.KeptReason, errPrunerBoom.Error()) {
		t.Errorf("Preview() = %+v, want it kept", decision)
	}
}

// Preview gives the decisions of the prune itself, for the same worktrees and
// sessions.
func TestPrunerPreview(t *testing.T) {
	const (
		busy    = "a live agent session is in it"
		refused = PruneNothing
	)
	dirty := Cleanup{KeptReason: PruneSkipDirty}
	removable := Cleanup{WouldRemove: true}

	tests := []struct {
		name            string
		read            func() (Snapshot, error)
		landed, refuses Cleanup
	}{
		{"all sessions known", readOK, removable, removable},
		{"a session is in one", readBusy, Cleanup{KeptReason: busy}, removable},
		{"a registry file was skipped", readSkipped,
			Cleanup{KeptReason: refused + "1 session registry file(s) in " + UnknownRegistryDir}, Cleanup{}},
		{"the sessions cannot be read", readFails,
			Cleanup{KeptReason: refused + PruneSessionsUnknown + errPrunerBoom.Error()}, Cleanup{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var removals []string
			pruner := testPruner(&removals, tt.read)
			worktrees, err := pruner.ListWorktrees(t.Context(), prunerRepo)
			if err != nil {
				t.Fatal(err)
			}
			snap, err := tt.read()

			got := pruner.Preview(prunerRepo, worktrees, snap, err)

			if _, main := got[prunerRepo]; main || len(got) != len(worktrees)-1 {
				t.Errorf("decisions = %+v, want one per linked worktree", got)
			}
			assertDecision(t, got[prunerLanded], tt.landed)
			assertDecision(t, got[prunerDirty], dirty)
			if tt.refuses == removable && got[prunerRefuses] != removable {
				t.Errorf("refusing worktree = %+v, git's refusal cannot be foreseen", got[prunerRefuses])
			}
			if len(removals) != 0 {
				t.Errorf("a preview removed %v", removals)
			}
		})
	}
}

// assertDecision compares a decision, taking the wanted reason as a prefix.
func assertDecision(t *testing.T, got, want Cleanup) {
	t.Helper()
	if got.WouldRemove != want.WouldRemove || !strings.HasPrefix(got.KeptReason, want.KeptReason) ||
		(want.KeptReason == "" && got.KeptReason != "") {
		t.Errorf("decision = %+v, want %+v", got, want)
	}
}

func TestListOnce(t *testing.T) {
	asked := map[string]int{}
	list := ListOnce(func(path string) ([]string, error) {
		asked[path]++
		if path == "/silent" {
			return nil, errPrunerBoom
		}
		return []string{path + "-tree"}, nil
	})
	tests := []struct {
		path    string
		want    []string
		wantErr error
	}{
		{path: "/a", want: []string{"/a-tree"}},
		{path: "/b", want: []string{"/b-tree"}},
		{path: "/silent", wantErr: errPrunerBoom},
	}
	for range 2 {
		for _, tt := range tests {
			got, err := list(tt.path)
			if !slices.Equal(got, tt.want) || !errors.Is(err, tt.wantErr) {
				t.Errorf("list(%q) = %v, %v", tt.path, got, err)
			}
		}
	}
	for _, tt := range tests {
		if asked[tt.path] != 1 {
			t.Errorf("%s was asked %d times, want once", tt.path, asked[tt.path])
		}
	}
}

func TestPrunerHoldsEachRemoval(t *testing.T) {
	tests := []struct {
		name string
		// refuse is the worktree that cannot be held.
		refuse string
		// busyOnHold has a session start while the hold is waited for.
		busyOnHold bool
		asked      []string
		reason     string
	}{
		{name: "held while it is removed", asked: []string{prunerLanded, prunerRefuses}},
		{name: "cannot be held", refuse: prunerLanded, asked: []string{prunerRefuses}, reason: errPrunerBoom.Error()},
		{name: "a session starts during the wait", busyOnHold: true, asked: []string{prunerRefuses}, reason: PruneSkipSession},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var asked, held []string
			waited := false
			p := testPruner(&asked, func() (Snapshot, error) {
				if tt.busyOnHold && waited {
					return readBusy()
				}
				return readOK()
			})
			remove := p.RemoveWorktree
			p.RemoveWorktree = func(ctx context.Context, repoPath, path string) error {
				if !slices.Equal(held, []string{path}) {
					t.Errorf("held %v during the removal of %s", held, path)
				}
				return remove(ctx, repoPath, path)
			}
			p.Hold = func(repoPath, path string) (func(), error) {
				if repoPath != prunerRepo {
					t.Errorf("repository = %s", repoPath)
				}
				if path == tt.refuse {
					return nil, errPrunerBoom
				}
				waited = true
				held = append(held, path)
				return func() { held = slices.DeleteFunc(held, func(h string) bool { return h == path }) }, nil
			}

			_, skipped, err := p.Prune(t.Context(), prunerRepo)

			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(asked, tt.asked) {
				t.Errorf("asked = %v, want %v", asked, tt.asked)
			}
			if len(held) != 0 {
				t.Errorf("still held: %v", held)
			}
			if tt.reason != "" && !slices.Contains(skipped, PruneSkip{Path: prunerLanded, Reason: tt.reason}) {
				t.Errorf("skipped = %v, want %s for %q", skipped, prunerLanded, tt.reason)
			}
		})
	}
}

func TestPrunerLooksAgainBeforeARemoval(t *testing.T) {
	tests := []struct {
		name string
		// again is what the listing before the removal answers.
		again  []git.WorktreeInfo
		err    error
		reason string
	}{
		{name: "the listing fails", err: errPrunerBoom, reason: PruneKeptBecause + errPrunerBoom.Error()},
		{name: "the worktree is gone", again: []git.WorktreeInfo{{Path: prunerRepo, IsMain: true}}, reason: pruneSkipUnlisted},
		{
			name:   "it has changes by now",
			again:  []git.WorktreeInfo{{Path: prunerRepo, IsMain: true}, {Path: prunerLanded, Merged: true, UncommittedChanges: 1}},
			reason: PruneSkipDirty,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var asked []string
			p := testPruner(&asked, readOK)
			list := p.ListWorktrees
			listings := 0
			p.ListWorktrees = func(ctx context.Context, repoPath string) ([]git.WorktreeInfo, error) {
				if listings++; listings == 1 {
					return list(ctx, repoPath)
				}
				return tt.again, tt.err
			}

			removed, skipped, err := p.Prune(t.Context(), prunerRepo)
			if err != nil {
				t.Fatal(err)
			}
			if len(removed) != 0 || len(asked) != 0 {
				t.Errorf("removed %v, git asked for %v", removed, asked)
			}
			if !slices.Contains(skipped, PruneSkip{Path: prunerLanded, Reason: tt.reason}) {
				t.Errorf("skipped = %v, want %s for %q", skipped, prunerLanded, tt.reason)
			}
		})
	}
}

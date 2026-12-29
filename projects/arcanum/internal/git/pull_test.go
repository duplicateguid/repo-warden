package git

import (
	"strings"
	"testing"
)

// newPullEnv is a shared environment with main checked out and a commit on the
// remote's main that mine does not have.
func newPullEnv(t *testing.T) *sharedBranchEnv {
	t.Helper()
	e := newSharedBranchEnv(t)
	gitRun(t, e.mine, "checkout", "main")
	e.advanceMain()
	return e
}

// parents counts the parents of HEAD, which is two for a merge.
func (e *sharedBranchEnv) parents() int {
	e.t.Helper()
	return len(strings.Fields(gitRun(e.t, e.mine, "log", "-1", "--format=%P")))
}

// TestPullFollowsTheSettings compares what Pull leaves with what `git pull`
// leaves in a copy of the same repository.
func TestPullFollowsTheSettings(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		config   []string
		diverged bool
		wantErr  bool
		parents  int
	}{
		{name: "fast-forward", parents: 1},
		{name: "fast-forward with a rebase set", config: []string{"pull.rebase=true"}, parents: 1},
		{name: "fast-forward turned off", config: []string{"pull.ff=false"}, parents: 2},
		{name: "fast-forward turned off for merges", config: []string{"merge.ff=no"}, parents: 2},
		{name: "diverged with nothing set", diverged: true, wantErr: true, parents: 1},
		{name: "diverged, merge", config: []string{"pull.rebase=false"}, diverged: true, parents: 2},
		{name: "diverged, rebase", config: []string{"pull.rebase=true"}, diverged: true, parents: 1},
		{name: "diverged, rebase keeping merges", config: []string{"pull.rebase=merges"}, diverged: true, parents: 1},
		{name: "diverged, rebase for the branch", config: []string{"pull.rebase=false", "branch.main.rebase=true"}, diverged: true, parents: 1},
		{name: "diverged, fast-forward only", config: []string{"pull.ff=only", "pull.rebase=true"}, diverged: true, wantErr: true, parents: 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var trees [2]string
			for i, pull := range []func(e *sharedBranchEnv) error{
				func(e *sharedBranchEnv) error { return Pull(e.t.Context(), e.mine) },
				func(e *sharedBranchEnv) error { _, err := run(e.t.Context(), e.mine, "pull"); return err },
			} {
				e := newPullEnv(t)
				if tt.diverged {
					writeAndCommit(t, e.mine, fileMine, "mine\n", "own change")
				}
				for _, setting := range tt.config {
					key, value, _ := strings.Cut(setting, "=")
					gitRun(t, e.mine, "config", key, value)
				}
				if err := pull(e); (err != nil) != tt.wantErr {
					t.Fatalf("pull %d: error = %v, want one = %v", i, err, tt.wantErr)
				}
				if got := e.parents(); got != tt.parents {
					t.Errorf("pull %d: HEAD has %d parents, want %d", i, got, tt.parents)
				}
				trees[i] = gitRun(t, e.mine, "rev-parse", "HEAD^{tree}")
			}
			if trees[0] != trees[1] {
				t.Errorf("tree %s, but git pull gives %s", trees[0], trees[1])
			}
		})
	}
}

// TestPullAfterTheUpstreamWasRewritten checks that a rebase does not bring back
// a commit that was dropped upstream, for which git needs the fork point.
func TestPullAfterTheUpstreamWasRewritten(t *testing.T) {
	t.Parallel()
	e := newPullEnv(t)
	gitRun(t, e.mine, "config", "pull.rebase", "true")
	if err := Pull(t.Context(), e.mine); err != nil {
		t.Fatal(err)
	}
	writeAndCommit(t, e.mine, fileMine, "mine\n", "own change")
	gitRun(t, e.theirs, "checkout", "main")
	gitRun(t, e.theirs, "reset", "--hard", "HEAD~1")
	writeAndCommit(t, e.theirs, fileTheirs, "theirs\n", "instead")
	gitRun(t, e.theirs, "push", "--force", "origin", "main")

	if err := Pull(t.Context(), e.mine); err != nil {
		t.Fatal(err)
	}
	if e.mineHas(fileMain) || !e.mineHas(fileMine) || !e.mineHas(fileTheirs) {
		t.Errorf("files after the pull: %s", gitRun(t, e.mine, "ls-files"))
	}
}

func TestPullConflictIsLeftToTheUser(t *testing.T) {
	t.Parallel()
	e := newPullEnv(t)
	gitRun(t, e.mine, "config", "pull.rebase", "true")
	writeAndCommit(t, e.mine, fileMain, "mine\n", "conflicting change")
	if err := Pull(t.Context(), e.mine); err == nil || !strings.Contains(err.Error(), "CONFLICT") {
		t.Errorf("Pull() = %v, want git's report of the conflict", err)
	}
	if !IsRebaseInProgress(t.Context(), e.mine) {
		t.Error("the rebase was undone")
	}
}

func TestPullWithoutAnUpstream(t *testing.T) {
	t.Parallel()
	e := newPullEnv(t)
	gitRun(t, e.mine, "checkout", "-b", "local")
	if err := Pull(t.Context(), e.mine); err == nil || !strings.Contains(err.Error(), "no upstream") {
		t.Errorf("Pull() = %v, want git's reason", err)
	}
}

// TestPullStopsAtAnUnansweredQuestion has each command of a pull stopped in
// turn: none may be taken for "not set" or "cannot fast-forward".
func TestPullStopsAtAnUnansweredQuestion(t *testing.T) {
	const (
		upstream = "refs/remotes/origin/main"
		pullFF   = testRepo + " pull --ff-only --no-recurse-submodules . " + upstream
	)
	base := map[string]resp{
		testRepo + " fetch --all --prune":                        {},
		testRepo + " rev-parse --symbolic-full-name @{upstream}": {output: upstream},
		testRepo + " config --get pull.ff":                       {err: errTest},
		testRepo + " config --get merge.ff":                      {output: "true"},
		pullFF:                                                   {err: errTest},
		testRepo + " rev-parse --abbrev-ref HEAD":                {output: "main"},
		testRepo + " config --get branch.main.rebase":            {output: ""},
		testRepo + " rebase":                                     {},
	}
	useMock(t, newMock(base))
	if err := Pull(t.Context(), testRepo); err != nil {
		t.Fatalf("Pull() = %v", err)
	}
	for command := range base {
		m := newMock(base)
		m.responses[command] = resp{err: errStopped}
		useMock(t, m)
		if err := Pull(t.Context(), testRepo); !strings.Contains(errorText(err), errStopped.Error()) {
			t.Errorf("%s stopped: Pull() = %v", command, err)
		}
	}
}

func errorText(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

package git

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
)

const (
	envFile = ".env"
	envMine = "mine\n"
	// upstreamContent is what the upstream puts in shared.txt.
	upstreamContent = "theirs\n"
	pullMerge       = "pull.rebase=false"
	pullOnto        = "pull.rebase=true"
)

func (e *sharedBranchEnv) configure(settings ...string) {
	e.t.Helper()
	for _, setting := range settings {
		key, value, _ := strings.Cut(setting, "=")
		gitRun(e.t, e.mine, "config", key, value)
	}
}

// newPullKeepsEnv is main behind its upstream, which adds .env and changes
// shared.txt, and leaves theirs.txt alone. With diverged, main has a commit of
// its own, of mine.txt.
func newPullKeepsEnv(t *testing.T, diverged bool) *sharedBranchEnv {
	t.Helper()
	e := newSharedBranchEnv(t)
	e.toMain()
	gitRun(t, e.theirs, "checkout", "-q", "main")
	writeAndCommit(t, e.theirs, fileTheirs, "kept\n", "add one that stays")
	gitRun(t, e.theirs, "push", "-q", "origin", "main")
	gitRun(t, e.mine, "pull", "-q", "--ff-only")
	writeAndCommit(t, e.theirs, envFile, "theirs\n", "add env")
	writeAndCommit(t, e.theirs, fileShared, upstreamContent, "change shared")
	gitRun(t, e.theirs, "push", "-q", "origin", "main")
	if diverged {
		writeAndCommit(t, e.mine, fileMine, envMine, "own change")
	}
	return e
}

func (e *sharedBranchEnv) ignoreEnv() {
	e.t.Helper()
	e.write(".git/info/exclude", envFile+"\n")
	e.write(envFile, envMine)
}

// assertPullRefused pulls and checks that the error names the file and that
// nothing has moved or changed.
func (e *sharedBranchEnv) assertPullRefused(reason SyncBlockReason, file string) {
	e.t.Helper()
	before := e.snapshot()
	err := Pull(e.t.Context(), e.mine)
	var stopped *BlockedError
	if !errors.As(err, &stopped) || stopped.Block.Reason != reason || !slices.Contains(stopped.Block.Files, file) {
		e.t.Fatalf("Pull() = %v, want %s for %s", err, reason, file)
	}
	if !strings.Contains(err.Error(), file) || strings.Contains(err.Error(), "sync again") {
		e.t.Errorf("error = %q", err)
	}
	if after := e.snapshot(); after != before {
		e.t.Errorf("the repository changed:\n%s\nwas:\n%s", after, before)
	}
}

func TestPullDivergedKeepsWhatIsNotCommitted(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		setUp  func(e *sharedBranchEnv)
		reason SyncBlockReason
		file   string
	}{
		{"uncommitted changes", func(e *sharedBranchEnv) { e.write(fileMine, "edited\n") }, SyncBlockUncommitted, fileMine},
		{"an assume-unchanged file", func(e *sharedBranchEnv) {
			gitRun(e.t, e.mine, "update-index", "--assume-unchanged", fileShared)
			e.write(fileShared, "hidden\n")
		}, SyncBlockHidden, fileShared},
		{"an ignored file in the way", func(e *sharedBranchEnv) { e.ignoreEnv() }, SyncBlockInTheWay, envFile},
	}
	for _, tt := range tests {
		for _, setting := range []string{pullOnto, pullMerge} {
			t.Run(tt.name+", "+setting, func(t *testing.T) {
				t.Parallel()
				e := newPullKeepsEnv(t, true)
				// Git would stash by itself, and reset the working tree.
				e.configure(setting, "rebase.autoStash=true", "merge.autoStash=true")
				tt.setUp(e)
				e.assertPullRefused(tt.reason, tt.file)
			})
		}
	}
}

func TestPullFastForwardKeepsWhatIsNotCommitted(t *testing.T) {
	t.Parallel()
	for _, setting := range []string{"pull.ff=true", pullOnto, pullMerge} {
		t.Run("ignored file, "+setting, func(t *testing.T) {
			t.Parallel()
			e := newPullKeepsEnv(t, false)
			e.configure(setting)
			e.ignoreEnv()
			e.assertPullRefused(SyncBlockInTheWay, envFile)
		})
	}
}

func TestPullWithFastForwardOffRequiresACleanTree(t *testing.T) {
	t.Parallel()
	e := newPullKeepsEnv(t, false)
	e.configure("pull.ff=false", pullMerge)
	e.ignoreEnv()
	e.assertPullRefused(SyncBlockInTheWay, envFile)
}

// TestPullBringsTheUpdateIn has settings and files with which the pull succeeds
// and has to keep both the update and the user's work.
func TestPullBringsTheUpdateIn(t *testing.T) {
	t.Parallel()
	const ours = "branch.main.mergeOptions=-s ours"
	tests := []struct {
		name     string
		diverged bool
		config   []string
		edit     bool
	}{
		{name: "merge options ours", config: []string{ours}},
		{name: "twohead ours", config: []string{"pull.twohead=ours"}},
		{name: "diverged merge with merge options ours", diverged: true, config: []string{ours, pullMerge}},
		{name: "diverged merge with twohead ours", diverged: true, config: []string{"pull.twohead=ours", pullMerge}},
		{name: "diverged rebase with twohead ours", diverged: true, config: []string{"pull.twohead=ours", pullOnto}},
		{name: "uncommitted changes that do not overlap", edit: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := newPullKeepsEnv(t, tt.diverged)
			e.configure(tt.config...)
			if tt.edit {
				e.write(fileTheirs, "edited\n")
			}
			if err := Pull(t.Context(), e.mine); err != nil {
				t.Fatal(err)
			}
			if got := e.read(fileShared); got != upstreamContent {
				t.Errorf("%s = %q, the update is not in", fileShared, got)
			}
			if tt.diverged && e.read(fileMine) != envMine {
				t.Error("the own commit is gone")
			}
			if tt.edit && e.read(fileTheirs) != "edited\n" {
				t.Error("the edit is gone")
			}
		})
	}
}

// A branch with nothing to bring in is left alone. A rebase would still drop a
// commit that the upstream removed, and flatten a merge.
func TestPullWithNothingToBringInLeavesTheBranch(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		setUp func(e *sharedBranchEnv)
		edit  bool
	}{
		{name: "a commit removed from the remote", setUp: func(e *sharedBranchEnv) {
			e.advanceMain()
			gitRun(e.t, e.mine, "pull", "-q", "--ff-only")
			writeAndCommit(e.t, e.mine, fileMine, envMine, "own change")
			gitRun(e.t, e.theirs, "checkout", "-q", "main")
			gitRun(e.t, e.theirs, "reset", "-q", "--hard", "HEAD~1")
			gitRun(e.t, e.theirs, "push", "-q", "--force", "origin", "main")
		}},
		{name: "a merge commit that adds a file", setUp: func(e *sharedBranchEnv) {
			gitRun(e.t, e.mine, "checkout", "-q", "-b", "side")
			writeAndCommit(e.t, e.mine, fileTheirs, "side\n", "side")
			e.toMain()
			gitRun(e.t, e.mine, "merge", "-q", "--no-ff", "--no-commit", "side")
			e.write(fileMine, envMine)
			gitRun(e.t, e.mine, "add", fileMine)
			gitRun(e.t, e.mine, "commit", "-q", "-m", "merge side")
		}},
		{name: "uncommitted changes", edit: true, setUp: func(e *sharedBranchEnv) {
			writeAndCommit(e.t, e.mine, fileMine, envMine, "own change")
		}},
	}
	for _, tt := range tests {
		for _, setting := range []string{pullOnto, pullMerge} {
			t.Run(tt.name+", "+setting, func(t *testing.T) {
				t.Parallel()
				e := newSharedBranchEnv(t)
				e.toMain()
				tt.setUp(e)
				e.configure(setting)
				if tt.edit {
					e.write(fileMine, "edited\n")
				}
				before := e.snapshot()
				if err := Pull(t.Context(), e.mine); err != nil {
					t.Fatal(err)
				}
				if after := e.snapshot(); after != before {
					t.Errorf("the repository changed:\n%s\nwas:\n%s", after, before)
				}
			})
		}
	}
}

// Git refuses these whatever the tree is like, so the error does not ask to
// commit first.
func TestPullThatGitRefusesAsksForNoCommit(t *testing.T) {
	t.Parallel()
	for name, config := range map[string][]string{
		"no strategy":              nil,
		"fast-forward only":        {"pull.ff=only", pullOnto},
		"merges fast-forward only": {"merge.ff=only", pullMerge},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			e := newPullKeepsEnv(t, true)
			e.configure(config...)
			e.write(fileMine, "edited\n")
			before := e.snapshot()
			err := Pull(t.Context(), e.mine)
			if !strings.Contains(errorText(err), "diverged") || strings.Contains(errorText(err), "Commit") {
				t.Errorf("Pull() = %v", err)
			}
			if e.snapshot() != before {
				t.Error("the repository changed")
			}
		})
	}
}

// A tag with the name of the branch has git call the branch heads/main, which
// is not the name that its settings are under.
func TestPullWithATagNamedLikeTheBranch(t *testing.T) {
	t.Parallel()
	for _, diverged := range []bool{false, true} {
		t.Run(fmt.Sprintf("diverged %v", diverged), func(t *testing.T) {
			t.Parallel()
			e := newPullKeepsEnv(t, diverged)
			gitRun(t, e.mine, "tag", "main")
			e.configure("branch.main.mergeOptions=-s ours", pullMerge)
			if err := Pull(t.Context(), e.mine); err != nil {
				t.Fatal(err)
			}
			if got := e.read(fileShared); got != upstreamContent {
				t.Errorf("%s = %q, the update is not in", fileShared, got)
			}
		})
	}
}

// A pull that git stops part-way says which files it left.
func TestPullStoppedPartWay(t *testing.T) {
	t.Parallel()
	for _, setting := range []string{pullOnto, pullMerge, "pull.ff=true"} {
		t.Run(setting, func(t *testing.T) {
			t.Parallel()
			e := newSharedBranchEnv(t)
			e.toMain()
			e.updateOfThree()
			e.configure(setting)
			if setting != "pull.ff=true" {
				writeAndCommit(t, e.mine, fileMine, envMine, "own change")
			}
			unlock := e.lockDir()
			defer unlock()
			err := Pull(t.Context(), e.mine)
			var stopped *BlockedError
			if !errors.As(err, &stopped) || stopped.Block.Reason != SyncBlockPartial {
				t.Fatalf("Pull() = %v, want a partial update", err)
			}
		})
	}
}

// stopAt answers as git does, except for the one command that it is to stop.
type stopAt struct {
	next  Runner
	stop  string
	calls []string
}

func (s *stopAt) Run(ctx context.Context, repoPath string, args ...string) (string, error) {
	command := strings.Join(args, " ")
	s.calls = append(s.calls, command)
	if command == s.stop {
		return "", errStopped
	}
	return s.next.Run(ctx, repoPath, args...)
}

// TestPullStopsAtAnUnansweredQuestion has each command of a pull stopped in
// turn: none may be taken for "not set" or for "nothing there".
func TestPullStopsAtAnUnansweredQuestion(t *testing.T) {
	for _, tt := range []struct {
		name     string
		diverged bool
		config   []string
	}{
		{name: "fast-forward"},
		{name: "rebase", diverged: true, config: []string{pullOnto}},
		{name: "merge", diverged: true, config: []string{pullMerge}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			pull := func(stop string) (*stopAt, error) {
				e := newPullKeepsEnv(t, tt.diverged)
				e.configure(tt.config...)
				s := &stopAt{next: execRunner{}, stop: stop}
				SetRunner(s)
				defer SetRunner(nil)
				return s, Pull(t.Context(), e.mine)
			}
			all, err := pull("")
			if err != nil {
				t.Fatal(err)
			}
			for _, command := range all.calls {
				// The upstream is named by its commit nowhere, so the commands
				// are the same in each new repository.
				if strings.HasPrefix(command, "submodule") || strings.HasSuffix(command, "submodule.recurse") {
					continue
				}
				if _, err := pull(command); !strings.Contains(errorText(err), errStopped.Error()) {
					t.Errorf("%s stopped: Pull() = %v", command, err)
				}
			}
		})
	}
}

// cutOff runs the rebase of a pull and then reports it as stopped, and fails the
// abort when noAbort is set.
type cutOff struct{ noAbort bool }

func (c cutOff) Run(ctx context.Context, repoPath string, args ...string) (string, error) {
	if c.noAbort && slices.Equal(args, []string{gitSubcmdRebase, flagAbort}) {
		return "", errTest
	}
	out, err := execRunner{}.Run(ctx, repoPath, args...)
	if err != nil && slices.Contains(args, flagStrategyORT) {
		return out, errStopped
	}
	return out, err
}

// A rebase that was stopped has nothing to resolve, so it is aborted.
func TestPullAbortsAStoppedRebase(t *testing.T) {
	for _, tt := range []struct {
		name       string
		noAbort    bool
		says       string
		inProgress bool
	}{
		{name: "aborted", says: errStopped.Error()},
		{name: "abort fails", noAbort: true, says: "git rebase --abort", inProgress: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			e := newPullKeepsEnv(t, false)
			writeAndCommit(t, e.mine, fileShared, envMine, "conflicting change")
			e.configure(pullOnto)
			SetRunner(cutOff{noAbort: tt.noAbort})
			defer SetRunner(nil)
			err := Pull(t.Context(), e.mine)
			if !strings.Contains(errorText(err), tt.says) {
				t.Errorf("Pull() = %v, want %q", err, tt.says)
			}
			if got := IsRebaseInProgress(t.Context(), e.mine); got != tt.inProgress {
				t.Errorf("rebase in progress = %v", got)
			}
		})
	}
}

// A merge that stops on a conflict is left for the user to resolve.
func TestPullLeavesAMergeConflict(t *testing.T) {
	t.Parallel()
	e := newPullKeepsEnv(t, false)
	writeAndCommit(t, e.mine, fileShared, envMine, "conflicting change")
	e.configure(pullMerge)
	if err := Pull(t.Context(), e.mine); !strings.Contains(errorText(err), "CONFLICT") {
		t.Errorf("Pull() = %v, want git's report of the conflict", err)
	}
	if !strings.Contains(gitRun(t, e.mine, "status", "--porcelain"), "UU "+fileShared) {
		t.Error("the merge was undone")
	}
}

// A branch with = in its name has merge options that cannot be turned off.
func TestPullWithMergeOptionsThatStay(t *testing.T) {
	t.Parallel()
	e := newPullKeepsEnv(t, true)
	gitRun(t, e.mine, "branch", "-m", "a=b")
	e.configure(pullMerge)
	gitRun(t, e.mine, "config", "branch.a=b.mergeOptions", "-s ours")
	if err := Pull(t.Context(), e.mine); !strings.Contains(errorText(err), "to go on") {
		t.Errorf("Pull() = %v", err)
	}
}

package git

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"udit.ca/arcanum/internal/boundedexec"
)

const (
	fileWIP    = "wip.txt"
	contentWIP = "not committed\n"
	// cancelBudget is far below any deadline, so what takes longer did not
	// notice that its context ended.
	cancelBudget = 20 * time.Second
)

// cancelingRunner runs git and ends the context once count commands have run.
type cancelingRunner struct {
	Runner
	count  int
	cancel context.CancelFunc
}

func (r *cancelingRunner) Run(ctx context.Context, repoPath string, args ...string) (string, error) {
	out, err := r.Runner.Run(ctx, repoPath, args...)
	r.count--
	if r.count == 0 {
		r.cancel()
	}
	return out, err
}

// addWIP leaves a change in the working tree that is not committed.
func (e *sharedBranchEnv) addWIP() {
	e.t.Helper()
	if err := os.WriteFile(filepath.Join(e.mine, fileWIP), []byte(contentWIP), 0o644); err != nil {
		e.t.Fatal(err)
	}
}

// assertNothingStranded checks what a sync owes the repository however it ends.
func (e *sharedBranchEnv) assertNothingStranded() {
	e.t.Helper()
	if got, err := os.ReadFile(filepath.Join(e.mine, fileWIP)); err != nil || string(got) != contentWIP {
		e.t.Errorf("uncommitted file = %q, %v", got, err)
	}
	e.assertNoStash()
	if status := gitRun(e.t, e.mine, "status", "--porcelain"); status != "?? "+fileWIP {
		e.t.Errorf("status = %q, want only the uncommitted file", status)
	}
	if busy, err := operationInProgress(e.t.Context(), e.mine); busy || err != nil {
		e.t.Errorf("operationInProgress = %v, %v", busy, err)
	}
	if _, err := os.Stat(filepath.Join(e.mine, ".git", "index.lock")); err == nil {
		e.t.Error("index.lock left behind")
	}
}

// TestSyncRepo_CanceledAfterEachCommand ends the context after the first
// command, then after the second, and so on until the sync completes, and syncs
// again each time.
func TestSyncRepo_CanceledAfterEachCommand(t *testing.T) {
	t.Parallel()
	scenarios := []struct {
		name  string
		setup func(e *sharedBranchEnv)
		want  string
		// wantNext is what else the sync after a canceled one may report.
		wantNext string
	}{
		{
			name: "task branch",
			setup: func(e *sharedBranchEnv) {
				writeAndCommit(e.t, e.mine, fileMine, "mine\n", "own change")
				e.advanceMain()
			},
			want: SyncStatusSynced,
		},
		{
			// Once their commits were rebased onto, they are in the reflog of
			// HEAD, which is how a sync tells a local rewrite. The next one then
			// leaves the branch alone, as it does after a failed push.
			name:     "task branch with a collaborator's commits",
			wantNext: SyncStatusSkipped,
			setup: func(e *sharedBranchEnv) {
				writeAndCommit(e.t, e.mine, fileMine, "mine\n", "own change")
				writeAndCommit(e.t, e.theirs, fileTheirs, "theirs\n", "their change")
				gitRun(e.t, e.theirs, "push", "origin", sharedBranch)
				e.advanceMain()
			},
			want: SyncStatusSynced,
		},
		{
			name: "merged branch",
			setup: func(e *sharedBranchEnv) {
				e.advanceMain()
				e.deleteSharedBranchOnRemote()
			},
			want: SyncStatusCleaned,
			// The default branch, which is up to date by then, may have been
			// checked out already.
			wantNext: SyncStatusUnchanged,
		},
		{
			name: "default branch",
			setup: func(e *sharedBranchEnv) {
				e.advanceMain()
				gitRun(e.t, e.mine, "checkout", "main")
			},
			want: SyncStatusSynced,
		},
	}
	for _, sc := range scenarios {
		t.Run(sc.name, func(t *testing.T) {
			t.Parallel()
			for n, finished := 1, false; !finished; n++ {
				e := newSharedBranchEnv(t)
				sc.setup(e)
				e.addWIP()
				before := e.head()

				ctx, cancel := context.WithCancel(t.Context())
				r := &cancelingRunner{Runner: execRunner{}, count: n, cancel: cancel}
				unroute := routeRunner(t, r)
				res, err := SyncRepo(ctx, e.mine)
				cancel()
				unroute()
				finished = r.count > 0

				e.assertNothingStranded()
				if err != nil {
					if !errors.Is(err, context.Canceled) {
						t.Fatalf("after %d commands: error = %v, want canceled", n, err)
					}
					e.assertResumable(before, sc.want, sc.wantNext)
				} else if res.Status != sc.want {
					t.Fatalf("after %d commands: %q (%s), want %q", n, res.Status, res.Detail, sc.want)
				}
				if t.Failed() {
					t.Fatalf("stopped after %d commands", n)
				}
			}
		})
	}
}

// assertResumable checks that a canceled sync left the repository so that the
// next one goes ahead. before is where HEAD was.
func (e *sharedBranchEnv) assertResumable(before string, want ...string) {
	e.t.Helper()
	if e.mineCurrentBranch() == sharedBranch && e.head() != before {
		e.t.Errorf("HEAD = %s, want it back at %s", e.head(), before)
	}
	res, err := SyncRepo(e.t.Context(), e.mine)
	if err != nil {
		e.t.Fatalf("the next sync: %v", err)
	}
	if !slices.Contains(want, res.Status) {
		e.t.Errorf("the next sync = %q (%s), want one of %q", res.Status, res.Detail, want)
	}
}

// useHangingRemote points origin at a host whose ssh never answers and leaves a
// child on git's output, and returns the file that says a fetch has started.
func (e *sharedBranchEnv) useHangingRemote() (started string) {
	e.t.Helper()
	dir := e.t.TempDir()
	started = filepath.Join(dir, "started")
	ssh := filepath.Join(dir, "ssh")
	script := "#!/bin/sh\n: > '" + started + "'\nsleep 60 &\nsleep 60\n"
	if err := os.WriteFile(ssh, []byte(script), 0o755); err != nil { //nolint:gosec // it has to be executable
		e.t.Fatal(err)
	}
	e.t.Setenv("GIT_SSH_COMMAND", ssh)
	gitRun(e.t, e.mine, "remote", "set-url", "origin", "ssh://git@host.invalid/repo.git")
	return started
}

// TestSyncRepo_CancelStopsAHungFetch checks that a fetch which never returns
// does not hold the scheduler.
func TestSyncRepo_CancelStopsAHungFetch(t *testing.T) {
	for name, terminal := range map[string]bool{"service": false, "terminal": true} {
		t.Run(name, func(t *testing.T) {
			setHasTerminal(t, terminal)
			e := newSharedBranchEnv(t)
			e.addWIP()
			started := e.useHangingRemote()
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()

			done := make(chan error, 1)
			go func() {
				_, err := SyncRepo(ctx, e.mine)
				done <- err
			}()
			waitFor(t, started)
			cancel()
			select {
			case err := <-done:
				if !errors.Is(err, context.Canceled) {
					t.Errorf("error = %v, want canceled", err)
				}
			case <-time.After(cancelBudget):
				t.Fatal("the sync did not stop")
			}
			e.assertNothingStranded()
		})
	}
}

func waitFor(t *testing.T, path string) {
	t.Helper()
	for deadline := time.Now().Add(cancelBudget); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		if _, err := os.Stat(path); err == nil {
			return
		}
	}
	t.Fatalf("%s did not appear", filepath.Base(path))
}

// TestSyncRepo_UnansweredQuestions checks that a command that timed out is not
// read as a no. Taking the remote branch to be gone would delete the local one.
func TestSyncRepo_UnansweredQuestions(t *testing.T) {
	const (
		gitDirCmd = testRepo + " rev-parse --git-dir"
		pushedCmd = testRepo + " rev-parse --verify --quiet refs/remotes/origin/feature"
		countCmd  = testRepo + " rev-list --count refs/heads/feature --not abc123 refs/remotes/origin/main"
	)
	base := map[string]resp{
		gitDirCmd: {output: "/nonexistent"},
		pushedCmd: {output: "abc123"},
		countCmd:  {output: "0"},
		testRepo + " rev-list --left-right --count HEAD...@{upstream}":                             {output: "0\t1"},
		testRepo + " symbolic-ref refs/remotes/origin/HEAD":                                        {output: "refs/remotes/origin/main"},
		testRepo + " fetch --all --prune":                                                          {},
		testRepo + " config --get branch.feature.remote":                                           {output: "origin"},
		testRepo + " checkout --no-recurse-submodules --no-overwrite-ignore main":                  {},
		testRepo + " merge --ff-only --no-autostash --no-squash --no-overwrite-ignore @{upstream}": {},
	}
	tests := []struct {
		name    string
		command string
		branch  string
	}{
		{name: "whether a rebase is under way", command: gitDirCmd, branch: "feature"},
		{name: "whether the remote branch exists", command: testRepo + " rev-parse --verify refs/remotes/origin/feature", branch: "feature"},
		{name: "what origin had of the branch", command: pushedCmd, branch: "feature"},
		{name: "whether the merged branch has unpushed commits", command: countCmd, branch: "feature"},
		{name: "whether the merged branch was deleted", command: testRepo + " branch -D feature", branch: "feature"},
		{name: "whether the default branch moved", command: testRepo + " merge --ff-only --no-autostash --no-squash --no-overwrite-ignore @{upstream}", branch: "main"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := newMock(base)
			useMock(t, m)
			m.responses[testRepo+" branch --show-current"] = resp{output: tt.branch}
			m.responses[tt.command] = resp{err: errStopped}

			res, err := SyncRepo(t.Context(), testRepo)
			if !boundedexec.Interrupted(err) {
				t.Fatalf("SyncRepo() = %+v, %v, want the timeout", res, err)
			}
		})
	}
}

func TestRealignDefaultBranchTimeout(t *testing.T) {
	useMock(t, newMock(map[string]resp{testRepo + " rev-list --count refs/remotes/origin/main..refs/heads/main": {err: errStopped}}))
	if left, err := realignDefaultBranch(t.Context(), testRepo, "main"); !errors.Is(err, errStopped) {
		t.Errorf("realignDefaultBranch() = %q, %v, want the timeout and not a claim about commits", left, err)
	}
}

// TestReadsEndWithTheContext checks that a read made of several commands does
// not present the zero values of those that did not run as an answer.
func TestReadsEndWithTheContext(t *testing.T) {
	t.Parallel()
	e := newSharedBranchEnv(t)
	gitRun(t, e.mine, "worktree", "add", "-b", "extra", filepath.Join(t.TempDir(), "extra"))
	reads := map[string]func(ctx context.Context) error{
		"GetRepoInfo":   func(ctx context.Context) error { _, err := GetRepoInfo(ctx, e.mine); return err },
		"ListWorktrees": func(ctx context.Context) error { _, err := ListWorktrees(ctx, e.mine); return err },
	}
	for name, read := range reads {
		t.Run(name, func(t *testing.T) {
			for n, finished := 1, false; !finished; n++ {
				ctx, cancel := context.WithCancel(t.Context())
				r := &cancelingRunner{Runner: execRunner{}, count: n, cancel: cancel}
				routeRunner(t, r)
				err := read(ctx)
				cancel()
				finished = r.count > 0
				if finished != (err == nil) {
					t.Fatalf("after %d commands: error = %v", n, err)
				}
				if err != nil && !errors.Is(err, context.Canceled) {
					t.Fatalf("after %d commands: error = %v, want canceled", n, err)
				}
			}
		})
	}
}

// stoppedRunner has one command, the count-th, stopped at its deadline while
// the caller's context lives on.
type stoppedRunner struct {
	Runner
	count int
}

func (r *stoppedRunner) Run(ctx context.Context, repoPath string, args ...string) (string, error) {
	r.count--
	if r.count == 0 {
		return "", errStopped
	}
	return r.Runner.Run(ctx, repoPath, args...)
}

// TestReadsFailWhenACommandIsStopped is TestReadsEndWithTheContext for a single
// command that takes too long, such as the status of a worktree on a disk that
// does not answer. The worktree must not be reported as clean.
func TestReadsFailWhenACommandIsStopped(t *testing.T) {
	t.Parallel()
	e := newSharedBranchEnv(t)
	gitRun(t, e.mine, "worktree", "add", "-b", "extra", filepath.Join(t.TempDir(), "extra"))
	reads := map[string]func() error{
		"GetRepoInfo":   func() error { _, err := GetRepoInfo(t.Context(), e.mine); return err },
		"ListWorktrees": func() error { _, err := ListWorktrees(t.Context(), e.mine); return err },
	}
	for name, read := range reads {
		t.Run(name, func(t *testing.T) {
			for n, finished := 1, false; !finished; n++ {
				r := &stoppedRunner{Runner: execRunner{}, count: n}
				routeRunner(t, r)
				err := read()
				finished = r.count > 0
				if finished != (err == nil) || (err != nil && !errors.Is(err, errStopped)) {
					t.Fatalf("command %d stopped: error = %v", n, err)
				}
				if !finished && r.count != 0 {
					t.Fatalf("command %d stopped: %d more were started", n, -r.count)
				}
			}
		})
	}
}

// TestGetRepoInfoWhenTheVersionIsStopped checks that a version that could not be
// asked for does not read as a repository without one.
func TestGetRepoInfoWhenTheVersionIsStopped(t *testing.T) {
	e := newSharedBranchEnv(t)
	e.write(versionFileName, "not: a version\n")
	old := VersionResolverFunc
	t.Cleanup(func() { VersionResolverFunc = old })
	VersionResolverFunc = func(context.Context, string) (string, error) { return "", errStopped }
	if info, err := GetRepoInfo(t.Context(), e.mine); !errors.Is(err, errStopped) {
		t.Errorf("GetRepoInfo() = %+v, %v, want the timeout", info, err)
	}
}

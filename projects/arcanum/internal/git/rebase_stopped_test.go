package git

// KeptRebase.Stopped: whether the rebase is still there for a resolver.

import (
	"errors"
	"path/filepath"
	"testing"
)

// gitFails runs a git in mine that is to stop on a conflict.
func (e *sharedBranchEnv) gitFails(args ...string) {
	e.t.Helper()
	if out, err := e.resolverGit(&KeptRebase{}, args...); err == nil {
		e.t.Fatalf("git %v succeeded, want a conflict\n%s", args, out)
	}
}

func TestKeptRebase_Stopped(t *testing.T) {
	t.Parallel()
	abort := func(e *sharedBranchEnv, _ *KeptRebase) { gitRun(e.t, e.mine, gitSubcmdRebase, flagAbort) }
	tests := []struct {
		name string
		act  func(e *sharedBranchEnv, kept *KeptRebase)
		want bool
		err  error
	}{
		{name: "stopped", want: true},
		{name: "ended", act: func(e *sharedBranchEnv, kept *KeptRebase) { e.resolve(kept, fileMine, resolvedEdit) }},
		{name: "aborted", act: abort},
		{
			name: "aborted and merging", err: errOtherOperation,
			act: func(e *sharedBranchEnv, kept *KeptRebase) {
				abort(e, kept)
				e.gitFails("merge", kept.Onto)
			},
		},
		{
			name: "aborted and rebasing onto something else", err: errOtherRebase,
			act: func(e *sharedBranchEnv, kept *KeptRebase) {
				abort(e, kept)
				gitRun(e.t, e.mine, "switch", "--quiet", "--create", "other", kept.Onto)
				writeAndCommit(e.t, e.mine, fileMine, "other\n", "other")
				gitRun(e.t, e.mine, "switch", "--quiet", sharedBranch)
				e.gitFails(gitSubcmdRebase, "other")
			},
		},
		{
			name: "a merge while it is stopped", err: errOtherOperation,
			act: func(e *sharedBranchEnv, kept *KeptRebase) {
				e.write(filepath.Join(".git", "MERGE_HEAD"), kept.OrigHead+"\n")
			},
		},
		{
			name: "the cherry-pick head of the rebase itself", want: true,
			act: func(e *sharedBranchEnv, kept *KeptRebase) {
				e.write(filepath.Join(".git", cherryPickHead), gitRun(e.t, e.mine, "rev-parse", rebaseHead)+"\n")
			},
		},
		{
			name: "a cherry-pick while it is stopped", err: errOtherOperation,
			act: func(e *sharedBranchEnv, kept *KeptRebase) {
				e.write(filepath.Join(".git", cherryPickHead), kept.Onto+"\n")
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := newConflictEnv(t, true)
			kept := e.keep()
			if tt.act != nil {
				tt.act(e, kept)
			}

			got, err := kept.Stopped(t.Context())

			if got != tt.want || !errors.Is(err, tt.err) {
				t.Errorf("Stopped() = %v, %v, want %v, %v", got, err, tt.want, tt.err)
			}
		})
	}
}

func TestKeptRebase_StoppedCannotTell(t *testing.T) {
	t.Parallel()
	kept := &KeptRebase{RepoPath: t.TempDir()}
	if got, err := kept.Stopped(t.Context()); got || err == nil {
		t.Errorf("Stopped() outside a repository = %v, %v, want an error", got, err)
	}
}

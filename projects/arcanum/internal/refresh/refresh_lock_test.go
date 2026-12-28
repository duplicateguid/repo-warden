package refresh

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"testing"

	"udit.ca/arcanum/internal/git"
	"udit.ca/arcanum/internal/repolock"
)

// worktreeRunner says that every path is a worktree of one repository, and
// tracks what runs at once like trackingRunner.
type worktreeRunner struct {
	trackingRunner
	commonDir string
}

func (r *worktreeRunner) Run(ctx context.Context, repoPath string, args ...string) (string, error) {
	if slices.Contains(args, "--git-common-dir") {
		return r.commonDir, nil
	}
	return r.trackingRunner.Run(ctx, repoPath, args...)
}

func TestRefreshAllTakesWorktreesOfOneRepositoryInTurn(t *testing.T) {
	r := &worktreeRunner{commonDir: t.TempDir()}
	git.SetRunner(r)
	t.Cleanup(func() { git.SetRunner(nil) })
	worktrees := []string{t.TempDir(), t.TempDir(), t.TempDir(), t.TempDir()}

	summary := RefreshAll(t.Context(), worktrees, r, repolock.New())

	if r.max != 1 {
		t.Errorf("peak concurrency = %d, want 1", r.max)
	}
	for _, repo := range summary.Repos {
		if repo.Busy || repo.Error != "" {
			t.Errorf("result = %+v, want it refreshed", repo)
		}
	}
}

func TestRefreshAllLeavesABusyRepository(t *testing.T) {
	locks := repolock.New()
	repo := t.TempDir()
	release, err := locks.Acquire(t.Context(), repo)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	r := &trackingRunner{}

	summary := RefreshAll(t.Context(), []string{repo}, r, locks)

	if r.max != 0 {
		t.Error("git ran in a repository that is busy")
	}
	if summary.TotalSkipped != 1 || summary.TotalErrors != 0 {
		t.Errorf("summary = %+v, want one skipped", summary)
	}
	want := BranchResult{Name: filepath.Base(repo), Status: StatusSkipped, Detail: repolock.ErrBusy.Error()}
	got := summary.Repos[0]
	if !got.Busy || len(got.Branches) != 1 || got.Branches[0] != want {
		t.Errorf("result = %+v, want busy with %+v", got, want)
	}
}

func TestNotRun(t *testing.T) {
	tests := []struct {
		name      string
		err       error
		wantBusy  bool
		wantError string
	}{
		{name: "busy", err: repolock.ErrBusy, wantBusy: true},
		{name: "stopped while waiting", err: context.Canceled, wantError: context.Canceled.Error()},
		{name: "another failure", err: errors.New("boom"), wantError: "boom"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := NotRun("/repo", tt.err)
			if got.Path != "/repo" || got.Busy != tt.wantBusy || got.Error != tt.wantError {
				t.Errorf("NotRun() = %+v", got)
			}
		})
	}
}

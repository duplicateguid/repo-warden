package security

import (
	"context"
	"os/exec"
	"strings"
	"testing"
	"time"
)

const userLockReason = "kept by hand"

// lockLine returns the "locked" line git prints for the only linked worktree
// of repo, or "" when it is not locked.
func lockLine(t *testing.T, repo string) string {
	t.Helper()
	out, err := exec.Command("git", "-C", repo, "worktree", "list", "--porcelain").Output()
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Split(string(out), "\n") {
		if strings.HasPrefix(line, "locked") {
			return line
		}
	}
	return ""
}

// The agent of a fix run is in no session registry. Its worktree is locked for
// as long as the run works in it, so that a worktree prune leaves it alone.
func TestFixWorktreeIsLockedWhileARunWorksInIt(t *testing.T) {
	repo := newRepo(t, "repo")
	path := repo + "-security-fix"
	f := newTestFixer(t)

	if err := f.stepCreateWorktree(context.Background(), repo, path, testFixBranch); err != nil {
		t.Fatal(err)
	}
	if got, want := lockLine(t, repo), "locked "+fixLockReason; got != want {
		t.Fatalf("lock = %q, want %q", got, want)
	}
	if !lockedByFix(context.Background(), path) {
		t.Error("lockedByFix does not see the lock")
	}
	// A prune as Arcanum runs it, without --force, must fail.
	if out, err := exec.Command("git", "-C", repo, "worktree", "remove", "--", path).CombinedOutput(); err == nil {
		t.Fatalf("a locked worktree was removed: %s", out)
	}

	f.releaseWorktree(path)
	if got := lockLine(t, repo); got != "" {
		t.Errorf("after the run the lock is still %q", got)
	}
	// Releasing twice, or nothing, is harmless.
	f.releaseWorktree(path)
	f.releaseWorktree("")
	f.releaseWorktree(repo + "-missing")
}

// A run that was cut short leaves its lock. The next run replaces the worktree
// all the same, and a restart of the service removes the lock.
func TestLeftoverFixLockIsCleared(t *testing.T) {
	repo := newRepo(t, "repo")
	path := repo + "-security-fix"
	f := newTestFixer(t)
	ctx := context.Background()

	if err := f.stepCreateWorktree(ctx, repo, path, testFixBranch); err != nil {
		t.Fatal(err)
	}
	if err := f.stepCreateWorktree(ctx, repo, path, fixBranchPrefix+"1800000000"); err != nil {
		t.Fatalf("replacing a locked leftover: %v", err)
	}
	if lockLine(t, repo) == "" {
		t.Fatal("the new worktree is not locked")
	}

	state := &FixJobState{RepoID: testResumeRepoID, Status: FixCreatingWorktree, WorktreePath: path, UpdatedAt: time.Now()}
	if err := f.store.SaveFixState(state); err != nil {
		t.Fatal(err)
	}
	f.RecoverStaleFixes()
	if got := lockLine(t, repo); got != "" {
		t.Errorf("after recovery the lock is still %q", got)
	}
	if !exists(path) {
		t.Error("recovery removed the worktree")
	}
}

// A resumed run locks the worktree it continues in, and releases it.
func TestLockFixWorktreeOnResume(t *testing.T) {
	repo := newRepo(t, "repo")
	path := repo + "-security-fix"
	addWorktree(testFixBranch)(t, repo, path)
	ctx := context.Background()

	if err := lockFixWorktree(ctx, repo, path); err != nil {
		t.Fatal(err)
	}
	if lockLine(t, repo) == "" {
		t.Fatal("not locked")
	}
	if err := lockFixWorktree(ctx, repo, path); err == nil {
		t.Error("locking twice reported no error")
	}
	if err := unlockFixWorktree(ctx, path); err != nil {
		t.Fatal(err)
	}
	if got := lockLine(t, repo); got != "" {
		t.Errorf("lock is still %q", got)
	}
}

// A lock the user made is theirs: a fix run neither removes it nor, therefore,
// the worktree under it.
func TestUserLockIsKept(t *testing.T) {
	repo := newRepo(t, "repo")
	path := repo + "-security-fix"
	addWorktree(testFixBranch)(t, repo, path)
	gitIn(t, repo, "worktree", "lock", "--reason", userLockReason, path)

	newTestFixer(t).releaseWorktree(path)
	if got, want := lockLine(t, repo), "locked "+userLockReason; got != want {
		t.Errorf("lock = %q, want %q", got, want)
	}
	if err := removeFixWorktree(context.Background(), repo, path); err == nil {
		t.Error("a worktree the user locked was removed")
	}
	if !exists(path) {
		t.Error("the worktree is gone")
	}
}

func TestFixLockedPaths(t *testing.T) {
	porcelain := "worktree /srv/demo/app\nHEAD abc\nbranch refs/heads/main\n\n" +
		"worktree /srv/demo/app-security-fix\r\nHEAD def\nbranch refs/heads/security/fix-cves-1\nlocked " + fixLockReason + "\r\n\n" +
		"worktree /srv/demo/app-kept\nHEAD 123\nlocked " + userLockReason + "\n\n" +
		"worktree /srv/demo/app-bare-lock\nHEAD 456\nlocked\n"
	got := fixLockedPaths(porcelain)
	if len(got) != 1 || got[0] != "/srv/demo/app-security-fix" {
		t.Errorf("fixLockedPaths = %q", got)
	}
}

// A run that fails keeps its worktree for a resume, but not its lock.
func TestFailedFixRunLeavesItsWorktreeUnlocked(t *testing.T) {
	repo := newRepo(t, "repo")
	path := repo + "-security-fix"
	f := newTestFixer(t)
	job, ok := f.claimFixSlot(testResumeRepoID, "test")
	if !ok {
		t.Fatal("no fix slot")
	}

	// The run is cancelled once its worktree exists, as a failing agent would end it.
	ctx, cancel := context.WithCancel(context.Background())
	job.mu.Lock()
	job.cancel = cancel
	job.mu.Unlock()
	go func() {
		for !exists(path) || lockLine(t, repo) == "" {
			time.Sleep(10 * time.Millisecond)
		}
		cancel()
	}()
	f.fix(ctx, job, testResumeRepoID, repo, "main", nil)

	if got := job.GetStatus(); got != FixFailed {
		t.Fatalf("status = %q, want %q", got, FixFailed)
	}
	if !exists(path) {
		t.Fatal("the failed run's worktree is gone")
	}
	if got := lockLine(t, repo); got != "" {
		t.Errorf("after the failed run the lock is still %q", got)
	}
}

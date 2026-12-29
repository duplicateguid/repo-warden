package git

import (
	"bytes"
	"context"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const (
	siblingEdit  = "edited in the sibling\n"
	mineEdit     = "edited in mine\n"
	upstreamEdit = "from upstream\n"
)

// snapshot is what a sync that is blocked must leave as it is: the commit, the
// index, every file, the stashes, and the branches of the remote.
func (e *sharedBranchEnv) snapshot() string {
	e.t.Helper()
	parts := []string{
		e.mineCurrentBranch(), e.head(),
		gitRun(e.t, e.mine, "ls-files", "-v", "--stage"),
		gitRun(e.t, e.mine, "for-each-ref", autoStashRefs, "refs/stash"),
		gitBare(e.t, e.remote, "for-each-ref"),
	}
	err := filepath.WalkDir(e.mine, func(path string, entry fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return err
		case entry.Name() == ".git" && entry.IsDir():
			return filepath.SkipDir
		case entry.IsDir():
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		content, _ := os.ReadFile(path)
		target, _ := os.Readlink(path)
		parts = append(parts, fmt.Sprintf("%s %s %q %q", path, info.Mode(), target, content))
		return nil
	})
	if err != nil {
		e.t.Fatal(err)
	}
	return strings.Join(parts, "\n")
}

// assertBlocked runs a sync that must be blocked by the files, for the reason,
// and must change nothing.
func (e *sharedBranchEnv) assertBlocked(reason SyncBlockReason, files ...string) *SyncResult {
	e.t.Helper()
	before := e.snapshot()
	res := e.assertBlockedSomewhere(reason, files...)
	if after := e.snapshot(); after != before {
		e.t.Errorf("after the sync:\n%s\nwant:\n%s", after, before)
	}
	if res.Changed {
		e.t.Errorf("SyncRepo() = %+v, want nothing changed", res)
	}
	return res
}

// assertBlockedSomewhere is assertBlocked for a sync that may have moved the
// branch before.
func (e *sharedBranchEnv) assertBlockedSomewhere(reason SyncBlockReason, files ...string) *SyncResult {
	e.t.Helper()
	res, err := SyncRepo(e.t.Context(), e.mine)
	if err != nil {
		e.t.Fatalf("SyncRepo() = %v, want it blocked", err)
	}
	if res.Status != SyncStatusBlocked || res.Blocked == nil {
		e.t.Fatalf("SyncRepo() = %+v, want it blocked", res)
	}
	got := res.Blocked
	if got.Reason != reason || !slices.Equal(got.Files, files) || got.FileCount != len(files) || got.Branch != e.mineCurrentBranch() || got.Detail == "" {
		e.t.Errorf("blocked = %+v, want %s: %q on %s", got, reason, files, e.mineCurrentBranch())
	}
	return res
}

// assertSynced runs a sync that must end with status.
func (e *sharedBranchEnv) assertSynced(status string) *SyncResult {
	e.t.Helper()
	res, err := SyncRepo(e.t.Context(), e.mine)
	if err != nil {
		e.t.Fatalf("SyncRepo() = %v, want %s", err, status)
	}
	if res.Status != status {
		e.t.Fatalf("SyncRepo() = %+v, want %s", res, status)
	}
	return res
}

// assertNoStash checks that no stash is left, neither one of a sync nor one that
// was moved to the user's.
func (e *sharedBranchEnv) assertNoStash() {
	e.t.Helper()
	if refs := gitRun(e.t, e.mine, "for-each-ref", autoStashRefs, "refs/stash"); refs != "" {
		e.t.Errorf("stash left behind: %s", refs)
	}
}

// recordingRunner notes the commands that run in the repository dir.
type recordingRunner struct {
	Runner
	commands []string
}

func (r *recordingRunner) index(prefix string) int {
	return slices.IndexFunc(r.commands, func(command string) bool { return strings.HasPrefix(command, prefix) })
}

// changes describes what is not committed: which files, and their content in the
// index and in the working tree.
func (e *sharedBranchEnv) changes() string {
	e.t.Helper()
	return strings.Join([]string{
		gitRun(e.t, e.mine, "status", "--porcelain"),
		gitRun(e.t, e.mine, "diff", "--cached"),
		gitRun(e.t, e.mine, "diff"),
	}, "\n---\n")
}

func (r *recordingRunner) Run(ctx context.Context, repoPath string, args ...string) (string, error) {
	r.commands = append(r.commands, strings.Join(args, " "))
	return r.Runner.Run(ctx, repoPath, args...)
}

func (r *hookRunner) Run(ctx context.Context, repoPath string, args ...string) (string, error) {
	if repoPath == r.dir {
		if answered, out, err := r.before(args); answered {
			return out, err
		}
	}
	return r.Runner.Run(ctx, repoPath, args...)
}

// hookRunner calls before ahead of a git command in the repository dir, and
// returns its answer instead of running the command when it has one.
type hookRunner struct {
	Runner
	dir    string
	before func(args []string) (answered bool, out string, err error)
}

// addSibling links a worktree to mine that has an edit and an untracked file.
func (e *sharedBranchEnv) addSibling() string {
	e.t.Helper()
	sibling := filepath.Join(e.t.TempDir(), "sibling")
	gitRun(e.t, e.mine, "worktree", "add", "-b", "sibling", sibling)
	writeTestFile(e.t, sibling, fileShared, siblingEdit)
	writeTestFile(e.t, sibling, fileWIP, siblingEdit)
	return sibling
}

func writeTestFile(t *testing.T, dir, name, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func assertFile(t *testing.T, dir, name, want string) {
	t.Helper()
	got, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil || string(got) != want {
		t.Errorf("%s in %s = %q, %v, want %q", name, filepath.Base(dir), got, err, want)
	}
}

func (e *sharedBranchEnv) pushToMain(name, content string) {
	e.t.Helper()
	gitRun(e.t, e.theirs, "checkout", "main")
	writeAndCommit(e.t, e.theirs, name, content, "upstream change")
	gitRun(e.t, e.theirs, "push", "origin", "main")
}

// captureLog returns what is logged during the test.
func captureLog(t *testing.T) *bytes.Buffer {
	t.Helper()
	var logged bytes.Buffer
	log.SetOutput(&logged)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
	return &logged
}

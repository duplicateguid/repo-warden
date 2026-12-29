package git

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

const (
	sharedBranch  = "feature/shared"
	fileShared    = "shared.txt"
	fileMine      = "mine.txt"
	fileTheirs    = "theirs.txt"
	fileMain      = "main.txt"
	revParseVerb  = gitSubcmdRevParse
	remoteBranchP = remoteOriginPrefix + sharedBranch
	testUserName  = "Test User"
	testUserEmail = "test@example.com"
)

// sharedBranchEnv is a bare remote with two clones of it: "mine" (the repo under
// sync) and "theirs" (a collaborator). Everything lives under t.TempDir().
type sharedBranchEnv struct {
	t      *testing.T
	remote string
	mine   string
	theirs string
}

func gitRun(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return strings.TrimSpace(string(out))
}

// gitBare runs git against a bare repository, which -C alone cannot open when
// safe.bareRepository=explicit.
func gitBare(t *testing.T, gitDir string, args ...string) string {
	t.Helper()
	out, err := exec.Command("git", append([]string{"--git-dir", gitDir}, args...)...).CombinedOutput()
	if err != nil {
		t.Fatalf("git --git-dir %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return strings.TrimSpace(string(out))
}

func writeAndCommit(t *testing.T, dir, name, content, msg string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", name, err)
	}
	gitRun(t, dir, "add", name)
	gitRun(t, dir, "commit", "--date", nextAuthorDate(), "-m", msg)
}

var commitSeq atomic.Int64

// nextAuthorDate gives every test commit a distinct author date, as commits
// made at different times by real users have.
func nextAuthorDate() string {
	return fmt.Sprintf("@%d +0000", 1700000000+commitSeq.Add(1)*60)
}

// gitTestEnv hides the developer's git config and identity from both the tests'
// own git calls and those made by the code under test.
func gitTestEnv(globalConfig string) map[string]string {
	return map[string]string{
		"GIT_CONFIG_GLOBAL":   globalConfig,
		"GIT_CONFIG_NOSYSTEM": "1",
		"GIT_AUTHOR_NAME":     testUserName,
		"GIT_COMMITTER_NAME":  testUserName,
		"GIT_AUTHOR_EMAIL":    testUserEmail,
		"GIT_COMMITTER_EMAIL": testUserEmail,
	}
}

// isolateGitEnv gives one test a git config of its own, for a test that writes
// to the global one. Such a test cannot run in parallel.
func isolateGitEnv(t *testing.T) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	for name, value := range gitTestEnv(filepath.Join(home, ".gitconfig")) {
		t.Setenv(name, value)
	}
}

// newSharedBranchEnv seeds main and a pushed shared feature branch, then checks
// the shared branch out in both clones.
func newSharedBranchEnv(t *testing.T) *sharedBranchEnv {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}

	root := t.TempDir()
	e := &sharedBranchEnv{
		t:      t,
		remote: filepath.Join(root, "remote.git"),
		mine:   filepath.Join(root, "mine"),
		theirs: filepath.Join(root, "theirs"),
	}
	gitRun(t, root, "init", "--bare", "-b", "main", e.remote)
	gitRun(t, root, "clone", e.remote, e.mine)
	gitRun(t, e.mine, "checkout", "-b", "main")
	writeAndCommit(t, e.mine, fileShared, "base\n", "initial")
	gitRun(t, e.mine, "push", "-u", "origin", "main")
	gitRun(t, e.mine, "checkout", "-b", sharedBranch)
	gitRun(t, e.mine, "push", "-u", "origin", sharedBranch)
	gitRun(t, e.mine, "remote", "set-head", "origin", "main")

	gitRun(t, root, "clone", e.remote, e.theirs)
	gitRun(t, e.theirs, "checkout", sharedBranch)
	return e
}

func (e *sharedBranchEnv) remoteSHA() string {
	e.t.Helper()
	return gitBare(e.t, e.remote, revParseVerb, "refs/heads/"+sharedBranch)
}

func (e *sharedBranchEnv) remoteHas(file string) bool {
	e.t.Helper()
	out := gitBare(e.t, e.remote, "ls-tree", "-r", "--name-only", "refs/heads/"+sharedBranch)
	return strings.Contains(out, file)
}

func (e *sharedBranchEnv) mineHas(file string) bool {
	e.t.Helper()
	_, err := os.Stat(filepath.Join(e.mine, file))
	return err == nil
}

// advanceMain pushes a new commit to main from the collaborator clone so the
// sync has something to rebase onto.
func (e *sharedBranchEnv) advanceMain() {
	e.t.Helper()
	gitRun(e.t, e.theirs, "checkout", "main")
	gitRun(e.t, e.theirs, "pull", "--ff-only")
	writeAndCommit(e.t, e.theirs, fileMain, "main\n", "advance main")
	gitRun(e.t, e.theirs, "push", "origin", "main")
	gitRun(e.t, e.theirs, "checkout", sharedBranch)
}

func (e *sharedBranchEnv) advanceMain2() {
	e.t.Helper()
	gitRun(e.t, e.theirs, "checkout", "main")
	writeAndCommit(e.t, e.theirs, "main2.txt", "main2\n", "advance main again")
	gitRun(e.t, e.theirs, "push", "origin", "main")
	gitRun(e.t, e.theirs, "checkout", sharedBranch)
}

func (e *sharedBranchEnv) collaboratorPushes(file, content string) {
	e.t.Helper()
	writeAndCommit(e.t, e.theirs, file, content, "collaborator change")
	gitRun(e.t, e.theirs, "push", "origin", sharedBranch)
}

func TestSyncRepo_SharedBranchKeepsCollaboratorCommits(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name       string
		localEdit  func(e *sharedBranchEnv)
		wantStatus string
		wantRemote []string
		wantLocal  []string
	}{
		{
			name:       "local branch is behind the remote",
			localEdit:  func(e *sharedBranchEnv) {},
			wantStatus: SyncStatusSynced,
			wantRemote: []string{fileTheirs, fileMain},
			wantLocal:  []string{fileTheirs, fileMain},
		},
		{
			name: "local branch diverged without conflicts",
			localEdit: func(e *sharedBranchEnv) {
				writeAndCommit(e.t, e.mine, fileMine, "mine\n", "local change")
			},
			wantStatus: SyncStatusSynced,
			wantRemote: []string{fileTheirs, fileMine, fileMain},
			wantLocal:  []string{fileTheirs, fileMine, fileMain},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := newSharedBranchEnv(t)
			tt.localEdit(e)
			e.collaboratorPushes(fileTheirs, "theirs\n")
			e.advanceMain()

			res, err := SyncRepo(t.Context(), e.mine)
			if err != nil {
				t.Fatalf("SyncRepo: %v", err)
			}
			if res.Status != tt.wantStatus {
				t.Fatalf("Status = %q (%s), want %q", res.Status, res.Detail, tt.wantStatus)
			}
			e.assertFilesOnBothSides(tt.wantRemote, tt.wantLocal)
		})
	}
}

func (e *sharedBranchEnv) assertFilesOnBothSides(remote, local []string) {
	e.t.Helper()
	for _, f := range remote {
		if !e.remoteHas(f) {
			e.t.Errorf("remote shared branch lost %s", f)
		}
	}
	for _, f := range local {
		if !e.mineHas(f) {
			e.t.Errorf("local branch missing %s", f)
		}
	}
	if log := gitRun(e.t, e.mine, "log", "--format=%s", "origin/main..HEAD"); !strings.Contains(log, "collaborator change") {
		e.t.Errorf("collaborator commit not in local history above main: %q", log)
	}
	if got, want := e.head(), e.remoteSHA(); got != want {
		e.t.Errorf("local HEAD %s != remote %s", got, want)
	}
}

func TestSyncRepo_SharedBranchConflictIsSkipped(t *testing.T) {
	t.Parallel()
	e := newSharedBranchEnv(t)
	writeAndCommit(t, e.mine, fileShared, "mine\n", "local edit")
	savedHead := gitRun(t, e.mine, revParseVerb, "HEAD")
	e.collaboratorPushes(fileShared, "theirs\n")
	remoteBefore := e.remoteSHA()

	res, err := SyncRepo(t.Context(), e.mine)
	if err != nil {
		t.Fatalf("SyncRepo: %v", err)
	}
	if res.Status != SyncStatusSkipped {
		t.Fatalf("Status = %q (%s), want %q", res.Status, res.Detail, SyncStatusSkipped)
	}
	if !strings.Contains(res.Detail, "diverged from "+remoteBranchP) {
		t.Errorf("Detail %q should mention divergence from %s", res.Detail, remoteBranchP)
	}
	if got := e.remoteSHA(); got != remoteBefore {
		t.Errorf("remote moved from %s to %s; it must be untouched", remoteBefore, got)
	}
	if got := gitRun(t, e.mine, revParseVerb, "HEAD"); got != savedHead {
		t.Errorf("local HEAD = %s, want restored %s", got, savedHead)
	}
	if IsRebaseInProgress(t.Context(), e.mine) {
		t.Error("rebase left in progress")
	}
}

func TestSyncRepo_SharedBranchUpToDateDoesNotPush(t *testing.T) {
	t.Parallel()
	e := newSharedBranchEnv(t)
	before := e.remoteSHA()

	res, err := SyncRepo(t.Context(), e.mine)
	if err != nil {
		t.Fatalf("SyncRepo: %v", err)
	}
	if res.Status != SyncStatusUnchanged || res.Detail != "up to date" {
		t.Errorf("got %q/%q, want unchanged/up to date", res.Status, res.Detail)
	}
	if got := e.remoteSHA(); got != before {
		t.Errorf("remote moved from %s to %s", before, got)
	}
}

func TestSyncRepo_LocalRewriteOfOwnPushedCommitIsPushed(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name      string
		rewrite   func(e *sharedBranchEnv)
		wantFile  string
		wantInLog string
	}{
		{
			name: "message-only amend",
			rewrite: func(e *sharedBranchEnv) {
				gitRun(e.t, e.mine, "commit", "--amend", "-m", "reworded change")
			},
			wantFile:  fileMine,
			wantInLog: "reworded change",
		},
		{
			name: "content amend",
			rewrite: func(e *sharedBranchEnv) {
				if err := os.WriteFile(filepath.Join(e.mine, fileMine), []byte("amended\n"), 0o644); err != nil {
					e.t.Fatalf("write: %v", err)
				}
				gitRun(e.t, e.mine, "commit", "-a", "--amend", "--no-edit")
			},
			wantFile:  fileMine,
			wantInLog: "own change",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := newSharedBranchEnv(t)
			writeAndCommit(t, e.mine, fileMine, "mine\n", "own change")
			gitRun(t, e.mine, "push", "origin", sharedBranch)
			tt.rewrite(e)
			rewritten := e.head()

			res, err := SyncRepo(t.Context(), e.mine)
			if err != nil {
				t.Fatalf("SyncRepo: %v", err)
			}
			if res.Status != SyncStatusSynced {
				t.Fatalf("Status = %q (%s), want %q", res.Status, res.Detail, SyncStatusSynced)
			}
			e.assertRemoteRewritten(rewritten, tt.wantFile, tt.wantInLog)
		})
	}
}

func (e *sharedBranchEnv) assertRemoteRewritten(rewritten, file, inLog string) {
	e.t.Helper()
	if got := e.remoteSHA(); got != rewritten {
		e.t.Errorf("remote = %s, want rewritten commit %s", got, rewritten)
	}
	if log := gitBare(e.t, e.remote, "log", "--format=%s", "refs/heads/"+sharedBranch); !strings.Contains(log, inLog) {
		e.t.Errorf("remote log %q should contain %q", log, inLog)
	}
	if !e.remoteHas(file) {
		e.t.Errorf("remote missing %s", file)
	}
}

func (e *sharedBranchEnv) head() string {
	e.t.Helper()
	return gitRun(e.t, e.mine, revParseVerb, "HEAD")
}

var (
	baseLines  = []string{"l1", "l2", "l3", "l4", "l5", "l6", "l7", "l8", "l9", "l10"}
	debugLines = []string{"l1", "l2", "DEBUG", "l3", "l4", "l5", "l6", "l7", "l8", "l9", "l10"}
)

func joinLines(lines []string) string { return strings.Join(lines, "\n") + "\n" }

// seedBaseFile commits and pushes the 10-line mine.txt that the amend scenarios
// start from, and brings the collaborator clone up to date.
func (e *sharedBranchEnv) seedBaseFile() {
	e.t.Helper()
	writeAndCommit(e.t, e.mine, fileMine, joinLines(baseLines), "add mine")
	gitRun(e.t, e.mine, "push", "origin", sharedBranch)
	gitRun(e.t, e.theirs, "pull", "--ff-only")
}

// commitDebugLine adds the DEBUG line in dir and pushes it, the commit that the
// amend scenarios later partly undo.
func (e *sharedBranchEnv) commitDebugLine(dir string) {
	e.t.Helper()
	writeAndCommit(e.t, dir, fileMine, joinLines(debugLines), "add debug")
	gitRun(e.t, dir, "push", "origin", sharedBranch)
}

// amendRemovingDebug removes the DEBUG line and adds another file, so the
// amended commit differs from the pushed one in a non-conflicting way.
func (e *sharedBranchEnv) amendRemovingDebug() {
	e.t.Helper()
	if err := os.WriteFile(filepath.Join(e.mine, fileMine), []byte(joinLines(baseLines)), 0o644); err != nil {
		e.t.Fatalf("write: %v", err)
	}
	if err := os.WriteFile(filepath.Join(e.mine, "extra.txt"), []byte("extra\n"), 0o644); err != nil {
		e.t.Fatalf("write: %v", err)
	}
	gitRun(e.t, e.mine, "add", "-A")
	gitRun(e.t, e.mine, "commit", "--amend", "--no-edit")
}

func (e *sharedBranchEnv) assertSkippedUntouched(remoteBefore, headBefore string) {
	e.t.Helper()
	res, err := SyncRepo(e.t.Context(), e.mine)
	if err != nil {
		e.t.Fatalf("SyncRepo: %v", err)
	}
	if res.Status != SyncStatusSkipped || !strings.Contains(res.Detail, "resolve manually") {
		e.t.Fatalf("got %q/%q, want skipped/resolve manually", res.Status, res.Detail)
	}
	if got := e.head(); got != headBefore {
		e.t.Errorf("local HEAD = %s, want %s", got, headBefore)
	}
	if got := e.remoteSHA(); got != remoteBefore {
		e.t.Errorf("remote moved from %s to %s", remoteBefore, got)
	}
	if IsRebaseInProgress(e.t.Context(), e.mine) {
		e.t.Error("rebase left in progress")
	}
}

func TestSyncRepo_MissedAmendIsSkipped(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		setup func(e *sharedBranchEnv)
	}{
		{
			name: "T1 remote-tracking reflog disabled",
			setup: func(e *sharedBranchEnv) {
				e.commitDebugLine(e.mine)
				gitRun(e.t, e.mine, "reflog", "expire", "--expire=now", "--all")
				e.amendRemovingDebug()
			},
		},
		{
			name: "T2 collaborator commit on top fetched before the amend",
			setup: func(e *sharedBranchEnv) {
				e.commitDebugLine(e.mine)
				gitRun(e.t, e.theirs, "pull", "--ff-only")
				e.collaboratorPushes(fileTheirs, "theirs\n")
				gitRun(e.t, e.mine, "fetch", "origin")
				e.amendRemovingDebug()
			},
		},
		{
			name: "T3 commit pushed from another clone then pulled and amended",
			setup: func(e *sharedBranchEnv) {
				e.commitDebugLine(e.theirs)
				gitRun(e.t, e.mine, "pull", "--ff-only")
				e.amendRemovingDebug()
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := newSharedBranchEnv(t)
			e.seedBaseFile()
			tt.setup(e)
			e.assertSkippedUntouched(e.remoteSHA(), e.head())
		})
	}
}

func TestSyncRepo_MissedAmendWithConflictingLineIsSkipped(t *testing.T) {
	t.Parallel()
	e := newSharedBranchEnv(t)
	writeAndCommit(t, e.mine, fileMine, "mine\n", "own change")
	gitRun(t, e.mine, "push", "origin", sharedBranch)
	if err := os.WriteFile(filepath.Join(e.mine, fileMine), []byte("amended\n"), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
	gitRun(t, e.mine, "commit", "-a", "--amend", "--no-edit")
	// Expire the push record so the push heuristic cannot recognise the rewrite.
	gitRun(t, e.mine, "reflog", "expire", "--expire=now", "--all")
	e.assertSkippedUntouched(e.remoteSHA(), e.head())
}

func TestSyncRepo_LocalMergeOfDefaultIsNotReportedAsDiverged(t *testing.T) {
	t.Parallel()
	e := newSharedBranchEnv(t)
	writeAndCommit(t, e.mine, fileMine, "mine\n", "local change")
	e.advanceMain()
	gitRun(t, e.mine, "fetch", "origin")
	gitRun(t, e.mine, "merge", "--no-ff", "-m", "merge main", "origin/main")
	e.collaboratorPushes(fileTheirs, "theirs\n")

	res, err := SyncRepo(t.Context(), e.mine)
	if err != nil {
		t.Fatalf("SyncRepo: %v", err)
	}
	if res.Status != SyncStatusSynced {
		t.Fatalf("Status = %q (%s), want %q", res.Status, res.Detail, SyncStatusSynced)
	}
	for _, f := range []string{fileTheirs, fileMine, fileMain} {
		if !e.remoteHas(f) {
			t.Errorf("remote missing %s", f)
		}
	}
}

func TestSyncRepo_LocalMergeWithContentOnlyInMergeIsSkipped(t *testing.T) {
	t.Parallel()
	e := newSharedBranchEnv(t)
	writeAndCommit(t, e.mine, fileMine, "mine\n", "local change")
	e.advanceMain()
	gitRun(t, e.mine, "fetch", "origin")
	gitRun(t, e.mine, "merge", "--no-ff", "--no-commit", "origin/main")
	const mergeOnly = "merge-only.txt"
	if err := os.WriteFile(filepath.Join(e.mine, mergeOnly), []byte("only in merge\n"), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
	gitRun(t, e.mine, "add", mergeOnly)
	gitRun(t, e.mine, "commit", "-m", "merge main with extra file")
	e.collaboratorPushes(fileTheirs, "theirs\n")
	e.assertSkippedUntouched(e.remoteSHA(), e.head())
}

func TestSyncRepo_CollaboratorMergeOnlyContentIsNotDroppedByDefaultRebase(t *testing.T) {
	t.Parallel()
	e := newSharedBranchEnv(t)
	writeAndCommit(t, e.mine, fileMine, "mine\n", "local change")
	e.advanceMain()
	gitRun(t, e.theirs, "fetch", "origin")
	gitRun(t, e.theirs, "merge", "--no-ff", "--no-commit", "origin/main")
	const mergeOnly = "collab-merge-only.txt"
	if err := os.WriteFile(filepath.Join(e.theirs, mergeOnly), []byte("only in merge\n"), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
	gitRun(t, e.theirs, "add", mergeOnly)
	gitRun(t, e.theirs, "commit", "-m", "collaborator merge with extra file")
	gitRun(t, e.theirs, "push", "origin", sharedBranch)
	e.advanceMain2()

	before := e.remoteSHA()
	res, err := SyncRepo(t.Context(), e.mine)
	if err != nil {
		t.Fatalf("SyncRepo: %v", err)
	}
	if res.Status != SyncStatusSkipped {
		t.Fatalf("Status = %q (%s), want %q", res.Status, res.Detail, SyncStatusSkipped)
	}
	if e.remoteSHA() != before || e.remoteHas(mergeOnly) == false {
		t.Errorf("remote must keep the collaborator merge untouched")
	}
}

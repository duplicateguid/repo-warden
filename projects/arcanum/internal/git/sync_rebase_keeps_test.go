package git

// What a rebase of a sync would take away: an edit that git was told not to look
// at, when the rebase is aborted, and a file that a replayed commit writes over.

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const (
	fileEnv    = ".env"
	envEdit    = "precious\n"
	sideBranch = "side"
)

// pushFromMain has the collaborator change main, whatever was pushed to it last.
func (e *sharedBranchEnv) pushFromMain(change func()) {
	e.t.Helper()
	gitRun(e.t, e.theirs, "checkout", "main")
	gitRun(e.t, e.theirs, "pull", "--ff-only")
	change()
	gitRun(e.t, e.theirs, "push", "origin", "main")
	gitRun(e.t, e.theirs, "checkout", sharedBranch)
}

// addThenUntrack has the clone at dir commit name and stop tracking it again,
// which leaves a file that neither end of the two commits has.
func (e *sharedBranchEnv) addThenUntrack(dir, name string) {
	e.t.Helper()
	writeTestFile(e.t, dir, name, "committed\n")
	gitRun(e.t, dir, "add", "-f", name)
	gitRun(e.t, dir, "commit", "--date", nextAuthorDate(), "-m", "add "+name)
	e.untrack(dir, name)
}

func (e *sharedBranchEnv) untrack(dir, name string) {
	e.t.Helper()
	gitRun(e.t, dir, "rm", "--cached", name)
	gitRun(e.t, dir, "commit", "--date", nextAuthorDate(), "-m", "untrack "+name)
}

// TestSyncRepo_HiddenEditAndConflictingRebase has an assume-unchanged edit as the
// only change, and a rebase that would conflict: the abort would put the file back
// to what is committed.
func TestSyncRepo_HiddenEditAndConflictingRebase(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		upstream func(e *sharedBranchEnv)
	}{
		{
			name:     "onto the default branch",
			upstream: func(e *sharedBranchEnv) { e.pushToMain(fileMine, upstreamEdit) },
		},
		{
			name:     "onto the branch on the remote",
			upstream: func(e *sharedBranchEnv) { e.collaboratorPushes(fileMine, upstreamEdit) },
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := newSharedBranchEnv(t)
			writeAndCommit(t, e.mine, fileMine, "mine\n", ownChange)
			tt.upstream(e)
			gitRun(t, e.mine, "update-index", "--assume-unchanged", fileShared)
			e.write(fileShared, mineEdit)

			e.assertBlocked(SyncBlockHidden, fileShared)
		})
	}
}

// TestSyncRepo_IgnoredFileThatTheCommitsWrite has an ignored file at a path that
// a replayed commit writes, although the new base does not add it there.
func TestSyncRepo_IgnoredFileThatTheCommitsWrite(t *testing.T) {
	t.Parallel()
	exclude := func(e *sharedBranchEnv) { e.write(localExcludes, fileEnv+"\n") }
	tests := []struct {
		name  string
		setup func(e *sharedBranchEnv)
	}{
		{
			name: "added and untracked, onto the default branch",
			setup: func(e *sharedBranchEnv) {
				exclude(e)
				e.addThenUntrack(e.mine, fileEnv)
				e.advanceMain()
			},
		},
		{
			name: "added and untracked, onto the branch on the remote",
			setup: func(e *sharedBranchEnv) {
				exclude(e)
				e.addThenUntrack(e.mine, fileEnv)
				e.collaboratorPushes(fileTheirs, upstreamEdit)
			},
		},
		{
			name: "added and untracked on the side of a local merge",
			setup: func(e *sharedBranchEnv) {
				exclude(e)
				gitRun(e.t, e.mine, "checkout", "-b", sideBranch)
				e.addThenUntrack(e.mine, fileEnv)
				gitRun(e.t, e.mine, "checkout", sharedBranch)
				gitRun(e.t, e.mine, "merge", "--no-ff", "-m", "merge "+sideBranch, sideBranch)
				e.advanceMain()
			},
		},
		{
			name: "modified and untracked, deleted upstream",
			setup: func(e *sharedBranchEnv) {
				writeAndCommit(e.t, e.mine, fileEnv, "base\n", "add "+fileEnv)
				gitRun(e.t, e.mine, "push", "origin", "HEAD:main", "HEAD:"+sharedBranch)
				exclude(e)
				writeAndCommit(e.t, e.mine, fileEnv, "changed\n", ownChange)
				e.untrack(e.mine, fileEnv)
				e.pushFromMain(func() {
					gitRun(e.t, e.theirs, "rm", fileEnv)
					gitRun(e.t, e.theirs, "commit", "-m", "remove "+fileEnv)
				})
			},
		},
		{
			// The file is not ignored until the new base is checked out.
			name: "ignored only by the new base",
			setup: func(e *sharedBranchEnv) {
				e.addThenUntrack(e.mine, fileEnv)
				e.pushToMain(gitIgnoreFile, fileEnv+"\n")
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := newSharedBranchEnv(t)
			tt.setup(e)
			e.write(fileEnv, envEdit)

			e.assertBlocked(SyncBlockInTheWay, fileEnv)
		})
	}
}

// TestSyncRepo_IgnoredFileThatTheCommitsOnlyDelete has an ignored file at a
// path that a replayed commit only deletes, and that the new base no longer has,
// so the rebase writes nothing there.
func TestSyncRepo_IgnoredFileThatTheCommitsOnlyDelete(t *testing.T) {
	t.Parallel()
	removeUpstream := func(e *sharedBranchEnv) {
		gitRun(e.t, e.theirs, "rm", fileEnv)
		gitRun(e.t, e.theirs, "commit", "-m", "remove "+fileEnv)
	}
	tests := []struct {
		name     string
		upstream func(e *sharedBranchEnv)
	}{
		{name: "removed upstream too", upstream: removeUpstream},
		{
			name: "untracked by a squash merge of the branch so far",
			upstream: func(e *sharedBranchEnv) {
				gitRun(e.t, e.theirs, "rm", "--cached", fileEnv)
				gitRun(e.t, e.theirs, "commit", "-m", "squash")
				if err := os.Remove(filepath.Join(e.theirs, fileEnv)); err != nil {
					e.t.Fatal(err)
				}
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := newSharedBranchEnv(t)
			writeAndCommit(t, e.mine, fileEnv, "base\n", "add "+fileEnv)
			gitRun(t, e.mine, "push", "origin", "HEAD:main", "HEAD:"+sharedBranch)
			e.untrack(e.mine, fileEnv)
			writeAndCommit(t, e.mine, fileMine, "mine\n", ownChange)
			e.pushFromMain(func() { tt.upstream(e) })
			e.write(localExcludes, fileEnv+"\n")
			e.write(fileEnv, envEdit)
			head := e.head()

			res, err := SyncRepo(t.Context(), e.mine)

			if err != nil || res.Status != SyncStatusSynced {
				t.Errorf("SyncRepo() = %+v, %v, want it synced", res, err)
			}
			if e.head() == head {
				t.Error("the branch did not move")
			}
			assertFile(t, e.mine, fileEnv, envEdit)
		})
	}
}

// TestSyncRepo_IgnoredFileFoundAfterTheFirstRebase has the sync take in commits
// of a collaborator that add a file and stop tracking it. Only the rebase onto
// the default branch replays them, so the branch has moved by then.
func TestSyncRepo_IgnoredFileFoundAfterTheFirstRebase(t *testing.T) {
	t.Parallel()
	e := newSharedBranchEnv(t)
	e.addThenUntrack(e.theirs, fileEnv)
	gitRun(t, e.theirs, "push", "origin", sharedBranch)
	e.advanceMain()
	e.write(localExcludes, fileEnv+"\n")
	e.write(fileEnv, envEdit)

	e.assertBlockedSomewhere(SyncBlockInTheWay, fileEnv)

	assertFile(t, e.mine, fileEnv, envEdit)
	if head := e.head(); head != e.remoteSHA() {
		t.Errorf("HEAD = %s, want the fast-forward to %s kept", head, e.remoteSHA())
	}
	// Nothing keeps the branch from going on once the file is gone.
	if err := os.Remove(filepath.Join(e.mine, fileEnv)); err != nil {
		t.Fatal(err)
	}
	e.assertSynced(SyncStatusSynced)
}

const (
	oldDir, newDir = "old", "new"
	keptFile       = "kept.txt"
	keptContent    = "one\ntwo\nthree\n"
)

// seedRenamedDirectory puts a directory on main and on the shared branch.
func (e *sharedBranchEnv) seedRenamedDirectory() {
	e.t.Helper()
	e.mkdir(oldDir)
	writeAndCommit(e.t, e.mine, oldDir+"/"+keptFile, keptContent, "add "+oldDir)
	gitRun(e.t, e.mine, "push", "origin", "HEAD:main", "HEAD:"+sharedBranch)
}

// renameDirectoryUpstream renames that directory on main.
func (e *sharedBranchEnv) renameDirectoryUpstream() {
	e.t.Helper()
	e.pushFromMain(func() {
		gitRun(e.t, e.theirs, "mv", oldDir, newDir)
		gitRun(e.t, e.theirs, "commit", "-m", "rename "+oldDir)
	})
}

// TestSyncRepo_DirectoryRenamedUpstream has a local commit add a file to a
// directory that upstream renamed, with an ignored file where git would carry it.
// The new file stays where it was committed.
func TestSyncRepo_DirectoryRenamedUpstream(t *testing.T) {
	t.Parallel()
	const (
		added  = "added.txt"
		hidden = newDir + "/" + added
	)
	tests := []struct {
		name    string
		setting string
	}{
		{name: "with git's default"},
		{name: "with merge.directoryRenames set", setting: "true"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := newSharedBranchEnv(t)
			if tt.setting != "" {
				gitRun(t, e.mine, "config", "merge.directoryRenames", tt.setting)
			}
			e.seedRenamedDirectory()
			writeAndCommit(t, e.mine, oldDir+"/"+added, "mine\n", ownChange)
			e.renameDirectoryUpstream()
			e.write(localExcludes, hidden+"\n")
			e.mkdir(newDir)
			e.write(hidden, envEdit)
			head := e.head()

			res, err := SyncRepo(t.Context(), e.mine)

			if err != nil || res.Status != SyncStatusSynced {
				t.Errorf("SyncRepo() = %+v, %v, want it synced", res, err)
			}
			if e.head() == head {
				t.Error("the branch did not move")
			}
			assertFile(t, e.mine, hidden, envEdit)
			assertFile(t, e.mine, oldDir+"/"+added, "mine\n")
			assertFile(t, e.mine, newDir+"/"+keptFile, keptContent)
		})
	}
}

// TestSyncRepo_StagedFileInARenamedDirectory has a new file staged, and
// uncommitted, in a directory that upstream renamed. The fast-forward must not
// carry it onto the ignored file at the new path.
func TestSyncRepo_StagedFileInARenamedDirectory(t *testing.T) {
	t.Parallel()
	const (
		staged = oldDir + "/added.txt"
		hidden = newDir + "/added.txt"
	)
	tests := []struct {
		name    string
		branch  string
		setting string
	}{
		{name: "fast-forward with git's default", branch: "main"},
		{name: "fast-forward with merge.directoryRenames set", branch: "main", setting: "true"},
		{name: "fast-forward of a task branch", branch: sharedBranch},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := newSharedBranchEnv(t)
			if tt.setting != "" {
				gitRun(t, e.mine, "config", "merge.directoryRenames", tt.setting)
			}
			e.seedRenamedDirectory()
			gitRun(t, e.mine, "checkout", tt.branch)
			gitRun(t, e.mine, "merge", "--ff-only", remoteBranchP)
			e.renameDirectoryUpstream()
			e.write(staged, mineEdit)
			gitRun(t, e.mine, "add", staged)
			e.write(localExcludes, hidden+"\n")
			e.mkdir(newDir)
			e.write(hidden, envEdit)

			res, err := SyncRepo(t.Context(), e.mine)

			if err != nil || res.Status != SyncStatusSynced {
				t.Errorf("SyncRepo() = %+v, %v, want it synced", res, err)
			}
			assertFile(t, e.mine, hidden, envEdit)
			assertFile(t, e.mine, staged, mineEdit)
			e.assertNoStash()
		})
	}
}

// TestSyncRepo_UnwrittenFilesDoNotStopARebase replays a commit beside an ignored
// and an untracked file that it does not write.
func TestSyncRepo_UnwrittenFilesDoNotStopARebase(t *testing.T) {
	t.Parallel()
	e := newSharedBranchEnv(t)
	writeAndCommit(t, e.mine, fileMine, "mine\n", ownChange)
	e.advanceMain()
	e.write(localExcludes, fileEnv+"\n")
	e.write(fileEnv, envEdit)
	e.write(fileWIP, contentWIP)

	res, err := SyncRepo(t.Context(), e.mine)

	if err != nil || res.Status != SyncStatusSynced {
		t.Errorf("SyncRepo() = %+v, %v, want it synced", res, err)
	}
	assertFile(t, e.mine, fileEnv, envEdit)
	assertFile(t, e.mine, fileWIP, contentWIP)
	assertFile(t, e.mine, fileMain, "main\n")
}

// TestReadyToRebaseErrors has each question to git fail, which must not read as
// nothing being in the way.
func TestReadyToRebaseErrors(t *testing.T) {
	const onto = "origin/main"
	tests := []struct {
		name    string
		command string
		wantErr string
	}{
		{name: "hidden files", command: "ls-files -v -z", wantErr: "listing the files"},
		{
			name:    "added files",
			command: "diff --raw -z --no-renames --ignore-submodules=none HEAD " + onto + " --",
			wantErr: "comparing with " + onto,
		},
		{
			name:    "written files",
			command: "log --format= --no-show-signature --raw -z --no-renames --ignore-submodules=none " + onto + "..HEAD --",
			wantErr: "listing the commits that are not in " + onto,
		},
		{
			name:    "uncommitted changes",
			command: "status --porcelain=v2 -z --untracked-files=no --ignore-submodules=dirty --no-renames",
			wantErr: "looking for uncommitted changes",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			useMock(t, newMock(map[string]resp{testRepo + " " + tt.command: {err: errTest}}))

			err := readyToRebase(t.Context(), testRepo, sharedBranch, onto)

			if !errors.Is(err, errTest) || !strings.Contains(err.Error(), tt.wantErr) {
				t.Errorf("readyToRebase() = %v, want an error with %q", err, tt.wantErr)
			}
		})
	}
}

// TestParseWritesRejectsOtherOutput checks that output which is not that of
// a raw diff does not read as nothing being in the way.
func TestParseWritesRejectsOtherOutput(t *testing.T) {
	t.Parallel()
	for _, raw := range []string{"name\x00", ":000000 100644 0 1 A\x00", "one\x00two\x00"} {
		if writes, err := parseWrites(raw); err == nil {
			t.Errorf("parseWrites(%q) = %v, want an error", raw, writes)
		}
	}
}

// TestSubmodulesReplacedError has git fail to list the submodules, which must not
// read as there being none.
func TestSubmodulesReplacedError(t *testing.T) {
	useMock(t, newMock(map[string]resp{testRepo + " ls-files --stage -z": {err: errTest}}))

	found, err := submodulesReplaced(t.Context(), testRepo, []write{{to: "100644", path: fileShared}})

	if !errors.Is(err, errTest) {
		t.Errorf("submodulesReplaced() = %q, %v, want %v", found, err, errTest)
	}
}

// mkdir makes a directory in mine.
func (e *sharedBranchEnv) mkdir(name string) {
	e.t.Helper()
	if err := os.MkdirAll(filepath.Join(e.mine, name), 0o755); err != nil {
		e.t.Fatal(err)
	}
}

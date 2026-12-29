package git

// What a sync has to leave alone although git itself would not: edits that git
// was told not to look at, ignored files, a staged submodule commit, a commit
// made while it pushed, and a cherry-pick or a revert under way.

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const (
	localExcludes = ".git/info/exclude"
	ownChange     = "own change"
)

// behindOnMainWithTwoFiles has mine on main, one commit behind, with two tracked
// files.
func behindOnMainWithTwoFiles(t *testing.T) *sharedBranchEnv {
	t.Helper()
	e := newSharedBranchEnv(t)
	gitRun(t, e.mine, "checkout", "main")
	writeAndCommit(t, e.mine, fileMine, "mine\n", ownChange)
	gitRun(t, e.mine, "push", "origin", "main")
	e.advanceMain()
	return e
}

// TestSyncRepo_EditsThatGitDoesNotLookAt covers a file marked assume-unchanged.
// A stash leaves its edit out, and the reset would take it
// away, so the sync must not go on.
func TestSyncRepo_EditsThatGitDoesNotLookAt(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		flags []string
	}{
		{name: "assume-unchanged", flags: []string{"--assume-unchanged"}},
		{name: "with skip-worktree too", flags: []string{"--assume-unchanged", "--skip-worktree"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := behindOnMainWithTwoFiles(t)
			gitRun(t, e.mine, append([]string{"update-index"}, append(tt.flags, fileShared)...)...)
			e.write(fileShared, mineEdit)
			// Without another change there is nothing to stash, and no reset.
			e.write(fileMine, mineEdit)

			res, err := SyncRepo(t.Context(), e.mine)

			if err != nil || res.Status != SyncStatusSkipped || !strings.Contains(res.Detail, fileShared) {
				t.Errorf("SyncRepo() = %+v, %v, want it skipped, naming %s", res, err, fileShared)
			}
			assertFile(t, e.mine, fileShared, mineEdit)
			assertFile(t, e.mine, fileMine, mineEdit)
			e.assertNoStash()
		})
	}
}

// TestSyncRepo_UneditedHiddenFilesDoNotStopIt checks that such a mark alone is
// no reason to skip, nor a marked file that is gone.
func TestSyncRepo_UneditedHiddenFilesDoNotStopIt(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		change func(e *sharedBranchEnv)
	}{
		{name: "as committed", change: func(*sharedBranchEnv) {}},
		{name: "deleted", change: func(e *sharedBranchEnv) {
			if err := os.Remove(filepath.Join(e.mine, fileShared)); err != nil {
				e.t.Fatal(err)
			}
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := behindOnMainWithTwoFiles(t)
			gitRun(t, e.mine, "update-index", "--assume-unchanged", fileShared)
			tt.change(e)
			e.write(fileMine, mineEdit)

			res, err := SyncRepo(t.Context(), e.mine)

			if err != nil || res.Status != SyncStatusSynced {
				t.Errorf("SyncRepo() = %+v, %v, want it synced", res, err)
			}
			assertFile(t, e.mine, fileMine, mineEdit)
			assertFile(t, e.mine, fileMain, "main\n")
		})
	}
}

// TestSyncRepo_HiddenFileWithCRLF has a marked file that was committed with CRLF
// endings, which git would now turn into LF when it hashes the file.
func TestSyncRepo_HiddenFileWithCRLF(t *testing.T) {
	t.Parallel()
	const committed = "one\r\ntwo\r\n"
	autocrlf := func(e *sharedBranchEnv) { gitRun(e.t, e.mine, "config", "core.autocrlf", "input") }
	textAuto := func(e *sharedBranchEnv) { e.write(".git/info/attributes", "* text=auto\n") }
	tests := []struct {
		name       string
		setting    func(e *sharedBranchEnv)
		content    string
		wantStatus string
	}{
		{name: "unedited with core.autocrlf", setting: autocrlf, content: committed, wantStatus: SyncStatusSynced},
		{name: "unedited with text=auto", setting: textAuto, content: committed, wantStatus: SyncStatusSynced},
		{name: "edited", setting: autocrlf, content: "three\r\n", wantStatus: SyncStatusSkipped},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := newSharedBranchEnv(t)
			writeAndCommit(t, e.mine, fileMine, committed, "add "+fileMine)
			gitRun(t, e.mine, "push", "origin", "HEAD:main", "HEAD:"+sharedBranch)
			writeAndCommit(t, e.mine, fileWIP, contentWIP, ownChange)
			e.pushFromMain(func() { writeAndCommit(t, e.theirs, fileMain, "main\n", "advance main") })
			tt.setting(e)
			gitRun(t, e.mine, "update-index", "--assume-unchanged", fileMine)
			if tt.content != committed {
				e.write(fileMine, tt.content)
			}

			res, err := SyncRepo(t.Context(), e.mine)

			if err != nil || res.Status != tt.wantStatus {
				t.Errorf("SyncRepo() = %+v, %v, want %s", res, err, tt.wantStatus)
			}
			assertFile(t, e.mine, fileMine, tt.content)
		})
	}
}

// TestSyncRepo_IgnoredFileThatTheUpdateAdds has the update bring a file to a
// path where there is an ignored one, at each place where HEAD moves. Git
// overwrites such a file without a word.
func TestSyncRepo_IgnoredFileThatTheUpdateAdds(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name       string
		file       string
		setup      func(e *sharedBranchEnv)
		wantStatus string
	}{
		{
			name:       "fast-forward of the default branch",
			file:       fileMain,
			setup:      func(e *sharedBranchEnv) { gitRun(e.t, e.mine, "checkout", "main") },
			wantStatus: SyncStatusSkipped,
		},
		{
			name:       "rebase onto the default branch",
			file:       fileMain,
			setup:      func(*sharedBranchEnv) {},
			wantStatus: SyncStatusSkipped,
		},
		{
			name:       "rebase onto the branch on the remote",
			file:       fileTheirs,
			setup:      func(e *sharedBranchEnv) { e.collaboratorPushes(fileTheirs, "theirs\n") },
			wantStatus: SyncStatusSkipped,
		},
		{
			name:       "fast-forward after a merged branch is left",
			file:       fileMain,
			setup:      (*sharedBranchEnv).deleteSharedBranchOnRemote,
			wantStatus: SyncStatusCleaned,
		},
		{
			name: "checkout that leaves a merged branch",
			file: fileMain,
			setup: func(e *sharedBranchEnv) {
				gitRun(e.t, e.mine, "fetch", "origin")
				gitRun(e.t, e.mine, "branch", "-f", "main", "origin/main")
				e.deleteSharedBranchOnRemote()
			},
			wantStatus: SyncStatusFailed,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := newSharedBranchEnv(t)
			e.advanceMain()
			tt.setup(e)
			e.write(localExcludes, tt.file+"\n")
			e.write(tt.file, mineEdit)
			// Also with changes to stash.
			e.write(fileShared, mineEdit)

			res, err := SyncRepo(t.Context(), e.mine)

			if err != nil || res.Status != tt.wantStatus || !strings.Contains(res.Detail, tt.file) {
				t.Errorf("SyncRepo() = %+v, %v, want %s naming the file", res, err, tt.wantStatus)
			}
			assertFile(t, e.mine, tt.file, mineEdit)
			assertFile(t, e.mine, fileShared, mineEdit)
			e.assertNoStash()
		})
	}
}

// TestSyncRepo_IgnoredFilesElsewhereDoNotStopIt checks that an ignored file
// which the update does not write is no reason to skip.
func TestSyncRepo_IgnoredFilesElsewhereDoNotStopIt(t *testing.T) {
	t.Parallel()
	e := newSharedBranchEnv(t)
	e.advanceMain()
	e.write(localExcludes, "*.log\n")
	e.write("build.log", mineEdit)

	res, err := SyncRepo(t.Context(), e.mine)

	if err != nil || res.Status != SyncStatusSynced {
		t.Errorf("SyncRepo() = %+v, %v, want it synced", res, err)
	}
	assertFile(t, e.mine, "build.log", mineEdit)
	assertFile(t, e.mine, fileMain, "main\n")
}

// TestStagedSubmoduleCommitStays has the user commit in a submodule and stage
// that commit in the repository. The sync takes it out of the index for a while,
// and must not take the submodule back with it.
func TestStagedSubmoduleCommitStays(t *testing.T) {
	e := newSubmoduleEnv(t)
	if res, err := SyncRepo(t.Context(), e.mine); err != nil || !syncDone(res, err) {
		t.Fatalf("SyncRepo() = %+v, %v", res, err)
	}
	e.pushToMain(fileMain, "main\n")
	writeAndCommit(t, e.mineLib(), fileMine, "mine\n", ownChange)
	head := gitRun(t, e.mineLib(), "rev-parse", "HEAD")
	gitRun(t, e.mine, "add", libPath)
	// A stash leaves submodules out, so it takes another change to have one.
	e.write(fileShared, mineEdit)
	before := e.status()

	res, err := SyncRepo(t.Context(), e.mine)

	if err != nil || res.Status != SyncStatusSynced || strings.Contains(res.Detail, libPath) {
		t.Errorf("SyncRepo() = %+v, %v, want it synced with nothing to say of the submodule", res, err)
	}
	if got := gitRun(t, e.mineLib(), "rev-parse", "HEAD"); got != head {
		t.Errorf("submodule at %s, want the user's commit %s", got, head)
	}
	if after := e.status(); after != before {
		t.Errorf("status = %q, want %q", after, before)
	}
	assertFile(t, e.mine, fileMain, "main\n")
}

// TestSyncRepo_GitWarnings has git say something on stderr beside its answer.
// That is not part of the answer.
func TestSyncRepo_GitWarnings(t *testing.T) {
	tests := []struct {
		name  string
		setup func(e *sharedBranchEnv)
	}{
		{
			name: "settings that cannot be read",
			setup: func(e *sharedBranchEnv) {
				// The directory the other tests share must stay readable.
				isolateGitEnv(e.t)
				dir := filepath.Join(os.Getenv("XDG_CONFIG_HOME"), "git")
				if err := os.MkdirAll(dir, 0o755); err != nil {
					e.t.Fatal(err)
				}
				if err := os.Chmod(dir, 0); err != nil {
					e.t.Fatal(err)
				}
				e.t.Cleanup(func() { _ = os.Chmod(dir, 0o755) })
				if _, err := os.ReadDir(dir); err == nil {
					e.t.Skip("permissions do not apply to this user")
				}
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newSharedBranchEnv(t)
			e.advanceMain()
			gitRun(t, e.mine, "checkout", "main")
			e.write(fileShared, mineEdit)
			tt.setup(e)

			res, err := SyncRepo(t.Context(), e.mine)

			if err != nil || res.Status != SyncStatusSynced {
				t.Errorf("SyncRepo() = %+v, %v, want it synced", res, err)
			}
			assertFile(t, e.mine, fileShared, mineEdit)
			assertFile(t, e.mine, fileMain, "main\n")
		})
	}
}

// TestRecoverStashesIgnoresABrokenRef has a ref among the auto-stashes that names
// no commit. Git warns of it, and that warning is not an entry to recover.
func TestRecoverStashesIgnoresABrokenRef(t *testing.T) {
	t.Parallel()
	e := newSharedBranchEnv(t)
	dir := filepath.Join(e.mine, ".git", filepath.FromSlash(autoStashRefs))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, dir, "broken", "not a commit\n")

	if left, err := recoverStashes(t.Context(), e.mine); left != nil || err != nil {
		t.Errorf("recoverStashes() = %+v, %v, want nothing to recover", left, err)
	}
}

// TestListAutoStashesTakesOnlyItsOwn checks what is read as an entry.
func TestListAutoStashesTakesOnlyItsOwn(t *testing.T) {
	sha := strings.Repeat("a", 40)
	out := strings.Join([]string{
		"warning: ignoring broken ref " + autoStashRefs + "broken",
		sha + " " + autoStashRefs + "one",
		sha + " refs/heads/main",
		"short " + autoStashRefs + "two",
		sha,
	}, "\n")
	useMock(t, newMock(map[string]resp{
		testRepo + " for-each-ref --format=%(objectname) %(refname) " + autoStashRefs: {output: out},
	}))

	stashes, err := listAutoStashes(t.Context(), testRepo)

	if err != nil || len(stashes) != 1 || stashes[0].ref != autoStashRefs+"one" || stashes[0].sha != sha {
		t.Errorf("listAutoStashes() = %+v, %v, want the one entry", stashes, err)
	}
}

// TestFailedPushKeepsACommitMadeMeanwhile has the user commit while the sync
// pushes the rebased branch. Backing out must not take the branch off that
// commit.
func TestFailedPushKeepsACommitMadeMeanwhile(t *testing.T) {
	t.Parallel()
	e := newSharedBranchEnv(t)
	writeAndCommit(t, e.mine, fileMine, "mine\n", ownChange)
	e.advanceMain()
	routeRunner(t, &hookRunner{Runner: execRunner{}, dir: e.mine, before: func(args []string) (bool, string, error) {
		if args[0] != "push" {
			return false, "", nil
		}
		writeAndCommit(t, e.mine, fileWIP, contentWIP, "made during the push")
		return true, "rejected", errTest
	}})

	res, err := SyncRepo(t.Context(), e.mine)

	if err != nil || res.Status != SyncStatusFailed || !strings.Contains(res.Detail, "could not revert") {
		t.Errorf("SyncRepo() = %+v, %v, want it to say that the branch stays rebased", res, err)
	}
	if subject := gitRun(t, e.mine, "log", "-1", "--format=%s"); subject != "made during the push" {
		t.Errorf("HEAD is %q, want the commit made during the push", subject)
	}
	assertFile(t, e.mine, fileWIP, contentWIP)
}

// TestSyncRepo_SkipsAnOperationUnderWay covers what git keeps a state file for.
func TestSyncRepo_SkipsAnOperationUnderWay(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"MERGE_HEAD", "CHERRY_PICK_HEAD", "REVERT_HEAD"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			e := newSharedBranchEnv(t)
			e.advanceMain()
			head := e.head()
			writeTestFile(t, filepath.Join(e.mine, ".git"), name, head+"\n")

			res, err := SyncRepo(t.Context(), e.mine)

			if err != nil || res.Status != SyncStatusSkipped || !strings.Contains(res.Detail, "in progress") {
				t.Errorf("SyncRepo() = %+v, %v, want it skipped", res, err)
			}
			if e.head() != head {
				t.Errorf("HEAD = %s, want %s", e.head(), head)
			}
		})
	}
}

// TestNothingHidden covers the kinds of file that can have the mark.
func TestNothingHidden(t *testing.T) {
	t.Parallel()
	const link = "link"
	replace := func(e *sharedBranchEnv, name string, put func(path string) error) {
		path := filepath.Join(e.mine, name)
		if err := os.Remove(path); err != nil {
			e.t.Fatal(err)
		}
		if err := put(path); err != nil {
			e.t.Fatal(err)
		}
	}
	tests := []struct {
		name    string
		change  func(e *sharedBranchEnv)
		wantErr string
	}{
		{name: "nothing changed", change: func(*sharedBranchEnv) {}},
		{name: "file edited", change: func(e *sharedBranchEnv) { e.write(fileShared, mineEdit) }, wantErr: fileShared},
		{
			name: "file replaced by a directory",
			change: func(e *sharedBranchEnv) {
				replace(e, fileShared, func(path string) error { return os.Mkdir(path, 0o755) })
			},
			wantErr: fileShared,
		},
		{
			name: "link points elsewhere",
			change: func(e *sharedBranchEnv) {
				replace(e, link, func(path string) error { return os.Symlink(fileMine, path) })
			},
			wantErr: link,
		},
		{
			name: "link replaced by a file",
			change: func(e *sharedBranchEnv) {
				replace(e, link, func(path string) error { return os.WriteFile(path, []byte(mineEdit), 0o644) })
			},
			wantErr: link,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := newSharedBranchEnv(t)
			if err := os.Symlink(fileShared, filepath.Join(e.mine, link)); err != nil {
				t.Skipf("no symbolic links here: %v", err)
			}
			gitRun(t, e.mine, "add", link)
			gitRun(t, e.mine, "commit", "-m", "a link")
			gitRun(t, e.mine, "update-index", "--assume-unchanged", fileShared, link)
			tt.change(e)

			err := nothingHidden(t.Context(), e.mine)

			if (err == nil) != (tt.wantErr == "") || (err != nil && !strings.Contains(err.Error(), tt.wantErr+" is marked")) {
				t.Errorf("nothingHidden() = %v, want it to name %q", err, tt.wantErr)
			}
		})
	}
}

// TestHiddenEditThatTheUpdateChanges has the mark on the only edited file, so
// that nothing is stashed, and upstream change that file. Git refuses by itself.
func TestHiddenEditThatTheUpdateChanges(t *testing.T) {
	t.Parallel()
	e := newSharedBranchEnv(t)
	e.pushToMain(fileShared, upstreamEdit)
	gitRun(t, e.mine, "checkout", "main")
	gitRun(t, e.mine, "update-index", "--assume-unchanged", fileShared)
	e.write(fileShared, mineEdit)

	res, err := SyncRepo(t.Context(), e.mine)

	if err != nil || res.Status != SyncStatusSkipped || !strings.Contains(res.Detail, fileShared) {
		t.Errorf("SyncRepo() = %+v, %v, want it skipped, naming %s", res, err, fileShared)
	}
	assertFile(t, e.mine, fileShared, mineEdit)
}

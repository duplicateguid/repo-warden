package git

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const (
	libPath   = "vendor/my lib"
	deepPath  = libPath + "/deep"
	fileLib   = "lib.txt"
	fileOther = "other.txt"
	libOld    = "one\n"
	libNew    = "two\n"
	subEdit   = "edited in the submodule\n"
)

// submoduleEnv is a sharedBranchEnv on main in which upstream moved a submodule,
// itself with one inside that moved too, to a new commit that mine does not have yet.
type submoduleEnv struct {
	*sharedBranchEnv
	lib string
}

func newSubmoduleEnv(t *testing.T) *submoduleEnv {
	t.Helper()
	isolateGitEnv(t)
	e := &submoduleEnv{sharedBranchEnv: newSharedBranchEnv(t)}
	gitRun(t, e.mine, "config", "--global", "protocol.file.allow", "always")
	root := t.TempDir()
	deep := filepath.Join(root, "deep")
	e.lib = filepath.Join(root, "lib")
	for _, dir := range []string{deep, e.lib} {
		gitRun(t, root, "init", "-b", "main", dir)
		writeAndCommit(t, dir, fileLib, libOld, "one")
		writeAndCommit(t, dir, fileOther, libOld, "other")
	}
	gitRun(t, e.lib, "submodule", "add", deep, "deep")
	gitRun(t, e.lib, "commit", "-m", "deep")

	for _, dir := range []string{e.mine, e.theirs} {
		gitRun(t, dir, "checkout", "main")
	}
	gitRun(t, e.theirs, "submodule", "add", e.lib, libPath)
	gitRun(t, e.theirs, "commit", "-m", "add the library")
	gitRun(t, e.theirs, "push", "origin", "main")
	gitRun(t, e.mine, "pull", "--ff-only")
	gitRun(t, e.mine, "submodule", "update", "--init", "--recursive")
	gitRun(t, e.mine, "config", "--global", recurseOption, "true")

	writeAndCommit(t, deep, fileLib, libNew, "two")
	gitRun(t, filepath.Join(e.lib, "deep"), "pull", "origin", "main")
	gitRun(t, e.lib, "add", "deep")
	writeAndCommit(t, e.lib, fileLib, libNew, "two")
	gitRun(t, filepath.Join(e.theirs, libPath), "pull", "origin", "main")
	gitRun(t, e.theirs, "commit", "-am", "bump the library")
	gitRun(t, e.theirs, "push", "origin", "main")
	return e
}

func (e *submoduleEnv) mineLib() string { return filepath.Join(e.mine, libPath) }

func (e *submoduleEnv) status() string {
	e.t.Helper()
	return gitRun(e.t, e.mine, "status", "--porcelain")
}

// TestSubmodulesFollowAnUpdate checks that a sync and a pull leave submodules at
// the commits the repository records, for `arc amend` would commit others.
func TestSubmodulesFollowAnUpdate(t *testing.T) {
	sync := func(t *testing.T, repo string) {
		if res, err := SyncRepo(t.Context(), repo); err != nil || !syncDone(res, err) {
			t.Errorf("SyncRepo() = %+v, %v", res, err)
		}
	}
	pull := func(t *testing.T, repo string) {
		if err := Pull(t.Context(), repo); err != nil {
			t.Errorf("Pull() = %v", err)
		}
	}
	localCommit := func(e *submoduleEnv) { writeAndCommit(e.t, e.mine, fileMine, "mine\n", "own change") }
	tests := []struct {
		name   string
		setup  func(e *submoduleEnv)
		update func(t *testing.T, repo string)
	}{
		{name: "sync of the default branch", update: sync},
		{
			name: "sync of a task branch",
			setup: func(e *submoduleEnv) {
				gitRun(e.t, e.mine, "checkout", "-b", "task")
				localCommit(e)
				gitRun(e.t, e.mine, "push", "-u", "origin", "task")
			},
			update: sync,
		},
		{
			name: "sync of a merged branch",
			setup: func(e *submoduleEnv) {
				gitRun(e.t, e.mine, "checkout", "-b", "task")
				gitRun(e.t, e.mine, "push", "-u", "origin", "task")
				gitRun(e.t, e.theirs, "push", "origin", "--delete", "task")
			},
			update: sync,
		},
		{name: "pull that fast-forwards", update: pull},
		{
			name: "pull that rebases",
			setup: func(e *submoduleEnv) {
				localCommit(e)
				gitRun(e.t, e.mine, "config", "pull.rebase", "true")
			},
			update: pull,
		},
		{
			name: "pull that merges",
			setup: func(e *submoduleEnv) {
				localCommit(e)
				gitRun(e.t, e.mine, "config", "pull.rebase", "false")
			},
			update: pull,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newSubmoduleEnv(t)
			if tt.setup != nil {
				tt.setup(e)
			}
			tt.update(t, e.mine)
			assertFile(t, e.mineLib(), fileLib, libNew)
			if status := e.status(); status != "" {
				t.Errorf("status = %q, want the submodule at the recorded commit", status)
			}
		})
	}
}

// TestUpdatesKeepSubmoduleWork has something in a submodule that only the user
// has, at each place where git would overwrite it.
func TestUpdatesKeepSubmoduleWork(t *testing.T) {
	tests := []struct {
		name  string
		setup func(e *submoduleEnv)
	}{
		{name: "default branch"},
		{
			// It had the new commit already, so the checkout of main goes back,
			// and git's own would discard the edit there.
			name: "merged branch, which is left with a checkout",
			setup: func(e *submoduleEnv) {
				gitRun(e.t, e.mine, "fetch", "origin")
				gitRun(e.t, e.mine, "checkout", "-b", "task", "origin/main")
				gitRun(e.t, e.mine, "submodule", "update", "--init", "--recursive")
				gitRun(e.t, e.mine, "push", "-u", "origin", "task")
				gitRun(e.t, e.theirs, "push", "origin", "--delete", "task")
			},
		},
		{
			// The rebase conflicts, and the branch is reset.
			name: "task branch that is put back",
			setup: func(e *submoduleEnv) {
				gitRun(e.t, e.mine, "checkout", "-b", "task")
				writeAndCommit(e.t, e.mine, fileMain, "mine\n", "own change")
				gitRun(e.t, e.mine, "push", "-u", "origin", "task")
				writeAndCommit(e.t, e.theirs, fileMain, "theirs\n", "their change")
				gitRun(e.t, e.theirs, "push", "origin", "main")
				gitRun(e.t, e.theirs, "fetch")
				gitRun(e.t, e.theirs, "checkout", "task")
				writeAndCommit(e.t, e.theirs, fileTheirs, "theirs\n", "on the branch")
				gitRun(e.t, e.theirs, "push", "origin", "task")
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newSubmoduleEnv(t)
			if tt.setup != nil {
				tt.setup(e)
			}
			writeTestFile(t, e.mineLib(), fileOther, subEdit)
			writeTestFile(t, filepath.Join(e.mine, deepPath), fileOther, subEdit)
			// Also with changes to stash.
			e.write(fileShared, mineEdit)

			res, err := SyncRepo(t.Context(), e.mine)

			if err != nil {
				t.Errorf("SyncRepo() = %+v, %v", res, err)
			}
			assertFile(t, e.mineLib(), fileOther, subEdit)
			assertFile(t, filepath.Join(e.mine, deepPath), fileOther, subEdit)
			assertFile(t, e.mine, fileShared, mineEdit)
		})
	}
}

// TestSubmoduleUpdateThatCannotGoAhead has an edit in the way of the new commit.
func TestSubmoduleUpdateThatCannotGoAhead(t *testing.T) {
	e := newSubmoduleEnv(t)
	writeTestFile(t, e.mineLib(), fileLib, subEdit)

	res, err := SyncRepo(t.Context(), e.mine)

	if err != nil || res.Status != SyncStatusFailed || !strings.Contains(res.Detail, "submodules were not updated") {
		t.Errorf("SyncRepo() = %+v, %v, want it to say that the submodule stayed behind", res, err)
	}
	assertFile(t, e.mineLib(), fileLib, subEdit)
}

// TestSubmodulesTheUserMovedStay covers a submodule with a commit of the user's
// that the repository does not record yet, and a nested one.
func TestSubmodulesTheUserMovedStay(t *testing.T) {
	for _, path := range []string{libPath, deepPath} {
		t.Run(path, func(t *testing.T) {
			e := newSubmoduleEnv(t)
			dir := filepath.Join(e.mine, path)
			writeAndCommit(t, dir, fileMine, "mine\n", "own change")
			head := gitRun(t, dir, "rev-parse", "HEAD")

			for _, sync := range []string{"first", "next"} {
				res, err := SyncRepo(t.Context(), e.mine)
				if err != nil || !syncDone(res, err) || !strings.Contains(res.Detail, "left as is: "+libPath) {
					t.Errorf("%s SyncRepo() = %+v, %v, want it to name the submodule", sync, res, err)
				}
			}
			if got := gitRun(t, dir, "rev-parse", "HEAD"); got != head {
				t.Errorf("submodule at %s, want the user's commit %s", got, head)
			}
		})
	}
}

// TestSubmodulesThatAreNotCheckedOut checks that an update clones nothing: not a
// submodule the user never checked out, and not one that it adds.
func TestSubmodulesThatAreNotCheckedOut(t *testing.T) {
	e := newSubmoduleEnv(t)
	e.mine = filepath.Join(t.TempDir(), "mine")
	gitRun(t, e.theirs, "clone", e.remote, e.mine)
	gitRun(t, e.mine, "config", "--global", recurseOption, "true")
	gitRun(t, e.theirs, "submodule", "add", e.lib, "added")
	gitRun(t, e.theirs, "commit", "-m", "another one")
	gitRun(t, e.theirs, "push", "origin", "main")

	if res, err := SyncRepo(t.Context(), e.mine); err != nil || !syncDone(res, err) {
		t.Errorf("SyncRepo() = %+v, %v", res, err)
	}
	for _, dir := range []string{"added", libPath} {
		if _, err := os.Stat(filepath.Join(e.mine, dir, fileLib)); err == nil {
			t.Errorf("%s was cloned", dir)
		}
	}
}

// TestSubmodulesStayWithoutTheSetting checks that git's default is kept.
func TestSubmodulesStayWithoutTheSetting(t *testing.T) {
	e := newSubmoduleEnv(t)
	gitRun(t, e.mine, "config", recurseOption, "false")
	if err := Pull(t.Context(), e.mine); err != nil {
		t.Errorf("Pull() = %v", err)
	}
	assertFile(t, e.mineLib(), fileLib, libOld)
}

func TestSubmodulesUnknown(t *testing.T) {
	const (
		setting = testRepo + " config --get --type=bool submodule.recurse"
		status  = testRepo + " submodule status --recursive"
	)
	for name, mock := range map[string]map[string]resp{
		"setting": {setting: {err: errStopped}},
		"state":   {setting: {output: "true"}, status: {err: errStopped}},
	} {
		t.Run(name, func(t *testing.T) {
			useMock(t, newMock(mock))
			err := ReadSubmodules(t.Context(), DefaultRunner(), testRepo).Update(t.Context())
			if err == nil || !strings.Contains(err.Error(), "submodules were not updated") {
				t.Errorf("Update() = %v, want it to say that nothing was updated", err)
			}
		})
	}
}

func TestSubmoduleStates(t *testing.T) {
	const output = "1a a (heads/main)\n+2b a/deep one (v1(rc))\n-3c with space\nU4d plain\n\n"
	useMock(t, newMock(map[string]resp{testRepo + " submodule status --recursive": {output: output}}))
	got, err := (&Submodules{runner: DefaultRunner(), repoPath: testRepo}).states(t.Context())
	want := []submoduleState{
		{mark: '1', path: "a", top: "a"},
		{mark: '+', path: "a/deep one", top: "a"},
		{mark: '-', path: "with space", top: "with space"},
		{mark: 'U', path: "plain", top: "plain"},
	}
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("states() = %+v, %v, want %+v", got, err, want)
	}
}

// TestKeptRebaseAcceptFollowsSubmodules has upstream move a submodule in the
// update that conflicts: Accept brings it along, as a sync does.
func TestKeptRebaseAcceptFollowsSubmodules(t *testing.T) {
	e := newSubmoduleEnv(t)
	gitRun(t, e.mine, "checkout", "-b", sharedBranch+"-task")
	writeAndCommit(t, e.mine, fileMine, ownEdit, ownChange)
	gitRun(t, e.mine, "push", "-u", "origin", sharedBranch+"-task")
	writeAndCommit(t, e.theirs, fileMine, upstreamEdit, "upstream change")
	gitRun(t, e.theirs, "push", "origin", "main")
	kept := e.keep()
	e.resolve(kept, fileMine, resolvedEdit)

	res, err := kept.Accept(t.Context())

	if err != nil || res.Status != SyncStatusSynced || !res.Changed {
		t.Fatalf("Accept() = %+v, %v, want it synced", res, err)
	}
	assertFile(t, e.mineLib(), fileLib, libNew)
	if status := e.status(); status != "" {
		t.Errorf("status = %q, want the submodule at the recorded commit", status)
	}
}

// TestKeptRebaseFollowSubmodules has an update that cannot be told or done.
func TestKeptRebaseFollowSubmodules(t *testing.T) {
	stopped, cancel := context.WithCancel(t.Context())
	cancel()
	tests := []struct {
		name   string
		ctx    context.Context
		noted  KeptSubmodules
		answer error
		want   string
	}{
		{name: "setting off", ctx: t.Context(), want: SyncStatusSynced},
		{name: "not known", ctx: t.Context(), noted: KeptSubmodules{Follow: true, Unknown: "git failed"}, want: SyncStatusFailed},
		{name: "interrupted", ctx: stopped, noted: KeptSubmodules{Follow: true}, answer: errStopped, want: SyncStatusFailed},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			useMock(t, newMock(map[string]resp{testRepo + " submodule status --recursive": {err: tt.answer}}))
			kept := &KeptRebase{RepoPath: testRepo, Submodules: tt.noted}
			got := kept.followSubmodules(tt.ctx, &SyncResult{Status: SyncStatusSynced, Detail: "rebased"})
			if got.Status != tt.want || !strings.HasPrefix(got.Detail, "rebased") {
				t.Errorf("followSubmodules() = %+v, want %s", got, tt.want)
			}
		})
	}
}

package git

// Files that a rebase would overwrite and that git does not list as ignored: one
// that only an uncommitted rule keeps from being ignored, one in a repository of
// its own, and one where a submodule is added.

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

const (
	nestedRepo    = "vendor/lib"
	nestedFile    = nestedRepo + "/file.txt"
	submodulePath = "module"
	gitIgnoreFile = ".gitignore"
)

// commitSubmodule has the clone at dir commit a submodule, without checking it
// out.
func (e *sharedBranchEnv) commitSubmodule(dir string) {
	e.t.Helper()
	gitRun(e.t, dir, "update-index", "--add", "--cacheinfo", "160000,"+e.head()+","+submodulePath)
	gitRun(e.t, dir, "commit", "--date", nextAuthorDate(), "-m", "add "+submodulePath)
}

// addThenDropSubmodule leaves a submodule that neither end of two commits of mine
// has, and nothing at its path.
func (e *sharedBranchEnv) addThenDropSubmodule() {
	e.t.Helper()
	e.commitSubmodule(e.mine)
	e.untrack(e.mine, submodulePath)
	if err := os.RemoveAll(filepath.Join(e.mine, submodulePath)); err != nil {
		e.t.Fatal(err)
	}
}

// mainAddsForced has main add name, even if a rule there ignores it.
func (e *sharedBranchEnv) mainAddsForced(name string) {
	e.t.Helper()
	e.pushFromMain(func() { e.addForced(name) })
}

func (e *sharedBranchEnv) addForced(name string) {
	e.t.Helper()
	if err := os.MkdirAll(filepath.Dir(filepath.Join(e.theirs, name)), 0o755); err != nil {
		e.t.Fatal(err)
	}
	writeTestFile(e.t, e.theirs, name, upstreamEdit)
	gitRun(e.t, e.theirs, "add", "-f", name)
	gitRun(e.t, e.theirs, "commit", "-m", "add "+name)
}

// commitIgnoreRule has every branch ignore fileEnv, and mine have a commit to
// replay.
func (e *sharedBranchEnv) commitIgnoreRule() {
	e.t.Helper()
	writeAndCommit(e.t, e.mine, gitIgnoreFile, fileEnv+"\n", "ignore "+fileEnv)
	gitRun(e.t, e.mine, "push", "origin", "HEAD:main", "HEAD:"+sharedBranch)
	gitRun(e.t, e.theirs, "pull", "--ff-only")
	writeAndCommit(e.t, e.mine, fileMine, "mine\n", ownChange)
}

// nest makes the directory of nestedFile a repository, which mine ignores.
func (e *sharedBranchEnv) nest() {
	e.t.Helper()
	e.write(localExcludes, "vendor/\n")
	e.mkdir(nestedRepo)
	gitRun(e.t, e.mine, "init", nestedRepo)
}

// TestSyncRepo_FileInTheWayOfARebase has a file that only the user has at a path
// that a rebase writes.
func TestSyncRepo_FileInTheWayOfARebase(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		setup func(e *sharedBranchEnv)
		// file is the one to keep, and named what the result names.
		file, named string
	}{
		{
			// The stash puts the committed rule back, which ignores the file again.
			name: "the rule that ignores it is edited out, onto the default branch",
			setup: func(e *sharedBranchEnv) {
				e.commitIgnoreRule()
				e.mainAddsForced(fileEnv)
				e.write(gitIgnoreFile, "")
			},
			file: fileEnv, named: fileEnv,
		},
		{
			name: "the rule that ignores it is edited out, onto the branch on the remote",
			setup: func(e *sharedBranchEnv) {
				e.commitIgnoreRule()
				e.addForced(fileEnv)
				gitRun(e.t, e.theirs, "push", "origin", sharedBranch)
				e.write(gitIgnoreFile, "")
			},
			file: fileEnv, named: fileEnv,
		},
		{
			name: "in a nested repository, added by the new base",
			setup: func(e *sharedBranchEnv) {
				writeAndCommit(e.t, e.mine, fileMine, "mine\n", ownChange)
				e.mainAddsForced(nestedFile)
				e.nest()
			},
			file: nestedFile, named: nestedRepo,
		},
		{
			name: "in a nested repository with a commit, added by the new base",
			setup: func(e *sharedBranchEnv) {
				writeAndCommit(e.t, e.mine, fileMine, "mine\n", ownChange)
				e.mainAddsForced(nestedFile)
				e.nest()
				writeAndCommit(e.t, filepath.Join(e.mine, nestedRepo), filepath.Base(nestedFile), "nested\n", "nested")
			},
			file: nestedFile, named: nestedRepo,
		},
		{
			name: "in a nested repository, written by a replayed commit",
			setup: func(e *sharedBranchEnv) {
				e.mkdir(nestedRepo)
				e.addThenUntrack(e.mine, nestedFile)
				e.advanceMain()
				e.nest()
			},
			file: nestedFile, named: nestedRepo,
		},
		{
			name: "in a repository inside a nested one",
			setup: func(e *sharedBranchEnv) {
				writeAndCommit(e.t, e.mine, fileMine, "mine\n", ownChange)
				e.mainAddsForced(nestedFile)
				e.nest()
				gitRun(e.t, e.mine, "init", filepath.Dir(nestedRepo))
			},
			file: nestedFile, named: filepath.Dir(nestedRepo),
		},
		{
			name: "where the new base adds a submodule",
			setup: func(e *sharedBranchEnv) {
				writeAndCommit(e.t, e.mine, fileMine, "mine\n", ownChange)
				e.pushFromMain(func() { e.commitSubmodule(e.theirs) })
				e.write(localExcludes, submodulePath+"\n")
			},
			file: submodulePath, named: submodulePath,
		},
		{
			name: "where a replayed commit adds a submodule",
			setup: func(e *sharedBranchEnv) {
				e.addThenDropSubmodule()
				e.advanceMain()
				e.write(localExcludes, submodulePath+"\n")
			},
			file: submodulePath, named: submodulePath,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := newSharedBranchEnv(t)
			tt.setup(e)
			e.write(tt.file, envEdit)

			e.assertSkippedNaming(tt.named, tt.file, envEdit)
		})
	}
}

// TestSyncRepo_SymlinkWhereASubmoduleIsAdded has an ignored link to a directory,
// which git removes as it does a file.
func TestSyncRepo_SymlinkWhereASubmoduleIsAdded(t *testing.T) {
	t.Parallel()
	e := newSharedBranchEnv(t)
	writeAndCommit(t, e.mine, fileMine, "mine\n", ownChange)
	e.pushFromMain(func() { e.commitSubmodule(e.theirs) })
	e.write(localExcludes, submodulePath+"\n")
	target := t.TempDir()
	writeTestFile(t, target, fileEnv, envEdit)
	if err := os.Symlink(target, filepath.Join(e.mine, submodulePath)); err != nil {
		t.Fatal(err)
	}

	e.assertSkippedNaming(submodulePath, submodulePath+"/"+fileEnv, envEdit)
}

// TestSyncRepo_SymlinkAboveAnAddedSubmodule has an ignored link in the place of
// the directory that a new submodule is in, with a directory behind it.
func TestSyncRepo_SymlinkAboveAnAddedSubmodule(t *testing.T) {
	t.Parallel()
	e := newSharedBranchEnv(t)
	writeAndCommit(t, e.mine, fileMine, "mine\n", ownChange)
	e.pushFromMain(func() {
		gitRun(t, e.theirs, "update-index", "--add", "--cacheinfo", "160000,"+e.head()+",deps/lib")
		gitRun(t, e.theirs, "commit", "-m", "add deps/lib")
	})
	e.write(localExcludes, "deps\n")
	target := t.TempDir()
	if err := os.Mkdir(filepath.Join(target, "lib"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, filepath.Join(target, "lib"), fileEnv, envEdit)
	if err := os.Symlink(target, filepath.Join(e.mine, "deps")); err != nil {
		t.Fatal(err)
	}

	e.assertSkippedNaming("deps", "deps/lib/"+fileEnv, envEdit)
}

// TestSyncRepo_NotInTheWayOfARebase has files that git does not track near the
// paths that a rebase writes, but not at them.
func TestSyncRepo_NotInTheWayOfARebase(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		setup func(e *sharedBranchEnv)
		file  string
	}{
		{
			name: "a nested repository elsewhere",
			setup: func(e *sharedBranchEnv) {
				writeAndCommit(e.t, e.mine, fileMine, "mine\n", ownChange)
				e.mainAddsForced("vendor/other/file.txt")
				e.nest()
			},
			file: nestedFile,
		},
		{
			name: "beside a tracked file in a directory with a repository",
			setup: func(e *sharedBranchEnv) {
				e.mkdir(nestedRepo)
				writeAndCommit(e.t, e.mine, nestedFile, "mine\n", ownChange)
				e.advanceMain()
				e.nest()
			},
			file: nestedRepo + "/beside.txt",
		},
		{
			name: "an ignored directory where the new base adds a submodule",
			setup: func(e *sharedBranchEnv) {
				writeAndCommit(e.t, e.mine, fileMine, "mine\n", ownChange)
				e.pushFromMain(func() { e.commitSubmodule(e.theirs) })
				e.write(localExcludes, submodulePath+"\n")
				e.mkdir(submodulePath)
			},
			file: submodulePath + "/file.txt",
		},
		{
			name: "an ignored directory where a replayed commit adds a submodule",
			setup: func(e *sharedBranchEnv) {
				e.addThenDropSubmodule()
				e.advanceMain()
				e.write(localExcludes, submodulePath+"\n")
				e.mkdir(submodulePath)
			},
			file: submodulePath + "/file.txt",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := newSharedBranchEnv(t)
			tt.setup(e)
			e.write(tt.file, envEdit)

			res, err := SyncRepo(t.Context(), e.mine)

			if err != nil || res.Status != SyncStatusSynced {
				t.Errorf("SyncRepo() = %+v, %v, want it synced", res, err)
			}
			assertFile(t, e.mine, tt.file, envEdit)
			e.assertNoStash()
		})
	}
}

// TestUntrackedAt_NestedRepositoryError has git fail when it is asked about a
// nested repository only, which must not read as nothing being in the way.
func TestUntrackedAt_NestedRepositoryError(t *testing.T) {
	t.Parallel()
	e := newSharedBranchEnv(t)
	e.nest()
	e.write(nestedFile, envEdit)
	routeRunner(t, &hookRunner{Runner: execRunner{}, dir: e.mine, before: func(args []string) (bool, string, error) {
		return args[len(args)-1] == literalPath+nestedRepo, "", errTest
	}})

	if found, err := untrackedAt(t.Context(), e.mine, []string{nestedFile}); !errors.Is(err, errTest) {
		t.Errorf("untrackedAt() = %q, %v, want %v", found, err, errTest)
	}
}

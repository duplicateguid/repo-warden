package git

// Work in a checked-out submodule that a rebase would replace by something else.
// Git does not list what is in a submodule, neither as untracked nor in a stash.

import (
	"os"
	"path/filepath"
	"testing"
)

const (
	submoduleFile = "lib.txt"
	submoduleWork = "work.txt"
	nestedModule  = "deps/lib"
	namedModule   = submodulePath + " is a submodule here"
)

// initRepository makes name in mine a repository with one commit.
func (e *sharedBranchEnv) initRepository(name string) {
	e.t.Helper()
	e.mkdir(name)
	gitRun(e.t, e.mine, "init", name)
	writeAndCommit(e.t, filepath.Join(e.mine, name), submoduleFile, "lib\n", "lib")
}

// addModule has mine commit the repository at name as a submodule.
func (e *sharedBranchEnv) addModule(name string) {
	e.t.Helper()
	e.initRepository(name)
	e.write(".gitmodules", "[submodule \""+name+"\"]\n\tpath = "+name+"\n\turl = ./"+name+"\n")
	gitRun(e.t, e.mine, "add", ".gitmodules", name)
	gitRun(e.t, e.mine, "commit", "--date", nextAuthorDate(), "-m", "add "+name)
}

// publish puts what mine has on both branches of the remote.
func (e *sharedBranchEnv) publish() {
	e.t.Helper()
	gitRun(e.t, e.mine, "push", "origin", "HEAD:main", "HEAD:"+sharedBranch)
	gitRun(e.t, e.theirs, "pull", "--ff-only")
}

func (e *sharedBranchEnv) seedModule(name string) {
	e.t.Helper()
	e.addModule(name)
	e.publish()
}

// replaceIn has the clone at dir commit what write puts where name was.
func (e *sharedBranchEnv) replaceIn(dir, name string, write func(path string) error) {
	e.t.Helper()
	gitRun(e.t, dir, "rm", "-r", "--cached", name)
	path := filepath.Join(dir, name)
	if err := os.RemoveAll(path); err != nil {
		e.t.Fatal(err)
	}
	if err := write(path); err != nil {
		e.t.Fatal(err)
	}
	gitRun(e.t, dir, "add", "-f", name)
	gitRun(e.t, dir, "commit", "--date", nextAuthorDate(), "-m", "replace "+name)
}

func asFile(path string) error { return os.WriteFile(path, []byte(upstreamEdit), 0o644) }

func asLink(path string) error { return os.Symlink(fileShared, path) }

func asDirectory(path string) error {
	if err := os.MkdirAll(path, 0o755); err != nil {
		return err
	}
	return asFile(filepath.Join(path, submoduleFile))
}

// theyReplace has the collaborator replace name on branch.
func (e *sharedBranchEnv) theyReplace(branch, name string, write func(string) error) {
	e.t.Helper()
	if branch == sharedBranch {
		e.replaceIn(e.theirs, name, write)
		gitRun(e.t, e.theirs, "push", "origin", sharedBranch)
		return
	}
	e.pushFromMain(func() { e.replaceIn(e.theirs, name, write) })
}

// TestSyncRepo_SubmoduleThatARebaseReplaces has uncommitted work in a submodule
// that a rebase would turn into something else.
func TestSyncRepo_SubmoduleThatARebaseReplaces(t *testing.T) {
	t.Parallel()
	replaced := func(branch string, write func(string) error) func(e *sharedBranchEnv) {
		return func(e *sharedBranchEnv) {
			e.seedModule(submodulePath)
			writeAndCommit(e.t, e.mine, fileMine, "mine\n", ownChange)
			e.theyReplace(branch, submodulePath, write)
		}
	}
	tests := []struct {
		name  string
		setup func(e *sharedBranchEnv)
		// module is the submodule that holds the work, submodulePath when empty.
		module string
	}{
		{name: "by a symlink, onto the default branch", setup: replaced("main", asLink)},
		{name: "by a symlink, onto the branch on the remote", setup: replaced(sharedBranch, asLink)},
		{name: "by a file, onto the default branch", setup: replaced("main", asFile)},
		{name: "by a file, onto the branch on the remote", setup: replaced(sharedBranch, asFile)},
		{name: "by a vendored directory", setup: replaced("main", asDirectory)},
		{
			name: "with its git directory in that of the repository",
			setup: func(e *sharedBranchEnv) {
				replaced("main", asFile)(e)
				gitRun(e.t, e.mine, "submodule", "absorbgitdirs")
			},
		},
		{
			name: "by a vendored directory that a rule ignores",
			setup: func(e *sharedBranchEnv) {
				replaced("main", asDirectory)(e)
				e.write(localExcludes, submodulePath+"/\n")
			},
		},
		{
			name: "by a file in place of the directory above it",
			setup: func(e *sharedBranchEnv) {
				e.seedModule(nestedModule)
				writeAndCommit(e.t, e.mine, fileMine, "mine\n", ownChange)
				e.pushFromMain(func() {
					gitRun(e.t, e.theirs, "rm", "-r", "--cached", nestedModule)
					if err := os.RemoveAll(filepath.Join(e.theirs, "deps")); err != nil {
						e.t.Fatal(err)
					}
					writeAndCommit(e.t, e.theirs, "deps", upstreamEdit, "replace deps")
				})
			},
			module: nestedModule,
		},
		{
			name: "back to the symlink that the branch had replaced",
			setup: func(e *sharedBranchEnv) {
				if err := asLink(filepath.Join(e.mine, submodulePath)); err != nil {
					e.t.Fatal(err)
				}
				gitRun(e.t, e.mine, "add", submodulePath)
				gitRun(e.t, e.mine, "commit", "-m", "add link")
				e.publish()
				gitRun(e.t, e.mine, "rm", submodulePath)
				e.addModule(submodulePath)
				e.advanceMain()
			},
		},
		{
			name: "back to the vendored directory that the branch had replaced",
			setup: func(e *sharedBranchEnv) {
				if err := asDirectory(filepath.Join(e.mine, submodulePath)); err != nil {
					e.t.Fatal(err)
				}
				gitRun(e.t, e.mine, "add", submodulePath)
				gitRun(e.t, e.mine, "commit", "-m", "vendor")
				e.publish()
				gitRun(e.t, e.mine, "rm", "-r", submodulePath)
				e.addModule(submodulePath)
				e.advanceMain()
				e.write(localExcludes, submodulePath+"/\n")
			},
		},
		{
			// Neither end of the replayed commits has anything but the submodule.
			name: "by a file in a replayed commit only",
			setup: func(e *sharedBranchEnv) {
				e.seedModule(submodulePath)
				module, aside := filepath.Join(e.mine, submodulePath), filepath.Join(e.t.TempDir(), "aside")
				if err := os.Rename(module, aside); err != nil {
					e.t.Fatal(err)
				}
				writeAndCommit(e.t, e.mine, submodulePath, "file\n", ownChange)
				if err := os.Remove(module); err != nil {
					e.t.Fatal(err)
				}
				if err := os.Rename(aside, module); err != nil {
					e.t.Fatal(err)
				}
				gitRun(e.t, e.mine, "add", submodulePath)
				gitRun(e.t, e.mine, "commit", "--date", nextAuthorDate(), "-m", "submodule again")
				e.advanceMain()
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := newSharedBranchEnv(t)
			tt.setup(e)
			module, named := submodulePath, namedModule
			if tt.module != "" {
				module, named = tt.module, tt.module+" is a submodule here"
			}
			e.write(module+"/"+submoduleFile, mineEdit)
			e.write(module+"/"+submoduleWork, envEdit)

			e.assertSkippedNaming(named, module+"/"+submoduleWork, envEdit)

			assertFile(t, e.mine, module+"/"+submoduleFile, mineEdit)
		})
	}
}

// TestSyncRepo_EmptySubmoduleThatARebaseReplaces has a submodule that was never
// checked out, which holds nothing to lose.
func TestSyncRepo_EmptySubmoduleThatARebaseReplaces(t *testing.T) {
	t.Parallel()
	e := newSharedBranchEnv(t)
	e.seedModule(submodulePath)
	writeAndCommit(t, e.mine, fileMine, "mine\n", ownChange)
	e.theyReplace("main", submodulePath, asFile)
	module := filepath.Join(e.mine, submodulePath)
	if err := os.RemoveAll(module); err != nil {
		t.Fatal(err)
	}
	e.mkdir(submodulePath)

	res, err := SyncRepo(t.Context(), e.mine)

	if err != nil || res.Status != SyncStatusSynced {
		t.Errorf("SyncRepo() = %+v, %v, want it synced", res, err)
	}
	assertFile(t, e.mine, submodulePath, upstreamEdit)
}

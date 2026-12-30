package git

// What a rebase must leave alone because it is not part of the branch that it
// rebases: another local branch, and a file where git puts its own copy when a
// file and a directory conflict.

import (
	"errors"
	"slices"
	"testing"
)

const (
	stackedBranch = "stacked"
	configTrue    = "true"
)

// stackBranch gives mine two commits to replay and a second branch at the first
// of them, with rebase.updateRefs on, and returns the commit of that branch.
func (e *sharedBranchEnv) stackBranch() string {
	e.t.Helper()
	gitRun(e.t, e.mine, "config", "rebase.updateRefs", configTrue)
	writeAndCommit(e.t, e.mine, fileMine, "mine\n", ownChange)
	gitRun(e.t, e.mine, "branch", stackedBranch)
	writeAndCommit(e.t, e.mine, fileWIP, contentWIP, ownChange)
	return e.commitOf(stackedBranch)
}

func (e *sharedBranchEnv) commitOf(branch string) string {
	e.t.Helper()
	return gitRun(e.t, e.mine, revParseVerb, localRef(branch))
}

// TestSyncRepo_RebaseLeavesOtherBranches has rebase.updateRefs set, with which
// git would carry a second local branch along, and a failed push would not take
// it back.
func TestSyncRepo_RebaseLeavesOtherBranches(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name       string
		upstream   func(e *sharedBranchEnv)
		failPush   bool
		wantStatus string
	}{
		{name: "push fails, onto the default branch", upstream: (*sharedBranchEnv).advanceMain, failPush: true, wantStatus: SyncStatusFailed},
		{name: "push succeeds, onto the default branch", upstream: (*sharedBranchEnv).advanceMain, wantStatus: SyncStatusSynced},
		{
			name:       "onto the branch on the remote",
			upstream:   func(e *sharedBranchEnv) { e.collaboratorPushes(fileTheirs, upstreamEdit) },
			wantStatus: SyncStatusSynced,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := newSharedBranchEnv(t)
			want := e.stackBranch()
			tt.upstream(e)
			if tt.failPush {
				routeRunner(t, &hookRunner{Runner: execRunner{}, dir: e.mine, before: func(args []string) (bool, string, error) {
					if args[0] != "push" {
						return false, "", nil
					}
					return true, "rejected", errTest
				}})
			}

			e.assertSynced(tt.wantStatus)

			if got := e.commitOf(stackedBranch); got != want {
				t.Errorf("%s = %s, want it at %s", stackedBranch, got, want)
			}
		})
	}
}

// TestPull_RebaseLeavesOtherBranches is the same for a pull that rebases.
func TestPull_RebaseLeavesOtherBranches(t *testing.T) {
	t.Parallel()
	e := newSharedBranchEnv(t)
	gitRun(t, e.mine, "config", "pull.rebase", configTrue)
	want := e.stackBranch()
	e.collaboratorPushes(fileTheirs, upstreamEdit)

	if err := Pull(t.Context(), e.mine); err != nil {
		t.Fatalf("Pull() = %v", err)
	}

	if got := e.commitOf(stackedBranch); got != want {
		t.Errorf("%s = %s, want it at %s", stackedBranch, got, want)
	}
	assertFile(t, e.mine, fileTheirs, upstreamEdit)
}

const (
	clashPath = "clash"
	clashCopy = clashPath + "~HEAD"
	nestPath  = "docs/clash"
	nestCopy  = nestPath + "~HEAD"
)

// dirAgainstFile has mine commit a directory at path, where upstream will have a
// file.
func (e *sharedBranchEnv) dirAgainstFile(path string) {
	e.t.Helper()
	e.mkdir(path)
	writeAndCommit(e.t, e.mine, path+"/inner.txt", "mine\n", ownChange)
}

// conflictCopyCase is a rebase that conflicts between a file and a directory, so
// git writes a copy of the file at copyName.
type conflictCopyCase struct {
	name     string
	setup    func(e *sharedBranchEnv)
	ignored  bool
	copyName string
}

func conflictCopyCases() []conflictCopyCase {
	onDefault := func(path string) func(e *sharedBranchEnv) {
		return func(e *sharedBranchEnv) {
			e.dirAgainstFile(path)
			e.pushFromMain(func() {
				e.addForced(path)
			})
		}
	}
	return []conflictCopyCase{
		{name: "ignored, onto the default branch", setup: onDefault(clashPath), ignored: true, copyName: clashCopy},
		{name: "untracked, onto the default branch", setup: onDefault(clashPath), copyName: clashCopy},
		{name: "beside a path inside a directory", setup: onDefault(nestPath), ignored: true, copyName: nestCopy},
		{
			name: "onto the branch on the remote",
			setup: func(e *sharedBranchEnv) {
				e.dirAgainstFile(clashPath)
				e.collaboratorPushes(clashPath, upstreamEdit)
			},
			ignored:  true,
			copyName: clashCopy,
		},
		{
			// Only the files below the path are new to either end: the file
			// itself is modified upstream.
			name: "a commit that has the directory for a while",
			setup: func(e *sharedBranchEnv) {
				writeAndCommit(e.t, e.mine, clashPath, "base\n", "add "+clashPath)
				gitRun(e.t, e.mine, "push", "origin", "HEAD:main", "HEAD:"+sharedBranch)
				gitRun(e.t, e.mine, "rm", clashPath)
				e.dirAgainstFile(clashPath)
				gitRun(e.t, e.mine, "rm", "-r", clashPath)
				writeAndCommit(e.t, e.mine, clashPath, "base\n", "file again")
				e.pushFromMain(func() { writeAndCommit(e.t, e.theirs, clashPath, upstreamEdit, "change "+clashPath) })
			},
			ignored:  true,
			copyName: clashCopy,
		},
	}
}

// TestSyncRepo_FileWhereGitPutsItsCopy has a file that only the user has where
// git would write its copy of a file that conflicts with a directory.
func TestSyncRepo_FileWhereGitPutsItsCopy(t *testing.T) {
	t.Parallel()
	for _, tt := range conflictCopyCases() {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := newSharedBranchEnv(t)
			tt.setup(e)
			if tt.ignored {
				e.write(localExcludes, tt.copyName+"\n")
			}
			e.write(tt.copyName, envEdit)

			e.assertBlocked(SyncBlockInTheWay, tt.copyName)

			assertFile(t, e.mine, tt.copyName, envEdit)
		})
	}
}

// TestPull_FileWhereGitPutsItsCopy is the same for a pull that rebases.
func TestPull_FileWhereGitPutsItsCopy(t *testing.T) {
	t.Parallel()
	e := newSharedBranchEnv(t)
	gitRun(t, e.mine, "config", "pull.rebase", configTrue)
	e.dirAgainstFile(clashPath)
	e.collaboratorPushes(clashPath, upstreamEdit)
	e.write(localExcludes, clashCopy+"\n")
	e.write(clashCopy, envEdit)

	err := Pull(t.Context(), e.mine)

	blocked := (*BlockedError)(nil)
	if !errors.As(err, &blocked) || !slices.Equal(blocked.Block.Files, []string{clashCopy}) {
		t.Errorf("Pull() = %v, want it blocked by %s", err, clashCopy)
	}
	assertFile(t, e.mine, clashCopy, envEdit)
}

// TestSyncRepo_CopyNameElsewhereDoesNotStopARebase has a file that is named like
// a copy, of a path that the rebase does not write.
func TestSyncRepo_CopyNameElsewhereDoesNotStopARebase(t *testing.T) {
	t.Parallel()
	e := newSharedBranchEnv(t)
	writeAndCommit(t, e.mine, fileMine, "mine\n", ownChange)
	e.advanceMain()
	e.write(localExcludes, clashCopy+"\n")
	e.write(clashCopy, envEdit)

	e.assertSynced(SyncStatusSynced)

	assertFile(t, e.mine, clashCopy, envEdit)
	assertFile(t, e.mine, fileMain, "main\n")
}

func TestConflictCopies(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		paths []string
		want  []string
	}{
		{name: "nothing written", want: nil},
		{name: "a file at the top", paths: []string{"a"}, want: []string{"a~HEAD"}},
		{name: "a file in directories", paths: []string{"a/b/c"}, want: []string{"a/b/c~HEAD", "a/b~HEAD", "a~HEAD"}},
		{name: "a directory that two files share", paths: []string{"a/c", "a/b"}, want: []string{"a/b~HEAD", "a/c~HEAD", "a~HEAD"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var writes []write
			for _, path := range tt.paths {
				writes = append(writes, write{path: path})
			}
			if got := conflictCopies(writes); !slices.Equal(got, tt.want) {
				t.Errorf("conflictCopies(%q) = %q, want %q", tt.paths, got, tt.want)
			}
		})
	}
}

// TestInTheWayOfRebaseCopyError has git fail to say whether the file at the name
// of a copy is tracked, which must not read as nothing being in the way.
func TestInTheWayOfRebaseCopyError(t *testing.T) {
	const onto = "refs/remotes/origin/main"
	dir := t.TempDir()
	writeTestFile(t, dir, clashCopy, envEdit)
	added := ":000000 100644 0000000 1111111 A\x00" + clashPath + "\x00"
	useMock(t, newMock(map[string]resp{
		dir + " diff --raw -z --no-renames --ignore-submodules=none HEAD " + onto + " --":                               {output: added},
		dir + " log --format= --no-show-signature --raw -z --no-renames --ignore-submodules=none " + onto + "..HEAD --": {},
		dir + " ls-files --stage -z":                                {},
		dir + " ls-files --others -z -- " + literalPath + clashCopy: {err: errTest},
	}))

	err := inTheWayOfRebase(t.Context(), dir, sharedBranch, onto, gitRefHead)

	if !errors.Is(err, errTest) {
		t.Errorf("inTheWayOfRebase() = %v, want %v", err, errTest)
	}
}

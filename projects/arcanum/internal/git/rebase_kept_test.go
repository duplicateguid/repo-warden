package git

// A sync with KeepConflict: what it leaves stopped, what it hands to a resolver
// and what it still aborts.

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

const (
	resolvedEdit = "resolved\n"
	ownEdit      = "mine\n"
)

// conflictCase is a sync whose rebase conflicts in fileMine.
type conflictCase struct {
	name        string
	ontoDefault bool
}

func conflictCases() []conflictCase {
	return []conflictCase{
		{name: "onto the default branch", ontoDefault: true},
		{name: "onto the branch on the remote"},
	}
}

// newConflictEnv has mine and upstream add fileMine in two ways.
func newConflictEnv(t *testing.T, ontoDefault bool) *sharedBranchEnv {
	t.Helper()
	e := newSharedBranchEnv(t)
	writeAndCommit(t, e.mine, fileMine, ownEdit, ownChange)
	if ontoDefault {
		e.pushToMain(fileMine, upstreamEdit)
	} else {
		e.collaboratorPushes(fileMine, upstreamEdit)
	}
	return e
}

// keep syncs, and requires that the rebase is handed over.
func (e *sharedBranchEnv) keep() *KeptRebase {
	e.t.Helper()
	res, err := SyncRepo(e.t.Context(), e.mine, KeepConflict())
	if err != nil {
		e.t.Fatalf("SyncRepo() = %v", err)
	}
	if res.Kept == nil || res.Status != SyncStatusSkipped || res.Detail != detailHandedOver || res.Changed {
		e.t.Fatalf("SyncRepo() = %+v, want a rebase handed over", res)
	}
	return res.Kept
}

// resolverGit runs git in mine as a resolver does, with what the handle adds to
// the environment, and returns what git said.
func (e *sharedBranchEnv) resolverGit(kept *KeptRebase, args ...string) (string, error) {
	cmd := exec.CommandContext(e.t.Context(), "git", append([]string{"-C", e.mine}, args...)...)
	cmd.Env = append(os.Environ(), kept.Env()...)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

// resolve writes content over the file in conflict and continues the rebase.
func (e *sharedBranchEnv) resolve(kept *KeptRebase, name, content string) {
	e.t.Helper()
	e.write(name, content)
	gitRun(e.t, e.mine, "add", name)
	if out, err := e.resolverGit(kept, "rebase", "--continue"); err != nil {
		e.t.Fatalf("rebase --continue: %v\n%s", err, out)
	}
}

// ref returns the commit of a ref in mine, or "" when there is none.
func (e *sharedBranchEnv) ref(name string) string {
	e.t.Helper()
	return gitRun(e.t, e.mine, "for-each-ref", "--format=%(objectname)", name)
}

func (e *sharedBranchEnv) assertNotRebasing() {
	e.t.Helper()
	if busy, err := operationInProgress(e.t.Context(), e.mine); busy || err != nil {
		e.t.Errorf("operationInProgress = %v, %v, want none", busy, err)
	}
	if branch := e.mineCurrentBranch(); branch != sharedBranch {
		e.t.Errorf("on %q, want %s", branch, sharedBranch)
	}
}

func TestSyncRepo_KeepConflict(t *testing.T) {
	t.Parallel()
	for _, tt := range conflictCases() {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := newConflictEnv(t, tt.ontoDefault)
			before, remote := e.head(), e.remoteSHA()

			kept := e.keep()

			onto := remote
			if tt.ontoDefault {
				onto = gitBare(t, e.remote, revParseVerb, localRef("main"))
			}
			want := &KeptRebase{
				RepoPath: e.mine, Branch: sharedBranch, DefaultBranch: "main", OntoDefault: tt.ontoDefault,
				Onto: onto, Start: before, Back: before, OrigHead: before, RemoteSHA: remote,
				Files: []string{fileMine}, Authors: []string{e.authorOf(before)}, Conflict: kept.Conflict,
				Settings: []string{configNoDirectoryRenames, configNoRecurse, configNoUpdateRefs, configKeepMessages},
			}
			if !reflect.DeepEqual(kept, want) {
				t.Errorf("kept = %+v, want %+v", kept, want)
			}
			if !strings.Contains(kept.Conflict, "CONFLICT") {
				t.Errorf("Conflict = %q, want what git said", kept.Conflict)
			}
			if state, err := readRebaseState(t.Context(), e.mine); err != nil || state.branch != sharedBranch {
				t.Errorf("readRebaseState = %+v, %v, want the rebase stopped", state, err)
			}
			if got := e.ref(preRebaseRef(sharedBranch)); got != before {
				t.Errorf("pre-rebase ref = %q, want %q", got, before)
			}
			if got := e.ref(uncheckedRef(sharedBranch)); got != onto {
				t.Errorf("unchecked ref = %q, want %q", got, onto)
			}
			if e.remoteSHA() != remote {
				t.Error("the remote branch moved")
			}
			if res := e.assertSynced(SyncStatusSkipped); res.Detail != detailInProgress {
				t.Errorf("Detail = %q, want %q", res.Detail, detailInProgress)
			}
		})
	}
}

// TestSyncRepo_KeepConflictAfterFastForward has the branch fast-forwarded to the
// remote before the rebase onto the default branch conflicts.
func TestSyncRepo_KeepConflictAfterFastForward(t *testing.T) {
	t.Parallel()
	e := newSharedBranchEnv(t)
	e.collaboratorPushes(fileMine, ownEdit)
	e.pushToMain(fileMine, upstreamEdit)
	start := e.head()

	kept := e.keep()

	if kept.Start != start || kept.Back != e.remoteSHA() || kept.Start == kept.Back {
		t.Errorf("Start, Back = %s, %s, want %s, %s", kept.Start, kept.Back, start, e.remoteSHA())
	}
	res, err := kept.RollBack(t.Context())
	if err != nil {
		t.Fatalf("RollBack() = %v", err)
	}
	if res.Status != SyncStatusFailed || !res.Changed || e.head() != kept.Back {
		t.Errorf("RollBack() = %+v at %s, want the fast-forward kept at %s", res, e.head(), kept.Back)
	}
	e.assertNotRebasing()
}

// TestSyncRepo_KeepConflictCounts has a rebase that stops at the second of three
// commits.
func TestSyncRepo_KeepConflictCounts(t *testing.T) {
	t.Parallel()
	e := newSharedBranchEnv(t)
	writeAndCommit(t, e.mine, fileWIP, contentWIP, ownChange)
	writeAndCommit(t, e.mine, fileMine, ownEdit, ownChange)
	writeAndCommit(t, e.mine, fileTheirs, ownEdit, ownChange)
	e.pushToMain(fileMine, upstreamEdit)

	kept := e.keep()

	want := []string{e.authorOf("ORIG_HEAD~2"), e.authorOf("ORIG_HEAD~1"), e.authorOf("ORIG_HEAD")}
	if !slices.Equal(kept.Authors, want) {
		t.Errorf("Authors = %q, want %q", kept.Authors, want)
	}
}

// TestSyncRepo_KeepConflictOnlyForConflicts has syncs that ask for a conflict to
// be kept and have none to keep.
func TestSyncRepo_KeepConflictOnlyForConflicts(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name       string
		setup      func(e *sharedBranchEnv)
		wantStatus string
	}{
		{
			name: "a rebase that goes through",
			setup: func(e *sharedBranchEnv) {
				writeAndCommit(e.t, e.mine, fileMine, ownEdit, ownChange)
				e.advanceMain()
			},
			wantStatus: SyncStatusSynced,
		},
		{
			name: "files in the way",
			setup: func(e *sharedBranchEnv) {
				writeAndCommit(e.t, e.mine, fileMine, ownEdit, ownChange)
				e.pushToMain(fileTheirs, upstreamEdit)
				e.write(fileTheirs, ownEdit)
			},
			wantStatus: SyncStatusBlocked,
		},
		{
			name: "a rebase that a hook refuses",
			setup: func(e *sharedBranchEnv) {
				writeAndCommit(e.t, e.mine, fileMine, ownEdit, ownChange)
				e.advanceMain()
				hook := filepath.Join(e.mine, ".git", "hooks", "pre-rebase")
				if err := os.WriteFile(hook, []byte("#!/bin/sh\nexit 1\n"), 0o755); err != nil {
					e.t.Fatal(err)
				}
			},
			wantStatus: SyncStatusFailed,
		},
		{
			// refs/arcanum/pre-rebase/feature stands where a directory has to be.
			name: "no ref to go back to",
			setup: func(e *sharedBranchEnv) {
				writeAndCommit(e.t, e.mine, fileMine, ownEdit, ownChange)
				e.pushToMain(fileMine, upstreamEdit)
				gitRun(e.t, e.mine, "update-ref", preRebaseRefsPrefix+"feature", "HEAD")
			},
			wantStatus: SyncStatusFailed,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := newSharedBranchEnv(t)
			tt.setup(e)

			res, err := SyncRepo(t.Context(), e.mine, KeepConflict())

			if err != nil || res.Status != tt.wantStatus || res.Kept != nil {
				t.Fatalf("SyncRepo() = %+v, %v, want %s and nothing kept", res, err, tt.wantStatus)
			}
			e.assertNotRebasing()
			if got := e.ref(uncheckedRef(sharedBranch)); got != "" {
				t.Errorf("unchecked ref = %q, want none", got)
			}
		})
	}
}

// TestSyncRepo_KeepConflictStopped ends the context of a sync before and after
// it has kept the rebase. Neither leaves a rebase that nobody was told of.
func TestSyncRepo_KeepConflictStopped(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		at   func(args []string) bool
	}{
		{name: "during the rebase", at: func(args []string) bool { return slices.Contains(args, flagStrategyORT) }},
		{name: "once it is kept", at: func(args []string) bool {
			return args[0] == gitSubcmdUpdateRef && args[1] == uncheckedRef(sharedBranch)
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := newConflictEnv(t, true)
			before := e.head()
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			routeRunner(t, &hookRunner{Runner: execRunner{}, dir: e.mine, before: func(args []string) (bool, string, error) {
				if tt.at(args) {
					cancel()
				}
				return false, "", nil
			}})

			res, err := SyncRepo(ctx, e.mine, KeepConflict())

			if res != nil || !errors.Is(err, context.Canceled) {
				t.Fatalf("SyncRepo() = %+v, %v, want it interrupted", res, err)
			}
			e.assertNotRebasing()
			if e.head() != before || e.ref(uncheckedRef(sharedBranch)) != "" {
				t.Errorf("head = %s, unchecked = %q, want the branch as before", e.head(), e.ref(uncheckedRef(sharedBranch)))
			}
		})
	}
}

// authorOf is the identity of a commit as authorIdentities gives it.
func (e *sharedBranchEnv) authorOf(commit string) string {
	e.t.Helper()
	return strings.ReplaceAll(gitRun(e.t, e.mine, "log", "-1", "--date=raw", "--format=%an|%ae|%ad", commit), " ", "_")
}

// TestKeptRebase_Saved rolls back with a handle that was saved and read again,
// as after a restart.
func TestKeptRebase_Saved(t *testing.T) {
	t.Parallel()
	e := newConflictEnv(t, true)
	before := e.head()
	saved, err := json.Marshal(e.keep())
	if err != nil {
		t.Fatal(err)
	}
	var kept KeptRebase
	if err := json.Unmarshal(saved, &kept); err != nil {
		t.Fatal(err)
	}

	res, err := kept.RollBack(t.Context())

	if err != nil || res.Status != SyncStatusFailed || e.head() != before {
		t.Fatalf("RollBack() = %+v, %v at %s, want the branch back at %s", res, err, e.head(), before)
	}
	e.assertNotRebasing()
}

func TestKeptRebase_Env(t *testing.T) {
	settings := []string{configNoUpdateRefs, "submodule.a.b.ignore=none"}
	tests := []struct {
		name    string
		already string
		want    []string
	}{
		{
			name: "nothing given to the process",
			want: []string{
				envNoEditor, envNoPrompt, "GIT_CONFIG_COUNT=2",
				"GIT_CONFIG_KEY_0=rebase.updateRefs", "GIT_CONFIG_VALUE_0=false",
				"GIT_CONFIG_KEY_1=submodule.a.b.ignore", "GIT_CONFIG_VALUE_1=none",
			},
		},
		{
			name:    "behind what the process has",
			already: "3",
			want: []string{
				envNoEditor, envNoPrompt, "GIT_CONFIG_COUNT=5",
				"GIT_CONFIG_KEY_3=rebase.updateRefs", "GIT_CONFIG_VALUE_3=false",
				"GIT_CONFIG_KEY_4=submodule.a.b.ignore", "GIT_CONFIG_VALUE_4=none",
			},
		},
		{
			name:    "a count that git would not take",
			already: "-1",
			want: []string{
				envNoEditor, envNoPrompt, "GIT_CONFIG_COUNT=2",
				"GIT_CONFIG_KEY_0=rebase.updateRefs", "GIT_CONFIG_VALUE_0=false",
				"GIT_CONFIG_KEY_1=submodule.a.b.ignore", "GIT_CONFIG_VALUE_1=none",
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv(envConfigCount, tt.already)
			kept := &KeptRebase{Settings: settings}
			if got := kept.Env(); !slices.Equal(got, tt.want) {
				t.Errorf("Env() = %q, want %q", got, tt.want)
			}
		})
	}
}

// TestKeptRebase_EnvSettings has the repository set what the sync turned off,
// and the git of a resolver read it.
func TestKeptRebase_EnvSettings(t *testing.T) {
	t.Parallel()
	e := newConflictEnv(t, true)
	for _, name := range []string{"merge.directoryRenames", "submodule.recurse", "rebase.updateRefs"} {
		gitRun(t, e.mine, "config", name, configTrue)
	}

	kept := e.keep()

	for _, setting := range kept.Settings {
		name, want, _ := strings.Cut(setting, "=")
		if got, err := e.resolverGit(kept, "config", "--get", name); err != nil || strings.TrimSpace(got) != want {
			t.Errorf("config --get %s = %q, %v, want %q", name, got, err, want)
		}
	}
}

// TestKeptRebase_ContinueKeepsFilesInPlace has a later commit of the branch add
// a file to a directory that upstream renamed. Git reads merge.directoryRenames
// for each commit, so the resolver's git has to be told too.
func TestKeptRebase_ContinueKeepsFilesInPlace(t *testing.T) {
	t.Parallel()
	const added = oldDir + "/added.txt"
	e := newSharedBranchEnv(t)
	e.seedRenamedDirectory()
	gitRun(t, e.mine, "config", "merge.directoryRenames", configTrue)
	writeAndCommit(t, e.mine, fileMine, ownEdit, ownChange)
	writeAndCommit(t, e.mine, added, ownEdit, ownChange)
	e.renameDirectoryUpstream()
	e.pushToMain(fileMine, upstreamEdit)
	kept := e.keep()

	e.resolve(kept, fileMine, resolvedEdit)

	assertFile(t, e.mine, added, ownEdit)
	e.assertNotRebasing()
}

// TestRollBackInterrupted has nothing to roll back, and a roll back that fails.
func TestRollBackInterrupted(t *testing.T) {
	if err := rollBackInterrupted(t.Context(), nil); err != nil {
		t.Errorf("rollBackInterrupted(nil) = %v", err)
	}
	if err := rollBackInterrupted(t.Context(), &SyncResult{}); err != nil {
		t.Errorf("rollBackInterrupted() = %v", err)
	}
	useMock(t, newMock(map[string]resp{testRepo + " rev-parse --git-dir": {err: errTest}}))
	err := rollBackInterrupted(t.Context(), handedOver(&KeptRebase{RepoPath: testRepo}))
	if !errors.Is(err, errTest) {
		t.Errorf("rollBackInterrupted() = %v, want %v", err, errTest)
	}
}

// TestKeptRebase_ContinueKeepsMessages has lines that start with the comment
// character in the message of a commit that conflicts and of one that does not.
func TestKeptRebase_ContinueKeepsMessages(t *testing.T) {
	t.Parallel()
	const message = "own change\n\n# Heading\n#123 was wrong\n\nbody"
	e := newSharedBranchEnv(t)
	writeAndCommit(t, e.mine, fileMine, ownEdit, message)
	writeAndCommit(t, e.mine, fileTheirs, ownEdit, message)
	e.pushToMain(fileMine, upstreamEdit)
	kept := e.keep()

	e.resolve(kept, fileMine, resolvedEdit)

	for _, commit := range []string{"HEAD", "HEAD~1"} {
		if got := gitRun(t, e.mine, "log", "-1", "--format=%B", commit); got != message {
			t.Errorf("message of %s = %q, want %q", commit, got, message)
		}
	}
}

func TestPicks(t *testing.T) {
	t.Parallel()
	const todo = "pick a1 # one\np a2 # two\nmerge -C a3 side\nlabel onto\nreset onto\n\n# pick in a comment\n"
	if got := picks(todo); !slices.Equal(got, []string{"a1", "a2"}) {
		t.Errorf("picks() = %q, want a1 and a2", got)
	}
}

package git

import (
	"context"
	"fmt"
	"strings"
	"testing"
)

// seqRunner returns scripted responses per command; each call consumes the next
// response for its key (the last one repeats) and every call is recorded.
type seqRunner struct {
	responses map[string][]resp
	calls     []string
}

func (s *seqRunner) Run(_ context.Context, repoPath string, args ...string) (string, error) {
	args, output, known := noChanges(args)
	key := strings.Join(append([]string{repoPath}, args...), " ")
	s.calls = append(s.calls, key)
	list, ok := s.responses[key]
	if !ok && known {
		return output, nil
	}
	if !ok || len(list) == 0 {
		return "", fmt.Errorf("unexpected call: %s", key)
	}
	r := list[0]
	if len(list) > 1 {
		s.responses[key] = list[1:]
	}
	return r.output, r.err
}

func (s *seqRunner) called(substr string) bool {
	for _, c := range s.calls {
		if strings.Contains(c, substr) {
			return true
		}
	}
	return false
}

func TestSyncTaskBranch(t *testing.T) {
	const (
		headKey      = testRepo + " rev-parse HEAD"
		remoteKey    = testRepo + " rev-parse refs/remotes/origin/feature"
		ancestorKey  = testRepo + " merge-base --is-ancestor refs/remotes/origin/feature HEAD"
		reflogKey    = testRepo + " reflog show --format=%H %gs -n 1 refs/remotes/origin/feature"
		mbKey        = testRepo + " merge-base refs/remotes/origin/feature saved1"
		beforeKey    = testRepo + " rev-list --count --no-merges base1..saved1"
		afterKey     = testRepo + " rev-list --count --no-merges remote1..HEAD"
		rebaseRemote = testRepo + " rebase --no-autostash --strategy=ort refs/remotes/origin/feature"
		rebaseMain   = testRepo + " rebase --no-autostash --strategy=ort refs/remotes/origin/main"
		replayRemote = testRepo + " rev-list --max-count=1 refs/remotes/origin/feature..HEAD --"
		replayMain   = testRepo + " rev-list --max-count=1 refs/remotes/origin/main..HEAD --"
		ffRemote     = testRepo + " merge --ff-only --no-autostash --no-squash --no-overwrite-ignore refs/remotes/origin/feature"
		ffMain       = testRepo + " merge --ff-only --no-autostash --no-squash --no-overwrite-ignore refs/remotes/origin/main"
		pushKey      = testRepo + " push origin --force-with-lease=refs/heads/feature:remote1 HEAD:refs/heads/feature"
		resetKey     = testRepo + " reset --keep --no-recurse-submodules saved1"
		abortKey     = testRepo + " rebase --abort"
		gitDirKey    = testRepo + " rev-parse --git-dir"
		logFmt       = " log --no-merges --date=raw --format=%an|%ae|%ad "
		remoteOnlyK  = testRepo + logFmt + "saved1..refs/remotes/origin/feature"
		localOnlyK   = testRepo + logFmt + "refs/remotes/origin/feature..saved1"
		revListK     = testRepo + " rev-list --no-merges saved1..refs/remotes/origin/feature"
		headReflogK  = testRepo + " reflog show --format=%H HEAD"
		treeK        = testRepo + " rev-parse merge1^{tree}"
		mtK          = testRepo + " merge-tree --write-tree p1 p2"
		mergesK      = testRepo + " rev-list --merges --parents refs/remotes/origin/feature..saved1"
	)
	fail := fmt.Errorf("boom")
	ok := []resp{{output: ""}}
	rwRemote := []resp{{output: "Collab|c@x|100 +0000"}}
	rwLocal := []resp{{output: "Me|m@x|200 +0000"}}
	tests := []syncTaskCase{
		{
			name: "remote commit sharing author and date with a local commit is a rewrite",
			mock: map[string][]resp{
				headKey: {{output: "saved1"}}, remoteKey: {{output: "remote1"}},
				ancestorKey: {{err: fail}}, reflogKey: ok,
				revListK: {{output: "remote1"}}, headReflogK: {{output: "old0"}}, remoteOnlyK: {{output: "Me|m@x|200 +0000"}}, localOnlyK: rwLocal,
			},
			wantStatus: SyncStatusSkipped, wantDetail: "diverged from origin/feature; resolve manually",
			wantNot: []string{"rebase", "push", "reset"},
		},
		{
			name: "remote commit pulled earlier then amended with reset author is a rewrite",
			mock: map[string][]resp{
				headKey: {{output: "saved1"}}, remoteKey: {{output: "remote1"}},
				ancestorKey: {{err: fail}}, reflogKey: ok,
				revListK: {{output: "remote1"}}, headReflogK: {{output: "saved1\nremote1"}},
				remoteOnlyK: rwRemote, localOnlyK: rwLocal,
			},
			wantStatus: SyncStatusSkipped, wantDetail: "diverged from origin/feature; resolve manually",
			wantNot: []string{"rebase", "push", "reset"},
		},
		{
			name: "reflog lookup failure is treated as a rewrite",
			mock: map[string][]resp{
				headKey: {{output: "saved1"}}, remoteKey: {{output: "remote1"}},
				ancestorKey: {{err: fail}}, reflogKey: ok,
				revListK: {{output: "remote1"}}, headReflogK: {{err: fail}},
			},
			wantStatus: SyncStatusSkipped, wantDetail: "resolve manually",
			wantNot: []string{"rebase", "push"},
		},
		{
			name: "rewrite check failure is treated as a rewrite",
			mock: map[string][]resp{
				headKey: {{output: "saved1"}}, remoteKey: {{output: "remote1"}},
				ancestorKey: {{err: fail}}, reflogKey: ok,
				revListK: {{err: fail}},
			},
			wantStatus: SyncStatusSkipped, wantDetail: "resolve manually",
			wantNot: []string{"rebase", "push"},
		},
		{
			name: "rewrite check failure on local side is treated as a rewrite",
			mock: map[string][]resp{
				headKey: {{output: "saved1"}}, remoteKey: {{output: "remote1"}},
				ancestorKey: {{err: fail}}, reflogKey: ok,
				revListK: {{output: "remote1"}}, headReflogK: {{output: "old0"}}, remoteOnlyK: rwRemote, localOnlyK: {{err: fail}},
			},
			wantStatus: SyncStatusSkipped, wantDetail: "resolve manually",
			wantNot: []string{"rebase", "push"},
		},
		{
			name: "up to date does not push",
			mock: map[string][]resp{
				headKey: {{output: "remote1"}}, remoteKey: {{output: "remote1"}},
				ancestorKey: ok, rebaseMain: ok,
			},
			wantStatus: SyncStatusUnchanged, wantDetail: "up to date",
			wantNot: []string{"push"},
		},
		{
			name: "local ahead rebases and pushes with explicit lease",
			mock: map[string][]resp{
				headKey: {{output: "saved1"}, {output: "new1"}}, remoteKey: {{output: "remote1"}},
				ancestorKey: ok, rebaseMain: ok, pushKey: ok,
			},
			wantStatus: SyncStatusSynced, wantDetail: "rebased onto origin/main",
			wantCalled: []string{"push origin --force-with-lease=refs/heads/feature:remote1 HEAD:refs/heads/feature"},
			wantNot:    []string{"rebase --no-autostash --strategy=ort refs/remotes/origin/feature"},
		},
		{
			name: "behind remote integrates remote first then pushes",
			mock: map[string][]resp{
				headKey: {{output: "saved1"}, {output: "new1"}}, remoteKey: {{output: "remote1"}},
				ancestorKey: {{err: fail}}, reflogKey: ok, revListK: {{output: "remote1"}}, headReflogK: {{output: "old0"}}, remoteOnlyK: rwRemote, localOnlyK: rwLocal, mergesK: ok, rebaseRemote: ok, mbKey: {{output: "base1"}}, beforeKey: {{output: "1"}}, afterKey: {{output: "1"}}, rebaseMain: ok, pushKey: ok,
			},
			wantStatus: SyncStatusSynced, wantDetail: "rebased onto origin/main",
			wantCalled: []string{"rebase --no-autostash --strategy=ort refs/remotes/origin/feature", "push origin --force-with-lease=refs/heads/feature:remote1 HEAD:refs/heads/feature"},
		},
		{
			name: "behind remote and fast-forwarded equals remote does not push",
			mock: map[string][]resp{
				headKey: {{output: "saved1"}, {output: "remote1"}}, remoteKey: {{output: "remote1"}},
				ancestorKey: {{err: fail}}, reflogKey: ok, revListK: {{output: "remote1"}}, headReflogK: {{output: "old0"}}, remoteOnlyK: rwRemote, localOnlyK: rwLocal, mergesK: ok,
				replayRemote: ok, ffRemote: ok, replayMain: ok, ffMain: ok,
			},
			wantStatus: SyncStatusSynced, wantDetail: "fast-forwarded to origin/feature",
			wantNot: []string{"push", "rebase"},
		},
		{
			name: "remote tip pushed by this clone is a local rewrite and is pushed over",
			mock: map[string][]resp{
				headKey: {{output: "saved1"}, {output: "amended1"}}, remoteKey: {{output: "remote1"}},
				ancestorKey: {{err: fail}}, reflogKey: {{output: "remote1 update by push"}},
				rebaseMain: ok, pushKey: ok,
			},
			wantStatus: SyncStatusSynced, wantDetail: "rebased onto origin/main",
			wantCalled: []string{"push origin --force-with-lease=refs/heads/feature:remote1 HEAD:refs/heads/feature"},
			wantNot:    []string{"rebase --no-autostash --strategy=ort refs/remotes/origin/feature"},
		},
		{
			name: "remote tip fetched by this clone is integrated",
			mock: map[string][]resp{
				headKey: {{output: "saved1"}, {output: "new1"}}, remoteKey: {{output: "remote1"}},
				ancestorKey: {{err: fail}}, reflogKey: {{output: "remote1 fetch origin: fast-forward"}},
				revListK: {{output: "remote1"}}, headReflogK: {{output: "old0"}}, remoteOnlyK: rwRemote, localOnlyK: rwLocal, mergesK: ok, rebaseRemote: ok, mbKey: {{output: "base1"}}, beforeKey: {{output: "1"}}, afterKey: {{output: "1"}},
				rebaseMain: ok, pushKey: ok,
			},
			wantStatus: SyncStatusSynced, wantDetail: "rebased onto origin/main",
			wantCalled: []string{"rebase --no-autostash --strategy=ort refs/remotes/origin/feature"},
		},
		{
			name: "pushed entry for a different sha is integrated",
			mock: map[string][]resp{
				headKey: {{output: "saved1"}, {output: "new1"}}, remoteKey: {{output: "remote1"}},
				ancestorKey: {{err: fail}}, reflogKey: {{output: "other1 update by push"}},
				revListK: {{output: "remote1"}}, headReflogK: {{output: "old0"}}, remoteOnlyK: rwRemote, localOnlyK: rwLocal, mergesK: ok, rebaseRemote: ok, mbKey: {{output: "base1"}}, beforeKey: {{output: "1"}}, afterKey: {{output: "1"}},
				rebaseMain: ok, pushKey: ok,
			},
			wantStatus: SyncStatusSynced, wantDetail: "rebased onto origin/main",
			wantCalled: []string{"rebase --no-autostash --strategy=ort refs/remotes/origin/feature"},
		},
		{
			name: "local merge commit is never dropped by rebasing onto the remote",
			mock: map[string][]resp{
				headKey: {{output: "saved1"}}, remoteKey: {{output: "remote1"}},
				ancestorKey: {{err: fail}}, reflogKey: ok, revListK: {{output: "remote1"}}, headReflogK: {{output: "old0"}}, remoteOnlyK: rwRemote, localOnlyK: rwLocal,
				mergesK: {{output: "merge1 p1 p2"}}, treeK: {{output: "treeA"}}, mtK: {{output: "treeB"}},
			},
			wantStatus: SyncStatusSkipped, wantDetail: "local merge commit has content a rebase would drop",
			wantNot: []string{"rebase", "push", "reset"},
		},
		{
			name: "octopus merge is unsafe",
			mock: map[string][]resp{
				headKey: {{output: "saved1"}}, remoteKey: {{output: "remote1"}},
				ancestorKey: {{err: fail}}, reflogKey: ok, revListK: {{output: "remote1"}}, headReflogK: {{output: "old0"}}, remoteOnlyK: rwRemote, localOnlyK: rwLocal,
				mergesK: {{output: "merge1 p1 p2 p3"}},
			},
			wantStatus: SyncStatusSkipped, wantDetail: "resolve manually",
			wantNot: []string{"rebase", "push"},
		},
		{
			name: "merge tree lookup failure is unsafe",
			mock: map[string][]resp{
				headKey: {{output: "saved1"}}, remoteKey: {{output: "remote1"}},
				ancestorKey: {{err: fail}}, reflogKey: ok, revListK: {{output: "remote1"}}, headReflogK: {{output: "old0"}}, remoteOnlyK: rwRemote, localOnlyK: rwLocal,
				mergesK: {{output: "merge1 p1 p2"}}, treeK: {{err: fail}},
			},
			wantStatus: SyncStatusSkipped, wantDetail: "resolve manually",
			wantNot: []string{"rebase", "push"},
		},
		{
			name: "reproducible local merge does not block integration",
			mock: map[string][]resp{
				headKey: {{output: "saved1"}, {output: "integrated1"}}, remoteKey: {{output: "remote1"}},
				ancestorKey: {{err: fail}}, reflogKey: ok, revListK: {{output: "remote1"}}, headReflogK: {{output: "old0"}}, remoteOnlyK: rwRemote, localOnlyK: rwLocal,
				mergesK: {{output: "merge1 p1 p2"}}, treeK: {{output: "treeA"}}, mtK: {{output: "treeA"}},
				rebaseRemote: ok, mbKey: {{output: "base1"}}, beforeKey: {{output: "1"}}, afterKey: {{output: "1"}}, rebaseMain: ok, pushKey: ok,
			},
			wantStatus: SyncStatusSynced, wantDetail: "rebased onto origin/main",
			wantCalled: []string{"rebase --no-autostash --strategy=ort refs/remotes/origin/feature"},
		},
		{
			name: "merge lookup failure is treated as unsafe",
			mock: map[string][]resp{
				headKey: {{output: "saved1"}}, remoteKey: {{output: "remote1"}},
				ancestorKey: {{err: fail}}, reflogKey: ok, revListK: {{output: "remote1"}}, headReflogK: {{output: "old0"}}, remoteOnlyK: rwRemote, localOnlyK: rwLocal,
				mergesK: {{err: fail}},
			},
			wantStatus: SyncStatusSkipped, wantDetail: "resolve manually",
			wantNot: []string{"rebase", "push", "reset"},
		},
		{
			name: "dropped local commit is restored and skipped",
			mock: map[string][]resp{
				headKey: {{output: "saved1"}, {output: "remote1"}}, remoteKey: {{output: "remote1"}},
				ancestorKey: {{err: fail}}, reflogKey: ok, revListK: {{output: "remote1"}}, headReflogK: {{output: "old0"}}, remoteOnlyK: rwRemote, localOnlyK: rwLocal, mergesK: ok, rebaseRemote: ok,
				mbKey: {{output: "base1"}}, beforeKey: {{output: "1"}}, afterKey: {{output: "0"}},
				resetKey: ok,
			},
			wantStatus: SyncStatusSkipped, wantDetail: "diverged from origin/feature; resolve manually",
			wantCalled: []string{"reset --keep --no-recurse-submodules saved1"},
			wantNot:    []string{"push", "rebase --no-autostash --strategy=ort refs/remotes/origin/main"},
		},
		{
			name: "dropped local commit with failed restore is reported",
			mock: map[string][]resp{
				headKey: {{output: "saved1"}, {output: "remote1"}}, remoteKey: {{output: "remote1"}},
				ancestorKey: {{err: fail}}, reflogKey: ok, revListK: {{output: "remote1"}}, headReflogK: {{output: "old0"}}, remoteOnlyK: rwRemote, localOnlyK: rwLocal, mergesK: ok, rebaseRemote: ok,
				mbKey: {{output: "base1"}}, beforeKey: {{output: "1"}}, afterKey: {{output: "0"}},
				resetKey: {{err: fail}},
			},
			wantStatus: SyncStatusSkipped, wantDetail: "could not restore original head",
		},
		{
			name: "survival check failure is treated as dropped",
			mock: map[string][]resp{
				headKey: {{output: "saved1"}, {output: "remote1"}}, remoteKey: {{output: "remote1"}},
				ancestorKey: {{err: fail}}, reflogKey: ok, revListK: {{output: "remote1"}}, headReflogK: {{output: "old0"}}, remoteOnlyK: rwRemote, localOnlyK: rwLocal, mergesK: ok, rebaseRemote: ok,
				mbKey: {{err: fail}}, resetKey: ok,
			},
			wantStatus: SyncStatusSkipped, wantDetail: "resolve manually",
			wantNot: []string{"push"},
		},
		{
			name: "reflog failure falls back to integrating the remote",
			mock: map[string][]resp{
				headKey: {{output: "saved1"}, {output: "new1"}}, remoteKey: {{output: "remote1"}},
				ancestorKey: {{err: fail}}, reflogKey: {{err: fail}}, revListK: {{output: "remote1"}}, headReflogK: {{output: "old0"}}, remoteOnlyK: rwRemote, localOnlyK: rwLocal, mergesK: ok, rebaseRemote: ok, mbKey: {{output: "base1"}}, beforeKey: {{output: "1"}}, afterKey: {{output: "1"}}, rebaseMain: ok, pushKey: ok,
			},
			wantStatus: SyncStatusSynced, wantDetail: "rebased onto origin/main",
			wantCalled: []string{"rebase --no-autostash --strategy=ort refs/remotes/origin/feature"},
		},
		{
			name: "restore failure is reported",
			mock: map[string][]resp{
				headKey: {{output: "saved1"}, {output: "integrated1"}}, remoteKey: {{output: "remote1"}},
				ancestorKey: {{err: fail}}, reflogKey: ok, revListK: {{output: "remote1"}}, headReflogK: {{output: "old0"}}, remoteOnlyK: rwRemote, localOnlyK: rwLocal, mergesK: ok, rebaseRemote: ok, mbKey: {{output: "base1"}}, beforeKey: {{output: "1"}}, afterKey: {{output: "1"}}, rebaseMain: {{output: "CONFLICT", err: fail}},
				abortKey: ok, gitDirKey: {{output: "/nonexistent"}}, resetKey: {{err: fail}},
			},
			wantStatus: SyncStatusFailed, wantDetail: "could not restore original head",
		},
		{
			name: "diverged with conflicts is skipped and never pushed",
			mock: map[string][]resp{
				headKey: {{output: "saved1"}}, remoteKey: {{output: "remote1"}},
				ancestorKey: {{err: fail}}, reflogKey: ok, revListK: {{output: "remote1"}}, headReflogK: {{output: "old0"}}, remoteOnlyK: rwRemote, localOnlyK: rwLocal, mergesK: ok, rebaseRemote: {{output: "CONFLICT", err: fail}},
				abortKey: ok, gitDirKey: {{output: "/nonexistent"}},
			},
			wantStatus: SyncStatusSkipped, wantDetail: "diverged from origin/feature; resolve manually",
			wantCalled: []string{"rebase --abort"},
			wantNot:    []string{"push", "rebase --no-autostash --strategy=ort refs/remotes/origin/main"},
		},
		{
			name: "default rebase conflict after integrating restores original head",
			mock: map[string][]resp{
				headKey: {{output: "saved1"}, {output: "integrated1"}}, remoteKey: {{output: "remote1"}},
				ancestorKey: {{err: fail}}, reflogKey: ok, revListK: {{output: "remote1"}}, headReflogK: {{output: "old0"}}, remoteOnlyK: rwRemote, localOnlyK: rwLocal, mergesK: ok, rebaseRemote: ok, mbKey: {{output: "base1"}}, beforeKey: {{output: "1"}}, afterKey: {{output: "1"}}, rebaseMain: {{output: "CONFLICT", err: fail}},
				abortKey: ok, gitDirKey: {{output: "/nonexistent"}}, resetKey: ok,
			},
			wantStatus: SyncStatusFailed, wantDetail: "auto-aborted",
			wantCalled: []string{"reset --keep --no-recurse-submodules saved1"},
			wantNot:    []string{"push"},
		},
		{
			name: "default rebase conflict without integration needs no reset",
			mock: map[string][]resp{
				headKey: {{output: "saved1"}}, remoteKey: {{output: "remote1"}},
				ancestorKey: ok, rebaseMain: {{output: "CONFLICT", err: fail}},
				abortKey: ok, gitDirKey: {{output: "/nonexistent"}},
			},
			wantStatus: SyncStatusFailed, wantDetail: "auto-aborted",
			wantNot: []string{"reset", "push"},
		},
		{
			name: "push failure with failed revert is reported",
			mock: map[string][]resp{
				headKey: {{output: "saved1"}, {output: "new1"}}, remoteKey: {{output: "remote1"}},
				ancestorKey: ok, rebaseMain: ok,
				pushKey:  {{output: "stale info", err: fail}},
				resetKey: {{err: fail}},
			},
			wantStatus: SyncStatusFailed, wantDetail: "could not revert",
		},
		{
			name: "head lookup failure during restore still resets",
			mock: map[string][]resp{
				headKey: {{output: "saved1"}, {err: fail}}, remoteKey: {{output: "remote1"}},
				ancestorKey: ok, rebaseMain: {{output: "CONFLICT", err: fail}},
				abortKey: ok, gitDirKey: {{output: "/nonexistent"}}, resetKey: ok,
			},
			wantStatus: SyncStatusFailed, wantDetail: "rev-parse HEAD",
			wantCalled: []string{"reset --keep --no-recurse-submodules saved1"},
		},
		{
			name: "push failure reverts to saved head",
			mock: map[string][]resp{
				headKey: {{output: "saved1"}, {output: "new1"}}, remoteKey: {{output: "remote1"}},
				ancestorKey: ok, rebaseMain: ok,
				pushKey:  {{output: "stale info", err: fail}},
				resetKey: ok,
			},
			wantStatus: SyncStatusFailed, wantDetail: "push failed (reverted)",
			wantCalled: []string{"reset --keep --no-recurse-submodules saved1"},
		},
		{
			name: "unsafe merge in the default rebase range is skipped and head restored",
			mock: map[string][]resp{
				headKey: {{output: "saved1"}, {output: "new1"}}, remoteKey: {{output: "remote1"}},
				ancestorKey: ok,
				testRepo + " rev-list --merges --parents refs/remotes/origin/main..HEAD": {{err: fail}},
				resetKey: ok,
			},
			wantStatus: SyncStatusSkipped, wantDetail: "not rebasing onto origin/main",
			wantCalled: []string{"reset --keep --no-recurse-submodules saved1"},
			wantNot:    []string{"rebase --no-autostash --strategy=ort refs/remotes/origin/main", "push"},
		},
		{
			name: "unsafe merge skip reports a failed restore",
			mock: map[string][]resp{
				headKey: {{output: "saved1"}, {output: "new1"}}, remoteKey: {{output: "remote1"}},
				ancestorKey: ok,
				testRepo + " rev-list --merges --parents refs/remotes/origin/main..HEAD": {{err: fail}},
				resetKey: {{err: fail}},
			},
			wantStatus: SyncStatusSkipped, wantDetail: "could not restore original head",
		},
		{
			name: "failed ancestor check of a rewrite is an error",
			mock: map[string][]resp{
				headKey: {{output: "saved1"}}, remoteKey: {{output: "remote1"}},
				ancestorKey: {{err: fail}}, reflogKey: ok, revListK: {{err: fail}},
				testRepo + " merge-base --is-ancestor saved1 refs/remotes/origin/feature": {{err: exitError(128)}},
			},
			wantErr: true,
		},
		{
			name: "failed ancestor check after a conflict is an error",
			mock: map[string][]resp{
				headKey: {{output: "saved1"}}, remoteKey: {{output: "remote1"}},
				ancestorKey: {{err: fail}}, reflogKey: ok, revListK: {{output: "remote1"}}, headReflogK: {{output: "old0"}}, remoteOnlyK: rwRemote, localOnlyK: rwLocal, mergesK: ok, rebaseRemote: {{output: "CONFLICT", err: fail}},
				abortKey: ok, gitDirKey: {{output: "/nonexistent"}},
				testRepo + " merge-base --is-ancestor saved1 refs/remotes/origin/feature": {{err: fail}},
			},
			wantErr: true,
		},
		{
			name: "failed ancestor check of a dropped commit is an error",
			mock: map[string][]resp{
				headKey: {{output: "saved1"}, {output: "remote1"}}, remoteKey: {{output: "remote1"}},
				ancestorKey: {{err: fail}}, reflogKey: ok, revListK: {{output: "remote1"}}, headReflogK: {{output: "old0"}}, remoteOnlyK: rwRemote, localOnlyK: rwLocal, mergesK: ok, rebaseRemote: ok,
				mbKey: {{output: "base1"}}, beforeKey: {{output: "1"}}, afterKey: {{output: "0"}},
				resetKey: ok,
				testRepo + " merge-base --is-ancestor saved1 refs/remotes/origin/feature": {{err: errStopped}},
			},
			wantErr: true,
		},
		{
			name:    "initial head lookup fails",
			mock:    map[string][]resp{headKey: {{err: fail}}},
			wantErr: true,
		},
		{
			name:    "remote branch lookup fails",
			mock:    map[string][]resp{headKey: {{output: "saved1"}}, remoteKey: {{err: fail}}},
			wantErr: true,
		},
		{
			name: "head lookup after rebase fails",
			mock: map[string][]resp{
				headKey: {{output: "saved1"}, {err: fail}}, remoteKey: {{output: "remote1"}},
				ancestorKey: ok, rebaseMain: ok,
			},
			wantErr: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) { runSyncTaskCase(t, tt) })
	}
}

type syncTaskCase struct {
	name       string
	mock       map[string][]resp
	wantStatus string
	wantDetail string
	wantErr    bool
	wantCalled []string
	wantNot    []string
}

// exitError is git ending with an exit code.
type exitError int

func (e exitError) Error() string { return fmt.Sprintf("exit status %d", int(e)) }

func (e exitError) ExitCode() int { return int(e) }

func runSyncTaskCase(t *testing.T, tt syncTaskCase) {
	t.Helper()
	const defaultMergesKey = testRepo + " rev-list --merges --parents refs/remotes/origin/main..HEAD"
	if _, set := tt.mock[defaultMergesKey]; !set {
		tt.mock[defaultMergesKey] = []resp{{output: ""}}
	}
	const notContainedKey = testRepo + " merge-base --is-ancestor saved1 refs/remotes/origin/feature"
	if _, set := tt.mock[notContainedKey]; !set {
		tt.mock[notContainedKey] = []resp{{err: exitError(1)}}
	}
	r := &seqRunner{responses: tt.mock}
	SetRunner(r)
	t.Cleanup(func() { SetRunner(execRunner{}) })
	got, err := syncTaskBranch(t.Context(), testRepo, "feature", "main", syncOptions{})
	if tt.wantErr {
		if err == nil {
			t.Fatal("expected error, got nil")
		}
		return
	}
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.Status != tt.wantStatus {
		t.Errorf("Status = %q, want %q (detail %q)", got.Status, tt.wantStatus, got.Detail)
	}
	if !strings.Contains(got.Detail, tt.wantDetail) {
		t.Errorf("Detail %q should contain %q", got.Detail, tt.wantDetail)
	}
	assertCalls(t, r, tt.wantCalled, true)
	assertCalls(t, r, tt.wantNot, false)
}

func assertCalls(t *testing.T, r *seqRunner, subs []string, want bool) {
	t.Helper()
	for _, c := range subs {
		if r.called(c) != want {
			t.Errorf("call containing %q: want called=%v; calls: %v", c, want, r.calls)
		}
	}
}

func TestCommitCountErrors(t *testing.T) {
	const key = testRepo + " rev-list --count --no-merges a..b"
	tests := []struct {
		name string
		resp resp
	}{
		{"git error", resp{err: fmt.Errorf("boom")}},
		{"non numeric", resp{output: "abc"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			useMock(t, newMock(map[string]resp{key: tt.resp}))
			if _, err := commitCount(t.Context(), testRepo, "a..b"); err == nil {
				t.Fatal("expected error")
			}
		})
	}
}

func TestLocalCommitsSurvivedFailures(t *testing.T) {
	const (
		mb     = testRepo + " merge-base refs/remotes/origin/feature saved1"
		before = testRepo + " rev-list --count --no-merges base1..saved1"
		after  = testRepo + " rev-list --count --no-merges remote1..HEAD"
	)
	boom := fmt.Errorf("boom")
	tests := []struct {
		name string
		mock map[string]resp
	}{
		{"merge-base fails", map[string]resp{mb: {err: boom}}},
		{"before count fails", map[string]resp{mb: {output: "base1"}, before: {err: boom}}},
		{"after count fails", map[string]resp{mb: {output: "base1"}, before: {output: "1"}, after: {err: boom}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			useMock(t, newMock(tt.mock))
			if localCommitsSurvived(t.Context(), testRepo, "feature", "remote1", "saved1", gitRefHead) {
				t.Fatal("expected false")
			}
		})
	}
}

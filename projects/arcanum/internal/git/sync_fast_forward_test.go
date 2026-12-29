package git

// A sync moves a branch that has no commits of its own forward without a rebase.

import (
	"errors"
	"strings"
	"testing"
)

const (
	fileCRLF    = "crlf.txt"
	contentCRLF = "one\r\ntwo\r\n"
	fileAttrs   = ".gitattributes"
	attrsEOL    = "*.txt text eol=lf\n"
)

// pushEach has the collaborator commit each file on main in turn, and push every
// commit to the branches that come with it. That clone stays on main: git would
// not leave it with a file that looks modified.
func (e *sharedBranchEnv) pushEach(steps ...upstreamStep) {
	e.t.Helper()
	gitRun(e.t, e.theirs, "checkout", "main")
	for _, step := range steps {
		writeAndCommit(e.t, e.theirs, step.file, step.content, "add "+step.file)
		for _, branch := range step.to {
			gitRun(e.t, e.theirs, "push", "origin", "HEAD:refs/heads/"+branch)
		}
	}
}

type upstreamStep struct {
	file, content string
	to            []string
}

// TestSyncRepo_HiddenEditAndUpdateThatLooksModified has the update bring a file
// with CRLF endings and a rule by which git takes it for modified as soon as it
// is written. A rebase stops half-way on that, and its abort resets every file.
func TestSyncRepo_HiddenEditAndUpdateThatLooksModified(t *testing.T) {
	t.Parallel()
	both, onlyMain := []string{sharedBranch, "main"}, []string{"main"}
	tests := []struct {
		name  string
		steps []upstreamStep
	}{
		{
			name:  "file from the remote branch, rule from the default one",
			steps: []upstreamStep{{fileCRLF, contentCRLF, both}, {fileAttrs, attrsEOL, onlyMain}},
		},
		{
			name:  "both from the default branch",
			steps: []upstreamStep{{fileCRLF, contentCRLF, onlyMain}, {fileAttrs, attrsEOL, onlyMain}},
		},
		{
			name:  "both from the remote branch",
			steps: []upstreamStep{{fileCRLF, contentCRLF, both}, {fileAttrs, attrsEOL, both}},
		},
		{
			name:  "both from the remote branch, and more from the default one",
			steps: []upstreamStep{{fileCRLF, contentCRLF, both}, {fileAttrs, attrsEOL, both}, {fileMain, "main\n", onlyMain}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := newSharedBranchEnv(t)
			e.pushEach(tt.steps...)
			e.hideEdit()

			res, err := SyncRepo(t.Context(), e.mine)

			if err != nil || res.Status != SyncStatusSynced {
				t.Errorf("SyncRepo() = %+v, %v, want it synced", res, err)
			}
			assertFile(t, e.mine, fileShared, mineEdit)
			assertFile(t, e.mine, fileCRLF, contentCRLF)
			assertFile(t, e.mine, fileAttrs, attrsEOL)
			e.assertNoStash()
		})
	}
}

// TestSyncRepo_FastForwardIgnoresMergeSettings has settings of the user that
// would have a merge stash and reset, or leave HEAD where it is.
func TestSyncRepo_FastForwardIgnoresMergeSettings(t *testing.T) {
	t.Parallel()
	tests := []struct{ name, key, value string }{
		{name: "merge.autoStash", key: "merge.autoStash", value: "true"},
		{name: "--autostash of the branch", key: "branch." + sharedBranch + ".mergeOptions", value: "--autostash"},
		{name: "--squash of the branch", key: "branch." + sharedBranch + ".mergeOptions", value: "--squash"},
		{name: "--no-ff of the branch", key: "branch." + sharedBranch + ".mergeOptions", value: "--no-ff"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := newSharedBranchEnv(t)
			both := []string{sharedBranch, "main"}
			e.pushEach(
				upstreamStep{fileCRLF, contentCRLF, both},
				upstreamStep{fileAttrs, attrsEOL, both},
				upstreamStep{fileMain, "main\n", []string{"main"}},
			)
			gitRun(t, e.mine, "config", tt.key, tt.value)
			e.hideEdit()

			res, err := SyncRepo(t.Context(), e.mine)

			if err != nil || res.Status != SyncStatusSynced {
				t.Errorf("SyncRepo() = %+v, %v, want it synced", res, err)
			}
			assertFile(t, e.mine, fileShared, mineEdit)
			if head, main := e.head(), gitRun(t, e.mine, "rev-parse", "origin/main"); head != main {
				t.Errorf("HEAD = %s, want origin/main %s", head, main)
			}
			e.assertNoStash()
		})
	}
}

// TestMoveOnto has git answer each of the questions and commands.
func TestMoveOnto(t *testing.T) {
	const (
		onto        = "origin/main"
		replays     = testRepo + " rev-list --max-count=1 " + onto + "..HEAD --"
		rebase      = testRepo + " rebase " + onto
		fastForward = testRepo + " -c submodule.recurse=false merge --ff-only --no-autostash --no-squash --no-overwrite-ignore " + onto
	)
	tests := []struct {
		name    string
		mock    map[string]resp
		wantErr string
	}{
		{name: "commits to replay", mock: map[string]resp{replays: {output: "c0ffee"}, rebase: {}}},
		{name: "nothing to replay", mock: map[string]resp{replays: {}, fastForward: {}}},
		{name: "not known", mock: map[string]resp{replays: {err: errTest}}, wantErr: "listing the commits that are not in " + onto},
		{name: "rebase fails", mock: map[string]resp{replays: {output: "c0ffee"}, rebase: {err: errTest}}, wantErr: "rebase onto " + onto},
		{name: "fast-forward fails", mock: map[string]resp{replays: {}, fastForward: {err: errTest}}, wantErr: "fast-forward to " + onto},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			useMock(t, newMock(tt.mock))

			err := moveOnto(t.Context(), testRepo, onto)

			if tt.wantErr == "" {
				if err != nil {
					t.Errorf("moveOnto() = %v", err)
				}
				return
			}
			if !errors.Is(err, errTest) || !strings.Contains(err.Error(), tt.wantErr) {
				t.Errorf("moveOnto() = %v, want an error with %q", err, tt.wantErr)
			}
		})
	}
}

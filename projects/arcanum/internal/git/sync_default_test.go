package git

import (
	"errors"
	"fmt"
	"strings"
	"testing"
)

// ---------------------------------------------------------------------------
// Sync helper functions
// ---------------------------------------------------------------------------

func TestSyncDefaultBranch(t *testing.T) {
	const (
		distance = testRepo + " rev-list --left-right --count HEAD...@{upstream}"
		merge    = testRepo + " merge --ff-only --no-autostash --no-squash --no-overwrite-ignore @{upstream}"
	)
	tests := []struct {
		name       string
		mock       map[string]resp
		wantStatus string
		wantDetail string
		wantErr    error
	}{
		{name: "behind", mock: map[string]resp{distance: {output: "0\t2"}, merge: {}}, wantStatus: SyncStatusSynced, wantDetail: "fast-forwarded main"},
		{name: "current", mock: map[string]resp{distance: {output: "0\t0"}}, wantStatus: SyncStatusUnchanged, wantDetail: detailUpToDate},
		{name: "ahead", mock: map[string]resp{distance: {output: "3\t0"}}, wantStatus: SyncStatusUnchanged, wantDetail: detailUpToDate},
		{name: "diverged", mock: map[string]resp{distance: {output: "1\t2"}}, wantStatus: SyncStatusSkipped, wantDetail: "commits that are not on its upstream"},
		{name: "no upstream", mock: map[string]resp{distance: {output: "no upstream configured", err: errTest}}, wantStatus: SyncStatusSkipped, wantDetail: "no upstream configured"},
		{name: "unreadable counts", mock: map[string]resp{distance: {output: "none"}}, wantStatus: SyncStatusSkipped, wantDetail: "fast-forward failed: none"},
		{name: "refused", mock: map[string]resp{distance: {output: "0\t2"}, merge: {output: "fatal", err: errTest}}, wantStatus: SyncStatusFailed, wantDetail: "fast-forward failed: fatal"},
		{name: "distance stopped", mock: map[string]resp{distance: {err: errStopped}}, wantErr: errStopped},
		{name: "merge stopped", mock: map[string]resp{distance: {output: "0\t2"}, merge: {err: errStopped}}, wantErr: errStopped},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			useMock(t, newMock(tt.mock))
			r, err := syncDefaultBranch(t.Context(), testRepo, "main")
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("error = %v, want %v", err, tt.wantErr)
			}
			if err == nil && (r.Status != tt.wantStatus || !strings.Contains(r.Detail, tt.wantDetail)) {
				t.Errorf("syncDefaultBranch() = %+v, want %s: %s", r, tt.wantStatus, tt.wantDetail)
			}
		})
	}
}

const (
	testPushedSHA = "abc123"
	countUnpushed = testRepo + " rev-list --count refs/heads/feature --not " + testPushedSHA + " refs/remotes/origin/main"
)

func TestKeepMergedBranch(t *testing.T) {
	tests := []struct {
		name       string
		sha        string
		mock       map[string]resp
		wantDetail string
		wantErr    error
	}{
		{name: "nothing unpushed", sha: testPushedSHA, mock: map[string]resp{countUnpushed: {output: "0\n"}}},
		{name: "unpushed", sha: testPushedSHA, mock: map[string]resp{countUnpushed: {output: "3\n"}}, wantDetail: "never pushed: 3"},
		{name: "not known what was pushed", wantDetail: reasonPrunedBefore},
		{name: "count fails", sha: testPushedSHA, mock: map[string]resp{countUnpushed: {output: "fatal", err: errTest}}, wantDetail: reasonNotCounted},
		{name: "unreadable count", sha: testPushedSHA, mock: map[string]resp{countUnpushed: {output: "none"}}, wantDetail: reasonNotCounted},
		{name: "count stopped", sha: testPushedSHA, mock: map[string]resp{countUnpushed: {err: errStopped}}, wantErr: errStopped},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			useMock(t, newMock(tt.mock))
			r, err := keepMergedBranch(t.Context(), testRepo, "feature", "main", tt.sha)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("error = %v, want %v", err, tt.wantErr)
			}
			switch {
			case tt.wantDetail == "":
				if r != nil {
					t.Errorf("result = %+v, want none", r)
				}
			case r == nil || r.Status != SyncStatusSkipped || !strings.Contains(r.Detail, tt.wantDetail):
				t.Errorf("result = %+v, want skipped: %s", r, tt.wantDetail)
			}
		})
	}
}

func TestSyncMergedBranch_Success(t *testing.T) {
	useMock(t, newMock(map[string]resp{
		countUnpushed: {output: "0\n"},
		testRepo + " checkout --no-recurse-submodules --no-overwrite-ignore main":                  {output: ""},
		testRepo + " branch -D feature":                                                            {output: ""},
		testRepo + " merge --ff-only --no-autostash --no-squash --no-overwrite-ignore @{upstream}": {output: "Already up to date."},
	}))
	r, err := syncMergedBranch(t.Context(), testRepo, "feature", "main", testPushedSHA)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if r.Status != SyncStatusCleaned {
		t.Errorf("Status = %q, want %q", r.Status, SyncStatusCleaned)
	}
}

func TestSyncMergedBranch_CheckoutFails(t *testing.T) {
	useMock(t, newMock(map[string]resp{
		countUnpushed: {output: "0\n"},
		testRepo + " checkout --no-recurse-submodules --no-overwrite-ignore main": {output: "error", err: fmt.Errorf("fail")},
	}))
	r, err := syncMergedBranch(t.Context(), testRepo, "feature", "main", testPushedSHA)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if r.Status != SyncStatusFailed {
		t.Errorf("Status = %q, want %q", r.Status, SyncStatusFailed)
	}
}

func TestSyncMergedBranch_PullFails_RealignSucceeds(t *testing.T) {
	useMock(t, newMock(map[string]resp{
		countUnpushed: {output: "0\n"},
		testRepo + " checkout --no-recurse-submodules --no-overwrite-ignore main":                               {output: ""},
		testRepo + " branch -D feature":                                                                         {output: ""},
		testRepo + " merge --ff-only --no-autostash --no-squash --no-overwrite-ignore @{upstream}":              {output: "fatal", err: fmt.Errorf("fail")},
		testRepo + " rev-list --count refs/remotes/origin/main..refs/heads/main":                                {output: "0\n"},
		testRepo + " merge --ff-only --no-autostash --no-squash --no-overwrite-ignore refs/remotes/origin/main": {output: "Updating abc123..def456"},
	}))
	r, err := syncMergedBranch(t.Context(), testRepo, "feature", "main", testPushedSHA)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if r.Status != SyncStatusCleaned {
		t.Errorf("Status = %q, want %q", r.Status, SyncStatusCleaned)
	}
	if !strings.Contains(r.Detail, "merged branch feature removed") {
		t.Errorf("Detail %q should mention successful cleanup", r.Detail)
	}
}

func TestSyncMergedBranch_PullFails_RealignFails(t *testing.T) {
	useMock(t, newMock(map[string]resp{
		countUnpushed: {output: "0\n"},
		testRepo + " checkout --no-recurse-submodules --no-overwrite-ignore main":                               {output: ""},
		testRepo + " branch -D feature":                                                                         {output: ""},
		testRepo + " merge --ff-only --no-autostash --no-squash --no-overwrite-ignore @{upstream}":              {output: "fatal", err: fmt.Errorf("fail")},
		testRepo + " rev-list --count refs/remotes/origin/main..refs/heads/main":                                {output: "0\n"},
		testRepo + " merge --ff-only --no-autostash --no-squash --no-overwrite-ignore refs/remotes/origin/main": {output: "error", err: fmt.Errorf("fail")},
	}))
	r, err := syncMergedBranch(t.Context(), testRepo, "feature", "main", testPushedSHA)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if r.Status != SyncStatusFailed || !r.Changed {
		t.Errorf("result = %+v, want it failed after a change", r)
	}
	if !strings.Contains(r.Detail, "removed, now on main, but fast-forward failed") {
		t.Errorf("Detail %q should mention update failure", r.Detail)
	}
}

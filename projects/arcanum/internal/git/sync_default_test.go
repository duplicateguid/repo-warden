package git

import (
	"fmt"
	"strings"
	"testing"
)

// ---------------------------------------------------------------------------
// Sync helper functions
// ---------------------------------------------------------------------------

func TestSyncDefaultBranch_Success(t *testing.T) {
	useMock(t, newMock(map[string]resp{
		testRepo + " merge --ff-only @{upstream}": {output: "Already up to date."},
	}))
	r, err := syncDefaultBranch(t.Context(), testRepo, "main")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if r.Status != SyncStatusSynced {
		t.Errorf("Status = %q, want %q", r.Status, SyncStatusSynced)
	}
}

func TestSyncDefaultBranch_Failure(t *testing.T) {
	useMock(t, newMock(map[string]resp{
		testRepo + " merge --ff-only @{upstream}": {output: "fatal", err: fmt.Errorf("fail")},
	}))
	r, err := syncDefaultBranch(t.Context(), testRepo, "main")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if r.Status != SyncStatusSkipped {
		t.Errorf("Status = %q, want %q", r.Status, SyncStatusSkipped)
	}
}

func TestSyncMergedBranch_Success(t *testing.T) {
	useMock(t, newMock(map[string]resp{
		testRepo + " checkout --no-recurse-submodules main": {output: ""},
		testRepo + " branch -D feature":                     {output: ""},
		testRepo + " merge --ff-only @{upstream}":           {output: "Already up to date."},
	}))
	r, err := syncMergedBranch(t.Context(), testRepo, "feature", "main")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if r.Status != SyncStatusCleaned {
		t.Errorf("Status = %q, want %q", r.Status, SyncStatusCleaned)
	}
}

func TestSyncMergedBranch_CheckoutFails(t *testing.T) {
	useMock(t, newMock(map[string]resp{
		testRepo + " checkout --no-recurse-submodules main": {output: "error", err: fmt.Errorf("fail")},
	}))
	r, err := syncMergedBranch(t.Context(), testRepo, "feature", "main")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if r.Status != SyncStatusFailed {
		t.Errorf("Status = %q, want %q", r.Status, SyncStatusFailed)
	}
}

func TestSyncMergedBranch_PullFails_ResetSucceeds(t *testing.T) {
	useMock(t, newMock(map[string]resp{
		testRepo + " checkout --no-recurse-submodules main":            {output: ""},
		testRepo + " branch -D feature":                                {output: ""},
		testRepo + " merge --ff-only @{upstream}":                      {output: "fatal", err: fmt.Errorf("fail")},
		testRepo + " rev-list --count origin/main..main":               {output: "0\n"},
		testRepo + " reset --hard --no-recurse-submodules origin/main": {output: "HEAD is now at abc123"},
	}))
	r, err := syncMergedBranch(t.Context(), testRepo, "feature", "main")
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

func TestSyncMergedBranch_PullFails_ResetFails(t *testing.T) {
	useMock(t, newMock(map[string]resp{
		testRepo + " checkout --no-recurse-submodules main":            {output: ""},
		testRepo + " branch -D feature":                                {output: ""},
		testRepo + " merge --ff-only @{upstream}":                      {output: "fatal", err: fmt.Errorf("fail")},
		testRepo + " rev-list --count origin/main..main":               {output: "0\n"},
		testRepo + " reset --hard --no-recurse-submodules origin/main": {output: "error", err: fmt.Errorf("fail")},
	}))
	r, err := syncMergedBranch(t.Context(), testRepo, "feature", "main")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if r.Status != SyncStatusCleaned {
		t.Errorf("Status = %q, want %q", r.Status, SyncStatusCleaned)
	}
	if !strings.Contains(r.Detail, "could not update") {
		t.Errorf("Detail %q should mention update failure", r.Detail)
	}
}

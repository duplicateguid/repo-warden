package git

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// ---------------------------------------------------------------------------
// GetDefaultBranch
// ---------------------------------------------------------------------------

func TestGetDefaultBranch(t *testing.T) {
	tests := []struct {
		name      string
		mock      map[string]resp
		want      string
		wantErr   bool
		errSubstr string
	}{
		{
			name: "symbolic-ref succeeds with main",
			mock: map[string]resp{
				testRepo + " symbolic-ref refs/remotes/origin/HEAD": {output: "refs/remotes/origin/main"},
			},
			want: "main",
		},
		{
			name: "symbolic-ref succeeds with slashed branch",
			mock: map[string]resp{
				testRepo + " symbolic-ref refs/remotes/origin/HEAD": {output: "refs/remotes/origin/release/1.0"},
			},
			want: "release/1.0",
		},
		{
			name: "symbolic-ref fails, fallback to main",
			mock: map[string]resp{
				testRepo + " symbolic-ref refs/remotes/origin/HEAD": {err: fmt.Errorf("not set")},
				testRepo + " rev-parse --verify origin/main":        {output: "abc123"},
			},
			want: "main",
		},
		{
			name: "symbolic-ref fails, fallback to master",
			mock: map[string]resp{
				testRepo + " symbolic-ref refs/remotes/origin/HEAD": {err: fmt.Errorf("not set")},
				testRepo + " rev-parse --verify origin/main":        {err: fmt.Errorf("no ref")},
				testRepo + " rev-parse --verify origin/master":      {output: "abc123"},
			},
			want: "master",
		},
		{
			name: "all fail",
			mock: map[string]resp{
				testRepo + " symbolic-ref refs/remotes/origin/HEAD": {err: fmt.Errorf("not set")},
				testRepo + " rev-parse --verify origin/main":        {err: fmt.Errorf("no ref")},
				testRepo + " rev-parse --verify origin/master":      {err: fmt.Errorf("no ref")},
			},
			wantErr:   true,
			errSubstr: "cannot determine default branch",
		},
		{
			name: "unexpected output format",
			mock: map[string]resp{
				testRepo + " symbolic-ref refs/remotes/origin/HEAD": {output: "unexpected"},
			},
			wantErr:   true,
			errSubstr: "unexpected symbolic-ref output",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			useMock(t, newMock(tt.mock))
			got, err := GetDefaultBranch(testRepo)
			if tt.wantErr {
				if err == nil {
					t.Fatal("expected error, got nil")
				}
				if tt.errSubstr != "" && !strings.Contains(err.Error(), tt.errSubstr) {
					t.Errorf("error %q should contain %q", err, tt.errSubstr)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

// ---------------------------------------------------------------------------
// SyncRepo
// ---------------------------------------------------------------------------

func TestSyncRepo(t *testing.T) {
	tests := []struct {
		name       string
		setup      func(t *testing.T) string // returns repoPath, sets up temp dirs if needed
		mock       func(repoPath string) map[string]resp
		wantStatus string
		wantErr    bool
		errSubstr  string
		detailSub  string
	}{
		// Pre-flight checks
		{
			name: "auto-stash with uncommitted changes then sync",
			setup: func(t *testing.T) string {
				t.Helper()
				return testRepo
			},
			mock: func(rp string) map[string]resp {
				return map[string]resp{
					rp + " rev-parse --git-dir":                   {output: "/nonexistent"},
					rp + " stash push -u -m arcanum-auto-stash":   {output: "Saved working directory"},
					rp + " symbolic-ref refs/remotes/origin/HEAD": {output: "refs/remotes/origin/main"},
					rp + " rev-parse --abbrev-ref HEAD":           {output: "main"},
					rp + " fetch --all --prune":                   {output: ""},
					rp + " pull --ff-only":                        {output: "Already up to date."},
					rp + " stash pop":                             {output: ""},
				}
			},
			wantStatus: SyncStatusSynced,
			detailSub:  "fast-forwarded main",
		},
		{
			name: "stash fails skips sync",
			setup: func(t *testing.T) string {
				t.Helper()
				return testRepo
			},
			mock: func(rp string) map[string]resp {
				return map[string]resp{
					rp + " rev-parse --git-dir":                 {output: "/nonexistent"},
					rp + " stash push -u -m arcanum-auto-stash": {output: "error", err: fmt.Errorf("stash failed")},
				}
			},
			wantStatus: SyncStatusSkipped,
			detailSub:  "stash failed",
		},
		{
			name: "rebase in progress",
			setup: func(t *testing.T) string {
				t.Helper()
				dir := t.TempDir()
				os.MkdirAll(filepath.Join(dir, ".git", "rebase-merge"), 0o755)
				return dir
			},
			mock: func(rp string) map[string]resp {
				return map[string]resp{
					rp + " rev-parse --git-dir": {output: ".git"},
				}
			},
			wantStatus: SyncStatusSkipped,
			detailSub:  "rebase or merge in progress",
		},
		{
			name: "merge in progress",
			setup: func(t *testing.T) string {
				t.Helper()
				dir := t.TempDir()
				os.MkdirAll(filepath.Join(dir, ".git"), 0o755)
				os.WriteFile(filepath.Join(dir, ".git", "MERGE_HEAD"), []byte("abc"), 0o644)
				return dir
			},
			mock: func(rp string) map[string]resp {
				return map[string]resp{
					rp + " rev-parse --git-dir": {output: ".git"},
				}
			},
			wantStatus: SyncStatusSkipped,
			detailSub:  "rebase or merge in progress",
		},
		// Phase 1 — default branch
		{
			name:  "on default branch, ff-only succeeds",
			setup: func(t *testing.T) string { t.Helper(); return testRepo },
			mock: func(rp string) map[string]resp {
				return map[string]resp{
					rp + " stash push -u -m arcanum-auto-stash":   {output: "No local changes to save"},
					rp + " rev-parse --git-dir":                   {output: "/nonexistent"},
					rp + " symbolic-ref refs/remotes/origin/HEAD": {output: "refs/remotes/origin/main"},
					rp + " rev-parse --abbrev-ref HEAD":           {output: "main"},
					rp + " fetch --all --prune":                   {output: ""},
					rp + " pull --ff-only":                        {output: "Already up to date."},
				}
			},
			wantStatus: SyncStatusSynced,
			detailSub:  "fast-forwarded main",
		},
		{
			name:  "on default branch, ff-only fails",
			setup: func(t *testing.T) string { t.Helper(); return testRepo },
			mock: func(rp string) map[string]resp {
				return map[string]resp{
					rp + " stash push -u -m arcanum-auto-stash":   {output: "No local changes to save"},
					rp + " rev-parse --git-dir":                   {output: "/nonexistent"},
					rp + " symbolic-ref refs/remotes/origin/HEAD": {output: "refs/remotes/origin/main"},
					rp + " rev-parse --abbrev-ref HEAD":           {output: "main"},
					rp + " fetch --all --prune":                   {output: ""},
					rp + " pull --ff-only":                        {output: "fatal: not possible", err: fmt.Errorf("exit 1")},
				}
			},
			wantStatus: SyncStatusSkipped,
			detailSub:  "ff-only pull failed",
		},
		// Phase 2 — merged branch cleanup
		{
			name:  "merged branch cleanup",
			setup: func(t *testing.T) string { t.Helper(); return testRepo },
			mock: func(rp string) map[string]resp {
				return map[string]resp{
					rp + " stash push -u -m arcanum-auto-stash":            {output: "No local changes to save"},
					rp + " rev-parse --git-dir":                            {output: "/nonexistent"},
					rp + " symbolic-ref refs/remotes/origin/HEAD":          {output: "refs/remotes/origin/main"},
					rp + " rev-parse --abbrev-ref HEAD":                    {output: "feature"},
					rp + " fetch --all --prune":                            {output: ""},
					rp + " rev-parse --verify refs/remotes/origin/feature": {err: fmt.Errorf("not found")},
					rp + " config --get branch.feature.remote":             {output: "origin"},
					rp + " checkout main":                                  {output: ""},
					rp + " branch -D feature":                              {output: ""},
					rp + " pull --ff-only":                                 {output: "Already up to date."},
				}
			},
			wantStatus: SyncStatusCleaned,
			detailSub:  "merged branch feature removed",
		},
		{
			name:  "merged branch, checkout fails",
			setup: func(t *testing.T) string { t.Helper(); return testRepo },
			mock: func(rp string) map[string]resp {
				return map[string]resp{
					rp + " stash push -u -m arcanum-auto-stash":            {output: "No local changes to save"},
					rp + " rev-parse --git-dir":                            {output: "/nonexistent"},
					rp + " symbolic-ref refs/remotes/origin/HEAD":          {output: "refs/remotes/origin/main"},
					rp + " rev-parse --abbrev-ref HEAD":                    {output: "feature"},
					rp + " fetch --all --prune":                            {output: ""},
					rp + " rev-parse --verify refs/remotes/origin/feature": {err: fmt.Errorf("not found")},
					rp + " config --get branch.feature.remote":             {output: "origin"},
					rp + " checkout main":                                  {output: "error", err: fmt.Errorf("checkout failed")},
				}
			},
			wantStatus: SyncStatusFailed,
			detailSub:  "checkout main",
		},
		// Phase 3 — task branch
		{
			name:  "task branch rebase succeeds",
			setup: func(t *testing.T) string { t.Helper(); return testRepo },
			mock: func(rp string) map[string]resp {
				return map[string]resp{
					rp + " stash push -u -m arcanum-auto-stash":                                   {output: "No local changes to save"},
					rp + " rev-parse --git-dir":                                                   {output: "/nonexistent"},
					rp + " symbolic-ref refs/remotes/origin/HEAD":                                 {output: "refs/remotes/origin/main"},
					rp + " rev-parse --abbrev-ref HEAD":                                           {output: "feature"},
					rp + " fetch --all --prune":                                                   {output: ""},
					rp + " rev-parse --verify refs/remotes/origin/feature":                        {output: "abc123"},
					rp + " rev-parse --abbrev-ref @{upstream}":                                    {output: "origin/feature"},
					rp + " rev-parse --symbolic-full-name feature@{push}":                         {output: "refs/remotes/origin/feature"},
					rp + " rev-parse HEAD":                                                        {output: "abc123"},
					rp + " rev-parse origin/feature":                                              {output: "def456"},
					rp + " merge-base --is-ancestor origin/feature HEAD":                          {output: ""},
					rp + " rev-list --merges --parents origin/main..HEAD":                         {output: ""},
					rp + " rebase origin/main":                                                    {output: ""},
					rp + " push origin --force-with-lease=feature:def456 HEAD:refs/heads/feature": {output: ""},
				}
			},
			wantStatus: SyncStatusSynced,
			detailSub:  "rebased onto origin/main",
		},
		{
			name:  "task branch push target is a fork",
			setup: func(t *testing.T) string { t.Helper(); return testRepo },
			mock: func(rp string) map[string]resp {
				return map[string]resp{
					rp + " stash push -u -m arcanum-auto-stash":            {output: "No local changes to save"},
					rp + " rev-parse --git-dir":                            {output: "/nonexistent"},
					rp + " symbolic-ref refs/remotes/origin/HEAD":          {output: "refs/remotes/origin/main"},
					rp + " rev-parse --abbrev-ref HEAD":                    {output: "feature"},
					rp + " fetch --all --prune":                            {output: ""},
					rp + " rev-parse --verify refs/remotes/origin/feature": {output: "abc123"},
					rp + " rev-parse --abbrev-ref @{upstream}":             {output: "origin/feature"},
					rp + " rev-parse --symbolic-full-name feature@{push}":  {output: "refs/remotes/fork/feature"},
				}
			},
			wantStatus: SyncStatusSkipped,
			detailSub:  "push target of feature is not origin/feature",
		},
		{
			name:  "task branch push target unresolvable",
			setup: func(t *testing.T) string { t.Helper(); return testRepo },
			mock: func(rp string) map[string]resp {
				return map[string]resp{
					rp + " stash push -u -m arcanum-auto-stash":            {output: "No local changes to save"},
					rp + " rev-parse --git-dir":                            {output: "/nonexistent"},
					rp + " symbolic-ref refs/remotes/origin/HEAD":          {output: "refs/remotes/origin/main"},
					rp + " rev-parse --abbrev-ref HEAD":                    {output: "feature"},
					rp + " fetch --all --prune":                            {output: ""},
					rp + " rev-parse --verify refs/remotes/origin/feature": {output: "abc123"},
					rp + " rev-parse --abbrev-ref @{upstream}":             {output: "origin/feature"},
					rp + " rev-parse --symbolic-full-name feature@{push}":  {err: fmt.Errorf("no push")},
				}
			},
			wantStatus: SyncStatusSkipped,
			detailSub:  "push target of feature is not origin/feature",
		},
		{
			name:  "task branch no upstream",
			setup: func(t *testing.T) string { t.Helper(); return testRepo },
			mock: func(rp string) map[string]resp {
				return map[string]resp{
					rp + " stash push -u -m arcanum-auto-stash":            {output: "No local changes to save"},
					rp + " rev-parse --git-dir":                            {output: "/nonexistent"},
					rp + " symbolic-ref refs/remotes/origin/HEAD":          {output: "refs/remotes/origin/main"},
					rp + " rev-parse --abbrev-ref HEAD":                    {output: "feature"},
					rp + " fetch --all --prune":                            {output: ""},
					rp + " rev-parse --verify refs/remotes/origin/feature": {output: "abc123"},
					rp + " rev-parse --abbrev-ref @{upstream}":             {err: fmt.Errorf("no upstream")},
				}
			},
			wantStatus: SyncStatusSkipped,
			detailSub:  "no upstream branch",
		},
		{
			name:  "task branch rebase fails",
			setup: func(t *testing.T) string { t.Helper(); return testRepo },
			mock: func(rp string) map[string]resp {
				return map[string]resp{
					rp + " stash push -u -m arcanum-auto-stash":            {output: "No local changes to save"},
					rp + " rev-parse --git-dir":                            {output: "/nonexistent"},
					rp + " symbolic-ref refs/remotes/origin/HEAD":          {output: "refs/remotes/origin/main"},
					rp + " rev-parse --abbrev-ref HEAD":                    {output: "feature"},
					rp + " fetch --all --prune":                            {output: ""},
					rp + " rev-parse --verify refs/remotes/origin/feature": {output: "abc123"},
					rp + " rev-parse --abbrev-ref @{upstream}":             {output: "origin/feature"},
					rp + " rev-parse --symbolic-full-name feature@{push}":  {output: "refs/remotes/origin/feature"},
					rp + " rev-parse HEAD":                                 {output: "abc123"},
					rp + " rev-parse origin/feature":                       {output: "def456"},
					rp + " merge-base --is-ancestor origin/feature HEAD":   {output: ""},
					rp + " rev-list --merges --parents origin/main..HEAD":  {output: ""},
					rp + " rebase origin/main":                             {output: "CONFLICT", err: fmt.Errorf("conflict")},
					rp + " rebase --abort":                                 {output: ""},
				}
			},
			wantStatus: SyncStatusFailed,
			detailSub:  "auto-aborted",
		},
		{
			name:  "task branch push fails",
			setup: func(t *testing.T) string { t.Helper(); return testRepo },
			mock: func(rp string) map[string]resp {
				return map[string]resp{
					rp + " stash push -u -m arcanum-auto-stash":                                   {output: "No local changes to save"},
					rp + " rev-parse --git-dir":                                                   {output: "/nonexistent"},
					rp + " symbolic-ref refs/remotes/origin/HEAD":                                 {output: "refs/remotes/origin/main"},
					rp + " rev-parse --abbrev-ref HEAD":                                           {output: "feature"},
					rp + " fetch --all --prune":                                                   {output: ""},
					rp + " rev-parse --verify refs/remotes/origin/feature":                        {output: "abc123"},
					rp + " rev-parse --abbrev-ref @{upstream}":                                    {output: "origin/feature"},
					rp + " rev-parse --symbolic-full-name feature@{push}":                         {output: "refs/remotes/origin/feature"},
					rp + " rev-parse HEAD":                                                        {output: "abc123"},
					rp + " rev-parse origin/feature":                                              {output: "def456"},
					rp + " merge-base --is-ancestor origin/feature HEAD":                          {output: ""},
					rp + " rev-list --merges --parents origin/main..HEAD":                         {output: ""},
					rp + " rebase origin/main":                                                    {output: ""},
					rp + " push origin --force-with-lease=feature:def456 HEAD:refs/heads/feature": {output: "rejected", err: fmt.Errorf("push failed")},
					rp + " reset --hard abc123":                                                   {output: ""},
				}
			},
			wantStatus: SyncStatusFailed,
			detailSub:  "reverted",
		},
		// Error cases
		{
			name:  "GetDefaultBranch fails",
			setup: func(t *testing.T) string { t.Helper(); return testRepo },
			mock: func(rp string) map[string]resp {
				return map[string]resp{
					rp + " stash push -u -m arcanum-auto-stash":   {output: "No local changes to save"},
					rp + " rev-parse --git-dir":                   {output: "/nonexistent"},
					rp + " symbolic-ref refs/remotes/origin/HEAD": {err: fmt.Errorf("fail")},
					rp + " rev-parse --verify origin/main":        {err: fmt.Errorf("fail")},
					rp + " rev-parse --verify origin/master":      {err: fmt.Errorf("fail")},
				}
			},
			wantErr:   true,
			errSubstr: "detecting default branch",
		},
		{
			name:  "getCurrentBranch fails",
			setup: func(t *testing.T) string { t.Helper(); return testRepo },
			mock: func(rp string) map[string]resp {
				return map[string]resp{
					rp + " stash push -u -m arcanum-auto-stash":   {output: "No local changes to save"},
					rp + " rev-parse --git-dir":                   {output: "/nonexistent"},
					rp + " symbolic-ref refs/remotes/origin/HEAD": {output: "refs/remotes/origin/main"},
					rp + " rev-parse --abbrev-ref HEAD":           {err: fmt.Errorf("detached")},
				}
			},
			wantErr:   true,
			errSubstr: "getting current branch",
		},
		{
			name:  "fetchWithPrune fails",
			setup: func(t *testing.T) string { t.Helper(); return testRepo },
			mock: func(rp string) map[string]resp {
				return map[string]resp{
					rp + " stash push -u -m arcanum-auto-stash":   {output: "No local changes to save"},
					rp + " rev-parse --git-dir":                   {output: "/nonexistent"},
					rp + " symbolic-ref refs/remotes/origin/HEAD": {output: "refs/remotes/origin/main"},
					rp + " rev-parse --abbrev-ref HEAD":           {output: "main"},
					rp + " fetch --all --prune":                   {output: "fatal", err: fmt.Errorf("network error")},
				}
			},
			wantErr:   true,
			errSubstr: "fetch --prune",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rp := tt.setup(t)
			useMock(t, newMock(tt.mock(rp)))
			result, err := SyncRepo(rp)
			if tt.wantErr {
				if err == nil {
					t.Fatal("expected error, got nil")
				}
				if tt.errSubstr != "" && !strings.Contains(err.Error(), tt.errSubstr) {
					t.Errorf("error %q should contain %q", err, tt.errSubstr)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if result.Status != tt.wantStatus {
				t.Errorf("Status = %q, want %q", result.Status, tt.wantStatus)
			}
			if tt.detailSub != "" && !strings.Contains(result.Detail, tt.detailSub) {
				t.Errorf("Detail %q should contain %q", result.Detail, tt.detailSub)
			}
		})
	}
}

// ---------------------------------------------------------------------------
// Stash helpers
// ---------------------------------------------------------------------------

func TestStashChanges(t *testing.T) {
	tests := []struct {
		name      string
		mock      map[string]resp
		wantStash bool
		wantErr   bool
	}{
		{
			name:      "clean repo — no stash created",
			mock:      map[string]resp{testRepo + " stash push -u -m arcanum-auto-stash": {output: "No local changes to save"}},
			wantStash: false,
		},
		{
			name:      "dirty repo — stash created",
			mock:      map[string]resp{testRepo + " stash push -u -m arcanum-auto-stash": {output: "Saved working directory and index state On feature: arcanum-auto-stash"}},
			wantStash: true,
		},
		{
			name:    "stash command fails",
			mock:    map[string]resp{testRepo + " stash push -u -m arcanum-auto-stash": {output: "error", err: fmt.Errorf("cannot stash")}},
			wantErr: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			useMock(t, newMock(tt.mock))
			got, err := stashChanges(testRepo)
			if tt.wantErr {
				if err == nil {
					t.Fatal("expected error, got nil")
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != tt.wantStash {
				t.Errorf("stashChanges = %v, want %v", got, tt.wantStash)
			}
		})
	}
}

func TestPopStash(t *testing.T) {
	tests := []struct {
		name    string
		mock    map[string]resp
		wantErr bool
	}{
		{
			name: "pop succeeds",
			mock: map[string]resp{testRepo + " stash pop": {output: ""}},
		},
		{
			name:    "pop fails",
			mock:    map[string]resp{testRepo + " stash pop": {output: "conflict", err: fmt.Errorf("merge conflict")}},
			wantErr: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			useMock(t, newMock(tt.mock))
			err := popStash(testRepo)
			if tt.wantErr {
				if err == nil {
					t.Fatal("expected error, got nil")
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}
}

// ---------------------------------------------------------------------------
// Sync helper functions
// ---------------------------------------------------------------------------

func TestSyncDefaultBranch_Success(t *testing.T) {
	useMock(t, newMock(map[string]resp{
		testRepo + " pull --ff-only": {output: "Already up to date."},
	}))
	r, err := syncDefaultBranch(testRepo, "main")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if r.Status != SyncStatusSynced {
		t.Errorf("Status = %q, want %q", r.Status, SyncStatusSynced)
	}
}

func TestSyncDefaultBranch_Failure(t *testing.T) {
	useMock(t, newMock(map[string]resp{
		testRepo + " pull --ff-only": {output: "fatal", err: fmt.Errorf("fail")},
	}))
	r, err := syncDefaultBranch(testRepo, "main")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if r.Status != SyncStatusSkipped {
		t.Errorf("Status = %q, want %q", r.Status, SyncStatusSkipped)
	}
}

func TestSyncMergedBranch_Success(t *testing.T) {
	useMock(t, newMock(map[string]resp{
		testRepo + " checkout main":     {output: ""},
		testRepo + " branch -D feature": {output: ""},
		testRepo + " pull --ff-only":    {output: "Already up to date."},
	}))
	r, err := syncMergedBranch(testRepo, "feature", "main")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if r.Status != SyncStatusCleaned {
		t.Errorf("Status = %q, want %q", r.Status, SyncStatusCleaned)
	}
}

func TestSyncMergedBranch_CheckoutFails(t *testing.T) {
	useMock(t, newMock(map[string]resp{
		testRepo + " checkout main": {output: "error", err: fmt.Errorf("fail")},
	}))
	r, err := syncMergedBranch(testRepo, "feature", "main")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if r.Status != SyncStatusFailed {
		t.Errorf("Status = %q, want %q", r.Status, SyncStatusFailed)
	}
}

func TestSyncMergedBranch_PullFails_ResetSucceeds(t *testing.T) {
	useMock(t, newMock(map[string]resp{
		testRepo + " checkout main":                      {output: ""},
		testRepo + " branch -D feature":                  {output: ""},
		testRepo + " pull --ff-only":                     {output: "fatal", err: fmt.Errorf("fail")},
		testRepo + " rev-list --count origin/main..main": {output: "0\n"},
		testRepo + " reset --hard origin/main":           {output: "HEAD is now at abc123"},
	}))
	r, err := syncMergedBranch(testRepo, "feature", "main")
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
		testRepo + " checkout main":                      {output: ""},
		testRepo + " branch -D feature":                  {output: ""},
		testRepo + " pull --ff-only":                     {output: "fatal", err: fmt.Errorf("fail")},
		testRepo + " rev-list --count origin/main..main": {output: "0\n"},
		testRepo + " reset --hard origin/main":           {output: "error", err: fmt.Errorf("fail")},
	}))
	r, err := syncMergedBranch(testRepo, "feature", "main")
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

// seqRunner returns scripted responses per command; each call consumes the next
// response for its key (the last one repeats) and every call is recorded.
type seqRunner struct {
	responses map[string][]resp
	calls     []string
}

func (s *seqRunner) Run(repoPath string, args ...string) (string, error) {
	key := strings.Join(append([]string{repoPath}, args...), " ")
	s.calls = append(s.calls, key)
	list, ok := s.responses[key]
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
		remoteKey    = testRepo + " rev-parse origin/feature"
		ancestorKey  = testRepo + " merge-base --is-ancestor origin/feature HEAD"
		reflogKey    = testRepo + " reflog show --format=%H %gs -n 1 refs/remotes/origin/feature"
		mbKey        = testRepo + " merge-base origin/feature saved1"
		beforeKey    = testRepo + " rev-list --count --no-merges base1..saved1"
		afterKey     = testRepo + " rev-list --count --no-merges remote1..HEAD"
		rebaseRemote = testRepo + " rebase origin/feature"
		rebaseMain   = testRepo + " rebase origin/main"
		pushKey      = testRepo + " push origin --force-with-lease=feature:remote1 HEAD:refs/heads/feature"
		resetKey     = testRepo + " reset --hard saved1"
		abortKey     = testRepo + " rebase --abort"
		gitDirKey    = testRepo + " rev-parse --git-dir"
		logFmt       = " log --no-merges --date=raw --format=%an|%ae|%ad "
		remoteOnlyK  = testRepo + logFmt + "saved1..origin/feature"
		localOnlyK   = testRepo + logFmt + "origin/feature..saved1"
		revListK     = testRepo + " rev-list --no-merges saved1..origin/feature"
		headReflogK  = testRepo + " reflog show --format=%H HEAD"
		treeK        = testRepo + " rev-parse merge1^{tree}"
		mtK          = testRepo + " merge-tree --write-tree p1 p2"
		mergesK      = testRepo + " rev-list --merges --parents origin/feature..saved1"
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
			wantStatus: SyncStatusSynced, wantDetail: "up to date",
			wantNot: []string{"push"},
		},
		{
			name: "local ahead rebases and pushes with explicit lease",
			mock: map[string][]resp{
				headKey: {{output: "saved1"}, {output: "new1"}}, remoteKey: {{output: "remote1"}},
				ancestorKey: ok, rebaseMain: ok, pushKey: ok,
			},
			wantStatus: SyncStatusSynced, wantDetail: "rebased onto origin/main",
			wantCalled: []string{"push origin --force-with-lease=feature:remote1 HEAD:refs/heads/feature"},
			wantNot:    []string{"rebase origin/feature"},
		},
		{
			name: "behind remote integrates remote first then pushes",
			mock: map[string][]resp{
				headKey: {{output: "saved1"}, {output: "new1"}}, remoteKey: {{output: "remote1"}},
				ancestorKey: {{err: fail}}, reflogKey: ok, revListK: {{output: "remote1"}}, headReflogK: {{output: "old0"}}, remoteOnlyK: rwRemote, localOnlyK: rwLocal, mergesK: ok, rebaseRemote: ok, mbKey: {{output: "base1"}}, beforeKey: {{output: "1"}}, afterKey: {{output: "1"}}, rebaseMain: ok, pushKey: ok,
			},
			wantStatus: SyncStatusSynced, wantDetail: "rebased onto origin/main",
			wantCalled: []string{"rebase origin/feature", "push origin --force-with-lease=feature:remote1 HEAD:refs/heads/feature"},
		},
		{
			name: "behind remote and fast-forwarded equals remote does not push",
			mock: map[string][]resp{
				headKey: {{output: "saved1"}, {output: "remote1"}}, remoteKey: {{output: "remote1"}},
				ancestorKey: {{err: fail}}, reflogKey: ok, revListK: {{output: "remote1"}}, headReflogK: {{output: "old0"}}, remoteOnlyK: rwRemote, localOnlyK: rwLocal, mergesK: ok, rebaseRemote: ok, mbKey: {{output: "base1"}}, beforeKey: {{output: "1"}}, afterKey: {{output: "1"}}, rebaseMain: ok,
			},
			wantStatus: SyncStatusSynced, wantDetail: "fast-forwarded to origin/feature",
			wantNot: []string{"push"},
		},
		{
			name: "remote tip pushed by this clone is a local rewrite and is pushed over",
			mock: map[string][]resp{
				headKey: {{output: "saved1"}, {output: "amended1"}}, remoteKey: {{output: "remote1"}},
				ancestorKey: {{err: fail}}, reflogKey: {{output: "remote1 update by push"}},
				rebaseMain: ok, pushKey: ok,
			},
			wantStatus: SyncStatusSynced, wantDetail: "rebased onto origin/main",
			wantCalled: []string{"push origin --force-with-lease=feature:remote1 HEAD:refs/heads/feature"},
			wantNot:    []string{"rebase origin/feature"},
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
			wantCalled: []string{"rebase origin/feature"},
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
			wantCalled: []string{"rebase origin/feature"},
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
			wantCalled: []string{"rebase origin/feature"},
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
			wantCalled: []string{"reset --hard saved1"},
			wantNot:    []string{"push", "rebase origin/main"},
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
			wantCalled: []string{"rebase origin/feature"},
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
			wantNot:    []string{"push", "rebase origin/main"},
		},
		{
			name: "default rebase conflict after integrating restores original head",
			mock: map[string][]resp{
				headKey: {{output: "saved1"}, {output: "integrated1"}}, remoteKey: {{output: "remote1"}},
				ancestorKey: {{err: fail}}, reflogKey: ok, revListK: {{output: "remote1"}}, headReflogK: {{output: "old0"}}, remoteOnlyK: rwRemote, localOnlyK: rwLocal, mergesK: ok, rebaseRemote: ok, mbKey: {{output: "base1"}}, beforeKey: {{output: "1"}}, afterKey: {{output: "1"}}, rebaseMain: {{output: "CONFLICT", err: fail}},
				abortKey: ok, gitDirKey: {{output: "/nonexistent"}}, resetKey: ok,
			},
			wantStatus: SyncStatusFailed, wantDetail: "auto-aborted",
			wantCalled: []string{"reset --hard saved1"},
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
			wantCalled: []string{"reset --hard saved1"},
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
			wantCalled: []string{"reset --hard saved1"},
		},
		{
			name: "unsafe merge in the default rebase range is skipped and head restored",
			mock: map[string][]resp{
				headKey: {{output: "saved1"}, {output: "new1"}}, remoteKey: {{output: "remote1"}},
				ancestorKey: ok,
				testRepo + " rev-list --merges --parents origin/main..HEAD": {{err: fail}},
				resetKey: ok,
			},
			wantStatus: SyncStatusSkipped, wantDetail: "not rebasing onto origin/main",
			wantCalled: []string{"reset --hard saved1"},
			wantNot:    []string{"rebase origin/main", "push"},
		},
		{
			name: "unsafe merge skip reports a failed restore",
			mock: map[string][]resp{
				headKey: {{output: "saved1"}, {output: "new1"}}, remoteKey: {{output: "remote1"}},
				ancestorKey: ok,
				testRepo + " rev-list --merges --parents origin/main..HEAD": {{err: fail}},
				resetKey: {{err: fail}},
			},
			wantStatus: SyncStatusSkipped, wantDetail: "could not restore original head",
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

func runSyncTaskCase(t *testing.T, tt syncTaskCase) {
	t.Helper()
	const defaultMergesKey = testRepo + " rev-list --merges --parents origin/main..HEAD"
	if _, set := tt.mock[defaultMergesKey]; !set {
		tt.mock[defaultMergesKey] = []resp{{output: ""}}
	}
	r := &seqRunner{responses: tt.mock}
	SetRunner(r)
	t.Cleanup(func() { SetRunner(execRunner{}) })
	got, err := syncTaskBranch(testRepo, "feature", "main")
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
			if _, err := commitCount(testRepo, "a..b"); err == nil {
				t.Fatal("expected error")
			}
		})
	}
}

func TestLocalCommitsSurvivedFailures(t *testing.T) {
	const (
		mb     = testRepo + " merge-base origin/feature saved1"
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
			if localCommitsSurvived(testRepo, "feature", "remote1", "saved1") {
				t.Fatal("expected false")
			}
		})
	}
}

// ---------------------------------------------------------------------------
// Helper functions
// ---------------------------------------------------------------------------

func TestHasUncommittedChanges(t *testing.T) {
	tests := []struct {
		name string
		mock map[string]resp
		want bool
	}{
		{
			name: "clean",
			mock: map[string]resp{testRepo + " status --porcelain": {output: ""}},
			want: false,
		},
		{
			name: "dirty",
			mock: map[string]resp{testRepo + " status --porcelain": {output: "M file.go"}},
			want: true,
		},
		{
			name: "error returns true",
			mock: map[string]resp{testRepo + " status --porcelain": {err: fmt.Errorf("fail")}},
			want: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			useMock(t, newMock(tt.mock))
			got := HasUncommittedChanges(testRepo)
			if got != tt.want {
				t.Errorf("got %v, want %v", got, tt.want)
			}
		})
	}
}

func TestRemoteRefExists(t *testing.T) {
	tests := []struct {
		name string
		mock map[string]resp
		want bool
	}{
		{
			name: "exists",
			mock: map[string]resp{testRepo + " rev-parse --verify refs/remotes/origin/feature": {output: "abc"}},
			want: true,
		},
		{
			name: "not exists",
			mock: map[string]resp{testRepo + " rev-parse --verify refs/remotes/origin/feature": {err: fmt.Errorf("no ref")}},
			want: false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			useMock(t, newMock(tt.mock))
			got := remoteRefExists(testRepo, "feature")
			if got != tt.want {
				t.Errorf("got %v, want %v", got, tt.want)
			}
		})
	}
}

func TestCheckoutBranch(t *testing.T) {
	tests := []struct {
		name    string
		mock    map[string]resp
		wantErr bool
	}{
		{
			name: "success",
			mock: map[string]resp{testRepo + " checkout main": {output: ""}},
		},
		{
			name:    "failure",
			mock:    map[string]resp{testRepo + " checkout main": {output: "error", err: fmt.Errorf("fail")}},
			wantErr: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			useMock(t, newMock(tt.mock))
			err := checkoutBranch(testRepo, "main")
			if (err != nil) != tt.wantErr {
				t.Errorf("error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestDeleteLocalBranch(t *testing.T) {
	tests := []struct {
		name    string
		mock    map[string]resp
		wantErr bool
	}{
		{
			name: "success",
			mock: map[string]resp{testRepo + " branch -D feature": {output: ""}},
		},
		{
			name:    "failure",
			mock:    map[string]resp{testRepo + " branch -D feature": {output: "error", err: fmt.Errorf("fail")}},
			wantErr: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			useMock(t, newMock(tt.mock))
			err := deleteLocalBranch(testRepo, "feature")
			if (err != nil) != tt.wantErr {
				t.Errorf("error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestFetchWithPrune(t *testing.T) {
	tests := []struct {
		name    string
		mock    map[string]resp
		wantErr bool
	}{
		{
			name: "success",
			mock: map[string]resp{testRepo + " fetch --all --prune": {output: ""}},
		},
		{
			name:    "failure",
			mock:    map[string]resp{testRepo + " fetch --all --prune": {output: "fatal", err: fmt.Errorf("fail")}},
			wantErr: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			useMock(t, newMock(tt.mock))
			err := fetchWithPrune(testRepo)
			if (err != nil) != tt.wantErr {
				t.Errorf("error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestGetCurrentHead(t *testing.T) {
	tests := []struct {
		name    string
		mock    map[string]resp
		want    string
		wantErr bool
	}{
		{
			name: "success",
			mock: map[string]resp{testRepo + " rev-parse HEAD": {output: "abc123"}},
			want: "abc123",
		},
		{
			name:    "failure",
			mock:    map[string]resp{testRepo + " rev-parse HEAD": {err: fmt.Errorf("fail")}},
			wantErr: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			useMock(t, newMock(tt.mock))
			got, err := getCurrentHead(testRepo)
			if (err != nil) != tt.wantErr {
				t.Errorf("error = %v, wantErr %v", err, tt.wantErr)
			}
			if got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestGetCurrentBranch(t *testing.T) {
	tests := []struct {
		name    string
		mock    map[string]resp
		want    string
		wantErr bool
	}{
		{
			name: "success",
			mock: map[string]resp{testRepo + " rev-parse --abbrev-ref HEAD": {output: "feature"}},
			want: "feature",
		},
		{
			name:    "failure",
			mock:    map[string]resp{testRepo + " rev-parse --abbrev-ref HEAD": {err: fmt.Errorf("fail")}},
			wantErr: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			useMock(t, newMock(tt.mock))
			got, err := getCurrentBranch(testRepo)
			if (err != nil) != tt.wantErr {
				t.Errorf("error = %v, wantErr %v", err, tt.wantErr)
			}
			if got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestHardReset(t *testing.T) {
	tests := []struct {
		name    string
		mock    map[string]resp
		wantErr bool
	}{
		{
			name: "success",
			mock: map[string]resp{testRepo + " reset --hard abc123": {output: ""}},
		},
		{
			name:    "failure",
			mock:    map[string]resp{testRepo + " reset --hard abc123": {output: "error", err: fmt.Errorf("fail")}},
			wantErr: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			useMock(t, newMock(tt.mock))
			err := hardReset(testRepo, "abc123")
			if (err != nil) != tt.wantErr {
				t.Errorf("error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestHasUpstreamConfigured(t *testing.T) {
	tests := []struct {
		name string
		mock map[string]resp
		want bool
	}{
		{
			name: "has config",
			mock: map[string]resp{testRepo + " config --get branch.feature.remote": {output: remoteOrigin}},
			want: true,
		},
		{
			name: "no config",
			mock: map[string]resp{testRepo + " config --get branch.feature.remote": {err: fmt.Errorf("no config")}},
			want: false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			useMock(t, newMock(tt.mock))
			got := hasUpstreamConfigured(testRepo, "feature")
			if got != tt.want {
				t.Errorf("got %v, want %v", got, tt.want)
			}
		})
	}
}

// ---------------------------------------------------------------------------
// Rebase / AbortRebase
// ---------------------------------------------------------------------------

func TestRebase(t *testing.T) {
	tests := []struct {
		name    string
		mock    map[string]resp
		wantErr bool
	}{
		{
			name: "success",
			mock: map[string]resp{testRepo + " rebase origin/main": {output: ""}},
		},
		{
			name:    "failure",
			mock:    map[string]resp{testRepo + " rebase origin/main": {output: "CONFLICT", err: fmt.Errorf("conflict")}},
			wantErr: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			useMock(t, newMock(tt.mock))
			err := Rebase(testRepo, "origin/main")
			if (err != nil) != tt.wantErr {
				t.Errorf("error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestAbortRebase(t *testing.T) {
	tests := []struct {
		name    string
		mock    map[string]resp
		wantErr bool
	}{
		{
			name: "success",
			mock: map[string]resp{testRepo + " rebase --abort": {output: ""}},
		},
		{
			name:    "failure",
			mock:    map[string]resp{testRepo + " rebase --abort": {output: "error", err: fmt.Errorf("fail")}},
			wantErr: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			useMock(t, newMock(tt.mock))
			err := AbortRebase(testRepo)
			if (err != nil) != tt.wantErr {
				t.Errorf("error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

// ---------------------------------------------------------------------------
// isMergeInProgress
// ---------------------------------------------------------------------------

func TestIsMergeInProgress(t *testing.T) {
	tests := []struct {
		name  string
		setup func(t *testing.T) string
		mock  func(rp string) map[string]resp
		want  bool
	}{
		{
			name: "merge head exists",
			setup: func(t *testing.T) string {
				t.Helper()
				dir := t.TempDir()
				os.MkdirAll(filepath.Join(dir, ".git"), 0o755)
				os.WriteFile(filepath.Join(dir, ".git", "MERGE_HEAD"), []byte("abc"), 0o644)
				return dir
			},
			mock: func(rp string) map[string]resp {
				return map[string]resp{rp + " rev-parse --git-dir": {output: ".git"}}
			},
			want: true,
		},
		{
			name: "no merge",
			setup: func(t *testing.T) string {
				t.Helper()
				dir := t.TempDir()
				os.MkdirAll(filepath.Join(dir, ".git"), 0o755)
				return dir
			},
			mock: func(rp string) map[string]resp {
				return map[string]resp{rp + " rev-parse --git-dir": {output: ".git"}}
			},
			want: false,
		},
		{
			name: "git-dir error",
			setup: func(t *testing.T) string {
				t.Helper()
				return testRepo
			},
			mock: func(rp string) map[string]resp {
				return map[string]resp{rp + " rev-parse --git-dir": {err: fmt.Errorf("fail")}}
			},
			want: false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rp := tt.setup(t)
			useMock(t, newMock(tt.mock(rp)))
			got := isMergeInProgress(rp)
			if got != tt.want {
				t.Errorf("got %v, want %v", got, tt.want)
			}
		})
	}
}

// ---------------------------------------------------------------------------
// safeAbortRebase
// ---------------------------------------------------------------------------

func TestSafeAbortRebase(t *testing.T) {
	t.Run("abort succeeds, no rebase in progress after", func(t *testing.T) {
		useMock(t, newMock(map[string]resp{
			testRepo + " rebase --abort":      {output: ""},
			testRepo + " rev-parse --git-dir": {output: "/nonexistent"},
		}))
		// Should not panic.
		safeAbortRebase(testRepo, "abc123")
	})

	t.Run("abort fails, falls back to hard reset", func(t *testing.T) {
		dir := t.TempDir()
		os.MkdirAll(filepath.Join(dir, ".git", "rebase-merge"), 0o755)
		useMock(t, newMock(map[string]resp{
			dir + " rebase --abort":      {output: "", err: fmt.Errorf("fail")},
			dir + " rev-parse --git-dir": {output: ".git"},
			dir + " reset --hard abc123": {output: ""},
		}))
		safeAbortRebase(dir, "abc123")
	})
}

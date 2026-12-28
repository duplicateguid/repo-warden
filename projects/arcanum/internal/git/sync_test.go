package git

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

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
					rp + " stash push -u -m arcanum-auto-stash":   {output: "Saved working directory and index state On main: arcanum-auto-stash"},
					rp + " stash list --format=%H %gs":            {output: "5a5 On main: arcanum-auto-stash"},
					rp + " symbolic-ref refs/remotes/origin/HEAD": {output: "refs/remotes/origin/main"},
					rp + " rev-parse --abbrev-ref HEAD":           {output: "main"},
					rp + " fetch --all --prune":                   {output: ""},
					rp + " merge --ff-only @{upstream}":           {output: "Already up to date."},
					rp + " stash apply 5a5":                       {output: ""},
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
					rp + " stash list --format=%H %gs":          {output: ""},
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
					rp + " merge --ff-only @{upstream}":           {output: "Already up to date."},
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
					rp + " merge --ff-only @{upstream}":           {output: "fatal: not possible", err: fmt.Errorf("exit 1")},
				}
			},
			wantStatus: SyncStatusSkipped,
			detailSub:  "fast-forward failed",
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
					rp + " checkout --no-recurse-submodules main":          {output: ""},
					rp + " branch -D feature":                              {output: ""},
					rp + " merge --ff-only @{upstream}":                    {output: "Already up to date."},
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
					rp + " checkout --no-recurse-submodules main":          {output: "error", err: fmt.Errorf("checkout failed")},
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
					rp + " reset --hard --no-recurse-submodules abc123":                           {output: ""},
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
			result, err := SyncRepo(t.Context(), rp)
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

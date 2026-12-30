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
			name:  "status fails",
			setup: func(t *testing.T) string { t.Helper(); return testRepo },
			mock: func(rp string) map[string]resp {
				return map[string]resp{
					rp + " rev-parse --git-dir":                              {output: "/nonexistent"},
					rp + " symbolic-ref refs/remotes/origin/HEAD":            {output: "refs/remotes/origin/main"},
					rp + " branch --show-current":                            {output: "main"},
					rp + " fetch --all --prune":                              {output: ""},
					rp + " rev-list --left-right --count HEAD...@{upstream}": {output: "0\t1"},
					rp + " status --porcelain=v2 -z --untracked-files=no --ignore-submodules=dirty --no-renames": {output: "error", err: errTest},
				}
			},
			wantErr:   true,
			errSubstr: "looking for uncommitted changes",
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
			detailSub:  detailInProgress,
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
			detailSub:  detailInProgress,
		},
		// Phase 1 — default branch
		{
			name:  "on default branch, ff-only succeeds",
			setup: func(t *testing.T) string { t.Helper(); return testRepo },
			mock: func(rp string) map[string]resp {
				return map[string]resp{
					rp + " rev-parse --git-dir":                                                          {output: "/nonexistent"},
					rp + " symbolic-ref refs/remotes/origin/HEAD":                                        {output: "refs/remotes/origin/main"},
					rp + " branch --show-current":                                                        {output: "main"},
					rp + " fetch --all --prune":                                                          {output: ""},
					rp + " rev-list --left-right --count HEAD...@{upstream}":                             {output: "0\t1"},
					rp + " merge --ff-only --no-autostash --no-squash --no-overwrite-ignore @{upstream}": {output: "Already up to date."},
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
					rp + " rev-parse --git-dir":                                                          {output: "/nonexistent"},
					rp + " symbolic-ref refs/remotes/origin/HEAD":                                        {output: "refs/remotes/origin/main"},
					rp + " branch --show-current":                                                        {output: "main"},
					rp + " fetch --all --prune":                                                          {output: ""},
					rp + " rev-list --left-right --count HEAD...@{upstream}":                             {output: "0\t1"},
					rp + " merge --ff-only --no-autostash --no-squash --no-overwrite-ignore @{upstream}": {output: "fatal: not possible", err: fmt.Errorf("exit 1")},
				}
			},
			wantStatus: SyncStatusFailed,
			detailSub:  "fast-forward failed",
		},
		// Phase 2 — merged branch cleanup
		{
			name:  "merged branch cleanup",
			setup: func(t *testing.T) string { t.Helper(); return testRepo },
			mock: func(rp string) map[string]resp {
				return map[string]resp{
					rp + " rev-parse --git-dir":                                                          {output: "/nonexistent"},
					rp + " symbolic-ref refs/remotes/origin/HEAD":                                        {output: "refs/remotes/origin/main"},
					rp + " branch --show-current":                                                        {output: "feature"},
					rp + " fetch --all --prune":                                                          {output: ""},
					rp + " rev-parse --verify refs/remotes/origin/feature":                               {err: fmt.Errorf("not found")},
					rp + " config --get branch.feature.remote":                                           {output: "origin"},
					rp + " rev-parse --verify --quiet refs/remotes/origin/feature":                       {output: "abc123"},
					rp + " rev-list --count refs/heads/feature --not abc123 refs/remotes/origin/main":    {output: "0"},
					rp + " checkout --no-recurse-submodules --no-overwrite-ignore main":                  {output: ""},
					rp + " branch -D feature":                                                            {output: ""},
					rp + " rev-list --left-right --count HEAD...@{upstream}":                             {output: "0\t1"},
					rp + " merge --ff-only --no-autostash --no-squash --no-overwrite-ignore @{upstream}": {output: "Already up to date."},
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
					rp + " rev-parse --git-dir":                                                       {output: "/nonexistent"},
					rp + " symbolic-ref refs/remotes/origin/HEAD":                                     {output: "refs/remotes/origin/main"},
					rp + " branch --show-current":                                                     {output: "feature"},
					rp + " fetch --all --prune":                                                       {output: ""},
					rp + " rev-parse --verify refs/remotes/origin/feature":                            {err: fmt.Errorf("not found")},
					rp + " config --get branch.feature.remote":                                        {output: "origin"},
					rp + " rev-parse --verify --quiet refs/remotes/origin/feature":                    {output: "abc123"},
					rp + " checkout --no-recurse-submodules --no-overwrite-ignore main":               {output: "error", err: fmt.Errorf("checkout failed")},
					rp + " rev-list --count refs/heads/feature --not abc123 refs/remotes/origin/main": {output: "0"},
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
					rp + " rev-parse --git-dir":                                                                {output: "/nonexistent"},
					rp + " symbolic-ref refs/remotes/origin/HEAD":                                              {output: "refs/remotes/origin/main"},
					rp + " branch --show-current":                                                              {output: "feature"},
					rp + " fetch --all --prune":                                                                {output: ""},
					rp + " rev-parse --verify refs/remotes/origin/feature":                                     {output: "abc123"},
					rp + " rev-parse --abbrev-ref @{upstream}":                                                 {output: "refs/remotes/origin/feature"},
					rp + " rev-parse --symbolic-full-name feature@{push}":                                      {output: "refs/remotes/origin/feature"},
					rp + " rev-parse HEAD":                                                                     {output: "abc123"},
					rp + " rev-parse refs/remotes/origin/feature":                                              {output: "def456"},
					rp + " merge-base --is-ancestor refs/remotes/origin/feature HEAD":                          {output: ""},
					rp + " rev-list --merges --parents refs/remotes/origin/main..HEAD":                         {output: ""},
					rp + " rebase --no-autostash --strategy=ort refs/remotes/origin/main":                      {output: ""},
					rp + " push origin --force-with-lease=refs/heads/feature:def456 abc123:refs/heads/feature": {output: ""},
				}
			},
			wantStatus: SyncStatusSynced,
			detailSub:  "pushed to origin/feature",
		},
		{
			name:  "task branch push target is a fork",
			setup: func(t *testing.T) string { t.Helper(); return testRepo },
			mock: func(rp string) map[string]resp {
				return map[string]resp{
					rp + " rev-parse --git-dir":                            {output: "/nonexistent"},
					rp + " symbolic-ref refs/remotes/origin/HEAD":          {output: "refs/remotes/origin/main"},
					rp + " branch --show-current":                          {output: "feature"},
					rp + " fetch --all --prune":                            {output: ""},
					rp + " rev-parse --verify refs/remotes/origin/feature": {output: "abc123"},
					rp + " rev-parse --abbrev-ref @{upstream}":             {output: "refs/remotes/origin/feature"},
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
					rp + " rev-parse --git-dir":                            {output: "/nonexistent"},
					rp + " symbolic-ref refs/remotes/origin/HEAD":          {output: "refs/remotes/origin/main"},
					rp + " branch --show-current":                          {output: "feature"},
					rp + " fetch --all --prune":                            {output: ""},
					rp + " rev-parse --verify refs/remotes/origin/feature": {output: "abc123"},
					rp + " rev-parse --abbrev-ref @{upstream}":             {output: "refs/remotes/origin/feature"},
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
					rp + " rev-parse --git-dir":                            {output: "/nonexistent"},
					rp + " symbolic-ref refs/remotes/origin/HEAD":          {output: "refs/remotes/origin/main"},
					rp + " branch --show-current":                          {output: "feature"},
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
					rp + " rev-parse --git-dir":                                           {output: "/nonexistent"},
					rp + " symbolic-ref refs/remotes/origin/HEAD":                         {output: "refs/remotes/origin/main"},
					rp + " branch --show-current":                                         {output: "feature"},
					rp + " fetch --all --prune":                                           {output: ""},
					rp + " rev-parse --verify refs/remotes/origin/feature":                {output: "abc123"},
					rp + " rev-parse --abbrev-ref @{upstream}":                            {output: "refs/remotes/origin/feature"},
					rp + " rev-parse --symbolic-full-name feature@{push}":                 {output: "refs/remotes/origin/feature"},
					rp + " rev-parse HEAD":                                                {output: "abc123"},
					rp + " rev-parse refs/remotes/origin/feature":                         {output: "def456"},
					rp + " merge-base --is-ancestor refs/remotes/origin/feature HEAD":     {output: ""},
					rp + " rev-list --merges --parents refs/remotes/origin/main..HEAD":    {output: ""},
					rp + " rebase --no-autostash --strategy=ort refs/remotes/origin/main": {output: "CONFLICT", err: fmt.Errorf("conflict")},
					rp + " rebase --abort":                                                {output: ""},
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
					rp + " rev-parse --git-dir":                                                                {output: "/nonexistent"},
					rp + " symbolic-ref refs/remotes/origin/HEAD":                                              {output: "refs/remotes/origin/main"},
					rp + " branch --show-current":                                                              {output: "feature"},
					rp + " fetch --all --prune":                                                                {output: ""},
					rp + " rev-parse --verify refs/remotes/origin/feature":                                     {output: "abc123"},
					rp + " rev-parse --abbrev-ref @{upstream}":                                                 {output: "refs/remotes/origin/feature"},
					rp + " rev-parse --symbolic-full-name feature@{push}":                                      {output: "refs/remotes/origin/feature"},
					rp + " rev-parse HEAD":                                                                     {output: "abc123"},
					rp + " rev-parse refs/remotes/origin/feature":                                              {output: "def456"},
					rp + " merge-base --is-ancestor refs/remotes/origin/feature HEAD":                          {output: ""},
					rp + " rev-list --merges --parents refs/remotes/origin/main..HEAD":                         {output: ""},
					rp + " rebase --no-autostash --strategy=ort refs/remotes/origin/main":                      {output: ""},
					rp + " push origin --force-with-lease=refs/heads/feature:def456 abc123:refs/heads/feature": {output: "rejected", err: fmt.Errorf("push failed")},
					rp + " reset --keep --no-recurse-submodules abc123":                                        {output: ""},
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
					rp + " rev-parse --git-dir":                           {output: "/nonexistent"},
					rp + " symbolic-ref refs/remotes/origin/HEAD":         {err: fmt.Errorf("fail")},
					rp + " rev-parse --verify refs/remotes/origin/main":   {err: fmt.Errorf("fail")},
					rp + " rev-parse --verify refs/remotes/origin/master": {err: fmt.Errorf("fail")},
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
					rp + " rev-parse --git-dir":                   {output: "/nonexistent"},
					rp + " symbolic-ref refs/remotes/origin/HEAD": {output: "refs/remotes/origin/main"},
					rp + " branch --show-current":                 {err: fmt.Errorf("detached")},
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
					rp + " rev-parse --git-dir":                   {output: "/nonexistent"},
					rp + " symbolic-ref refs/remotes/origin/HEAD": {output: "refs/remotes/origin/main"},
					rp + " branch --show-current":                 {output: "main"},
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

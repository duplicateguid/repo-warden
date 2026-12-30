package git

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// ---------------------------------------------------------------------------
// GetLastCommitMessage
// ---------------------------------------------------------------------------

func TestGetLastCommitMessage(t *testing.T) {
	tests := []struct {
		name      string
		mock      map[string]resp
		want      string
		wantErr   bool
		errSubstr string
	}{
		{
			name: "success",
			mock: map[string]resp{testRepo + " log -1 --format=%s": {output: "feat: add feature"}},
			want: "feat: add feature",
		},
		{
			name:      "empty message",
			mock:      map[string]resp{testRepo + " log -1 --format=%s": {output: ""}},
			wantErr:   true,
			errSubstr: "no commits found",
		},
		{
			name:      "git error",
			mock:      map[string]resp{testRepo + " log -1 --format=%s": {err: fmt.Errorf("fatal")}},
			wantErr:   true,
			errSubstr: "getting last commit message",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			useMock(t, newMock(tt.mock))
			got, err := GetLastCommitMessage(t.Context(), testRepo)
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
// HasUpstream
// ---------------------------------------------------------------------------

func TestHasUpstream(t *testing.T) {
	tests := []struct {
		name string
		mock map[string]resp
		want bool
	}{
		{
			name: "has upstream",
			mock: map[string]resp{testRepo + " rev-parse --abbrev-ref @{upstream}": {output: "refs/remotes/origin/main"}},
			want: true,
		},
		{
			name: "no upstream",
			mock: map[string]resp{testRepo + " rev-parse --abbrev-ref @{upstream}": {err: fmt.Errorf("no upstream")}},
			want: false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			useMock(t, newMock(tt.mock))
			got := HasUpstream(t.Context(), testRepo)
			if got != tt.want {
				t.Errorf("got %v, want %v", got, tt.want)
			}
		})
	}
}

// ---------------------------------------------------------------------------
// IsRebaseInProgress
// ---------------------------------------------------------------------------

func TestIsRebaseInProgress(t *testing.T) {
	tests := []struct {
		name  string
		setup func(t *testing.T) string
		mock  func(rp string) map[string]resp
		want  bool
	}{
		{
			name: "rebase-merge exists",
			setup: func(t *testing.T) string {
				t.Helper()
				dir := t.TempDir()
				os.MkdirAll(filepath.Join(dir, ".git", "rebase-merge"), 0o755)
				return dir
			},
			mock: func(rp string) map[string]resp {
				return map[string]resp{rp + " rev-parse --git-dir": {output: ".git"}}
			},
			want: true,
		},
		{
			name: "rebase-apply exists",
			setup: func(t *testing.T) string {
				t.Helper()
				dir := t.TempDir()
				os.MkdirAll(filepath.Join(dir, ".git", "rebase-apply"), 0o755)
				return dir
			},
			mock: func(rp string) map[string]resp {
				return map[string]resp{rp + " rev-parse --git-dir": {output: ".git"}}
			},
			want: true,
		},
		{
			name: "no rebase",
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
			got := IsRebaseInProgress(t.Context(), rp)
			if got != tt.want {
				t.Errorf("got %v, want %v", got, tt.want)
			}
		})
	}
}

// ---------------------------------------------------------------------------
// Amend
// ---------------------------------------------------------------------------

func TestAmend(t *testing.T) {
	tests := []struct {
		name      string
		message   string
		mock      map[string]resp
		wantErr   bool
		errSubstr string
	}{
		{
			name:    "with message",
			message: "fix: patch",
			mock: map[string]resp{
				testRepo + " add -A":                              {output: ""},
				testRepo + " commit --amend --message fix: patch": {output: ""},
			},
		},
		{
			name:    "no message (no-edit)",
			message: "",
			mock: map[string]resp{
				testRepo + " add -A":                   {output: ""},
				testRepo + " commit --amend --no-edit": {output: ""},
			},
		},
		{
			name:    "staging fails",
			message: "",
			mock: map[string]resp{
				testRepo + " add -A": {output: "error", err: fmt.Errorf("fail")},
			},
			wantErr:   true,
			errSubstr: "staging changes",
		},
		{
			name:    "commit fails",
			message: "",
			mock: map[string]resp{
				testRepo + " add -A":                   {output: ""},
				testRepo + " commit --amend --no-edit": {output: "error", err: fmt.Errorf("fail")},
			},
			wantErr:   true,
			errSubstr: "amending commit",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			useMock(t, newMock(tt.mock))
			err := Amend(t.Context(), testRepo, tt.message)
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
		})
	}
}

// ---------------------------------------------------------------------------
// forcePushWithLease
// ---------------------------------------------------------------------------

func TestForcePushWithLease(t *testing.T) {
	const key = testRepo + " push origin --force-with-lease=refs/heads/feature:abc123 new1:refs/heads/feature"
	tests := []struct {
		name    string
		mock    map[string]resp
		wantErr bool
	}{
		{name: "success", mock: map[string]resp{key: {output: ""}}},
		{name: "failure", mock: map[string]resp{key: {output: "stale info", err: fmt.Errorf("fail")}}, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			useMock(t, newMock(tt.mock))
			err := forcePushWithLease(t.Context(), testRepo, "new1", "feature", "abc123")
			if tt.wantErr {
				if err == nil {
					t.Fatal("expected error, got nil")
				}
				if !strings.Contains(err.Error(), "force push") {
					t.Errorf("error %q should contain %q", err, "force push")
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
// ForcePush
// ---------------------------------------------------------------------------

func TestForcePush(t *testing.T) {
	tests := []struct {
		name      string
		mock      map[string]resp
		wantErr   bool
		errSubstr string
	}{
		{
			name: "success",
			mock: map[string]resp{testRepo + " push --force-with-lease": {output: ""}},
		},
		{
			name:      "failure",
			mock:      map[string]resp{testRepo + " push --force-with-lease": {output: "rejected", err: fmt.Errorf("fail")}},
			wantErr:   true,
			errSubstr: "force push",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			useMock(t, newMock(tt.mock))
			err := ForcePush(t.Context(), testRepo)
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
		})
	}
}

// ---------------------------------------------------------------------------
// AmendAndPush
// ---------------------------------------------------------------------------

func TestAmendAndPush(t *testing.T) {
	tests := []struct {
		name      string
		message   string
		push      bool
		mock      map[string]resp
		wantErr   bool
		errSubstr string
	}{
		{
			name:    "amend and push",
			message: "fix: patch",
			push:    true,
			mock: map[string]resp{
				testRepo + " rev-parse --abbrev-ref @{upstream}":  {output: "refs/remotes/origin/feature"},
				testRepo + " add -A":                              {output: ""},
				testRepo + " commit --amend --message fix: patch": {output: ""},
				testRepo + " push --force-with-lease":             {output: ""},
			},
		},
		{
			name:    "amend only (no push)",
			message: "fix: patch",
			push:    false,
			mock: map[string]resp{
				testRepo + " add -A":                              {output: ""},
				testRepo + " commit --amend --message fix: patch": {output: ""},
			},
		},
		{
			name:    "no upstream, push requested",
			message: "",
			push:    true,
			mock: map[string]resp{
				testRepo + " rev-parse --abbrev-ref @{upstream}": {err: fmt.Errorf("no upstream")},
			},
			wantErr:   true,
			errSubstr: "no upstream branch",
		},
		{
			name:    "amend fails",
			message: "",
			push:    true,
			mock: map[string]resp{
				testRepo + " rev-parse --abbrev-ref @{upstream}": {output: "refs/remotes/origin/feature"},
				testRepo + " add -A":                             {output: "error", err: fmt.Errorf("fail")},
			},
			wantErr:   true,
			errSubstr: "staging changes",
		},
		{
			name:    "push fails",
			message: "",
			push:    true,
			mock: map[string]resp{
				testRepo + " rev-parse --abbrev-ref @{upstream}": {output: "refs/remotes/origin/feature"},
				testRepo + " add -A":                             {output: ""},
				testRepo + " commit --amend --no-edit":           {output: ""},
				testRepo + " push --force-with-lease":            {output: "rejected", err: fmt.Errorf("fail")},
			},
			wantErr:   true,
			errSubstr: "force push",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			useMock(t, newMock(tt.mock))
			err := AmendAndPush(t.Context(), testRepo, tt.message, tt.push)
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
		})
	}
}

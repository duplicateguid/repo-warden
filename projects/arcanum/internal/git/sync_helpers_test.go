package git

import (
	"context"
	"errors"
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
			got, err := GetDefaultBranch(t.Context(), testRepo)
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
			got := HasUncommittedChanges(t.Context(), testRepo)
			if got != tt.want {
				t.Errorf("got %v, want %v", got, tt.want)
			}
		})
	}
}

func TestRemoteRefExists(t *testing.T) {
	tests := []struct {
		name    string
		mock    map[string]resp
		want    bool
		wantErr error
	}{
		{
			name:    "git did not answer",
			mock:    map[string]resp{testRepo + " rev-parse --verify refs/remotes/origin/feature": {err: errStopped}},
			wantErr: context.DeadlineExceeded,
		},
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
			got, err := remoteRefExists(t.Context(), testRepo, "feature")
			if got != tt.want || !errors.Is(err, tt.wantErr) {
				t.Errorf("got %v, %v, want %v, %v", got, err, tt.want, tt.wantErr)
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
			err := checkoutBranch(t.Context(), testRepo, "main")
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
			err := deleteLocalBranch(t.Context(), testRepo, "feature")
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
			err := fetchWithPrune(t.Context(), testRepo)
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
			got, err := getCurrentHead(t.Context(), testRepo)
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
			got, err := GetCurrentBranch(t.Context(), testRepo)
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
			err := hardReset(t.Context(), testRepo, "abc123")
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
			got := hasUpstreamConfigured(t.Context(), testRepo, "feature")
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
			err := Rebase(t.Context(), testRepo, "origin/main")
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
			err := AbortRebase(t.Context(), testRepo)
			if (err != nil) != tt.wantErr {
				t.Errorf("error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

// ---------------------------------------------------------------------------
// operationInProgress
// ---------------------------------------------------------------------------

func TestOperationInProgress(t *testing.T) {
	tests := []struct {
		name  string
		setup func(t *testing.T) string
		mock  func(rp string) map[string]resp
		want  bool
		// wantErr is nil for a git that answered with a failure.
		wantErr error
	}{
		{
			name: "rebase state exists",
			setup: func(t *testing.T) string {
				t.Helper()
				dir := t.TempDir()
				if err := os.MkdirAll(filepath.Join(dir, ".git", "rebase-merge"), 0o755); err != nil {
					t.Fatal(err)
				}
				return dir
			},
			mock: func(rp string) map[string]resp {
				return map[string]resp{rp + " rev-parse --git-dir": {output: ".git"}}
			},
			want: true,
		},
		{
			name: "git did not answer",
			setup: func(t *testing.T) string {
				t.Helper()
				return testRepo
			},
			mock: func(rp string) map[string]resp {
				return map[string]resp{rp + " rev-parse --git-dir": {err: errStopped}}
			},
			wantErr: context.DeadlineExceeded,
		},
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
			got, err := operationInProgress(t.Context(), rp)
			if got != tt.want || !errors.Is(err, tt.wantErr) {
				t.Errorf("got %v, %v, want %v, %v", got, err, tt.want, tt.wantErr)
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
		safeAbortRebase(t.Context(), testRepo, "abc123")
	})

	t.Run("abort fails, falls back to hard reset", func(t *testing.T) {
		dir := t.TempDir()
		os.MkdirAll(filepath.Join(dir, ".git", "rebase-merge"), 0o755)
		useMock(t, newMock(map[string]resp{
			dir + " rebase --abort":      {output: "", err: fmt.Errorf("fail")},
			dir + " rev-parse --git-dir": {output: ".git"},
			dir + " reset --hard abc123": {output: ""},
		}))
		safeAbortRebase(t.Context(), dir, "abc123")
	})
}

package security

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// TestStepCommitAndPush drives stepCommitAndPush through the fake-bash seam for
// both the "uncommitted changes" and "nothing to commit" branches.
func TestStepCommitAndPush(t *testing.T) {
	tests := []struct {
		name          string
		statusOutput  string // fake `git status --porcelain` output
		logEmpty      bool   // fake `git log` returns empty
		wantErr       bool
		wantErrSubstr string
	}{
		{
			name:         "uncommitted changes are staged committed and pushed",
			statusOutput: " M file.go\n",
			logEmpty:     false,
			wantErr:      false,
		},
		{
			name:          "no changes and no commits fails",
			statusOutput:  "",
			logEmpty:      true,
			wantErr:       true,
			wantErrSubstr: "nothing to commit",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			installStatusBash(t, tc.statusOutput, tc.logEmpty)
			fixer := NewFixer(NewScanner(tempSecurityStore(t), nil), tempSecurityStore(t), nil)

			err := fixer.stepCommitAndPush(context.Background(), &FixJob{}, t.TempDir(), "fix-branch", sampleFixCVEs())

			if tc.wantErr {
				if err == nil {
					t.Fatal("stepCommitAndPush() expected error, got nil")
				}
				if tc.wantErrSubstr != "" && !strings.Contains(err.Error(), tc.wantErrSubstr) {
					t.Fatalf("stepCommitAndPush() error = %q, want substring %q", err, tc.wantErrSubstr)
				}
				return
			}
			if err != nil {
				t.Fatalf("stepCommitAndPush() unexpected error: %v", err)
			}
		})
	}
}

// TestCleanupWorktree exercises both the empty-path early return and the
// command path (including a failing remove that is logged, not returned).
func TestCleanupWorktree(t *testing.T) {
	t.Run("empty worktree path is a no-op", func(t *testing.T) {
		fixer := NewFixer(NewScanner(tempSecurityStore(t), nil), tempSecurityStore(t), nil)
		fixer.cleanupWorktree(t.TempDir(), "") // must not panic
	})

	t.Run("remove failure is logged not returned", func(t *testing.T) {
		installFakeBash(t)
		t.Setenv("ARCANUM_FAKE_WORKTREE_REMOVE_EXIT", "1")
		var logged []string
		fixer := NewFixer(NewScanner(tempSecurityStore(t), nil), tempSecurityStore(t),
			func(format string, args ...any) { logged = append(logged, format) })

		fixer.cleanupWorktree(t.TempDir(), filepath.Join(t.TempDir(), "wt"))

		if !containsLogFormat(logged, "worktree cleanup failed: %v") {
			t.Fatalf("expected cleanup failure log, got %v", logged)
		}
	})
}

// TestSaveFixStateRoundTrip verifies SaveFixState persists and GetFixState reads
// it back, plus the not-found path.
func TestSaveFixStateRoundTrip(t *testing.T) {
	store := tempSecurityStore(t)
	state := &FixJobState{RepoID: "repo-x", RepoPath: t.TempDir(), Status: FixFailed}

	if err := store.SaveFixState(state); err != nil {
		t.Fatalf("SaveFixState() error: %v", err)
	}

	got, err := store.GetFixState("repo-x")
	if err != nil {
		t.Fatalf("GetFixState() error: %v", err)
	}
	if got == nil {
		t.Fatal("GetFixState() = nil, want persisted state")
	}
	if got.RepoID != "repo-x" || got.Status != FixFailed {
		t.Fatalf("GetFixState() = %+v, want RepoID=repo-x Status=FixFailed", got)
	}

	missing, err := store.GetFixState("does-not-exist")
	if err != nil {
		t.Fatalf("GetFixState(missing) error: %v", err)
	}
	if missing != nil {
		t.Fatalf("GetFixState(missing) = %+v, want nil", missing)
	}
}

// installStatusBash installs a fake bash that returns a controllable
// `git status --porcelain` output and an optionally-empty `git log`, so the
// stepCommitAndPush branches can be driven deterministically.
func installStatusBash(t *testing.T, statusOutput string, logEmpty bool) {
	if runtime.GOOS == "windows" {
		t.Skip("test requires a POSIX sh bash stub, skipping on Windows")
	}
	t.Helper()
	dir := t.TempDir()
	binDir := filepath.Join(dir, "bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatal(err)
	}
	logLine := "abc1234 fix commit"
	if logEmpty {
		logLine = ""
	}
	script := "#!/bin/sh\n" +
		"cmd=\"$3\"\n" +
		"case \"$cmd\" in\n" +
		"  *\"git status --porcelain\"*) printf '%s' " + shellQuote(statusOutput) + " ;;\n" +
		"  *\"git log\"*) printf '%s' " + shellQuote(logLine) + " ;;\n" +
		"  *) printf 'ok\\n' ;;\n" +
		"esac\n" +
		"exit 0\n"
	bashPath := filepath.Join(binDir, "bash")
	if err := os.WriteFile(bashPath, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))
}

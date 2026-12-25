package cantrip

import (
	"path/filepath"
	"testing"
)

func TestMatchesRepoInvalidGlob(t *testing.T) {
	if MatchesRepo("[", filepath.Join(t.TempDir(), "repo")) {
		t.Fatalf("MatchesRepo() = true for invalid glob")
	}
}

func TestExecuteDetachedStartError(t *testing.T) {
	missingDir := filepath.Join(t.TempDir(), "missing")
	got := executeDetached("bad", "echo nope", missingDir, nil)
	if got.ExitCode != -1 {
		t.Fatalf("ExitCode = %d, want -1", got.ExitCode)
	}
	if got.Error == "" {
		t.Fatalf("Error = empty")
	}
}

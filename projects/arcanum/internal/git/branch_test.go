package git

import (
	"fmt"
	"strings"
	"testing"
)

// ---------------------------------------------------------------------------
// parseBranch (uses runner)
// ---------------------------------------------------------------------------

func TestParseBranch(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		useMock(t, newMock(map[string]resp{
			"/repo rev-parse --abbrev-ref HEAD": {output: "main"},
		}))
		branch, err := parseBranch(t.Context(), "/repo")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if branch != "main" {
			t.Errorf("got %q, want %q", branch, "main")
		}
	})

	t.Run("error", func(t *testing.T) {
		useMock(t, newMock(map[string]resp{
			"/repo rev-parse --abbrev-ref HEAD": {err: fmt.Errorf("not a git repo")},
		}))
		_, err := parseBranch(t.Context(), "/repo")
		if err == nil {
			t.Fatal("expected error, got nil")
		}
	})
}

// ---------------------------------------------------------------------------
// Fetch
// ---------------------------------------------------------------------------

func TestFetch_Success(t *testing.T) {
	useMock(t, newMock(map[string]resp{
		"/repo fetch --all": {output: ""},
	}))
	if err := Fetch(t.Context(), "/repo"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestFetch_Failure(t *testing.T) {
	useMock(t, newMock(map[string]resp{
		"/repo fetch --all": {output: "fatal: could not read from remote", err: fmt.Errorf("exit status 128")},
	}))
	err := Fetch(t.Context(), "/repo")
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	if !strings.Contains(err.Error(), "fatal: could not read from remote") {
		t.Errorf("error %q should contain fetch output", err)
	}
}

// ---------------------------------------------------------------------------
// Pull
// ---------------------------------------------------------------------------

func TestPull_FetchFailure(t *testing.T) {
	useMock(t, newMock(map[string]resp{
		"/repo fetch --all --prune": {output: "fatal: no remote", err: fmt.Errorf("exit status 128")},
	}))
	err := Pull(t.Context(), "/repo")
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	if !strings.Contains(err.Error(), "fatal: no remote") {
		t.Errorf("error %q should contain fetch output", err)
	}
}

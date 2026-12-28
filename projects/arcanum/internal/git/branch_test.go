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
// parseAheadBehind (uses runner)
// ---------------------------------------------------------------------------

func TestParseAheadBehind(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		useMock(t, newMock(map[string]resp{
			"/repo rev-parse --abbrev-ref @{upstream}":               {output: "origin/main"},
			"/repo rev-list --left-right --count HEAD...@{upstream}": {output: "3\t2"},
		}))
		a, b := parseAheadBehind(t.Context(), "/repo")
		if a != 3 || b != 2 {
			t.Errorf("got (%d,%d), want (3,2)", a, b)
		}
	})

	t.Run("no upstream", func(t *testing.T) {
		useMock(t, newMock(map[string]resp{
			"/repo rev-parse --abbrev-ref @{upstream}": {err: fmt.Errorf("no upstream")},
		}))
		a, b := parseAheadBehind(t.Context(), "/repo")
		if a != 0 || b != 0 {
			t.Errorf("got (%d,%d), want (0,0)", a, b)
		}
	})

	t.Run("malformed rev-list", func(t *testing.T) {
		useMock(t, newMock(map[string]resp{
			"/repo rev-parse --abbrev-ref @{upstream}":               {output: "origin/main"},
			"/repo rev-list --left-right --count HEAD...@{upstream}": {output: "garbage"},
		}))
		a, b := parseAheadBehind(t.Context(), "/repo")
		if a != 0 || b != 0 {
			t.Errorf("got (%d,%d), want (0,0)", a, b)
		}
	})

	t.Run("rev-list error", func(t *testing.T) {
		useMock(t, newMock(map[string]resp{
			"/repo rev-parse --abbrev-ref @{upstream}":               {output: "origin/main"},
			"/repo rev-list --left-right --count HEAD...@{upstream}": {err: fmt.Errorf("fail")},
		}))
		a, b := parseAheadBehind(t.Context(), "/repo")
		if a != 0 || b != 0 {
			t.Errorf("got (%d,%d), want (0,0)", a, b)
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

func TestPull_Success(t *testing.T) {
	useMock(t, newMock(map[string]resp{
		"/repo fetch --all --prune": {output: ""},
		"/repo pull":                {output: "Already up to date."},
	}))
	if err := Pull(t.Context(), "/repo"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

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

func TestPull_PullFailure(t *testing.T) {
	useMock(t, newMock(map[string]resp{
		"/repo fetch --all --prune": {output: ""},
		"/repo pull":                {output: "fatal: refused", err: fmt.Errorf("exit status 1")},
	}))
	err := Pull(t.Context(), "/repo")
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	if !strings.Contains(err.Error(), "fatal: refused") {
		t.Errorf("error %q should contain pull output", err)
	}
}

package cantrip

import (
	"context"
	"path/filepath"
	"testing"

	"udit.ca/arcanum/internal/config"
)

func stubShellFn(output string, exitCode int) func() {
	orig := runShellFn
	runShellFn = func(_ context.Context, _, _ string, _ []string) (string, int, error) {
		return output, exitCode, nil
	}
	return func() { runShellFn = orig }
}

func TestCheckCondition_Empty(t *testing.T) {
	if !CheckCondition(t.Context(), "", "/tmp/repo", nil) {
		t.Error("empty condition should return true")
	}
}

func TestCheckCondition_Pass(t *testing.T) {
	restore := stubShellFn("", 0)
	defer restore()
	if !CheckCondition(t.Context(), "test -f rune.yaml", "/tmp/repo", nil) {
		t.Error("exit 0 should return true")
	}
}

func TestCheckCondition_Fail(t *testing.T) {
	restore := stubShellFn("", 1)
	defer restore()
	if CheckCondition(t.Context(), "test -f missing", "/tmp/repo", nil) {
		t.Error("exit 1 should return false")
	}
}

func TestMatchesRepo(t *testing.T) {
	tests := []struct {
		glob     string
		repoPath string
		want     bool
	}{
		{"", "/home/user/arcanum", true},
		{"arc*", "/home/user/arcanum", true},
		{"golem*", "/home/user/arcanum", false},
		{"*", "/home/user/anything", true},
	}
	for _, tt := range tests {
		got := MatchesRepo(tt.glob, tt.repoPath)
		if got != tt.want {
			t.Errorf("MatchesRepo(%q, %q) = %v, want %v", tt.glob, tt.repoPath, got, tt.want)
		}
	}
}

func TestExecute_AllScope(t *testing.T) {
	var commands []string
	orig := runShellFn
	runShellFn = func(_ context.Context, dir, cmd string, _ []string) (string, int, error) {
		commands = append(commands, cmd)
		return "ok", 0, nil
	}
	defer func() { runShellFn = orig }()

	c := config.Cantrip{
		Run:   "make lint",
		Scope: "all",
	}
	repos := []string{"/home/user/repo1", "/home/user/repo2"}
	results := Execute(t.Context(), "lint-all", c, repos, nil)

	if len(results) != 2 {
		t.Fatalf("expected 2 results, got %d", len(results))
	}
	for _, r := range results {
		if r.ExitCode != 0 {
			t.Errorf("expected exit 0, got %d", r.ExitCode)
		}
		if r.Output != "ok" {
			t.Errorf("expected output 'ok', got %q", r.Output)
		}
		if r.Name != "lint-all" {
			t.Errorf("expected name 'lint-all', got %q", r.Name)
		}
	}
	if len(commands) != 2 {
		t.Fatalf("expected 2 commands, got %d", len(commands))
	}
}

func TestExecute_ConditionFilters(t *testing.T) {
	callCount := 0
	orig := runShellFn
	runShellFn = func(_ context.Context, _, cmd string, _ []string) (string, int, error) {
		callCount++
		// Condition check returns fail for second call (the condition itself),
		// then actual command returns success
		if cmd == "test -f Makefile" {
			if callCount <= 1 {
				return "", 0, nil // first repo: condition passes
			}
			return "", 1, nil // second repo: condition fails
		}
		return "done", 0, nil
	}
	defer func() { runShellFn = orig }()

	c := config.Cantrip{
		Run:       "make lint",
		Scope:     "all",
		Condition: "test -f Makefile",
	}
	repos := []string{"/home/user/repo1", "/home/user/repo2"}
	results := Execute(t.Context(), "lint", c, repos, nil)

	if len(results) != 1 {
		t.Fatalf("expected 1 result (second filtered), got %d", len(results))
	}
	if results[0].Repo != "/home/user/repo1" {
		t.Errorf("expected repo1, got %s", results[0].Repo)
	}
}

func TestExecute_RepoGlobFilters(t *testing.T) {
	restore := stubShellFn("ok", 0)
	defer restore()

	c := config.Cantrip{
		Run:   "make test",
		Scope: "all",
		Repos: "arc*",
	}
	repos := []string{"/home/user/arcanum", "/home/user/golem"}
	results := Execute(t.Context(), "test", c, repos, nil)

	if len(results) != 1 {
		t.Fatalf("expected 1 result, got %d", len(results))
	}
	if results[0].Repo != "/home/user/arcanum" {
		t.Errorf("expected arcanum repo, got %s", results[0].Repo)
	}
}

func TestExecute_TemplateExpansion(t *testing.T) {
	var capturedCmd string
	orig := runShellFn
	runShellFn = func(_ context.Context, _, cmd string, _ []string) (string, int, error) {
		capturedCmd = cmd
		return "", 0, nil
	}
	defer func() { runShellFn = orig }()

	c := config.Cantrip{
		Run:   "echo {repo.name} in {repo}",
		Scope: "single",
	}
	Execute(t.Context(), "test", c, []string{"/home/user/arcanum"}, nil)

	want := "echo arcanum in /home/user/arcanum"
	if capturedCmd != want {
		t.Errorf("command = %q, want %q", capturedCmd, want)
	}
}

func TestAvailable(t *testing.T) {
	restore := stubShellFn("", 0)
	defer restore()

	cantrips := map[string]config.Cantrip{
		"lint":  {Run: "make lint", Scope: "all"},
		"build": {Run: "make build", Scope: "all", Repos: "golem*"},
	}

	avail := Available(t.Context(), cantrips, "/home/user/arcanum", nil)
	if !avail["lint"] {
		t.Error("lint should be available")
	}
	if avail["build"] {
		t.Error("build should not be available (repo glob)")
	}
}

func TestExecuteDetached(t *testing.T) {
	// The detach path bypasses runShellFn entirely, so we verify it
	// doesn't call the stub and returns immediately.
	orig := runShellFn
	runShellFn = func(_ context.Context, _, _ string, _ []string) (string, int, error) {
		t.Fatal("runShellFn should not be called in detach mode")
		return "", 0, nil
	}
	defer func() { runShellFn = orig }()

	workDir := t.TempDir()

	c := config.Cantrip{
		Run:    "echo hello",
		Scope:  "single",
		Detach: true,
	}
	results := Execute(t.Context(), "detach-test", c, []string{workDir}, nil)

	if len(results) != 1 {
		t.Fatalf("expected 1 result, got %d", len(results))
	}
	r := results[0]
	if r.ExitCode != 0 {
		t.Errorf("expected exit code 0, got %d", r.ExitCode)
	}
	if r.Output != "launched in background" {
		t.Errorf("expected output 'launched in background', got %q", r.Output)
	}
	if r.Name != "detach-test" {
		t.Errorf("expected name 'detach-test', got %q", r.Name)
	}
	if r.Repo != workDir {
		t.Errorf("expected repo %q, got %q", workDir, r.Repo)
	}
	if r.Error != "" {
		t.Errorf("unexpected error: %s", r.Error)
	}
}

func TestExecuteWithEcoPaths(t *testing.T) {
	tests := []struct {
		name     string
		cantrip  config.Cantrip
		ecoPaths map[string][]string
		wantDirs []string
	}{
		{
			name:     "ecosystem with matching paths runs in subpaths",
			cantrip:  config.Cantrip{Run: "go test ./...", Ecosystem: "go"},
			ecoPaths: map[string][]string{"go": {"services/api"}},
			wantDirs: []string{"services/api"},
		},
		{
			name:     "ecosystem with no matching paths runs in repo root",
			cantrip:  config.Cantrip{Run: "cargo build", Ecosystem: "rust"},
			ecoPaths: map[string][]string{"go": {"services/api"}},
			wantDirs: []string{""}, // repo root
		},
		{
			name:     "no ecosystem runs in repo root",
			cantrip:  config.Cantrip{Run: "ls"},
			ecoPaths: map[string][]string{"go": {"services/api"}},
			wantDirs: []string{""}, // repo root
		},
		{
			name:    "ecosystem with multiple paths runs once per subpath",
			cantrip: config.Cantrip{Run: "go vet ./...", Ecosystem: "go"},
			ecoPaths: map[string][]string{
				"go": {"services/api", "libs/core"},
			},
			wantDirs: []string{"services/api", "libs/core"},
		},
		{
			name:     "ecosystem set but ecoPaths nil falls back to repo root",
			cantrip:  config.Cantrip{Run: "go test", Ecosystem: "go"},
			ecoPaths: nil,
			wantDirs: []string{""},
		},
		{
			name:     "ecosystem with empty path list falls back to repo root",
			cantrip:  config.Cantrip{Run: "go test", Ecosystem: "go"},
			ecoPaths: map[string][]string{"go": {}},
			wantDirs: []string{""},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repoDir := t.TempDir()

			var capturedDirs []string
			orig := runShellFn
			runShellFn = func(_ context.Context, dir, _ string, _ []string) (string, int, error) {
				capturedDirs = append(capturedDirs, dir)
				return "ok", 0, nil
			}
			defer func() { runShellFn = orig }()

			results := ExecuteWithEcoPaths(t.Context(), "test-cantrip", tt.cantrip, []string{repoDir}, nil, tt.ecoPaths)

			if len(results) != len(tt.wantDirs) {
				t.Fatalf("got %d results, want %d", len(results), len(tt.wantDirs))
			}
			if len(capturedDirs) != len(tt.wantDirs) {
				t.Fatalf("got %d captured dirs, want %d", len(capturedDirs), len(tt.wantDirs))
			}

			for i, wantSub := range tt.wantDirs {
				var wantDir string
				if wantSub == "" {
					wantDir = repoDir
				} else {
					wantDir = filepath.Join(repoDir, wantSub)
				}
				if capturedDirs[i] != wantDir {
					t.Errorf("dir[%d] = %q, want %q", i, capturedDirs[i], wantDir)
				}
				if results[i].Repo != wantDir {
					t.Errorf("result[%d].Repo = %q, want %q", i, results[i].Repo, wantDir)
				}
			}
		})
	}
}

func TestCantripWorkDirs(t *testing.T) {
	tests := []struct {
		name      string
		ecosystem string
		ecoPaths  map[string][]string
		want      []string
	}{
		{
			name:      "no ecosystem uses repo root",
			ecosystem: "",
			ecoPaths:  map[string][]string{"go": {"cmd/arc"}},
			want:      []string{""},
		},
		{
			name:      "nil paths uses repo root",
			ecosystem: "go",
			ecoPaths:  nil,
			want:      []string{""},
		},
		{
			name:      "matching ecosystem expands subpaths",
			ecosystem: "go",
			ecoPaths:  map[string][]string{"go": {"cmd/arc", "internal/cantrip"}},
			want:      []string{"cmd/arc", "internal/cantrip"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repoDir := t.TempDir()
			got := cantripWorkDirs(repoDir, tt.ecosystem, tt.ecoPaths)
			if len(got) != len(tt.want) {
				t.Fatalf("got %d dirs, want %d", len(got), len(tt.want))
			}
			for i, wantSubpath := range tt.want {
				wantDir := repoDir
				if wantSubpath != "" {
					wantDir = filepath.Join(repoDir, wantSubpath)
				}
				if got[i] != wantDir {
					t.Errorf("dir[%d] = %q, want %q", i, got[i], wantDir)
				}
			}
		})
	}
}

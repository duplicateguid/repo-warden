package cmd

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"udit.ca/arcanum/internal/plugin"
)

func TestRuneExecutionEnvRepoPath(t *testing.T) {
	// EvalSymlinks because git reports the resolved path.
	repo, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("git", "init", "--quiet", repo).CombinedOutput(); err != nil {
		t.Fatalf("git init: %v: %s", err, out)
	}
	sub := filepath.Join(repo, "a", "b")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	outside := t.TempDir()
	// Keep git from finding a repository above the temporary directory.
	t.Setenv("GIT_CEILING_DIRECTORIES", filepath.Dir(outside))

	const inherited = "/somewhere/else"
	tests := []struct {
		name      string
		inherited string
		dir       string
		want      string
	}{
		{name: "inherited value wins inside a repository", inherited: inherited, dir: repo, want: inherited},
		{name: "inherited value wins outside a repository", inherited: inherited, dir: outside, want: inherited},
		{name: "repository root", dir: repo, want: repo},
		{name: "subdirectory of a repository", dir: sub, want: repo},
		{name: "outside a repository", dir: outside, want: ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv(plugin.EnvRepoPath, tc.inherited)
			t.Chdir(tc.dir)
			if got := runeExecutionEnv().RepoPath; got != tc.want {
				t.Errorf("RepoPath = %q, want %q", got, tc.want)
			}
		})
	}
}

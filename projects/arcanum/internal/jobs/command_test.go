package jobs

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"udit.ca/arcanum/internal/shellenv"
)

func TestCommandAllowed(t *testing.T) {
	tests := []struct {
		cmd  string
		want bool
	}{
		{"arc rune list", true},
		{"arc cantrip run lint", true},
		{"git status", true},
		{"git log --oneline -10", true},
		{"git diff HEAD", true},
		{"git branch -a", true},
		{"gol validate security", true},
		{"gol build go", true},
		{"kubectl get pods -A", true},
		{"kubectl logs my-pod -n default", true},
		{"helm list -A -o json", true},
		{"helm status my-release", true},
		{"rm -rf /", false},
		{"curl http://evil.com", false},
		{"bash -c 'echo pwned'", false},
		{"", false},
		{"git status\nrm -rf /", false},
		{"git status\r\ncurl http://evil.com", false},
		{"git status\x00rm -rf /", false},
		{"git status; rm -rf /", false},
		{"git status && rm -rf /", false},
		{"git status | sh", false},
		{"git status $(rm -rf /)", false},
		{"git status <(rm -rf /)", false},
		{"git status >(cat)", false},
		{"git log `rm -rf /`", false},
		{"  git status", true},
		// Prefix-lookalikes must not slip past the allow-list: a trusted prefix
		// has to match at a token boundary, not merely as a leading substring.
		{"gitstatus", false},
		{"git", false},
		{"git-crypt unlock", false},
		{"gol", false},
		{"kubect get pods", false},
		{"arcane cast", false},
	}

	for _, tt := range tests {
		got := CommandAllowed(tt.cmd)
		if got != tt.want {
			t.Errorf("CommandAllowed(%q) = %v, want %v", tt.cmd, got, tt.want)
		}
	}
}

// ShellCommand is the central place where the Windows shell fix takes
// effect for user-run commands. Without this test the suite would still pass if
// it reverted to a bare "bash -l -c", which fails on Windows because the bare
// name resolves to WSL's bash.
func TestShellCommand(t *testing.T) {
	dir := t.TempDir()
	const command = "gol validate security"

	cmd := ShellCommand(t.Context(), dir, command)

	if got, want := cmd.Path, shellenv.Path(); got != want && filepath.Base(got) != filepath.Base(want) {
		t.Fatalf("cmd.Path = %q, want the shellenv shell %q", got, want)
	}
	wantArgs := append([]string{shellenv.Path()}, shellenv.Args(command)...)
	if !slices.Equal(cmd.Args, wantArgs) {
		t.Fatalf("cmd.Args = %v, want %v", cmd.Args, wantArgs)
	}
	if cmd.Dir != dir {
		t.Fatalf("cmd.Dir = %q, want %q", cmd.Dir, dir)
	}

	var gotPath, gotRepo bool
	for _, e := range cmd.Env {
		if strings.HasPrefix(e, "PATH=") {
			gotPath = true
		}
		if e == "ARCANUM_REPO_PATH="+dir {
			gotRepo = true
		}
	}
	if !gotPath || !gotRepo {
		t.Fatalf("cmd.Env = %v, want PATH and ARCANUM_REPO_PATH entries", cmd.Env)
	}
}

// TestShellCommandNoSSHPass pins that gol cluster commands receive no keyring
// password: gol's cluster plugin never uses SSH.
func TestShellCommandNoSSHPass(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("test requires sh, skipping on Windows")
	}
	binDir := t.TempDir()
	writeSecretTool(t, binDir)
	t.Setenv("PATH", binDir)

	for _, command := range []string{"gol cluster switch x", "gol cluster status"} {
		t.Run(command, func(t *testing.T) {
			cmd := ShellCommand(t.Context(), t.TempDir(), command)
			for _, kv := range cmd.Env {
				if strings.Contains(kv, "s3cr3t") {
					t.Fatalf("env leaks keyring secret: %q", kv)
				}
			}
		})
	}
}

func writeSecretTool(t *testing.T, dir string) {
	t.Helper()
	path := filepath.Join(dir, "secret-tool")
	if err := os.WriteFile(path, []byte("#!/bin/sh\nprintf 's3cr3t\\n'\n"), 0o755); err != nil {
		t.Fatal(err)
	}
}

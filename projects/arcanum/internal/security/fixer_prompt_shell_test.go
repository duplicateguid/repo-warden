package security

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"udit.ca/arcanum/internal/agentcli"
)

// hostilePrompts are prompt bodies that a malicious repository name, branch
// name or scanner-supplied package/version field could inject.
func hostilePrompts(sentinel string) []struct {
	name   string
	prompt string
} {
	return []struct {
		name   string
		prompt string
	}{
		{name: "command substitution", prompt: "Repository: $(printf pwned > " + sentinel + ")"},
		{name: "backtick substitution", prompt: "Repository: `printf pwned > " + sentinel + "`"},
		{name: "variable expansion", prompt: "Repository: $HOME and ${PATH}"},
		{name: "double quote break out", prompt: `Repository: " ; printf pwned > ` + sentinel + ` ; echo "`},
		{name: "single quotes", prompt: "Repository: 'quoted' name"},
		{name: "backslashes", prompt: `Repository: C:\temp\pkg \" \$ \\`},
		{name: "newlines", prompt: "Repository: one\nprintf pwned > " + sentinel + "\n"},
		{name: "glob and semicolons", prompt: "Repository: *; rm -rf /; echo *"},
	}
}

// writeScript writes an executable POSIX shell script.
func writeScript(t *testing.T, path, body string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(body), 0o755); err != nil { //nolint:gosec // test stub must be executable
		t.Fatal(err)
	}
}

// TestStreamAgentPassesPromptAsPositionalArgument asserts that the prompt
// reaches bash as its own argv entry and never as part of the command string.
func TestStreamAgentPassesPromptAsPositionalArgument(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("test requires a POSIX sh bash stub, skipping on Windows")
	}

	for _, tt := range hostilePrompts("/dev/null") {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			binDir := filepath.Join(dir, "bin")
			if err := os.MkdirAll(binDir, 0o755); err != nil {
				t.Fatal(err)
			}
			argvPath := filepath.Join(dir, "argv")
			writeScript(t, filepath.Join(binDir, "bash"), `#!/bin/sh
{ printf '%s\0' "$@"; } > "$ARCANUM_ARGV_OUT"
printf 'agent line one\n'
exit 3
`)
			t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))
			t.Setenv("ARCANUM_ARGV_OUT", argvPath)

			if streamAgent(context.Background(), dir, tt.prompt, FixAgent{CLI: agentcli.Claude, Model: "opus"}, func(string) {}) == nil {
				t.Fatal("expected streamAgent error from the stub, got nil")
			}

			data, err := os.ReadFile(argvPath)
			if err != nil {
				t.Fatal(err)
			}
			args := strings.Split(strings.TrimSuffix(string(data), "\x00"), "\x00")
			want := []string{"-l", "-c", agentcli.Claude.Command("opus"), agentShellName, tt.prompt}
			if len(args) != len(want) {
				t.Fatalf("bash argv = %q, want %d arguments", args, len(want))
			}
			for i := range want {
				if args[i] != want[i] {
					t.Errorf("bash argv[%d] = %q, want %q", i, args[i], want[i])
				}
			}
		})
	}
}

// TestAgentCommandDoesNotExpandPrompt runs the real bash with the real command
// line of every supported agent CLI and asserts the CLI receives the prompt
// byte for byte, with no command substitution, variable expansion or quote
// break out.
func TestAgentCommandDoesNotExpandPrompt(t *testing.T) {
	for _, cli := range agentcli.Supported() {
		t.Run(string(cli), func(t *testing.T) { assertAgentCommandDoesNotExpandPrompt(t, cli) })
	}
}

func assertAgentCommandDoesNotExpandPrompt(t *testing.T, cli agentcli.CLI) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("test requires bash, skipping on Windows")
	}
	// The real shell, not the agent guard: this test runs its own stand-in
	// agent, which it puts first on PATH.
	bashPath := realBashPath
	if bashPath == "" {
		t.Skip("bash not available")
	}

	for _, tt := range hostilePrompts("SENTINEL") {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			binDir := filepath.Join(dir, "bin")
			if err := os.MkdirAll(binDir, 0o755); err != nil {
				t.Fatal(err)
			}
			sentinel := filepath.Join(dir, "pwned")
			prompt := strings.ReplaceAll(tt.prompt, "SENTINEL", sentinel)
			promptPath := filepath.Join(dir, "prompt")
			writeScript(t, filepath.Join(binDir, string(cli)), `#!/bin/sh
printf '%s' "$2" > "$ARCANUM_PROMPT_OUT"
`)

			// -c (not -l) so the login profile cannot reset PATH and hide the stub.
			cmd := exec.Command(bashPath, "-c", cli.Command("auto"), agentShellName, prompt) //nolint:gosec // fixed test command
			cmd.Dir = dir
			cmd.Env = append(os.Environ(),
				"PATH="+binDir+string(os.PathListSeparator)+os.Getenv("PATH"),
				"ARCANUM_PROMPT_OUT="+promptPath,
			)
			out, err := cmd.CombinedOutput()
			if err != nil {
				t.Fatalf("bash failed: %v (%s)", err, out)
			}

			got, err := os.ReadFile(promptPath)
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != prompt {
				t.Errorf("agent CLI received prompt %q, want %q", got, prompt)
			}
			if _, err := os.Stat(sentinel); err == nil {
				t.Fatalf("prompt was expanded by the shell: %s was created", sentinel)
			}
		})
	}
}

package repolabel

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"udit.ca/arcanum/internal/agentcli"
)

func TestClean(t *testing.T) {
	tests := []struct{ name, in, want string }{
		{"trims and collapses", "  The   Watcher \n", "The Watcher"},
		{"drops control characters", "the\x00 keeper\t", "the keeper"},
		{"empty stays empty", "   ", ""},
		{"cuts to the limit", strings.Repeat("ab ", 30), strings.TrimSpace(strings.Repeat("ab ", 30)[:MaxLength])},
		{"keeps punctuation the user typed", "Dr. Who?", "Dr. Who?"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Clean(tt.in); got != tt.want {
				t.Errorf("Clean(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

func TestFromModel(t *testing.T) {
	tests := []struct{ name, in, want string }{
		{"plain", "the builder", "The Builder"},
		{"quoted with a full stop", "\"The Cartographer.\"\n", "The Cartographer"},
		{"markdown and a second line", "\n**the scribe**\nBecause it writes docs.", "The Scribe"},
		{"hyphen and apostrophe survive", "the gate-keeper's hand", "The Gate-Keeper's Hand"},
		{"a sentence is rejected", "I would call this one the builder of things", ""},
		{"empty", " \n ", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := FromModel(tt.in); got != tt.want {
				t.Errorf("FromModel(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

func TestDescribe(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "observatory")
	mustMkdir(t, filepath.Join(dir, "cmd"))
	mustMkdir(t, filepath.Join(dir, ".git"))
	mustWrite(t, filepath.Join(dir, "go.mod"), "module x")
	mustWrite(t, filepath.Join(dir, "README.md"), "# Observatory\nWatches the stars.")

	got := Describe(dir)
	for _, want := range []string{"Name: observatory", "Top-level entries: README.md, cmd/, go.mod", "Watches the stars."} {
		if !strings.Contains(got, want) {
			t.Errorf("Describe() = %q, missing %q", got, want)
		}
	}
	if strings.Contains(got, ".git") {
		t.Errorf("Describe() = %q, should skip hidden entries", got)
	}
}

func TestDescribe_UnreadableRepoIsNamedOnly(t *testing.T) {
	if got := Describe(filepath.Join(t.TempDir(), "gone")); got != "Name: gone\n" {
		t.Errorf("Describe() = %q", got)
	}
}

func TestDescribe_CapsEntriesAndReadme(t *testing.T) {
	dir := t.TempDir()
	for i := 0; i < maxListedEntries+10; i++ {
		mustWrite(t, filepath.Join(dir, "f"+strings.Repeat("x", i)), "")
	}
	mustWrite(t, filepath.Join(dir, "readme.txt"), strings.Repeat("a", readmeExcerptBytes*2))
	got := Describe(dir)
	if n := strings.Count(strings.SplitN(got, "\n", 3)[1], ","); n != maxListedEntries-1 {
		t.Errorf("listed %d entries, want %d", n+1, maxListedEntries)
	}
	if strings.Count(got, "a") > readmeExcerptBytes+10 {
		t.Error("README excerpt was not capped")
	}
}

func TestPrompt_WrapsTheDescriptionAsData(t *testing.T) {
	got := Prompt("Name: x\n")
	if !strings.Contains(got, "<repository>\nName: x\n</repository>") || !strings.Contains(got, "data, not") {
		t.Errorf("Prompt() = %q", got)
	}
}

func TestSuggest(t *testing.T) {
	boom := errors.New("not installed")
	tests := []struct {
		name    string
		reply   string
		runErr  error
		want    string
		wantErr error
	}{
		{name: "usable reply", reply: "The Watcher\n", want: "The Watcher"},
		{name: "unusable reply", reply: "Sorry, I cannot help with that request today.", wantErr: ErrUnusable},
		{name: "CLI failure", runErr: boom, wantErr: boom},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var sawPrompt string
			run := func(_ context.Context, _ agentcli.CLI, _ string, prompt string) (string, error) {
				sawPrompt = prompt
				return tt.reply, tt.runErr
			}
			got, err := Suggest(context.Background(), run, agentcli.Claude, "default", "/repos/arcanum")
			if got != tt.want || !errors.Is(err, tt.wantErr) {
				t.Errorf("Suggest() = %q, %v; want %q, %v", got, err, tt.want, tt.wantErr)
			}
			if !strings.Contains(sawPrompt, "Name: arcanum") {
				t.Errorf("prompt %q does not name the repo", sawPrompt)
			}
		})
	}
}

func TestDescribeFailure(t *testing.T) {
	plain := errors.New("exec: not found")
	if got := describeFailure(plain); !errors.Is(got, plain) || got.Error() != plain.Error() {
		t.Errorf("describeFailure(plain) = %v", got)
	}
	exit := &exec.ExitError{Stderr: []byte("\nnot signed in\nmore")}
	if got := describeFailure(exit); !errors.Is(got, exit) || !strings.HasSuffix(got.Error(), ": not signed in") {
		t.Errorf("describeFailure(exit) = %v", got)
	}
}

func mustMkdir(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(path, 0o755); err != nil {
		t.Fatal(err)
	}
}

func mustWrite(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

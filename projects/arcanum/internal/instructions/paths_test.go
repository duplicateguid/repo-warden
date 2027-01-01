package instructions

import (
	"path/filepath"
	"testing"
)

func TestToolDirs(t *testing.T) {
	tests := []struct {
		name            string
		opts            Options
		claude, copilot string
	}{
		{"defaults", Options{Home: "/home/me"}, "/home/me/.claude", "/home/me/.copilot"},
		{"configured", Options{Home: "/home/me", ClaudeDir: "/c", CopilotDir: "/p"}, "/c", "/p"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dirs := tt.opts.ToolDirs()
			if dirs[ToolClaude] != filepath.FromSlash(tt.claude) || dirs[ToolCopilot] != filepath.FromSlash(tt.copilot) {
				t.Errorf("dirs = %v", dirs)
			}
		})
	}
}

func TestFileIDOfIsTheReportsID(t *testing.T) {
	f := newFixture(t)
	f.write("code/app/AGENTS.md", "Use tabs.\n")
	file := f.file(f.discover(), "code/app/AGENTS.md")
	if got := FileIDOf(file.Path()); got != file.ID {
		t.Errorf("id = %s, want %s", got, file.ID)
	}
}

func TestIsTextName(t *testing.T) {
	for name, want := range map[string]bool{"a.md": true, "a.MD": true, "a.txt": true, "a.json": false, "a": false} {
		if got := IsTextName(name); got != want {
			t.Errorf("IsTextName(%q) = %v", name, got)
		}
	}
}

func TestRisksIn(t *testing.T) {
	token := "ghp_" + "abcdefghijklmnopqrstuvwxyz0123456789"
	risks, cut := RisksIn("fine\r\ntoken: " + token + "\nAKIAEXAMPLEEXAMPLE12\n")
	if cut || len(risks) != 1 || risks[0].Line != 2 || risks[0].What != "a GitHub token" {
		t.Errorf("risks = %+v, want the token on line 2", risks)
	}
	if none, _ := RisksIn("nothing"); none == nil || len(none) != 0 {
		t.Errorf("risks = %#v, want an empty list", none)
	}
	many := ""
	for range maxFindingsPerFile {
		many += token + "\n"
	}
	if got, cut := RisksIn(many + "fine\n"); cut || len(got) != maxFindingsPerFile {
		t.Errorf("%d risks, cut %v, want all and not cut", len(got), cut)
	}
	if got, cut := RisksIn(many + token); !cut || len(got) != maxFindingsPerFile {
		t.Errorf("%d risks, cut %v, want the limit and cut", len(got), cut)
	}
}

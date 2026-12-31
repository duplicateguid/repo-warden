package instructions

import (
	"context"
	"slices"
	"testing"
)

func TestDiscoverEmpty(t *testing.T) {
	f := newFixture(t)
	r := f.discover()
	if r.Homes[ToolClaude].Found || r.Homes[ToolCopilot].Found {
		t.Errorf("homes = %+v, want neither found", r.Homes)
	}
	if r.Homes[ToolClaude].Dir != "~/.claude" {
		t.Errorf("Dir = %q", r.Homes[ToolClaude].Dir)
	}
	if r.Files == nil || r.Findings == nil || len(r.Repos) != 1 || r.Repos[0].FileIDs == nil {
		t.Fatalf("lists must be empty, not nil: %+v", r)
	}
	if !r.CheckedAt.Equal(testNow) {
		t.Errorf("CheckedAt = %v", r.CheckedAt)
	}
}

func TestDiscoverUserFiles(t *testing.T) {
	f := newFixture(t)
	f.write(".claude/CLAUDE.md", "hello @extra.md\n")
	f.write(".claude/extra.md", "12345678")
	f.write(".claude/rules/plain.md", "rule")
	f.write(".claude/rules/sub/scoped.md", "---\npaths: \"*.{ts,tsx}, src/**\"\n---\nx")
	f.write(".copilot/copilot-instructions.md", "copilot")
	f.write(".copilot/instructions/all.instructions.md", "---\napplyTo: \"**\"\n---\n")
	f.write(".copilot/instructions/go.instructions.md", "---\napplyTo: \"**/*.go\"\n---\n")
	f.write(".copilot/instructions/none.instructions.md", "no frontmatter")
	f.write(".copilot/instructions/readme.md", "not an instructions file")
	f.write("dotfiles/style.md", "linked")
	f.link(f.path("dotfiles/style.md"), ".claude/rules/style.md")
	f.link(f.path("nowhere.md"), ".claude/rules/gone.md")

	r := f.discover()
	cases := []struct {
		rel      string
		name     string
		loads    Loads
		tool     Tool
		start    bool
		patterns []string
	}{
		{".claude/CLAUDE.md", "CLAUDE.md", LoadsAlways, ToolClaude, true, nil},
		{".claude/extra.md", "extra.md", LoadsImport, ToolClaude, true, nil},
		{".claude/rules/plain.md", "rules/plain.md", LoadsAlways, ToolClaude, true, nil},
		{".claude/rules/sub/scoped.md", "rules/sub/scoped.md", LoadsPaths, ToolClaude, false, []string{"*.{ts,tsx}", "src/**"}},
		{".copilot/copilot-instructions.md", "copilot-instructions.md", LoadsAlways, ToolCopilot, true, nil},
		{".copilot/instructions/all.instructions.md", "instructions/all.instructions.md", LoadsAlways, ToolCopilot, true, nil},
		{".copilot/instructions/go.instructions.md", "instructions/go.instructions.md", LoadsPaths, ToolCopilot, false, []string{"**/*.go"}},
		{".copilot/instructions/none.instructions.md", "instructions/none.instructions.md", LoadsPaths, ToolCopilot, false, nil},
	}
	for _, tc := range cases {
		t.Run(tc.rel, func(t *testing.T) {
			got := f.file(r, tc.rel)
			if got.Name != tc.name || got.Loads != tc.loads || got.RepoID != "" {
				t.Errorf("got name %q loads %q repo %q", got.Name, got.Loads, got.RepoID)
			}
			if !slices.Equal(got.Tools, []Tool{tc.tool}) || got.LoadedAtStart(tc.tool) != tc.start {
				t.Errorf("tools %v start %v", got.Tools, got.LoadedAtStart(tc.tool))
			}
			if !slices.Equal(got.Patterns, tc.patterns) || got.Patterns == nil {
				t.Errorf("patterns %#v, want %v", got.Patterns, tc.patterns)
			}
		})
	}
	f.absent(r, ".copilot/instructions/readme.md")

	linked := f.file(r, ".claude/rules/style.md")
	if linked.LinkTarget != "~/dotfiles/style.md" || !linked.Readable() || linked.Tokens != 1 {
		t.Errorf("linked = %+v", linked)
	}
	gone := f.file(r, ".claude/rules/gone.md")
	if gone.LinkTarget != "~/nowhere.md" || gone.Readable() || gone.Bytes != 0 || gone.ResolvedPath() != "" {
		t.Errorf("dangling = %+v", gone)
	}
	want := 0
	for _, file := range r.Files {
		if file.LoadedAtStart(ToolClaude) {
			want += file.Tokens
		}
	}
	if got := r.Repos[0].Tokens[ToolClaude]; got != want || want == 0 {
		t.Errorf("repo tokens = %d, want %d", got, want)
	}
}

func TestDiscoverCancelled(t *testing.T) {
	f := newFixture(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	f.write("code/app/CLAUDE.md", "x")
	r := Build(ctx, Options{Home: f.home, Repos: []RepoInput{{ID: "app", Path: f.repo}}})
	// What was not reached in time is listed, and marked as not looked through.
	if len(r.Repos) != 1 || !r.Repos[0].Partial || r.Repos[0].FileIDs == nil || !r.UserPartial {
		t.Errorf("user partial %v, repos = %+v", r.UserPartial, r.Repos)
	}
	if len(r.Files) != 0 || len(r.Findings) != 0 {
		t.Errorf("%d files and findings %v from nothing looked at", len(r.Files), r.Findings)
	}
}

func TestDefaultOptions(t *testing.T) {
	t.Setenv(claudeConfigDirEnv, "/c")
	t.Setenv(copilotHomeEnv, "")
	opts, err := DefaultOptions()
	if err != nil {
		t.Fatal(err)
	}
	full := opts.withDefaults()
	if full.ClaudeDir != "/c" || full.CopilotDir == "" || full.Now == nil {
		t.Errorf("options = %+v", full)
	}
}

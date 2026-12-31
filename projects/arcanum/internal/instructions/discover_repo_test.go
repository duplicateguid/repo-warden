package instructions

import (
	"errors"
	"os"
	"slices"
	"strings"
	"testing"
)

var bothTools = []Tool{ToolClaude, ToolCopilot}

func TestDiscoverRepoPlacements(t *testing.T) {
	f := newFixture(t)
	for rel, content := range map[string]string{
		"CLAUDE.md":                       "@docs/a.md @AGENTS.md",
		"docs/a.md":                       "a",
		"CLAUDE.local.md":                 "local",
		"AGENTS.md":                       "agents",
		".claude/CLAUDE.md":               "dot",
		".claude/AGENTS.md":               "ignored",
		".claude/rules/r.md":              "r",
		".github/copilot-instructions.md": "c",
		".github/instructions/go.instructions.md": "---\napplyTo: \"**/*.go\"\n---\n",
		"pkg/CLAUDE.md":                              "nested",
		"pkg/CLAUDE.local.md":                        "nested local",
		"pkg/AGENTS.md":                              "nested agents",
		"pkg/.claude/rules/n.md":                     "n",
		"pkg/.claude/rules/p.md":                     "---\npaths: [\"*.go\"]\n---\n",
		"pkg/.github/instructions/x.instructions.md": "---\napplyTo: \"**\"\n---\n",
		"node_modules/CLAUDE.md":                     "no",
		".claude/worktrees/w/CLAUDE.md":              "no",
		"linked/CLAUDE.md":                           "no",
		"linked/.git":                                "gitdir: elsewhere",
		"nested-repo/CLAUDE.md":                      "no",
		"nested-repo/.git/HEAD":                      "ref",
		".hidden/CLAUDE.md":                          "no",
		"pkg/.github/copilot-instructions.md":        "no",
		".github/instructions/sub/s.instructions.md": "---\napplyTo: \"**\"\n---\n",
	} {
		f.write("code/app/"+rel, content)
	}
	r := f.discover()

	cases := []struct {
		rel   string
		loads Loads
		tools []Tool
		start []Tool
		base  string
	}{
		{"CLAUDE.md", LoadsAlways, bothTools, bothTools, ""},
		{"docs/a.md", LoadsImport, bothTools, bothTools, ""},
		{"CLAUDE.local.md", LoadsLocal, []Tool{ToolClaude}, []Tool{ToolClaude}, ""},
		{"AGENTS.md", LoadsAlways, bothTools, bothTools, ""},
		{".claude/CLAUDE.md", LoadsAlways, bothTools, bothTools, ""},
		{".claude/rules/r.md", LoadsAlways, []Tool{ToolClaude}, []Tool{ToolClaude}, ""},
		{".github/copilot-instructions.md", LoadsAlways, []Tool{ToolCopilot}, []Tool{ToolCopilot}, ""},
		{".github/instructions/go.instructions.md", LoadsPaths, []Tool{ToolCopilot}, nil, ""},
		{".github/instructions/sub/s.instructions.md", LoadsAlways, []Tool{ToolCopilot}, []Tool{ToolCopilot}, ""},
		{"pkg/CLAUDE.md", LoadsPaths, bothTools, nil, ""},
		{"pkg/CLAUDE.local.md", LoadsPaths, []Tool{ToolClaude}, nil, ""},
		{"pkg/AGENTS.md", LoadsPaths, []Tool{ToolCopilot}, nil, ""},
		{"pkg/.claude/rules/n.md", LoadsPaths, []Tool{ToolClaude}, nil, ""},
		{"pkg/.claude/rules/p.md", LoadsPaths, []Tool{ToolClaude}, nil, "pkg"},
		{"pkg/.github/instructions/x.instructions.md", LoadsPaths, []Tool{ToolCopilot}, nil, "pkg"},
	}
	for _, tc := range cases {
		t.Run(tc.rel, func(t *testing.T) {
			got := f.file(r, "code/app/"+tc.rel)
			if got.Loads != tc.loads || got.BaseDir() != tc.base || got.RepoID != "app" || got.Name != tc.rel {
				t.Errorf("loads %q base %q repo %q name %q", got.Loads, got.BaseDir(), got.RepoID, got.Name)
			}
			if !slices.Equal(got.Tools, tc.tools) {
				t.Errorf("tools %v, want %v", got.Tools, tc.tools)
			}
			for _, tool := range bothTools {
				if got.LoadedAtStart(tool) != slices.Contains(tc.start, tool) {
					t.Errorf("LoadedAtStart(%s) = %v", tool, got.LoadedAtStart(tool))
				}
			}
		})
	}
	if len(r.Files) != len(cases) {
		t.Errorf("listed %d files, want %d", len(r.Files), len(cases))
	}
	if len(r.Repos[0].FileIDs) != len(cases) {
		t.Errorf("FileIDs = %d", len(r.Repos[0].FileIDs))
	}
	if got := f.file(r, "code/app/pkg/CLAUDE.md").Patterns; !slices.Equal(got, []string{"pkg/**"}) {
		t.Errorf("patterns = %v", got)
	}
}

func TestAgentsFallback(t *testing.T) {
	cases := []struct {
		name  string
		extra string
		want  []Tool
	}{
		{"alone", "", bothTools},
		{"user file does not count", ".claude/CLAUDE.md", bothTools},
		{"rules do not count", "code/app/.claude/rules/r.md", bothTools},
		{"root file", "code/app/CLAUDE.md", []Tool{ToolCopilot}},
		{"local file", "code/app/CLAUDE.local.md", []Tool{ToolCopilot}},
		{"parent file", "code/CLAUDE.md", []Tool{ToolCopilot}},
		{"home file", "CLAUDE.md", []Tool{ToolCopilot}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			f.write("code/app/AGENTS.md", "x")
			if tc.extra != "" {
				f.write(tc.extra, "y")
			}
			if got := f.file(f.discover(), "code/app/AGENTS.md").Tools; !slices.Equal(got, tc.want) {
				t.Errorf("tools = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestLinkedClaudeFile(t *testing.T) {
	f := newFixture(t)
	f.write("code/app/AGENTS.md", "12345678")
	f.link("AGENTS.md", "code/app/CLAUDE.md")
	r := f.discover()
	if got := f.file(r, "code/app/AGENTS.md"); !slices.Equal(got.Tools, bothTools) || got.LoadedAtStart(ToolClaude) {
		t.Errorf("AGENTS.md = %v", got.Tools)
	}
	if got := f.file(r, "code/app/CLAUDE.md").LinkTarget; got != f.path("code/app/AGENTS.md") {
		t.Errorf("link target = %q", got)
	}
	if got := r.Repos[0].Tokens; got[ToolClaude] != 2 || got[ToolCopilot] != 2 {
		t.Errorf("tokens = %v, want one copy each", got)
	}
}

func TestRepositoryCannotExposeFiles(t *testing.T) {
	f := newFixture(t)
	f.write(".ssh/id_rsa", "secret")
	f.write("notes.md", "notes")
	f.write("code/app/CLAUDE.md", "@~/.ssh/id_rsa.md @../../notes.md @../../.ssh/id_rsa")
	f.link(f.path(".ssh/id_rsa"), "code/app/.claude/rules/key.md")
	r := f.discover()
	for _, rel := range []string{".ssh/id_rsa", "code/app/.claude/rules/key.md"} {
		file := f.file(r, rel)
		if _, _, err := file.Read(); !errors.Is(err, ErrNotReadable) {
			t.Errorf("%s: Read error = %v", rel, err)
		}
	}
	if !f.file(r, "notes.md").Readable() {
		t.Error("a markdown file under home should be readable")
	}
}

func TestSharedImport(t *testing.T) {
	f := newFixture(t)
	f.write(".claude/CLAUDE.md", "user")
	f.write("code/app/CLAUDE.md", "@../../.claude/CLAUDE.md")
	r := f.discover()
	user := f.file(r, ".claude/CLAUDE.md")
	if user.RepoID != "" || slices.Contains(r.Repos[0].FileIDs, user.ID) {
		t.Errorf("a user file stays the user's: %+v", user)
	}
}

func TestRead(t *testing.T) {
	f := newFixture(t)
	f.write("code/app/CLAUDE.md", strings.Repeat("a", MaxReadBytes+1))
	f.write("code/app/AGENTS.md", "short")
	r := f.discover()
	content, cut, err := f.file(r, "code/app/CLAUDE.md").Read()
	if err != nil || !cut || len(content) != MaxReadBytes {
		t.Errorf("long: len %d cut %v err %v", len(content), cut, err)
	}
	short := f.file(r, "code/app/AGENTS.md")
	if content, cut, err = short.Read(); err != nil || cut || string(content) != "short" {
		t.Errorf("short: %q %v %v", content, cut, err)
	}
	if got, ok := r.File(short.ID); !ok || got.Path() != short.Path() {
		t.Error("File(id) did not find the file")
	}
	if _, ok := r.File("nope"); ok {
		t.Error("File found an unknown id")
	}
	if err := os.Remove(short.Path()); err != nil {
		t.Fatal(err)
	}
	f.link(f.path("code/app/CLAUDE.md"), "code/app/AGENTS.md")
	if _, _, err := short.Read(); !errors.Is(err, ErrChanged) {
		t.Errorf("replaced: err = %v", err)
	}
}

func TestAutomation(t *testing.T) {
	cases := map[string]bool{
		"Taskfile.yml": true, "Makefile": true, ".github/workflows/ci.yaml": true, "README.md": false,
	}
	for rel, want := range cases {
		t.Run(rel, func(t *testing.T) {
			f := newFixture(t)
			f.write("code/app/"+rel, "x")
			repo := f.discover().Repos[0]
			if repo.HasAutomation() != want || repo.Path() != f.repo {
				t.Errorf("automation = %v, path %q", repo.HasAutomation(), repo.Path())
			}
		})
	}
}

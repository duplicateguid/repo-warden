package proposal

import (
	"testing"

	"udit.ca/arcanum/internal/instructions"
)

func TestW1_NewFilesOnlyAtThePlaces(t *testing.T) {
	tests := []struct {
		name, repoID string
		change       Change
		path         string
	}{
		{"a repository's AGENTS.md", appID, creation(PlaceRepoAgents, ""), "code/app/AGENTS.md"},
		{"the user's CLAUDE.md", "", creation(PlaceClaudeMemory, ""), ".claude/CLAUDE.md"},
		{"a rule, in a directory to be made", "", creation(PlaceClaudeRule, "my-rule"), ".claude/rules/my-rule.md"},
		{"Copilot's instructions", "", creation(PlaceCopilotInstructions, ""), ".copilot/copilot-instructions.md"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t)
			p := f.create(tt.repoID, tt.change)
			f.holds(tt.path, "")
			f.apply(p.ID)
			f.holds(tt.path, newText)
			f.undo(p.ID)
			f.holds(tt.path, "")
		})
	}
}

func TestW1_DraftsThatAreNotWellFormed(t *testing.T) {
	const hash = "0000000000000000000000000000000000000000000000000000000000000000"
	const id = "00000000000000000000000000000000"
	with := func(change func(c *Change)) Change {
		c := creation(PlaceClaudeRule, "rule")
		change(&c)
		return c
	}
	tests := []struct {
		name, repoID string
		change       Change
	}{
		{"an unknown place", "", creation("claude_settings", "")},
		{"a repository's place for the user", "", creation(PlaceRepoAgents, "")},
		{"the user's place for a repository", appID, creation(PlaceClaudeMemory, "")},
		{"a rule without a name", "", creation(PlaceClaudeRule, "")},
		{"a name for another place", "", creation(PlaceClaudeMemory, "x")},
		{"a name for AGENTS.md", appID, creation(PlaceRepoAgents, "x")},
		{"a rule that climbs", "", creation(PlaceClaudeRule, "../settings")},
		{"a rule in a directory", "", creation(PlaceClaudeRule, "a/b")},
		{"a hidden rule", "", creation(PlaceClaudeRule, ".x")},
		{"a rule with an extension", "", creation(PlaceClaudeRule, "x.md")},
		{"a rule with a line end", "", creation(PlaceClaudeRule, "x\n")},
		{"a place that replaces a text", "", with(func(c *Change) { c.OldHash = hash })},
		{"a place that is removed", "", with(func(c *Change) { c.Remove, c.Text = true, "" })},
		{"a place with an id", "", with(func(c *Change) { c.FileID = id })},
		{"a path for an id", "", Change{FileID: "/etc/passwd", Text: "x", OldHash: hash}},
		{"an id without a hash", "", Change{FileID: id, Text: "x", OldHash: Absent}},
		{"neither place nor id", "", Change{Text: "x", OldHash: hash}},
		{"a removal with a text", "", Change{FileID: id, Remove: true, Text: "x", OldHash: hash}},
		{"an empty text", "", with(func(c *Change) { c.Text = " \n" })},
		{"a text that is not UTF-8", "", with(func(c *Change) { c.Text = "\xff" })},
		{"a text with a NUL", "", with(func(c *Change) { c.Text = "a\x00b" })},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t)
			_, err := f.store.Create(draft(tt.repoID, tt.change), f.env())
			wantErr(t, err, ErrInvalid)
		})
	}
}

// The report lists whatever a file imports, so being listed is not enough.
func TestW1_ListedFilesThatAreNotInstructions(t *testing.T) {
	for _, name := range []string{
		".claude/settings.json", ".claude/skills/x/SKILL.md", ".claude/agents/a.md", ".claude/hooks/h.md",
		".claude/memory/MEMORY.md", ".github/prompts/p.md", "skills/x/notes.md", "package.json", ".git/x.md",
		"commands/deploy.md", ".opencode/agent/a.md", ".windsurf/workflows/w.md", ".claude-plugin/x.md",
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			f.write("code/app/CLAUDE.md", "@"+name+"\n")
			f.write("code/app/"+name, oldText)
			_, err := f.store.Create(draft(appID, f.change("code/app/"+name, newText)), f.env())
			wantErr(t, err, ErrRefused)
		})
	}
	f := newFixture(t)
	f.write(".claude/CLAUDE.md", "@skills/x/SKILL.md\n@~/outside/x.md\n")
	for _, name := range []string{".claude/skills/x/SKILL.md", "outside/x.md"} {
		f.write(name, oldText)
		_, err := f.store.Create(draft("", f.change(name, newText)), f.env())
		wantErr(t, err, ErrRefused)
	}
}

func TestW1_IsInstructionPath(t *testing.T) {
	tests := map[string]bool{
		"AGENTS.md": true, "CLAUDE.local.md": true, ".claude/CLAUDE.md": true, ".claude/rules/a/b.md": true,
		".claude/rules/agents/b.md": true, ".github/copilot-instructions.md": true, "docs/style.md": true,
		".github/instructions/go.instructions.md": true, "services/agents/CLAUDE.md": true,
		"services/agents/x.instructions.md": true, ".windsurf/rules/a.md": true, ".x/instructions/a.md": true,
		".opencode/AGENTS.md": true, "commands/CLAUDE.md": true,

		"commands/deploy.md": false, ".opencode/agent/a.md": false, ".windsurf/workflows/w.md": false,
		".claude-plugin/x.md": false, "docs/.hidden/a.md": false,

		".Claude/Skills/a.md": false, ".claude/commands/a.md": false, ".CLAUDE/settings.json": false,
		".claude/rules/.claude/agents/a.md": false, ".claude/projects/x/memory/a.md": false, "docs/SKILL.md": false,
		"services/agents/a.md": false, "x/.GIT/a.md": false, ".git": false,
		".git/AGENTS.md": false, ".git/hooks/CLAUDE.md": false, "Makefile": false, ".github/workflows/a.md": false,
	}
	for path, want := range tests {
		if got := isInstructionPath(path); got != want {
			t.Errorf("isInstructionPath(%q) = %v, want %v", path, got, want)
		}
	}
}

func TestW1_OnlyFilesOfTheReport(t *testing.T) {
	f := newFixture(t)
	f.write("code/app/AGENTS.md", oldText)
	f.write("dots/AGENTS.md", oldText)
	f.write("code/app/docs/notes.md", oldText)
	tests := []struct {
		name, repoID string
		change       Change
	}{
		{"not listed", appID, f.change("code/app/docs/notes.md", newText)},
		{"of another repository", dotsID, f.change("code/app/AGENTS.md", newText)},
		{"a repository's as the user's", "", f.change("code/app/AGENTS.md", newText)},
		{"two repositories", appID, f.change("dots/AGENTS.md", newText)},
		{"a repository that is not tracked", "gone", creation(PlaceRepoAgents, "")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := f.store.Create(draft(tt.repoID, tt.change), f.env())
			wantErr(t, err, ErrRefused)
		})
	}

	// One that has left the report by the time it is applied.
	p := f.create(appID, f.change("code/app/AGENTS.md", newText))
	env := f.env()
	env.Report.Files = nil
	_, err := f.store.Apply(p.ID, env)
	wantErr(t, err, ErrRefused)
	env.Report.Repos = nil
	_, err = f.store.Apply(p.ID, env)
	wantErr(t, err, ErrRefused)
	f.holds("code/app/AGENTS.md", oldText)
	f.status(p.ID, StatusOpen)
}

// A tracked repository can hold a tool's directory. The user's files there are
// not the repository's, though the same names would be if the repository had them.
func TestW1_OnlyFilesOfTheReport_TheUsersInARepository(t *testing.T) {
	const claudeID = "claude"
	names := []string{"plugins/p/notes.md", "projects/q/x.md", "plans/z.md"}
	f := newFixture(t)
	f.mkdir(".claude/.git")
	imports := ""
	for _, name := range names {
		f.write(".claude/"+name, oldText)
		imports += "@" + name + "\n"
	}
	f.write(".claude/CLAUDE.md", imports)
	env := f.env()
	opts := instructions.Options{Home: f.home, Repos: []instructions.RepoInput{{ID: claudeID, Path: f.path(".claude")}}}
	env.Report = instructions.Build(t.Context(), opts)
	for _, name := range names {
		if file, ok := env.Report.File(f.id(".claude/" + name)); !ok || file.RepoID != "" {
			t.Fatalf("%s is not listed as the user's: %v, %q", name, ok, file.RepoID)
		}
		_, err := f.store.Create(draft(claudeID, f.change(".claude/"+name, newText)), env)
		wantErr(t, err, ErrRefused)
	}
}

func TestW1_AToolThatIsNotThere(t *testing.T) {
	f := newFixture(t)
	f.remove(".copilot")
	_, err := f.store.Create(draft("", creation(PlaceCopilotInstructions, "")), f.env())
	wantErr(t, err, ErrRefused)

	// The tool's directory is another one than when the proposal was made.
	p := f.create("", creation(PlaceClaudeMemory, ""))
	env := f.env()
	env.ToolDirs = map[instructions.Tool]string{instructions.ToolClaude: f.path("outside")}
	_, err = f.store.Apply(p.ID, env)
	wantErr(t, err, ErrRefused)
	f.holds("outside/CLAUDE.md", "")
}

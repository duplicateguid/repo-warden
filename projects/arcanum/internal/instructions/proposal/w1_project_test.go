package proposal

import (
	"os"
	"path"
	"testing"
)

// projectLink is a symlink in the repository code/app.
type projectLink struct{ at, target string }

func (f *fixture) projectLinks(repo string, links []projectLink) {
	f.t.Helper()
	for _, link := range links {
		f.link(link.target, path.Join(repo, link.at))
	}
}

// A file that a repository's own tool directories have as a skill, agent or
// command, by a link to elsewhere in the repository.
func TestW1_ProtectedDirectoriesLinkedWithinARepository(t *testing.T) {
	tests := []struct{ name, link, target, file string }{
		{"all skills", ".claude/skills", "../skills", "skills/foo/AGENTS.md"},
		{"one skill", ".claude/skills/foo", "../../tools/foo", "tools/foo/AGENTS.md"},
		{"deeper in a skill", ".claude/skills/foo", "../../tools/foo", "tools/foo/docs/notes.md"},
		{"all skills, .agents", ".agents/skills", "../skills", "skills/foo/AGENTS.md"},
		{"one skill, .agents", ".agents/skills/foo", "../../tools/foo", "tools/foo/AGENTS.md"},
		{"one skill, .github", ".github/skills/foo", "../../tools/foo", "tools/foo/AGENTS.md"},
		{"all agents", ".claude/agents", "../prompts", "prompts/reviewer.md"},
		{"one agent", ".claude/agents/reviewer.md", "../../prompts/reviewer.md", "prompts/reviewer.md"},
		{"all commands", ".claude/commands", "../prompts", "prompts/deploy.md"},
		{"one command", ".claude/commands/deploy.md", "../../prompts/deploy.md", "prompts/deploy.md"},
		{"all agents, .github", ".github/agents", "../prompts", "prompts/reviewer.md"},
		{"one agent, .github", ".github/agents/r.md", "../../prompts/reviewer.md", "prompts/reviewer.md"},
		{"the tool's directory", ".claude", "config/claude", "config/claude/skills/foo/AGENTS.md"},
		{"the tool's directory, to the root", ".claude", ".", "skills/foo/AGENTS.md"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t)
			rel := path.Join("code/app", tt.file)
			f.write(rel, oldText)
			f.imported("code/app", rel)
			refusedEverywhere(t, f, appID, rel, func() Env {
				env := f.env()
				f.listedAs(env, appID, rel)
				return env
			}, func() { f.link(tt.target, path.Join("code/app", tt.link)) })
		})
	}
}

// A linked skill is refused by way of another link too, and beside links that
// refuse nothing.
func TestW1_ProtectedDirectoriesLinkedWithinARepository_Chained(t *testing.T) {
	tests := []struct {
		name, file, named string
		links             []projectLink
	}{
		{"a link in the linked directory", "tools/foo/AGENTS.md", "tools/foo/AGENTS.md",
			[]projectLink{{".claude/skills", "../skills"}, {"skills/foo", "../tools/foo"}}},
		{"an instruction file that leads there", "tools/foo/AGENTS.md", "CLAUDE.md",
			[]projectLink{{".claude/skills/foo", "../../tools/foo"}, {"CLAUDE.md", "tools/foo/AGENTS.md"}}},
		{"beside the whole repository as a skill", "tools/foo/AGENTS.md", "tools/foo/AGENTS.md",
			[]projectLink{{".claude/skills/all", "../.."}, {".claude/skills/foo", "../../tools/foo"}}},
		{"beside the rules in the same directory", "shared/notes/AGENTS.md", "shared/notes/AGENTS.md",
			[]projectLink{{".claude/skills/s", "../../shared"}, {".claude/rules", "../shared/rules"}}},
		{"as a rule and an agent", "shared/a.md", ".claude/rules/a.md",
			[]projectLink{{".claude/agents", "../shared"}, {".claude/rules", "../shared"}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t)
			f.write(path.Join("code/app", tt.file), oldText)
			f.projectLinks("code/app", tt.links)
			named := path.Join("code/app", tt.named)
			env := f.env()
			f.listedAs(env, appID, named)
			_, err := f.store.Create(draft(appID, f.change(named, newText)), env)
			wantErr(t, err, ErrRefused)
			f.holds(path.Join("code/app", tt.file), oldText)
		})
	}
}

// What may be written stays so beside such links, also where one leads to a
// directory that holds it.
func TestW1_ProtectedDirectoriesLinkedWithinARepository_Allowed(t *testing.T) {
	tests := []struct {
		name, real, named string
		links             []projectLink
	}{
		{"AGENTS.md beside linked skills and agents", "AGENTS.md", "AGENTS.md",
			[]projectLink{{".claude/skills", "../skills"}, {".claude/agents", "../prompts"}, {".agents/skills/x", "../../tools/x"}}},
		{"AGENTS.md, the repository as a skill", "AGENTS.md", "AGENTS.md", []projectLink{{".claude/skills/self", "../.."}}},
		{"AGENTS.md, the root as all skills", "AGENTS.md", "AGENTS.md",
			[]projectLink{{".agents/skills", ".."}, {"CLAUDE.md", "AGENTS.md"}}},
		{"AGENTS.md, a directory above as a skill", "AGENTS.md", "AGENTS.md", []projectLink{{".claude/skills/up", "../../.."}}},
		{"AGENTS.md as a command", "AGENTS.md", "AGENTS.md", []projectLink{{".claude/commands/go.md", "../../AGENTS.md"}}},
		{"AGENTS.md by CLAUDE.md", "AGENTS.md", "CLAUDE.md",
			[]projectLink{{"CLAUDE.md", "AGENTS.md"}, {".claude/skills/self", "../.."}}},
		{"a nested AGENTS.md", "services/api/AGENTS.md", "services/api/AGENTS.md",
			[]projectLink{{".claude/skills/self", "../.."}, {".claude/skills/foo", "../../tools/foo"}}},
		{"Copilot's file", ".github/copilot-instructions.md", ".github/copilot-instructions.md",
			[]projectLink{{".agents/skills/gh", "../../.github"}, {".github/agents", "../prompts"}}},
		{"linked rules", "rules/go.md", ".claude/rules/go.md",
			[]projectLink{{".claude/rules", "../rules"}, {".claude/agents", "../prompts"}}},
		{"linked rules in a linked directory", "shared/rules/go.md", ".claude/rules/go.md",
			[]projectLink{{".claude/rules", "../shared/rules"}, {".claude/skills/s", "../../shared"}}},
		{"links that lead nowhere", "AGENTS.md", "AGENTS.md",
			[]projectLink{{".claude/skills/gone", "../../gone"}, {".claude/agents", "agents"}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t)
			real := path.Join("code/app", tt.real)
			f.write(real, oldText)
			f.projectLinks("code/app", tt.links)
			p := f.create(appID, f.change(path.Join("code/app", tt.named), newText))
			f.apply(p.ID)
			f.holds(real, newText)
			f.undo(p.ID)
			f.holds(real, oldText)
		})
	}
}

func TestW1_ProtectedDirectoriesLinkedWithinARepository_ImportedAndNew(t *testing.T) {
	f := newFixture(t)
	f.projectLinks("code/app", []projectLink{{".claude/skills/self", "../.."}, {".claude/agents", "../prompts"}})
	const note = "code/app/docs/style.md"
	f.write(note, oldText)
	f.imported("code/app", note)
	p := f.create(appID, f.change(note, newText), creation(PlaceRepoAgents, ""))
	f.apply(p.ID)
	f.holds(note, newText)
	f.holds("code/app/AGENTS.md", newText)
	f.undo(p.ID)
	f.holds(note, oldText)
	f.holds("code/app/AGENTS.md", "")
}

// A rule of the user's in a repository that has the directory around it as a skill.
func TestW1_ProtectedDirectoriesLinkedWithinARepository_UserRules(t *testing.T) {
	tests := []struct{ name, link, target string }{
		{"one rule", ".claude/rules/go.md", "dots/playbook/rules/go.md"},
		{"all rules", ".claude/rules", "dots/playbook/rules"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t)
			const real = "dots/playbook/rules/go.md"
			f.write(real, oldText)
			f.link(f.path(tt.target), tt.link)
			f.projectLinks("dots", []projectLink{
				{".claude/skills/playbook", "../../playbook"}, {".claude/agents", "../playbook/agents"},
			})
			p := f.create("", f.change(".claude/rules/go.md", newText))
			f.apply(p.ID)
			f.holds(real, newText)
			f.undo(p.ID)
			f.holds(real, oldText)
		})
	}
}

// Where a protected directory cannot be listed, what it links to cannot be told.
func TestW1_ProtectedDirectoriesLinkedWithinARepository_Unlisted(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root lists every directory")
	}
	for dir, want := range map[string]error{"code/app/.claude/skills": ErrRefused, "code/app/.claude/rules": nil} {
		t.Run(dir, func(t *testing.T) {
			f := newFixture(t)
			f.write("code/app/CLAUDE.md", oldText)
			f.mkdir(dir)
			env := f.env()
			f.must(os.Chmod(f.path(dir), 0))
			t.Cleanup(func() { _ = os.Chmod(f.path(dir), 0o755) })
			_, err := f.store.Create(draft(appID, f.change("code/app/CLAUDE.md", newText)), env)
			wantErr(t, err, want)
		})
	}
}

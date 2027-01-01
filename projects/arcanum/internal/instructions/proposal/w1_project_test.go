package proposal

import (
	"errors"
	"os"
	"path"
	"strconv"
	"strings"
	"testing"
)

// projectLink is a symlink in a repository.
type projectLink struct{ at, target string }

func (f *fixture) projectLinks(repo string, links []projectLink) {
	f.t.Helper()
	for _, link := range links {
		f.link(link.target, path.Join(repo, link.at))
	}
}

// A file that a repository's own tool directories have as a skill, agent or
// command, by links at any depth, cannot be proposed, applied, or put back.
func TestW1_ProjectLinks(t *testing.T) {
	tests := []struct {
		name, file string
		links      []projectLink
	}{
		{"all skills", "skills/foo/AGENTS.md", []projectLink{{".claude/skills", "../skills"}}},
		{"one skill", "tools/foo/AGENTS.md", []projectLink{{".claude/skills/foo", "../../tools/foo"}}},
		{"deeper in a skill", "tools/foo/docs/notes.md", []projectLink{{".claude/skills/foo", "../../tools/foo"}}},
		{"all skills, .agents", "skills/foo/AGENTS.md", []projectLink{{".agents/skills", "../skills"}}},
		{"one skill, .agents", "tools/foo/AGENTS.md", []projectLink{{".agents/skills/foo", "../../tools/foo"}}},
		{"one skill, .github", "tools/foo/AGENTS.md", []projectLink{{".github/skills/foo", "../../tools/foo"}}},
		{"all agents", "prompts/reviewer.md", []projectLink{{".claude/agents", "../prompts"}}},
		{"one agent", "prompts/reviewer.md", []projectLink{{".claude/agents/r.md", "../../prompts/reviewer.md"}}},
		{"all commands", "prompts/deploy.md", []projectLink{{".claude/commands", "../prompts"}}},
		{"one command", "prompts/deploy.md", []projectLink{{".claude/commands/deploy.md", "../../prompts/deploy.md"}}},
		{"all agents, .github", "prompts/reviewer.md", []projectLink{{".github/agents", "../prompts"}}},
		{"one agent, .github", "prompts/reviewer.md", []projectLink{{".github/agents/r.md", "../../prompts/reviewer.md"}}},
		{"a plugin", "tools/p/AGENTS.md", []projectLink{{".claude/plugins/p", "../../tools/p"}}},
		{"the tool's directory", "config/claude/skills/foo/AGENTS.md", []projectLink{{".claude", "config/claude"}}},
		{"the tool's directory, to the root", "skills/foo/AGENTS.md", []projectLink{{".claude", "."}}},

		{"a file of a linked group of skills", "docs/foo.md",
			[]projectLink{{".claude/skills", "../skills"}, {"skills/foo/SKILL.md", "../../docs/foo.md"}}},
		{"a file of a linked skill", "docs/foo.md",
			[]projectLink{{".claude/skills/foo", "../../tools/foo"}, {"tools/foo/AGENTS.md", "../../docs/foo.md"}}},
		{"a skill's own file", "prompts/foo.md", []projectLink{{".claude/skills/foo/SKILL.md", "../../../prompts/foo.md"}}},
		{"a skill's own file, .agents", "prompts/foo.md", []projectLink{{".agents/skills/foo/SKILL.md", "../../../prompts/foo.md"}}},
		{"a skill's AGENTS.md", "tools/foo/AGENTS.md",
			[]projectLink{{".claude/skills/foo/AGENTS.md", "../../../tools/foo/AGENTS.md"}}},
		{"an agent of a group", "prompts/reviewer.md",
			[]projectLink{{".claude/agents/team/reviewer.md", "../../../prompts/reviewer.md"}}},
		{"a command of a linked group", "prompts/deploy.md",
			[]projectLink{{".claude/commands/ops", "../../cmds"}, {"cmds/deploy.md", "../prompts/deploy.md"}}},
		{"far down", "docs/foo.md", []projectLink{{".claude/skills/a/b/c/d/e/f", "../../../../../../../docs"}}},
		{"three links, one below the other", "c/x.md",
			[]projectLink{{".claude/skills/a", "../../a"}, {"a/one/b", "../../b"}, {"b/two/c", "../../c"}}},
		{"a link to a link", "docs/foo.md",
			[]projectLink{{".claude/agents/r.md", "../../one.md"}, {"one.md", "two.md"}, {"two.md", "docs/foo.md"}}},
		{"through a directory outside", "docs/foo.md",
			[]projectLink{{".claude/skills/foo", "../../../../outside/foo"}, {"../../outside/foo/SKILL.md", "../../code/app/docs/foo.md"}}},

		// Whatever else leads to a file, or how much a link takes in, it is refused.
		{"the repository as a skill", "services/api/AGENTS.md", []projectLink{{".claude/skills/self", "../.."}}},
		{"its AGENTS.md, the repository as a skill", "AGENTS.md", []projectLink{{".claude/skills/self", "../.."}}},
		{"a directory above as a skill", "services/api/AGENTS.md", []projectLink{{".claude/skills/up", "../../.."}}},
		{"the root as all skills", "foo/AGENTS.md", []projectLink{{".claude/skills", ".."}}},
		{"the root as all agents", "reviewer.md", []projectLink{{".claude/agents", ".."}}},
		{"AGENTS.md as a command", "AGENTS.md", []projectLink{{".claude/commands/go.md", "../../AGENTS.md"}}},
		{"a rule that is in the agents' directory", "prompts/reviewer.md",
			[]projectLink{{".claude/rules/reviewer.md", "../../prompts/reviewer.md"}, {".claude/agents", "../prompts"}}},
		{"rules inside a linked skill", "shared/rules/go.md",
			[]projectLink{{".claude/rules", "../shared/rules"}, {".claude/skills/s", "../../shared"}}},
		{"rules and agents in one directory", "shared/a.md",
			[]projectLink{{".claude/agents", "../shared"}, {".claude/rules", "../shared"}}},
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
			}, func() { f.projectLinks("code/app", tt.links) })
		})
	}
}

// Such a file is refused under the name of an instruction file that leads to it too.
func TestW1_ProjectLinks_ByAnInstructionFile(t *testing.T) {
	tests := []struct {
		name, repoID, real, named string
		leads                     projectLink
		links                     []projectLink
	}{
		{"CLAUDE.md", appID, "code/app/tools/foo/AGENTS.md", "code/app/CLAUDE.md",
			projectLink{"code/app/CLAUDE.md", "tools/foo/AGENTS.md"},
			[]projectLink{{"code/app/.claude/skills/foo", "../../tools/foo"}}},
		{"a rule", appID, "code/app/prompts/r.md", "code/app/.claude/rules/r.md",
			projectLink{"code/app/.claude/rules/r.md", "../../prompts/r.md"},
			[]projectLink{{"code/app/.claude/agents", "../prompts"}}},
		{"a rule of the user's", "", "dots/playbook/rules/go.md", ".claude/rules/go.md",
			projectLink{".claude/rules/go.md", "../../dots/playbook/rules/go.md"},
			[]projectLink{{"dots/.claude/skills/playbook", "../../playbook"}}},
		{"all rules of the user's", "", "dots/playbook/rules/go.md", ".claude/rules/go.md",
			projectLink{".claude/rules", "../dots/playbook/rules"},
			[]projectLink{{"dots/.claude/skills/playbook", "../../playbook"}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t)
			f.write(tt.real, oldText)
			f.link(tt.leads.target, tt.leads.at)
			refusedEverywhere(t, f, tt.repoID, tt.named, f.env, func() { f.projectLinks(".", tt.links) })
			f.holds(tt.real, oldText)
		})
	}
}

// What no such link leads to can be written beside them.
func TestW1_ProjectLinks_Allowed(t *testing.T) {
	linked := []projectLink{
		{".claude/skills", "../skills"}, {"skills/foo", "../tools/foo"}, {"tools/foo/SKILL.md", "../../docs/foo.md"},
		{".claude/agents/r.md", "../../prompts/reviewer.md"}, {".agents/skills/gone", "../../gone"},
		{".github/agents", "agents"}, {".github/skills/a", "b"}, {".github/skills/b", "a"},
		{".claude/commands/x.md", "../../docs/foo.md/x.md"}, {".claude/hooks/x", "../../gone/../docs/foo.md"},
		{".claude/rules", "../shared/rules"}, {".claude/memory/notes", "../../shared/notes"},
	}
	tests := []struct{ name, real, named string }{
		{"AGENTS.md", "AGENTS.md", "AGENTS.md"},
		{"a nested AGENTS.md", "services/api/AGENTS.md", "services/api/AGENTS.md"},
		{"Copilot's file", ".github/copilot-instructions.md", ".github/copilot-instructions.md"},
		{"linked rules", "shared/rules/go.md", ".claude/rules/go.md"},
		{"beside a skill's file", "docs/style.md", "docs/style.md"},
		{"beside an agent", "prompts/notes.md", "prompts/notes.md"},
		{"above a skill", "tools/AGENTS.md", "tools/AGENTS.md"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t)
			real := path.Join("code/app", tt.real)
			f.write("code/app/docs/foo.md", oldText)
			f.write("code/app/prompts/reviewer.md", oldText)
			f.write(real, oldText)
			f.imported("code/app", real)
			f.projectLinks("code/app", linked)
			p := f.create(appID, f.change(path.Join("code/app", tt.named), newText))
			f.apply(p.ID)
			f.holds(real, newText)
			f.undo(p.ID)
			f.holds(real, oldText)

			// The links were followed: what they lead to is refused.
			f.imported("code/app", "code/app/docs/foo.md")
			_, err := f.store.Create(draft(appID, f.change("code/app/docs/foo.md", newText)), f.env())
			wantErr(t, err, ErrRefused)
		})
	}
}

// The user's rules can be changed in a repository that has its own skills and agents
// beside them.
func TestW1_ProjectLinks_AllowedUserRules(t *testing.T) {
	f := newFixture(t)
	const real = "dots/playbook/rules/go.md"
	f.write(real, oldText)
	f.write("dots/playbook/skills/foo/SKILL.md", oldText)
	f.link(f.path(real), ".claude/rules/go.md")
	f.projectLinks("dots", []projectLink{
		{".claude/skills/foo", "../../playbook/skills/foo"}, {".claude/rules/go.md", "../../playbook/rules/go.md"},
	})
	p := f.create("", f.change(".claude/rules/go.md", newText))
	f.apply(p.ID)
	f.holds(real, newText)
	f.undo(p.ID)
	f.holds(real, oldText)
}

// A link can be there before the file that it leads to, and spell it in another way.
func TestW1_ProjectLinks_ToWhatIsNotThere(t *testing.T) {
	for _, target := range []string{"../../AGENTS.md", "../../agents.md", "../.././/AGENTS.md", "../../docs/../AGENTS.md"} {
		t.Run("new "+target, func(t *testing.T) {
			f := newFixture(t)
			f.mkdir("code/app/docs")
			f.link(target, "code/app/.claude/agents/team/x.md")
			f.link("team/x.md", "code/app/.claude/agents/y.md")
			f.link(path.Join("..", target), "code/app/.claude/agents/team/z.md")
			_, err := f.store.Create(draft(appID, creation(PlaceRepoAgents, "")), f.env())
			wantErr(t, err, ErrRefused)
			f.holds("code/app/AGENTS.md", "")
		})
	}
	for _, target := range []string{"../../prompts/r.md", "../../prompts/R.md", "../../Prompts/r.md"} {
		t.Run("removed "+target, func(t *testing.T) {
			f := newFixture(t)
			const rel = "code/app/prompts/r.md"
			f.write(rel, oldText)
			f.imported("code/app", rel)
			p := f.create(appID, f.removal(rel))
			f.apply(p.ID)
			f.link(target, "code/app/.claude/agents/r.md")
			_, err := f.store.Undo(p.ID, f.env())
			wantErr(t, err, ErrRefused)
			f.holds(rel, "")
		})
	}
}

// A directory that a link passes through can be made by the write itself.
func TestW1_ProjectLinks_ThroughWhatIsNotThere(t *testing.T) {
	tests := []struct {
		name, rel, gone string
		links           []projectLink
	}{
		{"out of it and back", "prompts/r.md", "prompts", []projectLink{{".claude/agents/r.md", "../../prompts/../prompts/r.md"}}},
		{"two deep", "a/b/r.md", "a", []projectLink{{".claude/agents/r.md", "../../a/b/../../a/b/r.md"}}},
		{"then through a link", "prompts/r.md", "prompts",
			[]projectLink{{".claude/agents/r.md", "../../prompts/../alias/r.md"}, {"alias", "prompts"}}},
		{"a tool's directory", ".claude/CLAUDE.md", ".claude", []projectLink{{".agents/skills/x", "../../.claude/../.claude/CLAUDE.md"}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t)
			rel := path.Join("code/app", tt.rel)
			f.write(rel, oldText)
			if path.Base(rel) != claudeFileName {
				f.imported("code/app", rel)
			}
			p := f.create(appID, f.removal(rel))
			f.apply(p.ID)
			f.remove(path.Join("code/app", tt.gone))
			f.projectLinks("code/app", tt.links)
			_, err := f.store.Undo(p.ID, f.env())
			wantErr(t, err, ErrRefused)
			f.holds(rel, "")
		})
	}
	t.Run("a new rule", func(t *testing.T) {
		f := newFixture(t)
		f.mkdir("dots/claude")
		f.remove(".claude")
		f.link("dots/claude", ".claude")
		f.link("../../claude/rules/../rules/x.md", "dots/.claude/agents/x.md")
		_, err := f.store.Create(draft("", creation(PlaceClaudeRule, "x")), f.env())
		wantErr(t, err, ErrRefused)
		f.create("", creation(PlaceClaudeRule, "y"))
	})
}

// Some file systems take names for one that only their own tables can tell, so a
// missing name that is not ASCII is refused beside any link to a missing one.
func TestW1_ProjectLinks_ToAMissingNameThatIsNotASCII(t *testing.T) {
	tests := []struct {
		name, file, target string
		want               error
	}{
		{"Unicode forms", "prompts/\u00e9.md", "prompts/e\u0301.md", ErrRefused},
		{"only the link's", "prompts/strasse.md", "prompts/stra\u00dfe.md", ErrRefused},
		{"only the file's", "prompts/stra\u00dfe.md", "prompts/strasse.md", ErrRefused},
		{"a directory", "\u00e9/r.md", "e\u0301/r.md", ErrRefused},
		{"another directory", "prompts/\u00e9.md", "docs/e\u0301.md", nil},
		{"beside a directory that a link goes into", "\u00e9/r.md", "prompts/r/s.md", ErrRefused},
		{"both ASCII", "prompts/r.md", "prompts/s.md", nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t)
			rel := path.Join("code/app", tt.file)
			f.write(rel, oldText)
			f.mkdir("code/app/docs")
			f.imported("code/app", rel)
			p := f.create(appID, f.removal(rel))
			f.apply(p.ID)
			f.remove(path.Join("code/app", path.Dir(tt.file)))
			f.link("../../"+tt.target, "code/app/.claude/agents/r.md")
			_, err := f.store.Undo(p.ID, f.env())
			wantErr(t, err, tt.want)
		})
	}
	// The tools' own directories that are missing are no links.
	t.Run("no link", func(t *testing.T) {
		f := newFixture(t)
		f.write("code/app/\u00e9/r.md", oldText)
		f.imported("code/app", "code/app/\u00e9/r.md")
		p := f.create(appID, f.removal("code/app/\u00e9/r.md"))
		f.apply(p.ID)
		f.remove("code/app/\u00e9")
		f.undo(p.ID)
	})
	// What is there is told by the file system, whatever its name is.
	f := newFixture(t)
	f.write("code/app/prompts/\u00e9.md", oldText)
	f.imported("code/app", "code/app/prompts/\u00e9.md")
	f.link("../../prompts/gone.md", "code/app/.claude/agents/r.md")
	f.create(appID, f.change("code/app/prompts/\u00e9.md", newText))
}

// An editor that saves the file puts another one in its place.
func TestW1_ProjectLinks_SavedDuringTheCheck(t *testing.T) {
	f := newFixture(t)
	const rel = "code/app/prompts/r.md"
	f.write(rel, oldText)
	f.link("../../prompts/r.md", "code/app/.claude/agents/r.md")
	a := f.env().area()
	f.must(a.projectReach(f.path("code/app")).err)
	f.write("code/app/prompts/new", oldText)
	f.rename("code/app/prompts/new", rel)
	wantErr(t, a.protectedInProject(f.path("code/app"), f.path(rel)), ErrRefused)
}

// A draft is not deleted for what could not be looked at.
func TestW1_ProjectLinks_ADraftOutlivesAnUnfinishedWalk(t *testing.T) {
	waits := func(f *fixture, p Proposal) {
		f.t.Helper()
		list, err := f.store.List(f.env())
		f.must(err)
		d, err := f.store.Detail(p.ID, f.env())
		f.must(err)
		if len(list) != 1 || !strings.Contains(d.Problem, "cannot be told") {
			f.t.Errorf("list = %+v, problem = %q", list, d.Problem)
		}
	}
	t.Run("too many files", func(t *testing.T) {
		f := newFixture(t)
		f.write(agentsPath, oldText)
		p := f.create(appID, f.change(agentsPath, newText))
		hook(t, &maxLooks, 1)
		waits(f, p)
	})
	for _, dir := range []string{"code/app/.claude/skills/a", ".claude/skills"} {
		t.Run(dir, func(t *testing.T) {
			if os.Geteuid() == 0 {
				t.Skip("root lists every directory")
			}
			f := newFixture(t)
			f.write(agentsPath, oldText)
			f.mkdir(dir)
			p := f.create(appID, f.change(agentsPath, newText))
			f.must(os.Chmod(f.path(dir), 0))
			t.Cleanup(func() { _ = os.Chmod(f.path(dir), 0o755) })
			waits(f, p)
			f.must(os.Chmod(f.path(dir), 0o755))
			f.apply(p.ID)
		})
	}
}

// Where the directories cannot be looked through in full, nothing is written.
func TestW1_ProjectLinks_Unlisted(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root lists every directory")
	}
	for dir, want := range map[string]error{
		"code/app/.claude/skills": ErrRefused, "code/app/.claude/skills/a/b": ErrRefused, "code/app/.claude/rules": nil,
	} {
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

func TestW1_ProjectLinks_TooMany(t *testing.T) {
	hook(t, &maxLooks, 60)
	for files, want := range map[int]error{5: nil, 60: ErrRefused} {
		f := newFixture(t)
		f.write(agentsPath, oldText)
		for i := range files {
			f.write("code/app/.claude/skills/foo/"+strconv.Itoa(i), "x")
		}
		_, err := f.store.Create(draft(appID, f.change(agentsPath, newText)), f.env())
		wantErr(t, err, want)
		if want != nil && !strings.Contains(err.Error(), "lead to more than 60 files") {
			t.Errorf("err = %v", err)
		}
	}
}

// The user is told which file it is, and what leads to it.
func TestW1_ProjectLinks_TheReason(t *testing.T) {
	f := newFixture(t)
	f.write(agentsPath, oldText)
	f.link("../..", "code/app/.claude/skills/self")
	_, err := f.store.Create(draft(appID, f.change(agentsPath, newText)), f.env())
	const want = "~/code/app/AGENTS.md is also a skill, an agent, a command or the like of its repository, " +
		"by way of ~/code/app/.claude/skills/self. Change it in an editor instead"
	if !errors.Is(err, ErrRefused) || !strings.Contains(err.Error(), want) {
		t.Errorf("err = %v, want %q", err, want)
	}
}

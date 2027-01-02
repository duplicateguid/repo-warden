package proposal

import (
	"path"
	"path/filepath"
	"testing"

	"udit.ca/arcanum/internal/instructions"
)

const toolRepoID = "tool"

// trackedAt is the fixture's env with the repository at repo tracked as well. It
// lists the user's files as that does.
func (f *fixture) trackedAt(repo string) Env {
	env := f.env()
	env.Report = instructions.Build(f.t.Context(), instructions.Options{Home: f.home, Repos: []instructions.RepoInput{
		{ID: appID, Path: f.path("code/app")}, {ID: dotsID, Path: f.path("dots")},
		{ID: toolRepoID, Path: f.path(repo)},
	}})
	return env
}

// imported makes a CLAUDE.md in the directory dir import the file at rel, which
// lists it in the report.
func (f *fixture) imported(dir, rel string) {
	f.t.Helper()
	f.write(path.Join(dir, claudeFileName), "@"+f.path(rel)+"\n")
}

// listedAs checks that the report lists the file at rel as the repository's, so
// that only its place can refuse a change of it.
func (f *fixture) listedAs(env Env, repoID, rel string) {
	f.t.Helper()
	file, ok := env.Report.File(f.id(rel))
	if !ok || file.RepoID != repoID || !file.Readable() {
		f.t.Fatalf("%s is listed as %q (%v), want %q", rel, file.RepoID, ok, repoID)
	}
}

// refusedEverywhere checks that a change of the file at rel cannot be proposed,
// and that one proposed while it was allowed is neither applied nor taken back.
// allowed sets the files up so that it is, and forbid then makes it protected.
func refusedEverywhere(t *testing.T, f *fixture, repoID, rel string, env func() Env, forbid func()) {
	t.Helper()
	applied, err := f.store.Create(draft(repoID, f.change(rel, newText)), env())
	f.must(err)
	// One proposal waits for a file, and none once it is written, so the store is
	// given the second one as it would keep it.
	open := applied
	open.ID = newID()
	_, err = f.store.Apply(applied.ID, env())
	f.must(err)
	f.must(f.store.save(&open))

	forbid()
	_, err = f.store.Undo(applied.ID, env())
	wantErr(t, err, ErrRefused)
	f.holds(rel, newText)
	f.status(applied.ID, StatusApplied)

	f.write(rel, oldText)
	_, err = f.store.Create(draft(repoID, f.change(rel, newText)), env())
	wantErr(t, err, ErrRefused)
	wantErr(t, Writable(env(), repoID, f.id(rel)), ErrRefused)
	_, err = f.store.Apply(open.ID, env())
	wantErr(t, err, ErrRefused)
	f.status(open.ID, StatusOpen)
	f.holds(rel, oldText)
	f.noLeftovers()
}

// A repository whose root is inside a tool's directory: the file is an ordinary
// one of the repository until the directory is the tool's.
func TestW1_ARepositoryInsideAToolsDirectory(t *testing.T) {
	tests := []struct{ name, tool, repo, file string }{
		{"agents", ".claude", "agents", "reviewer.md"},
		{"commands", ".claude", "commands", "deploy.md"},
		{"a skill", ".claude", "skills/foo", "notes.md"},
		{"a skill's AGENTS.md", ".claude", "skills/foo", "AGENTS.md"},
		{"a project's memory", ".claude", "projects/p/memory", "topic.md"},
		{"hooks", ".claude", "hooks", "note.md"},
		{"a plugin marketplace", ".claude", "plugins/marketplaces/m", "guide.md"},
		{"Copilot's agents", ".copilot", "agents", "reviewer.md"},
		{"deeper in the repository", ".claude", "plugins", "marketplaces/m/guide.md"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t)
			repo := path.Join(tt.tool, tt.repo)
			rel := path.Join(repo, tt.file)
			f.mkdir(repo + "/.git")
			f.write(rel, oldText)
			f.imported(repo, rel)
			f.listedAs(f.trackedAt(repo), toolRepoID, rel)
			tool := instructions.ToolClaude
			if tt.tool == ".copilot" {
				tool = instructions.ToolCopilot
			}
			// Until forbid, the tool's directory is elsewhere.
			dirs := map[instructions.Tool]string{tool: f.path("outside")}
			refusedEverywhere(t, f, toolRepoID, rel, func() Env {
				env := f.trackedAt(repo)
				env.ToolDirs = dirs
				return env
			}, func() { dirs[tool] = f.path(tt.tool) })
		})
	}
}

// The user's own instruction files in a repository that is a tool's directory,
// or is inside one, can still be changed.
func TestW1_ARepositoryInsideAToolsDirectory_Instructions(t *testing.T) {
	tests := []struct{ name, repo, repoID, file string }{
		{"the tool's directory itself", ".claude", "", "CLAUDE.md"},
		{"its rules", ".claude/rules", toolRepoID, "go.md"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t)
			f.mkdir(tt.repo + "/.git")
			rel := path.Join(tt.repo, tt.file)
			f.write(rel, oldText)
			_, err := f.store.Create(draft(tt.repoID, f.change(rel, newText)), f.trackedAt(tt.repo))
			f.must(err)
		})
	}
}

// A file system that takes another spelling for the tool's directory, or for a
// link in it, finds the same files.
func TestW1_ProtectedDirectories_Spellings(t *testing.T) {
	tests := []struct {
		name, repoID, repo, file, link string
	}{
		{"the tool's directory", toolRepoID, ".ｃlaude/agents", ".ｃlaude/agents/reviewer.md", ""},
		{"a link in it", dotsID, "dots", "dots/cc/reviewer.md", ".claude/ａgents"},
		{"a link below it", dotsID, "dots", "dots/cc/reviewer.md", ".claude/ｓkills/foo"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t)
			if tt.repoID == toolRepoID {
				f.remove(".claude")
				f.mkdir(tt.repo + "/.git")
			}
			f.write(tt.file, oldText)
			if tt.link != "" {
				f.link(f.path("dots/cc"), tt.link)
			}
			f.imported(tt.repo, tt.file)
			env := f.env()
			if tt.repoID == toolRepoID {
				env = f.trackedAt(tt.repo)
			}
			f.listedAs(env, tt.repoID, tt.file)
			// To a file system that tells the spellings apart, they are other names.
			c := f.change(tt.file, newText)
			p, err := f.store.Create(draft(tt.repoID, c), env)
			f.must(err)

			lenient(t)
			_, err = f.store.Create(draft(tt.repoID, c), env)
			wantErr(t, err, ErrRefused)
			wantErr(t, Writable(env, tt.repoID, c.FileID), ErrRefused)
			_, err = f.store.Apply(p.ID, env)
			wantErr(t, err, ErrRefused)
			f.holds(tt.file, oldText)
		})
	}
}

// A protected directory of a tool's directory, or a part of one, that is a link
// into a repository.
func TestW1_ProtectedDirectoriesLinkedIntoARepository(t *testing.T) {
	tests := []struct {
		name, link, target, file string
	}{
		{"agents", ".claude/agents", "dots/cc", "reviewer.md"},
		{"below agents", ".claude/agents", "dots/cc", "group/reviewer.md"},
		{"commands", ".claude/commands", "dots/cc", "deploy.md"},
		{"hooks", ".claude/hooks", "dots/cc", "note.md"},
		{"skills", ".claude/skills", "dots/cc", "foo/notes.md"},
		{"one skill", ".claude/skills/foo", "dots/cc", "notes.md"},
		{"one agent", ".claude/agents/reviewer.md", "dots/cc/reviewer.md", ""},
		{"memory", ".claude/projects/p/memory", "dots/cc", "topic.md"},
		{"a project", ".claude/projects/p", "dots/cc", "notes.md"},
		{"all projects", ".claude/projects", "dots/cc", "p/notes.md"},
		{"plugins", ".claude/plugins", "dots/cc", "guide.md"},
		{"a marketplace", ".claude/plugins/marketplaces/m", "dots/cc", "guide.md"},
		{"Copilot's agents", ".copilot/agents", "dots/cc", "reviewer.md"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t)
			rel := path.Join(tt.target, tt.file)
			f.write(rel, oldText)
			f.imported("dots", rel)
			f.listedAs(f.env(), dotsID, rel)
			refusedEverywhere(t, f, dotsID, rel, f.env, func() { f.link(f.path(tt.target), tt.link) })
		})
	}
}

// A link can lead to the directory by another link, and to a directory that a
// new file would be made in.
func TestW1_ProtectedDirectoriesLinkedIntoARepository_NewAndChained(t *testing.T) {
	f := newFixture(t)
	f.mkdir("dots/cc")
	f.link(f.path("dots"), "outside/dots")
	f.link(filepath.Join("..", "..", "outside", "dots"), ".claude/skills/dots")
	_, err := f.store.Create(draft(dotsID, creation(PlaceRepoAgents, "")), f.env())
	wantErr(t, err, ErrRefused)
	f.holds("dots/AGENTS.md", "")
}

// The links that instruction files are allowed to go through keep working, also
// beside a protected directory that is linked into the same repository.
func TestW1_ProtectedDirectoriesLinkedIntoARepository_InstructionLinks(t *testing.T) {
	tests := []struct{ name, link, target, file string }{
		{"CLAUDE.md", ".claude/CLAUDE.md", "dots/CLAUDE.md", ""},
		{"the rules", ".claude/rules", "dots/rules", "go.md"},
		{"one rule", ".claude/rules/go.md", "dots/rules/go.md", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t)
			real := path.Join(tt.target, tt.file)
			f.write(real, oldText)
			f.mkdir("dots/cc")
			f.link(f.path("dots/cc"), ".claude/agents")
			f.link(f.path("dots/gone"), ".claude/skills/gone")
			f.link("loop", ".claude/hooks/loop")
			f.link(f.path(tt.target), tt.link)
			named := path.Join(tt.link, tt.file)
			p := f.create("", f.change(named, newText))
			f.apply(p.ID)
			f.holds(real, newText)
			f.undo(p.ID)
			f.holds(real, oldText)
		})
	}
}

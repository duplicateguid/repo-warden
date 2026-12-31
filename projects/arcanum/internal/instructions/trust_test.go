package instructions

import (
	"errors"
	"path/filepath"
	"slices"
	"testing"
)

// assertServed checks whether the file at rel is listed and its content served.
func (f fixture) assertServed(r Report, rel string, want bool) {
	f.t.Helper()
	_, _, err := f.file(r, rel).Read()
	if want && err != nil || !want && !errors.Is(err, ErrNotReadable) {
		f.t.Errorf("%s: Read error = %v, want served %v", rel, err, want)
	}
}

func TestImportsNeverWidenDownAChain(t *testing.T) {
	outside := newFixture(t)
	outside.write("notes.md", "private")
	notes := outside.path("notes.md")
	cases := []struct {
		name    string
		files   map[string]string
		repos   []string
		refused string
		served  []string
	}{
		{"the home as a repository, then another", map[string]string{
			"CLAUDE.md": "@code/evil/AGENTS.md", "code/evil/.git/HEAD": "ref",
			"code/evil/AGENTS.md": "@~/.ssh/id_rsa", ".ssh/id_rsa": "key",
		}, []string{"."}, ".ssh/id_rsa", []string{"code/evil/AGENTS.md"}},
		{"the other one is tracked and has no .git", map[string]string{
			"CLAUDE.md": "@code/evil/AGENTS.md", "code/evil/AGENTS.md": "@~/.ssh/id_rsa", ".ssh/id_rsa": "key",
		}, []string{".", "code/evil"}, ".ssh/id_rsa", nil},
		{"user imports a repository that reaches outside the home", map[string]string{
			".claude/CLAUDE.md": "@~/code/evil/AGENTS.md", "code/evil/.git/HEAD": "ref",
			"code/evil/AGENTS.md": "@" + notes,
		}, nil, notes, []string{"code/evil/AGENTS.md"}},
		{"a repository imports back through another", map[string]string{
			"code/app/CLAUDE.md": "@../evil/AGENTS.md", "code/evil/.git/HEAD": "ref",
			"code/evil/AGENTS.md": "@../app/.env", "code/app/.env": "key",
		}, []string{"code/app"}, "code/app/.env", []string{"code/evil/AGENTS.md"}},
		{"the same with the other repository tracked", map[string]string{
			"code/app/CLAUDE.md": "@../evil/AGENTS.md", "code/evil/.git/HEAD": "ref",
			"code/evil/AGENTS.md": "@../app/.env", "code/app/.env": "key",
		}, []string{"code/evil", "code/app"}, "code/app/.env", nil},
		{"four hops back into the first repository", map[string]string{
			"code/app/CLAUDE.md": "@../evil/x.md", "code/evil/.git/HEAD": "ref",
			"code/evil/x.md": "@y.md", "code/evil/y.md": "@../app/z.md",
			"code/app/z.md": "@.env", "code/app/.env": "key",
		}, []string{"code/app"}, "code/app/.env", []string{"code/evil/y.md", "code/app/z.md"}},
		{"user imports, two repositories deep", map[string]string{
			".claude/CLAUDE.md": "@~/code/evil/x.md", "code/evil/.git/HEAD": "ref",
			"code/evil/x.md": "@../app/z.md", "code/app/.git/HEAD": "ref",
			"code/app/z.md": "@.env", "code/app/.env": "key",
		}, []string{"code/app"}, "code/app/.env", []string{"code/app/z.md"}},
		{"a repository inside a tool's directory", map[string]string{
			".claude/CLAUDE.md": "@plugins/p/AGENTS.md", ".claude/plugins/p/.git/HEAD": "ref",
			".claude/plugins/p/AGENTS.md": "@" + notes,
		}, nil, notes, []string{".claude/plugins/p/AGENTS.md"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			for rel, content := range tc.files {
				f.write(rel, content)
			}
			r := f.discoverRepos(tc.repos...)
			for _, rel := range tc.served {
				f.assertServed(r, rel, true)
			}
			assertRefused(t, r, f, tc.refused)
		})
	}
}

// assertRefused checks the file at path, absolute or relative to the home.
func assertRefused(t *testing.T, r Report, f fixture, path string) {
	t.Helper()
	i := slices.IndexFunc(r.Files, func(file File) bool { return file.Path() == path || file.Path() == f.path(path) })
	if i < 0 {
		t.Fatalf("no file %s in report", path)
	}
	if _, _, err := r.Files[i].Read(); !errors.Is(err, ErrNotReadable) {
		t.Errorf("%s: Read error = %v", path, err)
	}
}

func TestALinkNarrowsToTheRepositoryItIsIn(t *testing.T) {
	outside := newFixture(t)
	outside.write("notes.md", "private")
	f := newFixture(t)
	f.write(".claude/CLAUDE.md", "@~/code/evil/linked.md")
	f.write("code/evil/.git/HEAD", "ref")
	f.write("shared.md", "@x.md")
	f.link(f.path("shared.md"), "code/evil/linked.md")
	f.link(outside.path("notes.md"), "code/evil/x.md")
	f.assertServed(f.discover(), "code/evil/x.md", false)
}

func TestARepositorysOwnImportsKeepItsRights(t *testing.T) {
	f := newFixture(t)
	f.write("code/evil/.git/HEAD", "ref")
	f.write("code/evil/AGENTS.md", "@../app/z.md")
	f.write("code/app/z.md", "@.env")
	f.write("code/app/.env", "key")
	f.write("code/app/CLAUDE.md", "@../evil/AGENTS.md @z.md")
	f.assertServed(f.discoverRepos("code/app"), "code/app/.env", true)
}

func TestNamedUserFilesAreTextWhateverTheyLinkTo(t *testing.T) {
	for _, rel := range []string{".claude/CLAUDE.md", ".copilot/copilot-instructions.md"} {
		t.Run(rel, func(t *testing.T) {
			f := newFixture(t)
			f.write("dotfiles/.git/HEAD", "ref")
			f.write("dotfiles/main##os.Linux", "@x.md")
			f.write("dotfiles/x.md", "x")
			f.link(f.path("dotfiles/main##os.Linux"), rel)
			f.write(filepath.ToSlash(filepath.Dir(rel))+"/x.md", "x")
			r := f.discover()
			f.assertServed(r, rel, true)
			if got := f.file(r, rel).Imports(); len(got) != 1 || !got[0].Exists {
				t.Errorf("imports = %+v", got)
			}
		})
	}
}

func TestOtherUserLinksAreJudgedByTheirTarget(t *testing.T) {
	f := newFixture(t)
	f.write(".ssh/id_rsa", "key")
	f.link(f.path(".ssh/id_rsa"), ".claude/rules/a.md")
	f.link(f.path(".ssh/id_rsa"), ".claude/b.md")
	f.write(".claude/CLAUDE.md", "@b.md")
	r := f.discover()
	f.assertServed(r, ".claude/rules/a.md", false)
	f.assertServed(r, ".claude/b.md", false)
}

func TestHolder(t *testing.T) {
	f := newFixture(t)
	for _, rel := range []string{".git/HEAD", "code/app/sub/.git/HEAD", ".claude/plugins/p/.git/HEAD"} {
		f.write(rel, "ref")
	}
	f.mkdir("data/in")
	f.mkdir(".copilot")
	f.mkdir(".claude")
	opts := Options{Home: f.home, Repos: []RepoInput{{ID: "d", Path: f.path("data")}}}
	c := newCollector(t.Context(), opts.withDefaults())
	c.scoped(f.home, "")
	cases := map[string]string{
		"code/app/a.md":             ".",
		"code/app/sub/a.md":         "code/app/sub",
		"data/in/a.md":              "data",
		".claude/a.md":              "",
		".claude/plugins/p/a/b.md":  ".claude/plugins/p",
		".copilot/instructions.txt": "",
	}
	for rel, want := range cases {
		if want != "" {
			want = f.path(want)
		}
		if got := c.holder(f.path(rel)); got != want {
			t.Errorf("holder(%s) = %q, want %q", rel, got, want)
		}
	}
}

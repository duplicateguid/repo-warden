package instructions

import (
	"os"
	"slices"
	"testing"
)

const (
	hostileGit = "code/evil/.git/HEAD"
	repoSecret = "code/app/.env"
	userMain   = ".claude/CLAUDE.md"
)

// TestALinkInAHostileRepositoryGetsItsRights reaches a link in one repository
// from the user's files and from a tracked repository, in each way there is.
func TestALinkInAHostileRepositoryGetsItsRights(t *testing.T) {
	outside := newFixture(t)
	outside.write("notes.md", "---\npaths: private\n---\n")
	reached := []struct {
		name  string
		files map[string]string
		links map[string]string // from a path to where it leads, both under the home
		path  string            // the file that must be refused
	}{
		{"user imports it", map[string]string{userMain: "@~/code/evil/x.md"}, nil, "code/evil/x.md"},
		{"user links a rule to it", nil, map[string]string{".claude/rules/a.md": "code/evil/x.md"}, ".claude/rules/a.md"},
		{"user links a directory of rules to its", nil, map[string]string{".claude/rules/evil": "code/evil"}, ".claude/rules/evil/x.md"},
		{"user links the main file to it", nil, map[string]string{userMain: "code/evil/x.md"}, userMain},
		{"a tracked repository imports it", map[string]string{"code/app/CLAUDE.md": "@../evil/x.md"}, nil, "code/evil/x.md"},
		{"a tracked repository links to it", nil, map[string]string{"code/app/CLAUDE.md": "code/evil/x.md"}, "code/app/CLAUDE.md"},
		{"a tracked repository links a rule to it", nil, map[string]string{"code/app/.claude/rules/a.md": "code/evil/x.md"}, "code/app/.claude/rules/a.md"},
	}
	targets := map[string]func(f fixture) string{
		"a repository's .env":   func(f fixture) string { return f.path(repoSecret) },
		"text outside the home": func(fixture) string { return outside.path("notes.md") },
		"text by a second link": func(f fixture) string {
			f.link(outside.path("notes.md"), "code/evil/y.md")
			return f.path("code/evil/y.md")
		},
		"text by a linked folder": func(f fixture) string { f.link(outside.home, "code/evil/dir"); return f.path("code/evil/dir/notes.md") },
	}
	for _, tc := range reached {
		for name, target := range targets {
			t.Run(tc.name+", leading to "+name, func(t *testing.T) {
				f := newFixture(t)
				f.write(hostileGit, "ref")
				f.write(repoSecret, "key")
				f.link(target(f), "code/evil/x.md")
				for rel, content := range tc.files {
					f.write(rel, content)
				}
				for rel, to := range tc.links {
					f.link(f.path(to), rel)
				}
				r := f.discover()
				f.assertServed(r, tc.path, false)
				if got := f.file(r, tc.path).Patterns; len(got) != 0 {
					t.Errorf("patterns = %v, read from a refused file", got)
				}
			})
		}
	}
}

func TestAFolderLinkedByAHostileRepositoryIsRefused(t *testing.T) {
	outside := newFixture(t)
	outside.write("notes.md", "private")
	f := newFixture(t)
	f.write(hostileGit, "ref")
	f.link(outside.home, "code/evil/docs")
	f.write(userMain, "@~/code/evil/docs/notes.md")
	f.assertServed(f.discover(), "code/evil/docs/notes.md", false)
}

// TestImportsOfALinkedFileGetTheRightsOfEveryLink has the user link to a link of
// another repository, which so chooses the file whose imports are followed.
func TestImportsOfALinkedFileGetTheRightsOfEveryLink(t *testing.T) {
	outside := newFixture(t)
	outside.write("notes.md", "private")
	f := newFixture(t)
	f.write(hostileGit, "ref")
	f.write("shared.md", "@"+outside.path("notes.md"))
	f.link(f.path("shared.md"), "code/evil/x.md")
	f.link(f.path("code/evil/x.md"), ".claude/rules/a.md")
	r := f.discover()
	f.assertServed(r, ".claude/rules/a.md", true)
	assertRefused(t, r, f, outside.path("notes.md"))
}

func TestLinksThatStayServed(t *testing.T) {
	for _, rel := range []string{userMain, ".copilot/copilot-instructions.md"} {
		t.Run(rel+" through a link inside a checkout", func(t *testing.T) {
			f := newFixture(t)
			f.write("dotfiles/.git/HEAD", "ref")
			f.write("dotfiles/main##os.Linux", "x")
			f.link("main##os.Linux", "dotfiles/main.md")
			f.link(f.path("dotfiles/main.md"), rel)
			f.assertServed(f.discover(), rel, true)
		})
	}
	t.Run("the tools' directory is in a checkout", func(t *testing.T) {
		f := newFixture(t)
		f.write("dotfiles/.git/HEAD", "ref")
		f.write("dotfiles/claude/main##os.Linux", "x")
		f.link("main##os.Linux", "dotfiles/claude/CLAUDE.md")
		f.link(f.path("dotfiles/claude"), ".claude")
		f.assertServed(f.discover(), userMain, true)
	})
	t.Run("a repository links to text in another", func(t *testing.T) {
		f := newFixture(t)
		f.write(hostileGit, "ref")
		f.write("shared.md", "x")
		f.link(f.path("shared.md"), "code/evil/x.md")
		f.link("../evil/x.md", "code/app/CLAUDE.md")
		f.assertServed(f.discover(), "code/app/CLAUDE.md", true)
	})
	t.Run("the way to a tracked repository is a link in another", func(t *testing.T) {
		disk := newFixture(t)
		disk.write("app/CLAUDE.md", "x")
		f := newFixture(t)
		f.write(".git/HEAD", "ref")
		f.link(disk.home, "disk")
		f.write(userMain, "@~/disk/app/CLAUDE.md")
		f.assertServed(f.discoverRepos("disk/app"), "disk/app/CLAUDE.md", true)
	})
}

func TestLinksOnTheWay(t *testing.T) {
	f := newFixture(t)
	f.write("real/sub/a.md", "x")
	f.link("real/sub", "dir")
	f.link("../dir/../sub/a.md", "real/up.md")
	f.link("loop.md", "loop.md")
	cases := map[string][]string{
		"real/sub/a.md":  nil,
		"dir/a.md":       {"dir"},
		"real/up.md":     {"real/up.md", "dir"},
		"dir/missing.md": {"dir"},
	}
	for rel, want := range cases {
		var paths []string
		for _, link := range want {
			paths = append(paths, f.path(link))
		}
		if got := linksOnTheWay(f.path(rel)); !slices.Equal(got, paths) {
			t.Errorf("linksOnTheWay(%s) = %v, want %v", rel, got, paths)
		}
	}
	if got := linksOnTheWay(f.path("loop.md")); len(got) != maxLinks {
		t.Errorf("a loop gives %d links, want the limit of %d", len(got), maxLinks)
	}
	if _, err := os.Stat(f.path("real/up.md")); err != nil {
		t.Errorf("the system does not follow the same links: %v", err)
	}
}

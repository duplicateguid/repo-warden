package instructions

import (
	"fmt"
	"strings"
	"testing"
)

const privateKey = ".ssh/id_rsa"

// TestANamedUserFileStaysInTheRepositoryOfItsLink has a main user file linked,
// by the repository that holds it, to a file that is not text.
func TestANamedUserFileStaysInTheRepositoryOfItsLink(t *testing.T) {
	main := []struct{ dir, name string }{
		{claudeDirName, claudeFileName},
		{copilotDirName, copilotFileName},
	}
	layouts := []struct {
		name string
		// lay makes the link for the tool directory and returns the tracked repositories.
		lay func(f fixture, dir, name string) []string
	}{
		{"the directory is in a checkout", func(f fixture, dir, name string) []string {
			f.write("dotfiles/.git/HEAD", "ref")
			f.link("../../.ssh/id_rsa", "dotfiles/tool/"+name)
			f.link(f.path("dotfiles/tool"), dir)
			return nil
		}},
		{"the directory is in a tracked repository", func(f fixture, dir, name string) []string {
			f.link("../../.ssh/id_rsa", "dotfiles/tool/"+name)
			f.link(f.path("dotfiles/tool"), dir)
			return []string{"dotfiles"}
		}},
		{"the directory is a checkout", func(f fixture, dir, name string) []string {
			f.write(dir+"/.git/HEAD", "ref")
			f.link("../"+privateKey, dir+"/"+name)
			return nil
		}},
	}
	for _, m := range main {
		for _, tc := range layouts {
			t.Run(m.name+", "+tc.name, func(t *testing.T) {
				f := newFixture(t)
				f.write(privateKey, "key")
				repos := tc.lay(f, m.dir, m.name)
				f.assertServed(f.discoverRepos(repos...), m.dir+"/"+m.name, false)
			})
		}
	}
}

// TestARulesWalkFollowsTheLinkRule has a repository's link lead a rules walk out
// of what that repository reaches, so nothing there may be listed.
func TestARulesWalkFollowsTheLinkRule(t *testing.T) {
	outside := newFixture(t)
	outside.write("private/notes.md", "private")
	cases := []struct{ name, rules, target string }{
		{"user links to its link", ".claude/rules/evil", "code/evil/dir"},
		{"user links to its directory", ".claude/rules/evil", "code/evil"},
		{"a repository links to its link", "code/app/.claude/rules/evil", "code/evil/dir"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			f.write(hostileGit, "ref")
			f.link(outside.path("private"), "code/evil/dir")
			f.link(f.path(tc.target), tc.rules)
			for _, file := range f.discover().Files {
				if strings.HasSuffix(file.Path(), "notes.md") {
					t.Errorf("listed %s", file.Path())
				}
			}
		})
	}
}

// TestAPathWithTooManyPartsIsRefused chains links with long targets, which the
// system follows but which cost too much to judge.
func TestAPathWithTooManyPartsIsRefused(t *testing.T) {
	f := newFixture(t)
	f.mkdir("code/app/a")
	f.write("code/app/end.md", "x")
	long := strings.Repeat("a/../", 800)
	next := "end.md"
	for i := range 3 {
		name := fmt.Sprintf("%d.md", i)
		f.link(long+next, "code/app/"+name)
		next = name
	}
	f.link(next, "code/app/CLAUDE.md")
	f.assertServed(f.discover(), "code/app/CLAUDE.md", false)
}

func TestALinkInAGitDirectoryIsRefused(t *testing.T) {
	f := newFixture(t)
	f.write("shared.md", "x")
	f.link(f.path("shared.md"), "code/evil/.git/x.md")
	f.link(f.path("code/evil/.git/x.md"), ".claude/rules/a.md")
	f.assertServed(f.discover(), ".claude/rules/a.md", false)
}

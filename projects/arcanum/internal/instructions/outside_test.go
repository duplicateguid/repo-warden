package instructions

import (
	"strings"
	"testing"
)

// These tests are for what the report shows of places that a repository, or the
// user, leads to and that are not its own.

// TestNothingInAGitDirectoryIsListed: a rules directory that leads into a .git
// directory, or through one, lists no name found there. The names in one are
// those of branches, among others.
func TestNothingInAGitDirectoryIsListed(t *testing.T) {
	const names = "code/victim/.git/refs/heads"
	cases := map[string]func(f fixture){
		"a repository's rules are a link to one": func(f fixture) {
			f.link(f.path(names), "code/app/.claude/rules")
		},
		"a link among the rules leads into one": func(f fixture) {
			f.link(f.path("code/victim/.git"), "code/app/.claude/rules/x")
		},
		"a link in one leads out again": func(f fixture) {
			f.write("shared/secret.md", "s")
			f.link(f.path("shared"), "code/victim/.git/out")
			f.link(f.path("code/victim/.git/out"), "code/app/.claude/rules/x")
		},
		"the instructions of Copilot": func(f fixture) {
			f.write(names+"/secret.instructions.md", "s")
			f.link(f.path(names), "code/app/.github/instructions")
		},
		"a checkout among the rules": func(f fixture) {
			f.write("code/app/.claude/rules/shared/.git/secret.md", "s")
		},
		"the user's rules": func(f fixture) {
			f.link(f.path("code/victim/.git"), ".claude/rules/x")
		},
		"the user's rules are a checkout": func(f fixture) {
			f.write(".claude/rules/.git/refs/heads/secret.md", "s")
		},
	}
	for name, build := range cases {
		f := newFixture(t)
		f.write(names+"/secret.md", "s")
		build(f)
		report := f.discover()
		for _, file := range report.Files {
			if strings.Contains(file.Path(), "secret") {
				t.Errorf("%s: listed %s", name, file.Path())
			}
		}
		if report.Repos[0].Partial || report.UserPartial {
			t.Errorf("%s: partial, which tells that something is there", name)
		}
	}
}

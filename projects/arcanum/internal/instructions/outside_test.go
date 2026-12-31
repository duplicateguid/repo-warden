package instructions

import (
	"fmt"
	"os"
	"slices"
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

// TestALinkThatLeavesAndReturnsGivesOneAnswer: a link of a repository that goes
// out of it and comes back arrives only if what it goes through outside is there.
// The report is the same whether it does or not.
func TestALinkThatLeavesAndReturnsGivesOneAnswer(t *testing.T) {
	cases := map[string]func(f fixture){
		"through a directory outside": func(f fixture) {
			f.link("../../probe/../code/app/src", "code/app/back")
		},
		"through a link outside": func(f fixture) {
			f.link("../../probe/link", "code/app/back")
		},
		"by an absolute path": func(f fixture) {
			f.link(f.path("probe")+"/../code/app/src", "code/app/back")
		},
		"by way of another link inside": func(f fixture) {
			f.link("../../probe", "code/app/.x/out")
			f.link(".x/out/../code/app/src", "code/app/back")
		},
		"to a file": func(f fixture) {
			f.link("../../probe/../code/app/src/a.zz", "code/app/back")
		},
		"through a directory with names too long for a path": func(f fixture) {
			f.link("../../probe/"+strings.Repeat("n", maxPathBytes), "code/app/back")
		},
	}
	for name, build := range cases {
		var seen []string
		for _, exists := range []bool{false, true} {
			f := newFixture(t)
			f.write("code/app/src/a.zz", "")
			f.write(appRule, rulePaths("back/*.zz, gone/*.zz, back"))
			if exists {
				f.mkdir("probe")
				f.link("../code/app/src", "probe/link")
			}
			build(f)
			report := f.build()
			seen = append(seen, fmt.Sprintf("partial %v, findings %q", report.Repos[0].Partial, findingTexts(report, KindBroken)))
			if s := testScope(scopeBudget, f.repo); len(listed(t.Context(), s.tree)) != 2 || !s.tree.partial {
				t.Errorf("%s, there %v: partial %v, %d directories", name, exists, s.tree.partial, len(s.tree.dirs))
			}
		}
		if seen[0] != seen[1] {
			t.Errorf("%s: %s with nothing there, and %s with something", name, seen[0], seen[1])
		}
	}
}

// TestALinkThatStaysIsFollowed: links that keep to the repository all the way are
// listed through, up and down, and one that goes round in a circle ends.
func TestALinkThatStaysIsFollowed(t *testing.T) {
	f := newFixture(t)
	f.write("code/app/src/deep/a.zz", "")
	f.link("deep/../deep", "code/app/src/again")
	f.link("../src/again/", "code/app/docs/up")
	f.link(".", "code/app/self")
	s := testScope(scopeBudget, f.repo)
	got := listed(t.Context(), s.tree)
	want := []string{"docs/up/a.zz", "src/again/a.zz", "src/deep/a.zz"}
	if s.tree.partial || s.use.treeCut || !slices.Equal(got, want) {
		t.Errorf("partial %v, cut %v, files %q", s.tree.partial, s.use.treeCut, got)
	}
	if !matchesNothing(t.Context(), s.tree, "", "**/*.yy") {
		t.Error("a circle of links keeps a glob from being told to match nothing")
	}
	f.link("..", "code/app/above")
	if at := s.tree.links.entry(f.repo, "above"); at.resolved != "" {
		t.Errorf("a link that ends above the repository leads to %q", at.resolved)
	}
}

func TestStrays(t *testing.T) {
	cases := []struct {
		root, path string
		want       bool
	}{
		{"", "/a", false},
		{"/", "/a", false},
		{"/a/b", "/a/b", false},
		{"/a/b", "/a/b/c", false},
		{"/a/b", "/a/bc", true},
		{"/a/b", "/a", true},
		{"/a/b", "/", true},
		{"/a/b", "", true},
	}
	for _, tc := range cases {
		w := walker{root: tc.root}
		if got := w.strays(tc.path); got != tc.want {
			t.Errorf("%q from %q: %v", tc.path, tc.root, got)
		}
	}
}

// TestALinkPastTheDepthOfRulesGivesOneAnswer: a link at the last level of a rules
// walk is not followed to see whether it is a directory, which would tell what it
// leads to.
func TestALinkPastTheDepthOfRulesGivesOneAnswer(t *testing.T) {
	for _, target := range []string{"nothing", "file", "dir"} {
		f := newFixture(t)
		f.write("secret/file", "x")
		f.mkdir("secret/dir")
		f.link(f.path("secret/"+target), "code/app/.claude/rules/"+strings.Repeat("d/", maxRuleDepth)+"l")
		if repo := f.discover().Repos[0]; !repo.Partial || len(repo.FileIDs) != 0 {
			t.Errorf("%s: partial %v, %d files", target, repo.Partial, len(repo.FileIDs))
		}
	}
}

// TestADirectoryThatCannotBeRead: it is no limit, and leaves the repository not
// partial, but no glob is said to match nothing. Among the rules it may hold one,
// and then the repository is partial.
func TestADirectoryThatCannotBeRead(t *testing.T) {
	for rel, partial := range map[string]bool{"code/app/closed": false, "code/app/.claude/rules/closed": true} {
		f := newFixture(t)
		f.write(appRule, rulePaths("**/*.zz"))
		f.mkdir(rel)
		if err := os.Chmod(f.path(rel), 0); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(f.path(rel), 0o700) })
		if _, err := os.ReadDir(f.path(rel)); err == nil {
			t.Skip("this user reads every directory")
		}
		report := f.build()
		if got := findingTexts(report, KindBroken); len(got) != 0 || report.Repos[0].Partial != partial {
			t.Errorf("%s: partial %v, findings %q", rel, report.Repos[0].Partial, got)
		}
	}
}

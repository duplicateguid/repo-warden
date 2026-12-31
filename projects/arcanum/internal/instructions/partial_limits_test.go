package instructions

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
)

const (
	appRule      = "code/app/.claude/rules/r.md"
	appCopilot   = "code/app/.github/instructions/r.instructions.md"
	userRule     = ".claude/rules/r.md"
	userCopilot  = ".copilot/instructions/r.instructions.md"
	pathsList    = "paths:\n"
	applyToList  = "applyTo:\n"
	matchingGlob = "*.go"
	matchedFile  = "code/app/main.go"
)

// front is a file whose frontmatter is the block.
func front(block string) string { return "---\n" + block + "\n---\nbody\n" }

// globList is a YAML list of n globs, each of which matches matchedFile.
func globList(n int) string { return strings.Repeat("  - \""+matchingGlob+"\"\n", n) }

// blockOf is frontmatter of n bytes, as parseFrontmatter counts them: with the
// line end before it.
func blockOf(n int) string {
	head := pathsList + globList(1) + "# "
	return head + strings.Repeat("c", n-1-len(head))
}

// build is Build with the fixture's repository and an empty one after it.
func (f fixture) build() Report {
	f.write("code/other/CLAUDE.md", "x")
	return Build(context.Background(), Options{
		Home:  f.home,
		Repos: []RepoInput{{ID: "app", Path: f.repo}, {ID: "other", Path: f.path("code/other")}},
		Now:   func() time.Time { return testNow },
	})
}

// manyEntries makes a repository with some 150 entries fewer than are listed
// for globs, and then links to a directory of 400 files, which make many entries
// of few files, and files that are listed after everything else.
func manyEntries(f fixture, links, last int) {
	const files = 400
	f.write(appRule, rulePaths("**/*.zz"))
	for i := range files {
		f.write(fmt.Sprintf("code/app/y/%d", i), "")
	}
	for i := range maxTreeEntries/files - 2 + links {
		f.link("y", fmt.Sprintf("code/app/l%d", i))
	}
	for i := range last {
		f.write(fmt.Sprintf("code/app/z%d", i), "")
	}
}

// TestEveryLimitIsMarkedPartial: what these limits leave out is not left out in
// silence; for those that are, see TestLimitsThatAreNotMarked. Each row is built at its limit, which is not partial, and one past
// it, which marks its own scope and no other.
func TestEveryLimitIsMarkedPartial(t *testing.T) {
	rule := func(path string, text func(past int) string) func(fixture, int) {
		return func(f fixture, past int) { f.write(path, front(text(past))) }
	}
	list := func(field string) func(int) string {
		return func(past int) string { return field + globList(maxPatterns+past) }
	}
	long := func(field string) func(int) string {
		return func(past int) string { return field + "  - \"" + strings.Repeat("a", maxGlobBytes+past) + "\"\n" }
	}
	size := func(past int) string { return blockOf(maxFrontmatterBytes + past) }
	cases := []struct {
		name  string
		user  bool
		build func(f fixture, past int)
	}{
		{"patterns of a rule", false, rule(appRule, list(pathsList))},
		{"patterns in one text", false, rule(appRule, func(past int) string {
			return "paths: \"" + strings.Repeat(matchingGlob+",", maxPatterns+past) + "\""
		})},
		{"patterns over several texts", false, rule(appRule, func(past int) string {
			return pathsList + "  - \"" + strings.Repeat(matchingGlob+",", maxPatterns) + "\"\n" + globList(past)
		})},
		{"patterns of a Copilot file", false, rule(appCopilot, list(applyToList))},
		{"length of a pattern", false, rule(appRule, long(pathsList))},
		{"length of a Copilot pattern", false, rule(appCopilot, long(applyToList))},
		{"size of frontmatter", false, rule(appRule, size)},
		{"size of a Copilot file's frontmatter", false, rule(appCopilot, size)},
		{"patterns of a user rule", true, rule(userRule, list(pathsList))},
		{"length of a user pattern", true, rule(userRule, long(pathsList))},
		{"size of a user rule's frontmatter", true, rule(userRule, size)},
		{"patterns of a user's Copilot file", true, rule(userCopilot, list(applyToList))},
		{"length of a user's Copilot pattern", true, rule(userCopilot, long(applyToList))},
		{"size of a user's Copilot frontmatter", true, rule(userCopilot, size)},
		{"entries listed for globs, in the last directory", false, func(f fixture, past int) { manyEntries(f, past, 0) }},
		{"entries listed for globs, after a directory", false, func(f fixture, past int) { manyEntries(f, 0, past*200) }},
		{"depth listed for globs", false, func(f fixture, past int) {
			f.write(appRule, rulePaths("**/*.zz"))
			f.mkdir("code/app/" + strings.Repeat("d/", maxTreeDepth-1+past))
		}},
		{"path listed for globs", false, func(f fixture, past int) {
			// Links make a long way of directories whose own paths are short.
			const name = 200
			f.write(appRule, rulePaths("**/*.zz"))
			for i := range maxPathBytes/(name+1) + past {
				f.mkdir(fmt.Sprintf("code/app/.x/%d", i+1))
				f.link(fmt.Sprintf("../%d", i+1), fmt.Sprintf("code/app/.x/%d/%s", i, strings.Repeat("n", name)))
			}
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			for past, partial := range []bool{false, true} {
				f := newFixture(t)
				f.write(matchedFile, "")
				tc.build(f, past)
				report := f.build()
				if got := report.Repos[0].Partial; got != (partial && !tc.user) {
					t.Errorf("%d past the limit: repository partial %v", past, got)
				}
				if report.UserPartial != (partial && tc.user) {
					t.Errorf("%d past the limit: user partial %v", past, report.UserPartial)
				}
				if report.Repos[1].Partial {
					t.Errorf("%d past the limit: the other repository is partial", past)
				}
			}
		})
	}
}

// TestALinkOutOfTheRepositoryIsNotMarked: no glob is reported where a link
// leads out of the repository, and the repository is not partial for it: the
// report is the same whatever is at the link's end.
func TestALinkOutOfTheRepositoryIsNotMarked(t *testing.T) {
	deep := strings.Repeat("d/", maxTreeDepth+1)
	cases := map[string]func(f fixture){
		"nothing":     func(fixture) {},
		"a file":      func(f fixture) { f.write("elsewhere", "x") },
		"a directory": func(f fixture) { f.mkdir("elsewhere") },
		"a deep tree": func(f fixture) { f.mkdir("elsewhere/" + deep) },
	}
	for name, build := range cases {
		f := newFixture(t)
		f.write(appRule, rulePaths("**/*.zz"))
		f.link(f.path("elsewhere"), "code/app/linked")
		build(f)
		report := f.build()
		if report.Repos[0].Partial || len(report.Findings) != 0 {
			t.Errorf("%s: partial %v, findings %v", name, report.Repos[0].Partial, report.Findings)
		}
	}
}

// TestFrontmatterThatIsNotServedMarksNothing: a rule that leads to a file whose
// content is not served does not tell that its frontmatter is over a limit.
func TestFrontmatterThatIsNotServedMarksNothing(t *testing.T) {
	outside := newFixture(t)
	outside.write("big.md", front(pathsList+globList(maxPatterns+1)))
	f := newFixture(t)
	f.write(matchedFile, "")
	f.link(outside.path("big.md"), appRule)
	if report := f.build(); report.Repos[0].Partial {
		t.Error("partial for a file that is not served")
	}
}

func TestFrontmatterSaysWhatALimitLeftOut(t *testing.T) {
	long := strings.Repeat("a", maxGlobBytes+1)
	empty := strings.Repeat("  - \"\"\n", maxPatterns)
	cases := []struct {
		name, block     string
		unread, limited bool
		kept            int
	}{
		{"at the limit", pathsList + globList(maxPatterns), false, false, maxPatterns},
		{"one too many", pathsList + globList(maxPatterns+1), true, true, maxPatterns},
		{"a glob after empty ones", pathsList + empty + globList(1), true, true, 0},
		{"a long glob and too many", pathsList + "  - \"" + long + "\"\n" + globList(1), true, true, 1},
		// A rule loads always whatever its applyTo is, which Claude does not read.
		{"applyTo", applyToList + globList(maxPatterns+1), false, true, maxPatterns},
		{"a long applyTo", applyToList + "  - \"" + long + "\"\n", false, true, 0},
		{"merged mapping", "base: &b {paths: \"*.go\"}\n<<: *b", true, false, 0},
		{"named twice", pathsList + globList(maxPatterns+1) + pathsList + globList(1), false, false, 0},
	}
	for _, tc := range cases {
		fm := parseFrontmatter(newMeter(scopeBudget), []byte(front(tc.block)))
		kept := slices.Concat(fm.Paths, fm.ApplyTo)
		if fm.unread != tc.unread || fm.limited != tc.limited || len(kept) != tc.kept {
			t.Errorf("%s: unread %v, limited %v, %d globs", tc.name, fm.unread, fm.limited, len(kept))
		}
	}
}

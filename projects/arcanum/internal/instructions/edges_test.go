package instructions

import (
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
)

// These tests are for what happens right at a limit and right after a budget or
// the time ran out, and for files that change while a report is made.

// TestALinkThatIsKnownCountsAgain: a link met before counts towards the limit of
// links each time a path goes through it, as the system counts it.
func TestALinkThatIsKnownCountsAgain(t *testing.T) {
	f := newFixture(t)
	f.link(".", "code/app/l")
	for links, want := range map[int]string{maxLinks: f.repo, maxLinks + 1: ""} {
		if got := newWalker(nil).walk(f.repo + strings.Repeat("/l", links)).resolved; got != want {
			t.Errorf("%d links lead to %q, want %q", links, got, want)
		}
	}
}

// TestTheWayToARepositoryAddsNoRule: the user chose the path a repository is
// tracked at, so that another one holding a link on it does not narrow it.
func TestTheWayToARepositoryAddsNoRule(t *testing.T) {
	f := newFixture(t)
	f.write("code/outer/.git/HEAD", "ref")
	f.write("data/app/CLAUDE.md", "@own.env\n")
	f.write("data/app/own.env", "x")
	f.link(f.path("data/app"), "code/outer/app")
	f.assertServed(f.discoverRepos("code/outer/app"), "code/outer/app/own.env", true)
}

// TestAMainUserFileIsNamedOnlyByTheUser: what a main user file is linked to is
// taken for text when it is listed as itself, not when a repository imports it.
func TestAMainUserFileIsNamedOnlyByTheUser(t *testing.T) {
	f := newFixture(t)
	f.write("dotfiles/.git/HEAD", "ref")
	f.write("dotfiles/main##os.Linux", "x")
	f.link(f.path("dotfiles/main##os.Linux"), ".claude/CLAUDE.md")
	c := f.collector(t.Context())
	s := c.scoped(f.path(".claude"), "")
	path := f.path(".claude/CLAUDE.md")
	if !c.mayServe(s.trust(), path, c.w.walk(path)) {
		t.Error("refused as itself")
	}
	if c.mayServe(trust{user: true, roots: []string{f.path("dotfiles")}}, path, c.w.walk(path)) {
		t.Error("served by way of a repository")
	}
}

// TestNothingIsServedOrAddedOutOfBudget: what was looked up then may be wrong, so
// that no file is served for it and nothing more is said of one listed before.
func TestNothingIsServedOrAddedOutOfBudget(t *testing.T) {
	f := newFixture(t)
	f.write("a.md", "a")
	c := f.collector(t.Context())
	s := c.scoped(f.path(".claude"), "")
	path := f.path("a.md")
	v, readable := c.add(s, path, always(ToolClaude), s.trust())
	at := c.w.walk(path)
	if !readable || !c.mayServe(s.trust(), path, at) {
		t.Fatal("refused with budget")
	}
	c.m.out = true
	if c.mayServe(s.trust(), path, at) {
		t.Error("served without budget")
	}
	if again, readable := c.add(s, path, always(ToolCopilot), s.trust()); again != nil || readable || !slices.Equal(v.tools, []Tool{ToolClaude}) {
		t.Errorf("added without budget: %+v, tools %v", again, v.tools)
	}
}

// TestAListOfImportsIsWholeOrNotKept: wherever the budget ends, a file has all of
// its imports in the scope's view of it, or none.
func TestAListOfImportsIsWholeOrNotKept(t *testing.T) {
	f := manyImports(t, 20)
	c := f.collector(t.Context())
	importsWith := func(budget int) ([]Import, int) {
		s := c.scoped(f.repo, "app")
		c.m.limit = budget
		v := &view{file: &File{path: f.path("code/app/CLAUDE.md"), resolved: f.path("code/app/CLAUDE.md")}}
		c.importsOf(s, v)
		return v.imports, c.m.spent
	}
	whole, spent := importsWith(scopeBudget)
	if len(whole) != 20 {
		t.Fatalf("%d imports", len(whole))
	}
	for _, budget := range budgets(spent) {
		if got, _ := importsWith(budget); got != nil {
			t.Errorf("budget %d of %d: %d imports kept", budget, spent, len(got))
		}
	}
}

// TestAChainOfImportsPastTheLimitOnRepositoriesIsPartial: the repository that
// holds a file adds its rule to those of the links that led there. Past the limit
// the file's imports are not followed, and the importer is partial.
func TestAChainOfImportsPastTheLimitOnRepositoriesIsPartial(t *testing.T) {
	// The repository itself and the one that holds the file are two of them.
	for hops, past := range map[int]bool{maxTrustRoots - 2: false, maxTrustRoots - 1: true} {
		f := newFixture(t)
		f.write("code/app/.git/HEAD", "ref")
		f.write("code/last/.git/HEAD", "ref")
		f.write("code/last/end.md", "@z.md\n")
		f.write("code/last/z.md", "z")
		f.link(f.chainOfRepos(hops, "l.md", f.path("code/last/end.md")), "code/app/CLAUDE.md")
		f.write("code/app/z.md", "z")
		report := f.discover()
		followed := len(f.file(report, "code/app/CLAUDE.md").imports) != 0 && len(report.Files) == 2
		if report.Repos[0].Partial != past || followed == past {
			t.Errorf("%d links: partial %v, import followed %v", hops, report.Repos[0].Partial, followed)
		}
	}
}

// TestAFileThatLeadsElsewhereSinceItWasListedIsNotRead: the record of a file says
// where it led when it was first listed. A scope that comes to it later, and finds
// it leading elsewhere, does not get to read it.
func TestAFileThatLeadsElsewhereSinceItWasListedIsNotRead(t *testing.T) {
	f := newFixture(t)
	f.write("a.md", "a")
	f.write("b.md", "b")
	f.link("a.md", "l.md")
	c := f.collector(t.Context())
	path := f.path("l.md")
	s := c.scoped(f.path(".claude"), "")
	if _, readable := c.add(s, path, always(ToolClaude), s.trust()); !readable {
		t.Fatal("refused at first")
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	f.link("b.md", "l.md")
	s = c.scoped(f.path(".copilot"), "")
	if _, readable := c.add(s, path, always(ToolCopilot), s.trust()); readable {
		t.Error("readable, though it leads to another file")
	}
}

// TestAFileReplacedWhileItIsOpenedIsNotRead replaces the file after it was opened,
// when the link to it is followed again to check it.
func TestAFileReplacedWhileItIsOpenedIsNotRead(t *testing.T) {
	f := newFixture(t)
	f.write("code/app/a.md", "a")
	f.link("a.md", "code/app/CLAUDE.md")
	file := f.file(f.discover(), "code/app/CLAUDE.md")
	w := newWalker(nil)
	w.note = func(string, *walk) {
		f.write("code/app/new", "another file")
		if err := os.Rename(f.path("code/app/new"), f.path("code/app/a.md")); err != nil {
			t.Fatal(err)
		}
	}
	if content, _, err := file.read(w); !errors.Is(err, ErrChanged) {
		t.Errorf("read %q, error %v", content, err)
	}
	if content, _, err := file.Read(); err != nil || string(content) != "another file" {
		t.Errorf("read %q, error %v once nothing changes", content, err)
	}
}

// TestDriftLeavesAloneAFileThatGrew: one of the main files is over the limit of
// what is read by the time it is compared, so that the others are not said to
// differ either: it may import both.
func TestDriftLeavesAloneAFileThatGrew(t *testing.T) {
	f := newFixture(t)
	f.write("code/app/CLAUDE.md", "one")
	f.write("code/app/AGENTS.md", "two")
	f.write("code/app/.github/copilot-instructions.md", "three")
	report := f.discover()
	if got := Evaluate(t.Context(), report); len(got) != 1 {
		t.Fatalf("findings %v", got)
	}
	f.write("code/app/.github/copilot-instructions.md", strings.Repeat("text\n", MaxReadBytes/5+1))
	if got := Evaluate(t.Context(), report); len(got) != 0 {
		t.Errorf("findings %v", got)
	}
}

// TestALateReportMarksEverything: once the time for the report is over, wherever
// that is, every repository and the user's files are partial, those that were
// looked through included: not every rule has seen them.
func TestALateReportMarksEverything(t *testing.T) {
	f := newFixture(t)
	f.write(".claude/CLAUDE.md", "mine")
	f.write("code/a/CLAUDE.md", "@gone.md")
	f.write("code/b/CLAUDE.md", "b")
	const plenty = 1000
	whole := countdownAfter(t, plenty)
	f.buildRepos(whole, "a", "b")
	needed := plenty - *whole.left
	listed := 0
	for checks := range needed + 1 {
		r := f.buildRepos(countdownAfter(t, checks), "a", "b")
		over := checks < needed
		if got := []bool{r.UserPartial, r.Repos[0].Partial, r.Repos[1].Partial}; !slices.Equal(got, slices.Repeat([]bool{over}, 3)) {
			t.Errorf("after %d checks: over %v, partial %v", checks, over, got)
		}
		if over {
			listed = max(listed, len(r.Files))
		}
	}
	if listed != 3 {
		t.Errorf("late reports list at most %d files", listed)
	}
}

// TestLimitsOfTheListing has what is right at a limit listed in full.
func TestLimitsOfTheListing(t *testing.T) {
	cases := []struct {
		name  string
		build func(f fixture, past int)
		set   func(c *collector)
	}{
		{"depth of rules", func(f fixture, past int) {
			f.write("code/app/.claude/rules/"+strings.Repeat("d/", maxRuleDepth+past)+"r.md", "r")
		}, func(*collector) {}},
		{"directories", func(f fixture, past int) {
			f.write("code/app/CLAUDE.md", "x")
			for i := range 3 + past {
				f.mkdir(fmt.Sprintf("code/app/d%d", i))
			}
		}, func(c *collector) { c.maxDirs = 4 }},
		// A directory is read up to the limit, so that one of just as many entries
		// may hold more. The repository's own file is one of the entries.
		{"entries of a directory", func(f fixture, past int) {
			f.write("code/app/CLAUDE.md", "x")
			for i := range 8 + past {
				f.write(fmt.Sprintf("code/app/%d", i), "")
			}
		}, func(c *collector) { c.maxListed = 10 }},
	}
	for _, tc := range cases {
		for past, partial := range []bool{false, true} {
			f := newFixture(t)
			tc.build(f, past)
			repo := f.capped(tc.set).Repos[0]
			if repo.Partial != partial || !partial && len(repo.FileIDs) != 1 {
				t.Errorf("%s, %d past the limit: partial %v, %d files", tc.name, past, repo.Partial, len(repo.FileIDs))
			}
		}
	}
}

// TestLimitsThatAreNotMarked: these limits give fewer findings and do not mark the
// repository partial. Each row names a task or a glob that is reported at the
// limit, and past it is not.
func TestLimitsThatAreNotMarked(t *testing.T) {
	const undefined = "Run `task gone`.\n"
	cases := map[string]func(f fixture, past int){
		"depth of includes": func(f fixture, past int) {
			f.write("code/app/CLAUDE.md", undefined)
			f.write("code/app/Taskfile.yml", "includes: {n: {taskfile: 1.yml, flatten: true}}\n")
			for i := 1; i <= maxIncludeDepth+past; i++ {
				f.write(fmt.Sprintf("code/app/%d.yml", i), fmt.Sprintf("includes: {n: {taskfile: %d.yml, flatten: true}}\n", i+1))
			}
			f.write(fmt.Sprintf("code/app/%d.yml", maxIncludeDepth+past), "tasks: {a: b}\n")
		},
		"size of a Taskfile": func(f fixture, past int) {
			f.write("code/app/CLAUDE.md", undefined)
			tasks := "tasks: {a: b}\n#"
			f.write("code/app/Taskfile.yml", tasks+strings.Repeat("c", maxYAMLBytes-len(tasks)+past))
		},
		"namespaces of an include": func(f fixture, past int) {
			f.write("code/app/CLAUDE.md", undefined)
			f.write("code/app/Taskfile.yml", "includes: {n: {taskfile: gone.yml, aliases: ["+strings.Repeat("x,", maxIncludeAliases+past)+"]}}\n")
		},
		"stars of a glob": func(f fixture, past int) {
			f.write(appRule, rulePaths(strings.Repeat("a*", maxGlobWork-1+past)))
		},
		"alternatives of a glob": func(f fixture, past int) {
			f.write(appRule, rulePaths("{a"+strings.Repeat(",b", maxGlobWork-1+past)+"}"))
		},
	}
	for name, build := range cases {
		for past, want := range []int{1, 0} {
			f := newFixture(t)
			build(f, past)
			report := f.build()
			if got := findingTexts(report, KindBroken); len(got) != want || report.Repos[0].Partial {
				t.Errorf("%s, %d past the limit: partial %v, findings %q", name, past, report.Repos[0].Partial, got)
			}
		}
	}
}

// TestTheWayToAListedDirectoryIsBounded: the path of a directory in the listing is
// at most maxPathBytes long, with the slash at its end.
func TestTheWayToAListedDirectoryIsBounded(t *testing.T) {
	for past, cut := range []bool{false, true} {
		f := newFixture(t)
		f.mkdir("code/app/sub")
		s := testScope(scopeBudget, f.repo)
		listing := treeDir{rel: strings.Repeat("r", maxPathBytes-len("sub/")-1+past) + "/"}
		s.tree.resolved()
		s.tree.enter(t.Context(), &listing, f.repo, dirEntry{name: "sub", mode: os.ModeDir}, nil)
		if s.use.treeCut != cut || (len(s.tree.dirs) == 0) != cut {
			t.Errorf("%d past the limit: cut %v, %d directories", past, s.use.treeCut, len(s.tree.dirs))
		}
	}
}

// TestAGlobBelowAnUnlistedDirectoryIsNotJudged: the directory a glob is relative
// to counts as part of it.
func TestAGlobBelowAnUnlistedDirectoryIsNotJudged(t *testing.T) {
	tree := testScope(scopeBudget, newFixture(t).repo).tree
	if matchesNothing(t.Context(), tree, "node_modules/pkg", "*.go") {
		t.Error("a glob is judged where nothing is looked at")
	}
	if !matchesNothing(t.Context(), tree, "pkg", "*.go") {
		t.Error("a glob that matches nothing is not told")
	}
}

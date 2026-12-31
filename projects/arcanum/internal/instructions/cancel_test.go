package instructions

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
)

// brokenReport has a repository with a problem for each file-reading rule.
func brokenReport(t *testing.T, globs int) (fixture, Report) {
	f := newFixture(t)
	patterns := make([]string, globs)
	for i := range patterns {
		patterns[i] = fmt.Sprintf("  - \"none/%d/*\"", i)
	}
	f.write("code/app/.claude/rules/g.md", "---\npaths:\n"+strings.Join(patterns, "\n")+"\n---\n")
	f.write("code/app/Taskfile.yml", "tasks:\n  a: x\n")
	f.write("code/app/CLAUDE.md", "`task b` `task c`\nAKIAABCDEFGHIJKLMNO1\n@gone.md")
	f.write("code/app/AGENTS.md", "other")
	return f, f.discover()
}

func TestEvaluateStops(t *testing.T) {
	_, report := brokenReport(t, 10)
	all := Evaluate(t.Context(), report)
	if len(all) < 14 {
		t.Fatalf("findings = %d", len(all))
	}
	last := 0
	for _, checks := range []int{0, 8, 20, 40} {
		got := len(Evaluate(countdownAfter(t, checks), report))
		if got < last || got >= len(all) {
			t.Errorf("after %d checks: %d findings, of %d", checks, got, len(all))
		}
		last = got
	}
}

func TestFileRulesStop(t *testing.T) {
	_, report := brokenReport(t, 1)
	done, cancel := context.WithCancel(t.Context())
	cancel()
	for name, find := range map[string]rule{"broken": brokenFindings, "drift": driftFindings, "risk": riskFindings} {
		if len(find(newEvaluation(t.Context(), report, ruleBudget))) == 0 {
			t.Errorf("%s finds nothing", name)
		}
		if got := find(newEvaluation(done, report, ruleBudget)); len(got) != 0 {
			t.Errorf("%s = %v", name, got)
		}
	}
	files := map[string]File{}
	for _, file := range report.Files {
		files[file.ID] = file
	}
	e := newEvaluation(done, report, ruleBudget)
	scope := e.scope(KindDrift, "app")
	sources, _ := e.sharedTexts(scope, report.Repos[0], files)
	if imports, told := importsAnother(done, scope.m, sources, report.scopeViews["app"]); imports || told {
		t.Error("imports are followed after the end")
	}
}

func TestGlobsAreBounded(t *testing.T) {
	f, report := brokenReport(t, maxPatterns+20)
	file := f.file(report, "code/app/.claude/rules/g.md")
	if len(file.Patterns) != maxPatterns {
		t.Errorf("patterns = %d", len(file.Patterns))
	}
	e := newEvaluation(t.Context(), report, ruleBudget)
	found := &findings{s: e.scope(KindBroken, "app")}
	e.unmatchedPatterns(found, file)
	if len(found.list) != maxFindingsPerFile || !found.s.use.capped {
		t.Errorf("findings = %d", len(found.list))
	}
	if !slices.Contains(e.unchecked(), "app") {
		t.Errorf("unchecked = %v", e.unchecked())
	}
	if matchesNothing(t.Context(), testScope(scopeBudget, f.repo).tree, "", strings.Repeat("a", maxGlobBytes+1)) {
		t.Error("an oversized glob is checked")
	}
}

func TestTreeAndTasksStop(t *testing.T) {
	f, _ := brokenReport(t, 1)
	done, cancel := context.WithCancel(t.Context())
	cancel()
	tree := testScope(scopeBudget, f.repo).tree
	if matchesNothing(done, tree, "", "none") || len(listed(done, tree)) != 0 || !tree.partial {
		t.Errorf("tree = %+v", tree)
	}
	out := testScope(0, f.repo)
	if defined, told := out.tasks.defines([]string{f.path("code/app/Taskfile.yml")}, "anything"); defined || told {
		t.Error("tasks that were not read cannot be said to be undefined")
	}
}

// listed lists the tree and returns the paths of its files.
func listed(ctx context.Context, tree *repoTree) []string {
	tree.list(ctx)
	var files []string
	for _, dir := range tree.dirs {
		for _, name := range dir.files {
			files = append(files, dir.rel+name)
		}
	}
	return files
}

func TestTreeStaysInTheRepository(t *testing.T) {
	outside := newFixture(t)
	outside.write("elsewhere/out.go", "o")
	cases := []struct {
		name    string
		target  func(fixture) string
		partial bool
		found   bool
	}{
		{"inside", func(fixture) string { return "src" }, false, true},
		{"inside, by an absolute path", func(f fixture) string { return f.path("code/app/src") }, true, false},
		{"outside", func(fixture) string { return outside.path("elsewhere") }, true, false},
		{"the home", func(f fixture) string { return f.home }, true, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			f.write("code/app/src/in.go", "i")
			f.link(tc.target(f), "code/app/linked")
			tree := testScope(scopeBudget, f.repo).tree
			files := listed(t.Context(), tree)
			found := false
			for _, file := range files {
				found = found || strings.HasPrefix(file, "linked/")
			}
			if tree.partial != tc.partial || found != tc.found {
				t.Errorf("partial %v files %v", tree.partial, files)
			}
		})
	}
}

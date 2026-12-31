package instructions

import (
	"context"
	"fmt"
	"os"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
)

// These tests count the work a scope is charged, and the calls it makes to the
// file system, instead of timing it: the count is the same on every machine.

// discoverWith lists the fixture's home and repository with a budget of work
// for each scope, and gives the repository's meter with the report.
func (f fixture) discoverWith(budget int, repos ...RepoInput) (Report, *meter) {
	if len(repos) == 0 {
		repos = []RepoInput{{ID: "app", Path: f.repo}}
	}
	opts := Options{Home: f.home, Repos: repos, Now: func() time.Time { return testNow }}
	c := newCollector(context.Background(), opts.withDefaults())
	c.budget = budget
	// A small budget is little time too, which a busy machine can use up.
	c.clock = tickingClock(0)
	return c.discover(), c.m
}

// awkward is a repository with something for every rule to read, and with links
// that may and may not be served.
func awkward(t *testing.T) fixture {
	f := newFixture(t)
	f.write("code/app/.git/HEAD", "ref")
	f.write("code/app/Taskfile.yml", "tasks:\n  build: x\n  lint-*: y\n")
	f.write("code/app/CLAUDE.md", "@docs/a.md and @gone.md\n`task build` `task nope` `task lint-go`\n")
	f.write("code/app/docs/a.md", "see @b.md\n")
	f.write("code/app/docs/b.md", "the end\n")
	f.write("code/app/sub/AGENTS.md", "AKIAABCDEFGHIJKLMNO1\n`task gone`\n")
	f.write("code/app/.claude/rules/g.md", "---\npaths:\n  - \"src/**/*.go\"\n  - \"none/*\"\n  - \"**/*.zz\"\n---\nrule\n")
	f.write("code/app/.github/instructions/c.instructions.md", "---\napplyTo: \"src/deep/*.rs\"\n---\n")
	for i := range 12 {
		f.write(fmt.Sprintf("code/app/src/deep/d%d/x%d.go", i%3, i), "")
	}
	f.write(".ssh/key", "private")
	f.write("notes/n.md", "a note")
	f.link("../../docs/a.md", "code/app/.claude/rules/inside.md")
	f.link(f.path(".ssh/key"), "code/app/.claude/rules/key.md")
	f.link(f.path("notes/n.md"), "code/app/.claude/rules/note.md")
	f.link("../../.git/HEAD", "code/app/.claude/rules/head.md")
	f.link("nowhere.md", "code/app/.claude/rules/dangling.md")
	f.link("../src", "code/app/docs/loop")
	f.write(".claude/CLAUDE.md", "mine @"+f.path("notes/n.md")+"\n")
	return f
}

func findingIDs(findings []Finding) map[string]bool {
	ids := map[string]bool{}
	for _, finding := range findings {
		ids[finding.ID] = true
	}
	return ids
}

// budgets are some sixty budgets up to the whole one.
func budgets(whole int) []int {
	out := []int{0, 1, callCost, whole - 1}
	for b := whole / 60; b < whole; b += whole/60 + 1 {
		out = append(out, b)
	}
	return out
}

// TestNoBudgetServesOrReportsMore runs the listing out of budget at many points.
// What it then lists must be listed, and served, with the whole budget too, and
// a finding on it must be one the whole report has.
func TestNoBudgetServesOrReportsMore(t *testing.T) {
	f := awkward(t)
	whole, spent := f.discoverWith(scopeBudget)
	if spent.over() || whole.Repos[0].Partial || len(whole.Files) < 10 {
		t.Fatalf("the whole report: over %v, %d files", spent.over(), len(whole.Files))
	}
	listed := map[string]File{}
	for _, file := range whole.Files {
		listed[file.ID] = file
	}
	wholeFindings := findingIDs(Evaluate(t.Context(), whole))
	if len(wholeFindings) < 6 {
		t.Fatalf("findings = %d", len(wholeFindings))
	}
	fewer := 0
	for _, budget := range budgets(spent.spent) {
		report, m := f.discoverWith(budget)
		if m.spent > budget || !m.over() || !report.Repos[0].Partial {
			t.Fatalf("budget %d: spent %d, over %v, partial %v", budget, m.spent, m.over(), report.Repos[0].Partial)
		}
		if len(report.Files) < len(whole.Files) {
			fewer++
		}
		for _, file := range report.Files {
			want, ok := listed[file.ID]
			same := file.resolved == want.resolved && file.Bytes == want.Bytes && file.LinkTarget == want.LinkTarget
			if !ok || !same || file.readable && !want.readable {
				t.Errorf("budget %d: %s is not as in the whole report: %+v", budget, file.Path(), file)
			}
		}
		for _, finding := range Evaluate(t.Context(), report) {
			if !wholeFindings[finding.ID] {
				t.Errorf("budget %d: finding %q", budget, finding.Text)
			}
		}
	}
	if fewer < 50 {
		t.Errorf("only %d budgets listed fewer files", fewer)
	}
}

// TestNoBudgetOfEvaluationReportsMore runs the rules out of budget at many
// points, on the whole report.
func TestNoBudgetOfEvaluationReportsMore(t *testing.T) {
	f := awkward(t)
	report, _ := f.discoverWith(scopeBudget)
	whole := newEvaluation(t.Context(), report, ruleBudget)
	wholeFindings := findingIDs(whole.run())
	most := 0
	for _, kind := range fileRules {
		m := whole.use(kind, "app").m
		if m.over() || m.spent == 0 {
			t.Fatalf("the whole %s rule spent %d, over %v", kind, m.spent, m.over())
		}
		most = max(most, m.spent)
	}
	if got := whole.unchecked(); len(got) != 0 {
		t.Fatalf("unchecked = %v", got)
	}
	fewer := 0
	for _, budget := range budgets(most) {
		e := newEvaluation(t.Context(), report, flat(budget))
		findings := e.run()
		for _, kind := range fileRules {
			if m := e.use(kind, "app").m; m.spent > budget {
				t.Fatalf("budget %d: %s spent %d", budget, kind, m.spent)
			}
		}
		if _, _, over := e.used("app"); !over || !slices.Contains(e.unchecked(), "app") {
			t.Fatalf("budget %d: no rule ran out, unchecked %v", budget, e.unchecked())
		}
		for _, finding := range findings {
			if !wholeFindings[finding.ID] {
				t.Errorf("budget %d: finding %q", budget, finding.Text)
			}
		}
		if len(findings) < len(wholeFindings) {
			fewer++
		}
	}
	if fewer == 0 {
		t.Error("no budget left a finding out")
	}
}

func TestAScopeHasABudgetOfItsOwn(t *testing.T) {
	f := awkward(t)
	f.write("code/small/.git/HEAD", "ref")
	f.write("code/small/CLAUDE.md", "`task x`")
	small := RepoInput{ID: "small", Path: f.path("code/small")}
	_, alone := f.discoverWith(scopeBudget, small)
	// Enough for the small repository, in either order, and not for the other.
	budget := 2 * alone.spent
	for _, repos := range [][]RepoInput{{{ID: "app", Path: f.repo}, small}, {small, {ID: "app", Path: f.repo}}} {
		report, _ := f.discoverWith(budget, repos...)
		for _, repo := range report.Repos {
			if repo.Partial != (repo.RepoID == "app") {
				t.Errorf("%s: partial %v", repo.RepoID, repo.Partial)
			}
		}
		file := f.file(report, "code/small/CLAUDE.md")
		if _, _, err := file.Read(); err != nil {
			t.Errorf("the small repository's file: %v", err)
		}
		e := newEvaluation(t.Context(), report, flat(budget))
		e.clock = tickingClock(0)
		e.run()
		if _, _, over := e.used("small"); over {
			t.Error("the small repository's rules ran out of budget")
		}
	}
}

// TestSharedPathsAreLookedAtOnce has many links through one long way: each
// costs a few calls, and the way is paid for once.
func TestSharedPathsAreLookedAtOnce(t *testing.T) {
	const depth, links = 150, 200
	cases := []struct {
		name   string
		target func(f fixture) string
	}{
		{"a deep directory", func(f fixture) string { return f.path("code/app/" + strings.Repeat("d/", depth) + "end.md") }},
		{"a long target", func(f fixture) string { return strings.Repeat("../rules/", depth) + "../../end.md" }},
		{"a chain of links", func(f fixture) string {
			next := "end.md"
			for i := range maxLinks - 2 {
				name := fmt.Sprintf("c%d.md", i)
				f.link(next, "code/app/"+name)
				next = name
			}
			return f.path("code/app/" + next)
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			f.write("code/app/.git/HEAD", "ref")
			f.write("code/app/end.md", "x")
			f.write("code/app/"+strings.Repeat("d/", depth)+"end.md", "x")
			target := tc.target(f)
			for i := range links {
				f.link(target, fmt.Sprintf("code/app/.claude/rules/%03d.md", i))
			}
			report, m := f.discoverWith(scopeBudget)
			if m.over() || len(report.Files) != links {
				t.Fatalf("over %v, %d files", m.over(), len(report.Files))
			}
			if limit := 2*depth + 8*links; m.calls > limit {
				t.Errorf("%d calls for %d links, want at most %d", m.calls, links, limit)
			}
			e := newEvaluation(t.Context(), report, ruleBudget)
			e.run()
			// Each rule that reads the files follows the way once.
			for _, kind := range fileRules {
				if em := e.use(kind, "app").m; em.over() || em.calls > 3*depth+8*links {
					t.Errorf("%s: over %v, %d calls", kind, em.over(), em.calls)
				}
			}
		})
	}
}

// TestARepositoryIsListedOnce has no link at all: a directory costs a call to
// list it, whatever its depth and however many candidates it could hold.
func TestARepositoryIsListedOnce(t *testing.T) {
	f := newFixture(t)
	f.write("code/app/.git/HEAD", "ref")
	dirs := 3
	for i := range 40 {
		base := fmt.Sprintf("code/app/services/svc%02d", i)
		f.write(base+"/AGENTS.md", "x")
		for _, kind := range []string{"api", "model", "store", "web"} {
			f.write(base+"/src/main/java/com/acme/"+kind+"/File.java", "")
		}
		dirs += 10
	}
	report, m := f.discoverWith(scopeBudget)
	if len(report.Files) != 40 || m.over() {
		t.Fatalf("%d files, over %v", len(report.Files), m.over())
	}
	// One listing for each directory, and a few calls for each file found.
	if limit := dirs + 6*40 + 20; m.calls > limit {
		t.Errorf("%d calls for %d directories, want at most %d", m.calls, dirs, limit)
	}
	if perDir := m.spent / dirs; perDir > 2000 {
		t.Errorf("%d units for each directory", perDir)
	}
}

// TestReadingIsPaidFor has many links to one large file: each is read, and
// charged, so that their number is bounded by the budget and not by memory.
func TestReadingIsPaidFor(t *testing.T) {
	const links, size = 20, 50000
	f := newFixture(t)
	f.write("code/app/.git/HEAD", "ref")
	f.write("code/app/big.md", strings.Repeat("see @a.md\n", size/10))
	for i := range links {
		f.link("../../big.md", fmt.Sprintf("code/app/.claude/rules/%02d.md", i))
	}
	_, m := f.discoverWith(scopeBudget)
	if m.spent < links*size {
		t.Errorf("spent %d for %d readings of %d bytes", m.spent, links, size)
	}
	report, m := f.discoverWith(links * size / 2)
	if !m.over() || m.spent > links*size/2 || len(report.Files) >= links {
		t.Errorf("over %v, spent %d, %d files", m.over(), m.spent, len(report.Files))
	}
}

// TestEvaluationLooksUpNoImport: where an import leads was found when the files
// were listed, so the rules make no call for it.
func TestEvaluationLooksUpNoImport(t *testing.T) {
	calls := func(imports int) (int, int) {
		f := newFixture(t)
		f.write("code/app/.git/HEAD", "ref")
		var text strings.Builder
		for i := range imports {
			fmt.Fprintf(&text, "@gone/%d.md\n", i)
		}
		f.write("code/app/CLAUDE.md", "x\n"+text.String())
		f.write("code/app/AGENTS.md", "other")
		report, _ := f.discoverWith(scopeBudget)
		e := newEvaluation(t.Context(), report, ruleBudget)
		findings := e.run()
		_, calls, _ := e.used("app")
		return calls, len(findings)
	}
	none, _ := calls(0)
	many, findings := calls(300)
	if many != none || findings < maxFindingsPerFile {
		t.Errorf("%d calls for 300 imports, %d for none; %d findings", many, none, findings)
	}
}

// TestTheLimitOfLinksIsTheSystems: a path the system opens is followed, and one
// it refuses for its links is not.
func TestTheLimitOfLinksIsTheSystems(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("the limit is Linux's")
	}
	for _, chain := range []int{maxLinks - 1, maxLinks, maxLinks + 1} {
		f := newFixture(t)
		f.write("end.md", "x")
		next := "end.md"
		for i := range chain {
			name := fmt.Sprintf("c%d.md", i)
			f.link(next, name)
			next = name
		}
		_, err := os.Stat(f.path(next))
		at := newWalker(newMeter(scopeBudget)).walk(f.path(next))
		if (at.resolved != "") != (err == nil) {
			t.Errorf("%d links: followed to %q, the system says %v", chain, at.resolved, err)
		}
	}
}

func TestGlobsArePaidForByTheirWork(t *testing.T) {
	cases := []struct {
		pattern string
		ok      bool
		work    int
		prefix  string
		ends    string
	}{
		{"src/**/*.go", true, 3, "src/", ".go"},
		{"./docs/a.md", true, 1, "docs/a.md", "docs/a.md"},
		{"/src/ab*", true, 2, "src/ab", ""},
		{"*.{ts,tsx}", true, 3, "", "ts tsx"},
		{"src/{a,b}/*.{js,}", true, 4, "src/", "js "},
		{"*.{a*,b}", true, 4, "", ""},
		{"{a,b}c", true, 2, "", "c"},
		{"src/[ab]c/x?.md", true, 1, "src/", ".md"},
		{"***", true, 2, "", ""},
		{"!src/*.go", false, 0, "", ""},
		{"a}b", false, 0, "", ""},
		{strings.Repeat("*a", maxGlobWork), false, 0, "", ""},
		{"{" + strings.Repeat("a,", maxGlobWork) + "b}", false, 0, "", ""},
		{strings.Repeat("a", maxGlobBytes+1), false, 0, "", ""},
	}
	for _, tc := range cases {
		g, ok := newGlob(tc.pattern)
		if ok != tc.ok {
			t.Errorf("%.20q: ok = %v", tc.pattern, ok)
			continue
		}
		if ok && (g.work != tc.work || g.prefix != tc.prefix || strings.Join(g.ends, " ") != tc.ends) {
			t.Errorf("%q: work %d, prefix %q, ends %q", tc.pattern, g.work, g.prefix, g.ends)
		}
	}
}

// TestAGlobLooksOnlyWhereItCanMatch counts what matching costs.
func TestAGlobLooksOnlyWhereItCanMatch(t *testing.T) {
	f := newFixture(t)
	// dirs is the root, src with its ten packages, and web.
	const files, dirs = 300, 13
	for i := range files {
		f.write(fmt.Sprintf("code/app/src/pkg%d/file%03d.go", i%10, i), "")
		f.write(fmt.Sprintf("code/app/web/file%03d.ts", i), "")
	}
	cases := []struct {
		name    string
		pattern string
		base    string
		nothing bool
		atMost  int
	}{
		{"another directory", "docs/**/*.go", "", true, 0},
		{"another ending", "**/*.rs", "", true, 2*files + dirs},
		{"a prefix", "web/*.go", "", true, files + 1},
		{"under a base", "pkg1/*.rs", "src", true, files/10 + 1},
		{"found at once", "src/**/*.go", "", false, 100},
		{"every byte", "**/nofile*", "", true, 2 * files * 40},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			scope := testScope(scopeBudget, f.repo)
			scope.tree.list(t.Context())
			before := scope.m.spent
			if got := matchesNothing(t.Context(), scope.tree, tc.base, tc.pattern); got != tc.nothing {
				t.Errorf("matches nothing = %v", got)
			}
			// Preparing the glob is paid for by its bytes, wherever it looks.
			spent := scope.m.spent - before - globCost - globCompileCost*len(tc.pattern) - len(tc.base)
			if spent > tc.atMost || tc.atMost > 0 && spent <= 0 {
				t.Errorf("spent %d, want at most %d", spent, tc.atMost)
			}
		})
	}
	scope := testScope(scopeBudget, f.repo)
	scope.tree.list(t.Context())
	scope.m.limit = scope.m.spent + files
	if matchesNothing(t.Context(), scope.tree, "", "**/nofile*") || !scope.m.over() {
		t.Error("a glob that was not matched against every file matches nothing")
	}
}

// TestCredentialPatternsCostOnlyWhereMarked: a line is matched against a
// pattern, and pays for it, only if it holds one of the pattern's marks.
func TestCredentialPatternsCostOnlyWhereMarked(t *testing.T) {
	body := strings.Repeat("a1B2", 10)
	cases := []struct {
		line  string
		what  string
		times int
	}{
		{"nothing of note, with * and ? and - in it", "", 0},
		{"ASIA" + strings.Repeat("Q7", 8), "an AWS access key", 1},
		{"gho_" + body, "a GitHub token", 1},
		{"ghu_" + body, "a GitHub token", 1},
		{"ghs_" + body, "a GitHub token", 1},
		{"ghr_" + body, "a GitHub token", 1},
		{"github_pat_" + body, "a GitHub token", 1},
		{"sk-svcacct-" + body, "an API key", 1},
		{"sk-ant-" + body, "an Anthropic API key", 1},
		{"xoxa-" + body, "a Slack token", 1},
		{"xoxs-" + body, "a Slack token", 1},
		{"-----BEGIN OPENSSH PRIVATE KEY-----", "a private key", 1},
		{"sk-ant- and npm_ and AIza, none of them a key", "", 4},
	}
	for _, tc := range cases {
		m := newMeter(scopeBudget)
		what, told := secretIn(m, tc.line)
		if what != tc.what || !told || m.spent != tc.times*len(tc.line) {
			t.Errorf("%q: %q, told %v, spent %d", tc.line, what, told, m.spent)
		}
		if tc.times == 0 {
			continue
		}
		if what, told := secretIn(newMeter(len(tc.line)-1), tc.line); what != "" || told {
			t.Errorf("%q without budget: %q, told %v", tc.line, what, told)
		}
	}
}

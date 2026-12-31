package instructions

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
)

// These tests are for the limits on what one repository can make a report
// cost and hold. Like those of the cost, they count units, bytes and findings.

// kept is the bytes of paths and names a listed tree holds.
func (t *repoTree) kept() (bytes, deepest int) {
	for _, dir := range t.dirs {
		bytes += len(dir.rel)
		deepest = max(deepest, strings.Count(dir.rel, "/"))
		for _, name := range dir.files {
			bytes += len(name)
		}
	}
	return bytes, deepest
}

// TestATreeIsPaidForBeforeItIsKept: the path of a directory is paid for before
// the directory is read, so that a budget that ends on the way down holds no
// more than it paid for.
func TestATreeIsPaidForBeforeItIsKept(t *testing.T) {
	name := strings.Repeat("d", 30)
	layouts := map[string]func(f fixture){
		"a chain": func(f fixture) {
			f.write("code/app/"+strings.Repeat(name+"/", 100)+"x.md", "")
		},
		"a chain that fans out": func(f fixture) {
			deep := "code/app/" + strings.Repeat(name+"/", 90)
			for i := range 200 {
				f.write(fmt.Sprintf("%s%s%03d/x.md", deep, name, i), "")
			}
		},
		"wide": func(f fixture) {
			for i := range 500 {
				f.write(fmt.Sprintf("code/app/%s%03d/%s.md", name, i, name), "")
			}
		},
	}
	for layout, build := range layouts {
		t.Run(layout, func(t *testing.T) {
			f := newFixture(t)
			build(f)
			whole := testScope(scopeBudget, f.repo)
			whole.tree.list(t.Context())
			all, _ := whole.tree.kept()
			if whole.tree.partial || all == 0 || all > whole.m.spent {
				t.Fatalf("partial %v, %d bytes kept for %d units", whole.tree.partial, all, whole.m.spent)
			}
			for _, budget := range budgets(whole.m.spent) {
				s := testScope(budget, f.repo)
				used := allocated(func() { s.tree.list(t.Context()) })
				bytes, _ := s.tree.kept()
				if bytes > budget || !s.tree.partial || !s.m.over() {
					t.Errorf("budget %d: %d bytes kept, partial %v", budget, bytes, s.tree.partial)
				}
				// A directory's entries are read before they are paid for, a batch
				// at a time, and one path is put together before it is.
				if limit := uint64(64*budget + 1<<18); used > limit {
					t.Errorf("budget %d: allocated %d bytes, want at most %d", budget, used, limit)
				}
			}
		})
	}
}

func TestATreeIsListedToALimitOfDepth(t *testing.T) {
	f := newFixture(t)
	f.write("code/app/"+strings.Repeat("d/", maxTreeDepth+10)+"x.md", "")
	f.write("code/app/top.md", "")
	s := testScope(scopeBudget, f.repo)
	files := listed(t.Context(), s.tree)
	if _, deepest := s.tree.kept(); deepest > maxTreeDepth || !s.tree.partial || !slices.Contains(files, "top.md") {
		t.Errorf("deepest %d, partial %v", deepest, s.tree.partial)
	}
	// What is below the limit is not known to be absent.
	if matchesNothing(t.Context(), s.tree, "", "**/x.md") || matchesNothing(t.Context(), s.tree, "", "nothing/*.zz") {
		t.Error("a glob matches nothing in a tree that was not listed in full")
	}
}

// TestAFileThatCannotMatchTakesNoMemory: a glob is tried against the files
// with its ending only, and no path is put together for the others.
func TestAFileThatCannotMatchTakesNoMemory(t *testing.T) {
	f := newFixture(t)
	deep := "code/app/" + strings.Repeat(strings.Repeat("d", 30)+"/", 90)
	const files = 2000
	for i := range files {
		f.write(fmt.Sprintf("%sfile%04d.txt", deep, i), "")
	}
	cases := []struct {
		pattern string
		// each is the most units a file costs.
		each int
	}{
		{"**/*.md", 2},
		{"**/*.{md,mdx,markdown,rst}", 2},
		{"**/nothing.txt", 2},
		// Every file has this ending: each pays for its path, and for the match.
		{"**/none*.txt", partCost + 4096/lookupShare + 4096},
	}
	for _, tc := range cases {
		s := testScope(scopeBudget, f.repo)
		s.tree.list(t.Context())
		before := s.m.spent
		nothing := false
		used := allocated(func() { nothing = matchesNothing(t.Context(), s.tree, "", tc.pattern) })
		spent := s.m.spent - before
		if !nothing || s.m.over() {
			t.Errorf("%s: matches nothing = %v, over %v", tc.pattern, nothing, s.m.over())
		}
		if limit := files*tc.each + 4096; spent > limit {
			t.Errorf("%s: spent %d, want at most %d", tc.pattern, spent, limit)
		}
		// A unit pays for no more than a few bytes, and the glob itself takes some.
		if limit := uint64(8*spent + 1<<16); used > limit {
			t.Errorf("%s: allocated %d bytes for %d units, want at most %d", tc.pattern, used, spent, limit)
		}
	}
}

// textBytes adds up the text of the findings.
func textBytes(found []Finding) (bytes, longest int) {
	for _, finding := range found {
		bytes += len(finding.Text)
		longest = max(longest, len(finding.Text))
	}
	return bytes, longest
}

// noisy is a repository whose files give every rule that reads files as many
// findings as it can be made to: missing imports, globs that match nothing,
// tasks that are not defined, credentials and copies that differ, under names
// as long as the file system takes.
func noisy(t *testing.T, files int) fixture {
	f := newFixture(t)
	f.write("code/app/.git/HEAD", "ref")
	f.write("code/app/Taskfile.yml", "tasks: {x: y}\n")
	long := strings.Repeat("n", 200)
	var body strings.Builder
	for i := range 120 {
		fmt.Fprintf(&body, "@%s/%s%03d.md\n`task %s%03d`\nAKIAABCDEFGHIJKLM%03d\n", long, long, i, long[:100], i, i)
	}
	globs := "---\npaths: [" + strings.Repeat("\""+strings.Repeat("g", maxGlobBytes-8)+"/*.zz\",", 12) + "]\n---\n"
	f.write("code/app/CLAUDE.md", "one\n")
	f.write("code/app/AGENTS.md", "another\n")
	for i := range files {
		f.write(fmt.Sprintf("code/app/.claude/rules/%s%03d.md", long, i), globs+body.String())
		f.write(fmt.Sprintf("code/app/pkg%03d/AGENTS.md", i), body.String())
		f.write(fmt.Sprintf("code/app/pkg%03d/CLAUDE.md", i), fmt.Sprintf("differs %d\n", i)+body.String())
	}
	return f
}

// TestFindingsAreBoundedAndPaidFor: a repository can make each rule report so
// many findings and no more, each of a bounded length, and their text is paid
// for from the rule's budget.
func TestFindingsAreBoundedAndPaidFor(t *testing.T) {
	f := noisy(t, 20)
	report := f.discover()
	// A sentence around a name that is cut to maxShownBytes, or two.
	const longestText = 2*maxShownBytes + 200
	e := newEvaluation(t.Context(), report, ruleBudget)
	found := e.run()
	perFile := map[string]int{}
	for _, kind := range fileRules {
		var ofKind []Finding
		for _, finding := range found {
			if finding.Kind == kind {
				ofKind = append(ofKind, finding)
				perFile[string(kind)+finding.FileID]++
			}
		}
		bytes, longest := textBytes(ofKind)
		use := e.use(kind, "app")
		// The repository follows more imports than a scope may, which leaves it
		// partial, and the Drift rule says nothing of such a one.
		if (len(ofKind) == 0) != (kind == KindDrift) || len(ofKind) > maxFindingsPerScope || longest > longestText {
			t.Errorf("%s: %d findings, the longest of %d bytes", kind, len(ofKind), longest)
		}
		if reportCost*bytes > use.m.spent {
			t.Errorf("%s: %d bytes of findings for %d units", kind, bytes, use.m.spent)
		}
	}
	for file, n := range perFile {
		if n > maxFindingsPerFile {
			t.Errorf("%d findings on %s", n, file)
		}
	}
	if !slices.Contains(e.unchecked(), "app") {
		t.Errorf("unchecked = %v, though findings were left out", e.unchecked())
	}
	// With less to spend there is less text, and never more than was paid for.
	for _, budget := range []int{0, 1 << 8, 1 << 12, 1 << 16, 1 << 20} {
		small := newEvaluation(t.Context(), report, flat(budget))
		bytes, _ := textBytes(small.run())
		missing, _ := textBytes(missingRule(report))
		if limit := len(fileRules) * (budget/reportCost + longestText); bytes-missing > limit {
			t.Errorf("budget %d: %d bytes of findings, want at most %d", budget, bytes, limit)
		}
	}
}

func TestShortenKeepsToWholeCharacters(t *testing.T) {
	cases := []struct {
		name string
		text string
		want string
	}{
		{"short", "docs/a.md", "docs/a.md"},
		{"at the limit", strings.Repeat("a", maxShownBytes), strings.Repeat("a", maxShownBytes)},
		{"long", strings.Repeat("a", maxShownBytes+1), strings.Repeat("a", maxShownBytes) + cutMark},
		{"cut in a character", strings.Repeat("a", maxShownBytes-1) + "éé", strings.Repeat("a", maxShownBytes-1) + cutMark},
	}
	for _, tc := range cases {
		if got := shorten(tc.text); got != tc.want {
			t.Errorf("%s: %q", tc.name, got)
		}
	}
}

// TestARuleHasABudgetOfItsOwn: a repository that uses up what one rule may
// spend loses no finding of another rule, and is named as not checked in full.
func TestARuleHasABudgetOfItsOwn(t *testing.T) {
	f := awkward(t)
	report := f.discover()
	whole := newEvaluation(t.Context(), report, ruleBudget).run()
	for _, starved := range fileRules {
		budget := func(kind Kind) int {
			if kind == starved {
				return 0
			}
			return ruleBudget(kind)
		}
		e := newEvaluation(t.Context(), report, budget)
		found := findingIDs(e.run())
		for _, finding := range whole {
			if has := found[finding.ID]; has == (finding.Kind == starved) {
				t.Errorf("%s without budget: %s finding %q reported: %v", starved, finding.Kind, finding.Text, has)
			}
		}
		if !slices.Contains(e.unchecked(), "app") {
			t.Errorf("%s without budget: unchecked = %v", starved, e.unchecked())
		}
	}
}

// TestALargeRepositoryIsCheckedInFull: a repository of some thousands of files,
// with instruction files that name tasks and globs in many directories, costs
// each rule a small part of its budget.
func TestALargeRepositoryIsCheckedInFull(t *testing.T) {
	f := newFixture(t)
	f.write("code/app/.git/HEAD", "ref")
	f.write("code/app/Taskfile.yml", "tasks:\n"+strings.Repeat("  build: {cmds: [go build ./...], aliases: [b]}\n", 400))
	const dirs, perDir = 150, 20
	for d := range dirs {
		for i := range perDir {
			f.write(fmt.Sprintf("code/app/services/svc%03d/internal/file%02d.go", d, i), "")
		}
		f.write(fmt.Sprintf("code/app/services/svc%03d/AGENTS.md", d), "Run `task build`, then `task b`.\n@internal/file00.go\n")
		f.write(fmt.Sprintf("code/app/.claude/rules/svc%03d.md", d),
			fmt.Sprintf("---\npaths: [\"services/svc%03d/**/*.go\", \"**/*.proto\", \"services/**/*.go\"]\n---\nrule\n", d))
	}
	f.write("code/app/services/svc149/AGENTS.md", "token ghp_"+strings.Repeat("a1B2", 10)+"\n`task deploy`\n")
	found, unchecked := Check(t.Context(), f.discover())
	if len(unchecked) != 0 {
		t.Fatalf("unchecked = %v", unchecked)
	}
	counts := map[Kind]int{}
	for _, finding := range found {
		counts[finding.Kind]++
	}
	// Each rule file has a glob that matches nothing, and one file names a task
	// that is not defined.
	if counts[KindRisk] != 1 || counts[KindBroken] != dirs+1 {
		t.Errorf("findings = %v", counts)
	}
	e := newEvaluation(t.Context(), f.discover(), ruleBudget)
	e.run()
	for _, kind := range fileRules {
		if m := e.use(kind, "app").m; m.spent > ruleBudget(kind)/4 {
			t.Errorf("%s spent %d of %d", kind, m.spent, ruleBudget(kind))
		}
	}
}

// capped lists the fixture with limits set by set.
func (f fixture) capped(set func(c *collector)) Report {
	opts := Options{Home: f.home, Repos: []RepoInput{{ID: "app", Path: f.repo}}, Now: func() time.Time { return testNow }}
	c := newCollector(context.Background(), opts.withDefaults())
	set(c)
	return c.discover()
}

// TestARepositoryCutShortIsNotSaidToBeBare: a repository whose listing stopped
// at a limit may have files that were not seen. It is partial, and the Missing
// rule leaves it alone.
func TestARepositoryCutShortIsNotSaidToBeBare(t *testing.T) {
	cases := []struct {
		name  string
		build func(f fixture)
		set   func(c *collector)
		files int
	}{
		{"directories", func(f fixture) {
			for i := range 6 {
				f.mkdir(fmt.Sprintf("code/app/d%d", i))
			}
		}, func(c *collector) { c.maxDirs = 4 }, 0},
		{"entries of a rules directory", func(f fixture) {
			for i := range 6 {
				f.write(fmt.Sprintf("code/app/.claude/rules/r%d.txt", i), "not a rule")
			}
		}, func(c *collector) { c.maxEntries = 3 }, 0},
		{"depth of a rules directory", func(f fixture) {
			f.write("code/app/.claude/rules/"+strings.Repeat("d/", maxRuleDepth+1)+"r.md", "rule")
		}, func(*collector) {}, 0},
		{"files", func(f fixture) {
			for i := range 6 {
				f.write(fmt.Sprintf("code/app/.claude/rules/r%d.md", i), "rule")
			}
		}, func(c *collector) { c.maxFiles = 0 }, 0},
		{"imports", func(f fixture) {
			f.write("code/app/CLAUDE.md", "@a.md @b.md @c.md\n")
			for _, name := range []string{"a", "b", "c"} {
				f.write("code/app/"+name+".md", "text")
			}
		}, func(c *collector) { c.maxImports = 2 }, 3},
		{"budget", func(f fixture) { f.write("code/app/sub/AGENTS.md", "a") }, func(c *collector) { c.budget = callCost }, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			tc.build(f)
			report := f.capped(tc.set)
			repo := report.Repos[0]
			if !repo.Partial() || len(repo.FileIDs) != tc.files {
				t.Errorf("partial %v, files %d", repo.Partial(), len(repo.FileIDs))
			}
			if found := missingRule(report); len(found) != 0 {
				t.Errorf("findings = %v", found)
			}
			whole := f.capped(func(*collector) {})
			if tc.name != "depth of a rules directory" && whole.Repos[0].Partial() {
				t.Error("partial without the limit")
			}
		})
	}
	bare := newFixture(t)
	if found := missingRule(bare.discover()); len(found) != 1 {
		t.Errorf("a bare repository: findings = %v", found)
	}
}

// TestScansArePaidForByTheByte: each pass over a file's text is paid for at its
// rate, on top of reading it.
func TestScansArePaidForByTheByte(t *testing.T) {
	f := newFixture(t)
	f.write("code/app/.git/HEAD", "ref")
	f.write("code/app/Taskfile.yml", "tasks: {x: y}\n")
	text := strings.Repeat("plain words, and nothing to find\n", 2000)
	f.write("code/app/CLAUDE.md", text)
	report, m := f.discoverWith(scopeBudget)
	if m.spent < (1+importScanCost)*len(text) {
		t.Errorf("listing spent %d for %d bytes", m.spent, len(text))
	}
	e := newEvaluation(t.Context(), report, ruleBudget)
	e.run()
	rates := map[Kind]int{KindBroken: taskScanCost, KindRisk: riskScanCost}
	for kind, rate := range rates {
		if spent := e.use(kind, "app").m.spent; spent < (1+rate)*len(text) || spent > (2+rate)*len(text) {
			t.Errorf("%s spent %d for %d bytes at %d a byte", kind, spent, len(text), rate)
		}
	}
}

func TestOversizedReferencesAreLeftOut(t *testing.T) {
	f := newFixture(t)
	f.write("code/app/.git/HEAD", "ref")
	long := strings.Repeat("a/", maxPathBytes/2) + "x.md"
	f.write("code/app/CLAUDE.md", "@"+long+"\n@gone.md\n")
	f.write("code/app/Taskfile.yml", "includes:\n  far: "+long+"\ntasks: {x: y}\n")
	f.write("code/app/sub/AGENTS.md", "`task far:x` `task "+strings.Repeat("t", maxTaskNameBytes+1)+"` `task gone`\n")
	report := f.discover()
	for _, file := range report.Files {
		for _, ref := range file.imports {
			if len(ref.Ref) > maxPathBytes {
				t.Errorf("%s imports a reference of %d bytes", file.Name, len(ref.Ref))
			}
		}
	}
	var texts []string
	for _, finding := range Evaluate(t.Context(), report) {
		texts = append(texts, finding.Text)
	}
	slices.Sort(texts)
	if len(texts) != 2 || !strings.Contains(texts[0], "gone.md") || !strings.Contains(texts[1], "task gone") {
		t.Errorf("findings = %q", texts)
	}
}

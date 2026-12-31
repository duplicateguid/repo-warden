package instructions

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"
)

// tickingClock tells a time that is step later each time it is asked.
func tickingClock(step time.Duration) func() time.Time {
	now := testNow
	return func() time.Time {
		now = now.Add(step)
		return now
	}
}

// TestABudgetIsAlsoABoundOnTime: the units of a budget may take unitTime each
// on average. Work that is rated too low, so that it runs slower, is stopped
// by the clock when that time is over, with most of its units unspent.
func TestABudgetIsAlsoABoundOnTime(t *testing.T) {
	const budget = 1 << 20
	whole := time.Duration(budget) * unitTime
	cases := []struct {
		name string
		// step is the time that passes between two looks at the clock.
		step time.Duration
		// charge is what each call spends.
		charge int
		late   bool
	}{
		{"as rated", clockEvery * unitTime / 2, 64, false},
		{"ten times slower", clockEvery * unitTime * 10, 64, true},
		{"many small charges", clockEvery * unitTime * 10, 1, true},
		{"one stall", whole + 1, 64, true},
	}
	for _, tc := range cases {
		m := newMeter(budget)
		m.clock = tickingClock(tc.step)
		spends := 0
		for m.spend(tc.charge) {
			spends++
		}
		if m.late != tc.late || !m.over() {
			t.Errorf("%s: late %v, over %v after %d units", tc.name, m.late, m.over(), m.spent)
		}
		if !tc.late && m.spent < budget-tc.charge {
			t.Errorf("%s: stopped at %d units of %d", tc.name, m.spent, budget)
		}
		// The clock is looked at every clockEvery units, and a charge counts for
		// spendUnits at least: the time is found to be over within one look of
		// when it was.
		if looks := int(whole/tc.step) + 2; tc.late && spends > looks*clockEvery/min(tc.charge, spendUnits)+1 {
			t.Errorf("%s: %d charges before the time was found to be over", tc.name, spends)
		}
		if m.spend(1) {
			t.Errorf("%s: spent after the end", tc.name)
		}
	}
	var none *meter
	if !none.spend(1 << 40) {
		t.Error("a nil meter has a limit")
	}
}

// TestASlowRepositoryIsCutShortAndMarked: a repository whose work runs slower
// than it is rated is stopped by the clock and marked partial, and so is one
// whose rules are; the next repository has its own time.
func TestASlowRepositoryIsCutShortAndMarked(t *testing.T) {
	f := newFixture(t)
	f.write("code/app/.git/HEAD", "ref")
	f.write("code/other/.git/HEAD", "ref")
	f.write("code/other/CLAUDE.md", "x")
	for i := range 400 {
		f.write(fmt.Sprintf("code/app/.claude/rules/r%03d.md", i), rulePaths("src/*.go")+strings.Repeat("text\n", 200))
	}
	opts := Options{Home: f.home, Repos: []RepoInput{{ID: "app", Path: f.repo}, {ID: "other", Path: f.path("code/other")}}, Now: func() time.Time { return testNow }}

	c := newCollector(context.Background(), opts.withDefaults())
	c.clock = tickingClock(time.Duration(scopeBudget) * unitTime / 8)
	report := c.discover()
	if !report.Repos[0].Partial || len(report.Repos[0].FileIDs) >= 400 {
		t.Errorf("slow listing: partial %v with %d files", report.Repos[0].Partial, len(report.Repos[0].FileIDs))
	}
	if report.Repos[1].Partial || len(report.Repos[1].FileIDs) != 1 {
		t.Errorf("the repository after it: partial %v with %d files", report.Repos[1].Partial, len(report.Repos[1].FileIDs))
	}

	whole := Discover(context.Background(), opts)
	e := newEvaluation(context.Background(), whole, ruleBudget)
	e.clock = tickingClock(time.Duration(brokenBudget) * unitTime / 8)
	found := e.run()
	if unchecked := e.unchecked(); len(unchecked) != 1 || unchecked[0] != "app" {
		t.Errorf("slow rules: unchecked %v, %d findings", unchecked, len(found))
	}
	if len(found) >= 400 {
		t.Errorf("%d findings from rules that were out of time", len(found))
	}
}

// TestBuildMarksWhatARuleDidNotFinish: a repository in which a rule stopped at
// a limit is partial in the report, like one whose listing did.
func TestBuildMarksWhatARuleDidNotFinish(t *testing.T) {
	f := newFixture(t)
	f.write("code/app/.git/HEAD", "ref")
	f.write("code/other/.git/HEAD", "ref")
	f.write("code/other/CLAUDE.md", "x")
	var imports strings.Builder
	for i := range maxFindingsPerFile + 10 {
		_, _ = fmt.Fprintf(&imports, "@gone%d.md\n", i)
	}
	f.write("code/app/CLAUDE.md", imports.String())
	report := Build(context.Background(), Options{Home: f.home, Repos: []RepoInput{{ID: "app", Path: f.repo}, {ID: "other", Path: f.path("code/other")}}, Now: func() time.Time { return testNow }})
	if !report.Repos[0].Partial || report.Repos[1].Partial || report.UserPartial {
		t.Errorf("partial: app %v, other %v, user %v", report.Repos[0].Partial, report.Repos[1].Partial, report.UserPartial)
	}
	if len(report.Findings) != maxFindingsPerFile {
		t.Errorf("%d findings", len(report.Findings))
	}
}

// TestTheUsersOwnFilesCutShortAreMarked: a limit reached in the user's own
// directories shows in the report, which then counts less than a session
// starts with.
func TestTheUsersOwnFilesCutShortAreMarked(t *testing.T) {
	f := newFixture(t)
	for i := range 30 {
		f.write(fmt.Sprintf(".claude/rules/r%02d.md", i), "always\n")
	}
	if report := f.discover(); report.UserPartial {
		t.Fatal("partial without a limit")
	}
	report := f.capped(func(c *collector) { c.maxEntries = 10 })
	if !report.UserPartial {
		t.Error("a rules directory cut at a limit is not marked")
	}
	report = f.capped(func(c *collector) { c.budget = 2000 })
	if !report.UserPartial {
		t.Error("a budget used up in the user's files is not marked")
	}
}

// TestALongPathIsNotLookedAt: a path over maxPathBytes is refused whole, and
// its repository is partial, so that nothing false is said for want of it.
func TestALongPathIsNotLookedAt(t *testing.T) {
	f := newFixture(t)
	f.write("code/app/.git/HEAD", "ref")
	f.write("code/app/CLAUDE.md", "x")
	f.write("code/app/.claude/rules/r.md", rulePaths("**/*.deep"))
	deep := "code/app/" + strings.Repeat(strings.Repeat("d", 200)+"/", 6)
	f.write(deep+"x.deep", "")
	report := f.discover()
	if !report.Repos[0].Partial {
		t.Error("the repository is not marked partial")
	}
	if found := Evaluate(context.Background(), report); len(found) != 0 {
		t.Errorf("findings %v for a glob whose match is too deep to be seen", found)
	}
	// The rule's own listing stops at the path as well.
	s := testScope(scopeBudget, f.repo)
	if s.tree.list(context.Background()); !s.tree.partial && !s.m.over() {
		t.Error("the tree is listed in full")
	}

	m := newMeter(scopeBudget)
	if _, err := m.lstat("/" + strings.Repeat("a", maxPathBytes)); err == nil || !m.over() || m.calls != 0 {
		t.Errorf("a long path: err %v, over %v, %d calls", err, m.over(), m.calls)
	}
	w := newWalker(newMeter(scopeBudget))
	if at := w.walk(f.path(deep + "x.deep")); at.resolved != "" || !w.m.over() {
		t.Errorf("walked to %q, over %v", at.resolved, w.m.over())
	}
}

func TestPathParts(t *testing.T) {
	parents := map[string]string{"/": "/", "/a": "/", "/a/b": "/a", ".": "..", "..": "../..", "a": ".", "a/b": "a", "../a": ".."}
	for path, want := range parents {
		if got := parentOf(path); got != want {
			t.Errorf("parent of %q = %q, want %q", path, got, want)
		}
	}
	joined := [][3]string{{"/", "a", "/a"}, {".", "a", "a"}, {"/a", "b", "/a/b"}, {"a", "b", "a/b"}}
	for _, tc := range joined {
		if got := joinPart(tc[0], tc[1]); got != tc[2] {
			t.Errorf("%q and %q = %q", tc[0], tc[1], got)
		}
	}
}

// TestGoingUpIsPaidForByThePath: ".." in a path or a link's target goes
// through the path it is taken from.
func TestGoingUpIsPaidForByThePath(t *testing.T) {
	f := newFixture(t)
	deep := "code/app/" + strings.Repeat(strings.Repeat("d", 100)+"/", 6)
	f.mkdir(deep + "dd")
	w := newWalker(newMeter(scopeBudget))
	bottom := f.path(deep)
	w.walk(bottom)
	before := w.m.spent
	const ups = 200
	if at := w.walk(bottom + strings.Repeat("/..", ups)); at.resolved != "/" {
		t.Fatalf("walked to %q", at.resolved)
	}
	before = w.m.spent
	if at := w.walk(bottom + strings.Repeat("/dd/..", ups)); at.resolved != strings.TrimSuffix(bottom, "/") {
		t.Fatalf("walked to %q", at.resolved)
	}
	if spent := w.m.spent - before; spent < 2*ups*len(bottom)/lookupShare {
		t.Errorf("%d times down and up from a path of %d bytes spent %d", ups, len(bottom), spent)
	}
}

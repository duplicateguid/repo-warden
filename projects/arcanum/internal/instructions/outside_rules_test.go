package instructions

import (
	"context"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
	"time"
)

// These tests are for the directories of rules that a link leads to outside the
// repository: what is in them, other than the rules, does not show.

const (
	rulesOfApp = "code/app/.claude/rules/"
	privateDir = "priv"
)

// discoverSet is Discover with the collector changed by set first, and what the
// repository's own meter counted. Its clock stands still, so that only the work
// counts: a small budget is over in no time on a busy machine.
func (f fixture) discoverSet(set func(*collector)) (Report, *meter) {
	c := newCollector(context.Background(), Options{
		Home:  f.home,
		Repos: []RepoInput{{ID: "app", Path: f.repo}},
		Now:   func() time.Time { return testNow },
	}.withDefaults())
	c.clock = tickingClock(0)
	set(c)
	report := c.discover()
	return report, c.cur.meter
}

func (f fixture) many(dir string, n int, suffix string) {
	for i := range n {
		f.write(fmt.Sprintf("%s/%04d%s", dir, i, suffix), "")
	}
}

// TestWhatIsInADirectoryOutsideDoesNotShow: whatever else a linked directory
// holds, the repository is not partial for it, and spends the same.
func TestWhatIsInADirectoryOutsideDoesNotShow(t *testing.T) {
	long := strings.Repeat("n", 200)
	inside := map[string]func(f fixture){
		"nothing":     func(fixture) {},
		"a file":      func(f fixture) { f.write(privateDir+"/a.pdf", "") },
		"a directory": func(f fixture) { f.mkdir(privateDir + "/sub") },
		"many files":  func(f fixture) { f.many(privateDir, 60, ".pdf") },
		"a deep tree": func(f fixture) { f.mkdir(privateDir + strings.Repeat("/d", maxRuleDepth+2)) },
		"a long path": func(f fixture) { f.write(privateDir+strings.Repeat("/"+long, 5)+".md", "") },
		"a link":      func(f fixture) { f.link("nowhere", privateDir+"/l") },
		"a link to long": func(f fixture) {

			f.mkdir("deep" + strings.Repeat("/"+long, 4))
			f.link(f.path("deep"+strings.Repeat("/"+long, 5)), privateDir+"/l.md")

		},
		"a link back": func(f fixture) { f.link(f.path(rulesOfApp), privateDir+"/l") },
	}
	const ownFiles = 45
	outer := map[string]struct {
		// at is where the link is, below the rules.
		at  string
		set func(c *collector)
	}{
		"near the limit of entries": {"z", func(c *collector) { c.maxEntries = ownFiles + 5 }},
		"at the last depth":         {strings.Repeat("d/", maxRuleDepth-1) + "z", func(*collector) {}},
		"with little budget":        {"z", func(c *collector) { c.budget = 1 << 15 }},
	}
	for where, tc := range outer {
		spent := map[int][]string{}
		for what, build := range inside {
			f := newFixture(t)
			f.write("code/app/CLAUDE.md", "x")
			f.many(rulesOfApp+"a", ownFiles, "")
			f.mkdir(privateDir)
			f.link(f.path(privateDir), rulesOfApp+tc.at)
			build(f)
			report, m := f.discoverSet(tc.set)
			if repo := report.Repos[0]; repo.Partial || len(repo.FileIDs) != 1 {
				t.Errorf("%s, %s: partial %v, %d files", where, what, repo.Partial, len(repo.FileIDs))
			}
			// The length of the temporary directory's path is part of the cost.
			spent[m.calls] = append(spent[m.calls], what)
		}
		if len(spent) != 1 {
			t.Errorf("%s: the calls for the repository tell what is outside: %v", where, spent)
		}
	}
}

// TestTheRepositorysOwnRulesAreStillMarked: a limit that the repository's own
// entries reach marks it, with a link out of it or without.
func TestTheRepositorysOwnRulesAreStillMarked(t *testing.T) {
	cases := map[string]func(f fixture){
		"entries":                func(f fixture) { f.many(rulesOfApp+"a", 60, "") },
		"depth":                  func(f fixture) { f.mkdir(rulesOfApp + strings.Repeat("d/", maxRuleDepth+1)) },
		"a link to its own docs": func(f fixture) { f.many("code/app/docs", 60, ""); f.link(f.path("code/app/docs"), rulesOfApp+"docs") },
	}
	for name, build := range cases {
		f := newFixture(t)
		f.write(privateDir+"/shared.md", "s")
		f.link(f.path(privateDir), rulesOfApp+"0")
		build(f)
		report, _ := f.discoverSet(func(c *collector) { c.maxEntries = 50 })
		if !report.Repos[0].Partial {
			t.Errorf("%s: not partial", name)
		}
		f.file(report, rulesOfApp+"0/shared.md")
	}
}

// TestWorkOutsideIsBounded: all the linked directories of a scope share one limit
// of entries and one budget, and the repository's own rules are listed whatever
// they use up.
func TestWorkOutsideIsBounded(t *testing.T) {
	f := newFixture(t)
	f.write(rulesOfApp+"own.md", "o")
	f.write("code/app/sub/.claude/rules/own.md", "o")
	for i := range 4 {
		dir := fmt.Sprintf("%s/%d", privateDir, i)
		f.many(dir, 30, strings.Repeat("x", 60))
		f.link(f.path(dir), fmt.Sprintf("%s%d", rulesOfApp, i))
		f.link(f.path(dir), fmt.Sprintf("code/app/sub/.claude/rules/%d", i))
	}
	cases := map[string]struct {
		set     func(c *collector)
		entries int
		over    bool
	}{
		"in full": {func(*collector) {}, 240, false},
		"entries": {func(c *collector) { c.maxEntries = 50 }, 50, false},
		"budget":  {func(c *collector) { c.budget = 1 << 15 }, 239, true},
	}
	for name, tc := range cases {
		var c *collector
		report, _ := f.discoverSet(func(made *collector) { c = made; tc.set(made) })
		out := c.cur.outside
		if out.entries > tc.entries || !tc.over && out.entries != tc.entries || out.m.over() != tc.over {
			t.Errorf("%s: %d entries, over %v", name, out.entries, out.m.over())
		}
		if out.m.spent > c.budget/outsideShare {
			t.Errorf("%s: spent %d", name, out.m.spent)
		}
		if repo := report.Repos[0]; repo.Partial || len(repo.FileIDs) != 2 {
			t.Errorf("%s: partial %v, %d files", name, repo.Partial, len(repo.FileIDs))
		}
	}
}

// TestALinkBackIntoTheRulesListsThemOnce: the repository's own directories are
// looked through before those outside, which may lead back to them.
func TestALinkBackIntoTheRulesListsThemOnce(t *testing.T) {
	f := newFixture(t)
	f.write(rulesOfApp+"m/own.md", "o")
	f.write(privateDir+"/shared.md", "s")
	f.link(f.path(rulesOfApp+"m"), privateDir+"/back")
	f.link(f.path(privateDir), rulesOfApp+"a")
	c := f.collector(t.Context())
	got := c.markdownFiles(c.scoped(f.repo, "app"), f.path("code/app/.claude/rules"), markdownSuffix)
	want := []string{f.path(rulesOfApp + "m/own.md"), f.path(rulesOfApp + "a/shared.md")}
	if !slices.Equal(got, want) {
		t.Errorf("files = %q, want %q", got, want)
	}
}

// TestTheUsersOwnLinksAreMarked: the user chose where they lead, so what they
// leave out is marked, unless a repository's link is on the way.
func TestTheUsersOwnLinksAreMarked(t *testing.T) {
	for _, byRepo := range []bool{false, true} {
		f := newFixture(t)
		f.many(privateDir, 20, ".pdf")
		target := f.path(privateDir)
		if byRepo {
			f.link(target, "code/app/shared")
			target = f.path("code/app/shared")
		}
		f.link(target, ".claude/rules/z")
		report, _ := f.discoverSet(func(c *collector) { c.maxEntries = 10 })
		if report.UserPartial == byRepo {
			t.Errorf("through a repository %v: partial %v", byRepo, report.UserPartial)
		}
	}
}

// TestADirectoryOutsideThatCannotBeReadDoesNotShow: it looks like an empty one.
func TestADirectoryOutsideThatCannotBeReadDoesNotShow(t *testing.T) {
	f := newFixture(t)
	f.mkdir(privateDir)
	f.link(f.path(privateDir), rulesOfApp+"z")
	if err := os.Chmod(f.path(privateDir), 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(f.path(privateDir), 0o700) })
	if f.untimed().Repos[0].Partial {
		t.Error("partial")
	}
}

// TestTimeOutsideIsApart: time that passes on one of a scope's two meters is not
// taken from the other.
func TestTimeOutsideIsApart(t *testing.T) {
	f := newFixture(t)
	c := f.collector(t.Context())
	now := testNow
	c.clock = func() time.Time { return now }
	s := c.scoped(f.repo, "app")
	whole := time.Duration(c.budget) * unitTime
	spend := func(name string) {
		if !c.m.spend(clockEvery) {
			t.Errorf("%s: out of time", name)
		}
	}
	spend("own, at first")
	for range 3 {
		now = now.Add(whole / 8)
		c.apart(s, func() {
			spend("outside")
			now = now.Add(whole / outsideShare / 4)
			spend("outside, later")
		})
		spend("own")
	}
	c.apart(s, func() {
		now = now.Add(whole)
		if c.m.spend(clockEvery) {
			t.Error("the time outside has no limit")
		}
	})
	spend("own, after the outside ran out")
}

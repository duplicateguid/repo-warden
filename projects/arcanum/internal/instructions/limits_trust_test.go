package instructions

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
)

// spent runs a discovery of the fixture's repository, and returns the report
// with the work the repository took.
func (f fixture) spent() (Report, int) {
	opts := Options{Home: f.home, Repos: []RepoInput{{ID: "app", Path: f.repo}}, Now: func() time.Time { return testNow }}
	c := newCollector(context.Background(), opts.withDefaults())
	report := c.discover()
	return report, c.m.spent
}

// chainOfRepos makes hops repositories with long paths below the fixture's
// own, each with a link named name to the same name in the next, and the last
// to target. It returns the path of the first link.
func (f fixture) chainOfRepos(hops int, name, target string) string {
	base := "code/app/v/" + strings.Repeat(strings.Repeat("d", 200)+"/", 3)
	for i := range hops {
		dir := fmt.Sprintf("%sr%02d", base, i)
		f.write(dir+"/.git/HEAD", "x")
		next := target
		if i < hops-1 {
			next = fmt.Sprintf("../r%02d/%s", i+1, name)
		}
		f.link(next, dir+"/"+name)
	}
	return f.path(base + "r00/" + name)
}

// TestATrustIsNumberedOnce: the rights an import was reached with are told
// apart by a number, found by paying for each root's bytes, and not by a text
// made of every root for every import.
func TestATrustIsNumberedOnce(t *testing.T) {
	c := newCollector(context.Background(), Options{Home: t.TempDir()}.withDefaults())
	c.begin(newScope(t.TempDir(), "app"))
	long := strings.Repeat("r", 4000)
	one := trust{roots: []string{"/a", long}}
	other := trust{roots: []string{"/a", long + "x"}}
	first, ok := c.trustID(one)
	if !ok {
		t.Fatal("no budget")
	}
	before := c.m.spent
	var again, second int
	used := allocated(func() {
		again, _ = c.trustID(one)
		second, _ = c.trustID(other)
	})
	if again != first || second == first {
		t.Errorf("ids %d, %d and %d", first, again, second)
	}
	if spent := c.m.spent - before; spent < 2*len(long)/rootShare {
		t.Errorf("two lookups of 4000-byte roots spent %d", spent)
	}
	if used > 3*uint64(len(long)) {
		t.Errorf("allocated %d bytes", used)
	}
	c.m = newMeter(1)
	if _, ok := c.trustID(trust{roots: []string{long}}); ok {
		t.Error("numbered without budget")
	}
}

// TestAChainOfRepositoriesIsCutShort: a path that goes through the links of
// more than maxTrustRoots repositories is not followed. Each step of such a
// path would be checked against every one of them.
func TestAChainOfRepositoriesIsCutShort(t *testing.T) {
	for _, hops := range []int{maxTrustRoots - 2, maxTrustRoots + 4} {
		f := newFixture(t)
		f.write("code/app/.git/HEAD", "ref")
		f.write("code/app/end.md", "@z.md\n")
		f.write("code/app/z.md", "z")
		f.link(f.chainOfRepos(hops, "l.md", f.path("code/app/end.md")), "code/app/CLAUDE.md")
		report, spent := f.spent()
		listed := slices.ContainsFunc(report.Files, func(file File) bool { return file.Path() == f.path("code/app/z.md") })
		if short := hops <= maxTrustRoots; listed != short {
			t.Errorf("%d repositories: the import at the end listed = %v", hops, listed)
		}
		if spent > scopeBudget/16 {
			t.Errorf("%d repositories: spent %d", hops, spent)
		}
	}
}

// TestRulesThroughManyRepositoriesArePaidFor: every file in a rules directory
// that is reached through the links of several repositories is checked against
// each of them, and pays for it by the bytes compared.
func TestRulesThroughManyRepositoriesArePaidFor(t *testing.T) {
	const rules = 300
	costs := map[int]int{}
	for _, hops := range []int{0, maxTrustRoots - 1, maxTrustRoots + 4} {
		f := newFixture(t)
		f.write("code/app/.git/HEAD", "ref")
		f.mkdir("code/app/w")
		through := f.path("code/app/w")
		if hops > 0 {
			through = f.chainOfRepos(hops, "l", f.path("code/app/w"))
		}
		f.link(through, "code/app/s")
		for i := range rules {
			f.write(fmt.Sprintf("code/app/w/%d.md", i), "")
			f.link(fmt.Sprintf("../../s/%d.md", i), fmt.Sprintf("code/app/.claude/rules/%d.md", i))
		}
		report, spent := f.spent()
		costs[hops] = spent
		readable := 0
		for _, file := range report.Files {
			if file.readable {
				readable++
			}
		}
		if barred := hops > maxTrustRoots; barred == (readable > 0) {
			t.Errorf("%d repositories: %d files are readable", hops, readable)
		}
	}
	// 600 bytes of path for each of the roots, at rootShare bytes a unit.
	if least := rules * (maxTrustRoots - 1) * 600 / rootShare; costs[maxTrustRoots-1]-costs[0] < least {
		t.Errorf("through %d repositories cost %d, and through none %d: want %d more", maxTrustRoots-1, costs[maxTrustRoots-1], costs[0], least)
	}
	if costs[maxTrustRoots+4] > costs[maxTrustRoots-1] {
		t.Errorf("a barred chain cost %d, more than an allowed one at %d", costs[maxTrustRoots+4], costs[maxTrustRoots-1])
	}
}

// TestLinkTargetsArePaidFor: where a link says it leads is part of the report,
// and is paid for as such.
func TestLinkTargetsArePaidFor(t *testing.T) {
	costs := map[int]int{}
	for _, length := range []int{10, 800} {
		f := newFixture(t)
		f.write("code/app/.git/HEAD", "ref")
		for i := range 50 {
			f.link("/"+strings.Repeat(strings.Repeat("t", length/20)+"/", 20)+"x.md", fmt.Sprintf("code/app/.claude/rules/%d.md", i))
		}
		_, costs[length] = f.spent()
	}
	if least := 50 * 700 * reportCost; costs[800]-costs[10] < least {
		t.Errorf("long targets cost %d and short ones %d: want %d more", costs[800], costs[10], least)
	}
}

// TestPastTheLimitOnRepositoriesIsPartial: a file or a directory of rules that
// is reached through more repositories than are followed leaves its repository
// partial, since what is there was not looked at.
func TestPastTheLimitOnRepositoriesIsPartial(t *testing.T) {
	for _, hops := range []int{maxTrustRoots - 2, maxTrustRoots + 1} {
		past := hops > maxTrustRoots
		f := newFixture(t)
		f.write("code/app/.git/HEAD", "ref")
		f.write("code/app/end.md", "@z.md\n")
		f.write("code/app/z.md", "z")
		f.link(f.chainOfRepos(hops, "l.md", f.path("code/app/end.md")), "code/app/CLAUDE.md")
		if report := f.discover(); report.Repos[0].Partial != past {
			t.Errorf("a file through %d repositories: partial = %v", hops, report.Repos[0].Partial)
		}

		f = newFixture(t)
		f.write("code/app/.git/HEAD", "ref")
		f.write("code/app/w/a.md", "x")
		f.link(f.chainOfRepos(hops, "l", f.path("code/app/w")), "code/app/.claude/rules/sub")
		report := f.discover()
		if report.Repos[0].Partial != past || (len(report.Files) == 0) != past {
			t.Errorf("rules through %d repositories: partial = %v, %d files", hops, report.Repos[0].Partial, len(report.Files))
		}
	}
}

// TestReachingIsCheckedForFewRootsAndPaidFor: a file is checked against each
// repository on its way, for its bytes, and against no more than maxTrustRoots.
func TestReachingIsCheckedForFewRootsAndPaidFor(t *testing.T) {
	c := newCollector(context.Background(), Options{Home: t.TempDir()}.withDefaults())
	c.begin(newScope(t.TempDir(), "app"))
	roots := slices.Repeat([]string{"/a"}, maxTrustRoots)
	before := c.m.spent
	if !c.allReach(roots, "/a/x.md") {
		t.Fatal("a file inside every root is not reached")
	}
	if spent := c.m.spent - before; spent < maxTrustRoots*2*partCost {
		t.Errorf("spent %d for %d roots", spent, maxTrustRoots)
	}
	if c.allReach(append(roots, "/a"), "/a/x.md") {
		t.Error("reached through more roots than are followed")
	}
	c.m = newMeter(1)
	if c.allReach(roots[:1], "/a/x.md") {
		t.Error("reached with nothing left to pay for the check")
	}

	long := strings.Repeat("r", 800)
	next := walk{repos: []string{"/" + long}, holders: []string{"/" + long}}
	if got, want := joinCost(walk{}, next), 2*rootCost("/"+long); got != want {
		t.Errorf("the first link costs %d, want %d", got, want)
	}
	// Each root that is added is compared with those there already.
	held := walk{repos: []string{"/a", "/b"}, holders: []string{"/a"}}
	if got, want := joinCost(held, next), 4*2*rootCost("/"+long); got != want {
		t.Errorf("a link after three roots costs %d, want %d", got, want)
	}
}

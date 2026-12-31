package instructions

import (
	"slices"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

// These tests hold the charges of the work to what they are, to the unit. A
// charge that is dropped breaks no other test, as long as the budget is wide.

// spending is what work charges the meter.
func spending(m *meter, work func()) int {
	before := m.spent
	work()
	return m.spent - before
}

// knownWalk is what following the clean absolute path costs once each name in it
// is known, and is no link.
func knownWalk(path string) int {
	cost := partCost
	for i := 1; i <= len(path); i++ {
		if i == len(path) || path[i] == '/' {
			cost += partCost + partCost + i/lookupShare
		}
	}
	return cost
}

func TestAWalkIsPaidForByThePath(t *testing.T) {
	f := newFixture(t)
	deep := f.path("code/app/" + strings.Repeat(strings.Repeat("d", 100)+"/", 5) + "x")
	f.mkdir("code/app/" + strings.Repeat(strings.Repeat("d", 100)+"/", 5) + "x")
	w := newWalker(newMeter(scopeBudget))
	first := spending(w.m, func() { w.walk(deep) })
	again := spending(w.m, func() { w.walk(deep) })
	if want := knownWalk(deep); again != want {
		t.Errorf("a known path costs %d, want %d", again, want)
	}
	// Each name was looked at, and is remembered.
	looked := 0
	for i := 1; i <= len(deep); i++ {
		if i == len(deep) || deep[i] == '/' {
			looked += callCost + i + keepCost + i
		}
	}
	if first != again+looked {
		t.Errorf("the first walk costs %d, want %d", first, again+looked)
	}
	up := spending(w.m, func() { w.walk(deep + "/..") })
	if want := again + partCost + len(deep)/lookupShare; up != want {
		t.Errorf("one up costs %d, want %d", up, want)
	}
}

// TestAWalkThroughALinkPaysForItsRepositories: the repositories of a link are
// put together with those before it, each compared by its bytes.
func TestAWalkThroughALinkPaysForItsRepositories(t *testing.T) {
	f := newFixture(t)
	f.write("code/app/a.md", "a")
	f.link("a.md", "code/app/l.md")
	c := newCollector(t.Context(), Options{Home: f.home, Repos: []RepoInput{{ID: "app", Path: f.repo}}}.withDefaults())
	c.scoped(f.repo, "app")
	path := f.path("code/app/l.md")
	c.w.walk(path)
	if got, want := spending(c.m, func() { c.w.walk(path) }), knownWalk(path)+2*rootCost(f.repo); got != want {
		t.Errorf("spent %d, want %d", got, want)
	}
}

// TestAWalkKeptToARootPaysForIt: each step is compared with the root.
func TestAWalkKeptToARootPaysForIt(t *testing.T) {
	f := newFixture(t)
	root := f.path(strings.TrimSuffix(strings.Repeat(strings.Repeat("r", 100)+"/", 4), "/"))
	rel := strings.TrimPrefix(root, f.home+"/")
	f.write(rel+"/a", "")
	costs := map[string]int{}
	for _, kept := range []string{"", root} {
		f := newWalker(newMeter(scopeBudget))
		f.root = kept
		costs[kept] = spending(f.m, func() { f.along(walk{resolved: root, dir: true}, "a") })
	}
	if got, want := costs[root]-costs[""], len(root)/lookupShare; got != want {
		t.Errorf("one step within a root costs %d more, want %d", got, want)
	}
}

func TestATrustThatIsKnownIsPaidForByItsRoots(t *testing.T) {
	c := newFixture(t).collector(t.Context())
	c.scoped(t.TempDir(), "app")
	rights := trust{roots: []string{"/a", "/" + strings.Repeat("r", 900)}}
	c.trustID(rights)
	if got, want := spending(c.m, func() { c.trustID(rights) }), rootCost(rights.roots[0])+rootCost(rights.roots[1]); got != want {
		t.Errorf("spent %d, want %d", got, want)
	}
}

// TestAnImportIsPaidForAsPartOfTheReport: its reference and its path stay, and
// without the units for them there is no import.
func TestAnImportIsPaidForAsPartOfTheReport(t *testing.T) {
	f := newFixture(t)
	f.write("code/app/a.md", "a")
	c := f.collector(t.Context())
	c.scoped(f.repo, "app")
	from, path := f.path("code/app/CLAUDE.md"), f.path("code/app/a.md")
	c.importOf(from, "a.md")
	cost := spending(c.m, func() { c.importOf(from, "a.md") })
	if want := knownWalk(path) + keepCost + reportCost*(len("a.md")+len(path)); cost != want {
		t.Errorf("spent %d, want %d", cost, want)
	}
	c.m.limit = c.m.spent + cost - 1
	if _, ok := c.importOf(from, "a.md"); ok {
		t.Error("an import without the units to keep it")
	}
}

// TestAnIncludeIsPaidForBeforeItsPathIsMade: besides what looking for it costs.
func TestAnIncludeIsPaidForBeforeItsPathIsMade(t *testing.T) {
	f := newFixture(t)
	s := testScope(scopeBudget, f.repo)
	const ref = "gone.yml"
	path := f.path("code/app/" + ref)
	s.tasks.includedFile(f.repo, ref)
	want := len(f.repo) + len(ref) + 2*knownWalk(path) + knownWalk(f.repo) + callCost + len(path)
	if got := spending(s.m, func() { s.tasks.includedFile(f.repo, ref) }); got != want {
		t.Errorf("spent %d, want %d", got, want)
	}
}

func TestSmallCharges(t *testing.T) {
	tree := testScope(scopeBudget, newFixture(t).repo).tree
	tree.dirs = []treeDir{{rel: strings.Repeat("d", 200) + "/", files: []string{"a", "b", "c"}}}
	alternatives, ok := newGlob("*.{a,b,c,d,e,f,g,h}")
	if !ok {
		t.Fatal("the glob is refused")
	}
	commas := &yaml.Node{Kind: yaml.ScalarNode, Value: strings.Repeat(",", 500)}
	from := &view{file: &File{}, imports: []Import{{Path: "/" + strings.Repeat("p", 300)}, {Path: "/q"}}}
	cases := []struct {
		name string
		work func(m *meter)
		want int
	}{
		{"the endings of a glob, for a file with none of them", func(m *meter) {
			tree.scope.m = m
			tree.matches(alternatives, "", "", "x.go")
		}, 1 + 8/4},
		{"looking for names in a tree", func(m *meter) {
			tree.scope.m = m
			_, _ = tree.holdsName("", map[string]bool{"x": true})
		}, 1 + 3 + 201/lookupShare},
		{"passing directories that were not looked in", func(m *meter) {
			tree.scope.m = m
			tree.skipped = slices.Repeat([]string{"other/node_modules/"}, 100)
			_, _ = tree.reachesSkipped(alternatives.program, "sub/")
		}, 100},
		{"a name of a task with a star", func(m *meter) {
			_, _ = (&taskDefs{wildcards: []string{"lint-*"}}).matchesWildcard(m, "build")
		}, 1 + len("lint-*") + len("build")},
		{"splitting a text into globs", func(m *meter) { _, _, _ = patternsOf(m, commas) }, 1 + 500},
		{"going through the imports of a file", func(m *meter) {
			(&importSearch{ctx: t.Context(), m: m}).reaches(from)
		}, partCost + 301/lookupShare + partCost},
	}
	for _, tc := range cases {
		m := newMeter(scopeBudget)
		if tc.work(m); m.spent != tc.want {
			t.Errorf("%s costs %d, want %d", tc.name, m.spent, tc.want)
		}
	}
}

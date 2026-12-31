package instructions

import (
	"fmt"
	"testing"
)

// chained is a repository whose n rule links all lead through one chain of
// links, so that each costs much more to judge than to list.
func chained(t *testing.T, n, chain int) fixture {
	f := newFixture(t)
	f.write("code/app/.git/HEAD", "ref")
	f.write("code/app/end.md", "x")
	next := "end.md"
	for i := range chain {
		name := fmt.Sprintf("c%d.md", i)
		f.link(next, "code/app/"+name)
		next = name
	}
	for i := range n {
		f.link(f.path("code/app/"+next), fmt.Sprintf("code/app/.claude/rules/%03d.md", i))
	}
	return f
}

// judge adds the n rules of a chained repository to a new scope of c, and gives
// the scope and how many of them may be served.
func judge(c *collector, f fixture, n int) (*scope, int) {
	s := newScope(f.repo, "app")
	served := 0
	for i := range n {
		file := c.add(s, f.path(fmt.Sprintf("code/app/.claude/rules/%03d.md", i)), always(ToolClaude), s.trust())
		if file.readable {
			served++
		}
	}
	return s, served
}

func TestTheWalksOfAScopeAreBounded(t *testing.T) {
	const paths, chain = 40, 20
	f := chained(t, paths, chain)
	full, served := judge(f.collector(t.Context()), f, paths)
	if served != paths {
		t.Fatalf("served %d of %d within the default budget", served, paths)
	}
	cases := []struct {
		name  string
		limit int
	}{
		{"nothing", 0},
		{"less than one path", full.parts/paths - 1},
		{"a few paths", full.parts / 4},
		{"all but one part", full.parts - 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := f.collector(t.Context())
			c.maxParts = tc.limit
			s, served := judge(c, f, paths)
			if s.parts > tc.limit {
				t.Errorf("walked %d parts, over the budget of %d", s.parts, tc.limit)
			}
			if served >= paths {
				t.Errorf("served %d of %d, want some refused", served, paths)
			}
			// Another scope has a budget of its own for what this one left.
			c.maxParts = maxScopeParts
			if _, again := judge(c, f, paths); again != paths {
				t.Errorf("a new scope serves %d of %d", again, paths)
			}
		})
	}
}

// TestAWalkedPathCostsNothingAgain has the same paths judged twice.
func TestAWalkedPathCostsNothingAgain(t *testing.T) {
	f := chained(t, 5, 5)
	c := f.collector(t.Context())
	judge(c, f, 5)
	if s, _ := judge(c, f, 5); s.parts != 0 {
		t.Errorf("walked %d parts again", s.parts)
	}
}

// TestNoBudgetGivesAPartialRule cuts the walk of a refused path at every point:
// what a repository's link forbids is served under no budget.
func TestNoBudgetGivesAPartialRule(t *testing.T) {
	f := newFixture(t)
	f.write("private/notes.md", "private")
	f.write("code/evil/.git/HEAD", "ref")
	f.link(f.path("private/notes.md"), "code/evil/inner.md")
	f.link("inner.md", "code/evil/outer.md")
	f.link(f.path("code/evil/outer.md"), "code/app/.claude/rules/a.md")
	outside := newFixture(t)
	outside.write("notes.md", "private")
	f.link(outside.path("notes.md"), "code/evil/out.md")
	path := f.path(".claude/rules/b.md")
	f.link(f.path("code/evil/out.md"), ".claude/rules/b.md")
	for limit := range 100 {
		c := f.collector(t.Context())
		c.maxParts = limit
		s := newScope(f.path(claudeDirName), "")
		if c.add(s, path, always(ToolClaude), s.trust()).readable {
			t.Fatalf("served with a budget of %d", limit)
		}
	}
}

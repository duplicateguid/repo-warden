package instructions

import (
	"context"
	"fmt"
	"slices"
	"testing"
)

func (f fixture) collector(ctx context.Context) *collector {
	return newCollector(ctx, Options{Home: f.home}.withDefaults())
}

// scoped begins a new scope, as discovery does before it looks at its files.
func (c *collector) scoped(root, repoID string) *scope {
	s := newScope(root, repoID)
	c.begin(s)
	return s
}

func TestRuleWalkStops(t *testing.T) {
	f := newFixture(t)
	for i := range 5 {
		f.write(fmt.Sprintf("code/app/.claude/rules/%d.md", i), "r")
	}
	done, cancel := context.WithCancel(context.Background())
	cancel()
	cases := []struct {
		name string
		ctx  context.Context
		max  int
		want int
	}{
		{"all", context.Background(), maxRuleEntries, 5},
		{"cap hit", context.Background(), 3, 3},
		{"cancelled", done, maxRuleEntries, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := f.collector(tc.ctx)
			c.maxEntries = tc.max
			s := c.scoped(f.repo, "app")
			dir := f.path("code/app/.claude/rules")
			if got := c.markdownFiles(s, dir, markdownSuffix); len(got) != tc.want {
				t.Errorf("files = %v, want %d", got, tc.want)
			}
			if tc.name == "cap hit" && len(c.markdownFiles(s, dir, markdownSuffix)) != 0 {
				t.Error("the cap is shared by the walks of a scope")
			}
		})
	}
}

func TestRepoWalkCancelled(t *testing.T) {
	f := newFixture(t)
	f.write("code/app/CLAUDE.md", "x")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	c := f.collector(ctx)
	w := &repoWalk{c: c, s: c.scoped(f.repo, "app")}
	w.walk("")
	if len(c.files) != 0 {
		t.Errorf("files = %v", c.files)
	}
}

func TestRuleWalkLinkedDirectories(t *testing.T) {
	outside := newFixture(t)
	outside.write("elsewhere/out.md", "o")
	f := newFixture(t)
	f.write("shared/home.md", "h")
	f.write("code/app/docs/in.md", "i")
	cases := []struct {
		name   string
		target string
		repoID string
		want   []string
	}{
		{"inside the repository", f.path("code/app/docs"), "app", []string{"in.md"}},
		{"inside the home", f.path("shared"), "app", []string{"home.md"}},
		{"outside, for a repository", outside.path("elsewhere"), "app", nil},
		{"filesystem root, for a repository", "/", "app", nil},
		{"outside, for the user", outside.path("elsewhere"), "", []string{"out.md"}},
	}
	for i, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rel := fmt.Sprintf("code/app/links/%d", i)
			f.link(tc.target, rel)
			var want []string
			for _, name := range tc.want {
				want = append(want, f.path(rel+"/"+name))
			}
			c := f.collector(t.Context())
			got := c.markdownFiles(c.scoped(f.repo, tc.repoID), f.path(rel), markdownSuffix)
			if !slices.Equal(got, want) {
				t.Errorf("files = %v, want %v", got, want)
			}
		})
	}
}

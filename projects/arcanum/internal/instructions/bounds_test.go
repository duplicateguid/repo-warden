package instructions

import (
	"context"
	"fmt"
	"strings"
	"testing"
)

// countdown is done after its Err has been asked a number of times, so that a
// test stops work part-way without depending on the clock.
type countdown struct {
	context.Context
	left *int
}

func countdownAfter(t *testing.T, checks int) countdown {
	return countdown{t.Context(), &checks}
}

func (c countdown) Err() error {
	if *c.left <= 0 {
		return context.Canceled
	}
	*c.left--
	return nil
}

// manyImports is a repository whose CLAUDE.md imports n files.
func manyImports(t *testing.T, n int) fixture {
	f := newFixture(t)
	var text strings.Builder
	for i := range n {
		fmt.Fprintf(&text, "@%d.md\n", i)
		f.write(fmt.Sprintf("code/app/%d.md", i), "x")
	}
	f.write("code/app/CLAUDE.md", text.String())
	return f
}

func TestImportsAreBounded(t *testing.T) {
	f := manyImports(t, 20)
	cases := []struct {
		name string
		ctx  context.Context
		max  int
		want int
	}{
		{"all", t.Context(), maxImportsPerScope, 21},
		{"capped", t.Context(), 3, 4},
		{"cancelled while parsing", countdownAfter(t, 5), maxImportsPerScope, 1},
		{"cancelled while following", countdownAfter(t, 26), maxImportsPerScope, 4},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := newCollector(tc.ctx, Options{Home: f.home, Repos: []RepoInput{{ID: "app", Path: f.repo}}}.withDefaults())
			c.maxImports = tc.max
			s := c.scoped(f.repo, "app")
			c.addInstructions(s, f.path("code/app/CLAUDE.md"), always(ToolClaude))
			c.followImports(s)
			if len(c.files) != tc.want {
				t.Errorf("files = %d, want %d", len(c.files), tc.want)
			}
		})
	}
}

func TestPerFileLoopsStop(t *testing.T) {
	f := newFixture(t)
	for _, rel := range []string{
		".claude/rules/a.md", ".copilot/instructions/a.instructions.md",
		"code/app/.claude/rules/a.md", "code/app/.github/instructions/a.instructions.md",
	} {
		f.write(rel, "x")
	}
	done, cancel := context.WithCancel(t.Context())
	cancel()
	c := f.collector(done)
	c.discoverUser()
	w := &repoWalk{c: c, s: c.scoped(f.repo, "app")}
	w.addClaude(f.repo, "", nil)
	w.addCopilot(f.repo, "", nil)
	if len(c.files) != 0 || c.sessions30d(f.repo) != 0 {
		t.Errorf("files = %v", c.files)
	}
}

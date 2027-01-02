package instructions

import (
	"context"
	"os"
	"slices"
	"strings"
	"testing"
	"time"
)

// TestALinkedDirectoryIsListedOnce: by whichever of its names comes first,
// though links lead to it again or back to where they are.
func TestALinkedDirectoryIsListedOnce(t *testing.T) {
	cases := []struct {
		name  string
		file  string
		links map[string]string
		want  string
	}{
		{"two links to one", "docs/in.md", map[string]string{"a": "../../docs", "b": "../../docs"}, "a/in.md"},
		{"a link to itself", ".claude/rules/r.md", map[string]string{"loop": "."}, "r.md"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			f.write("code/app/"+tc.file, "r")
			for rel, target := range tc.links {
				f.link(target, "code/app/.claude/rules/"+rel)
			}
			c := f.collector(t.Context())
			got := c.markdownFiles(c.scoped(f.repo, "app"), f.path("code/app/.claude/rules"), markdownSuffix)
			if want := []string{f.path("code/app/.claude/rules/" + tc.want)}; !slices.Equal(got, want) {
				t.Errorf("files = %v, want %v", got, want)
			}
		})
	}
}

// TestAGlobForLinkedWorktreesIsNotJudged: they are not looked in, so that a
// glob that names them is left alone even while there are none.
func TestAGlobForLinkedWorktreesIsNotJudged(t *testing.T) {
	runRuleCases(t, KindBroken, []ruleCase{
		globCase("linked worktrees", ".claude/worktrees/x/**", nil, "a.go"),
		globCase("beside them", ".claude/other/x/**", missingGlob(".claude/other/x/**"), "a.go"),
	})
}

// TestADirectoryWithADotIsNoImport: its name looks like a file's.
func TestADirectoryWithADotIsNoImport(t *testing.T) {
	f := newFixture(t)
	f.write("code/app/CLAUDE.md", "@./my.d\n")
	f.write("code/app/my.d/x", "")
	r := f.discover()
	if got := f.file(r, "code/app/CLAUDE.md").Imports(); len(got) != 0 {
		t.Errorf("imports = %+v", got)
	}
	if got := findingTexts(r, KindBroken); len(got) != 0 {
		t.Errorf("findings %q", got)
	}
}

// TestCopilotKeepsWhatTheFirstHopAllowed: its limits on which file imports
// apply to the first hop only.
func TestCopilotKeepsWhatTheFirstHopAllowed(t *testing.T) {
	f := newFixture(t)
	f.write("code/app/.github/copilot-instructions.md", "@x.md\n")
	f.write("code/app/.github/x.md", "@y.md\n")
	f.write("code/app/.github/y.md", "y")
	r := f.discover()
	for _, rel := range []string{"x.md", "y.md"} {
		got := r.scopeViews["app"][f.file(r, "code/app/.github/"+rel).ID].tools
		if want := []Tool{ToolCopilot}; !slices.Equal(got, want) {
			t.Errorf("%s tools = %v, want %v", rel, got, want)
		}
	}
}

// TestAnImportThatNoToolFollowsIsNotListed: Copilot, the only reader of its own
// file, follows no absolute path.
func TestAnImportThatNoToolFollowsIsNotListed(t *testing.T) {
	f := newFixture(t)
	f.write("code/app/.github/copilot-instructions.md", "@"+f.path("code/app/x.md")+"\n")
	f.write("code/app/x.md", "x")
	f.absent(f.discover(), "code/app/x.md")
}

// TestAListedFileHasItsSizeAndTime: what the report says of them is the
// file's.
func TestAListedFileHasItsSizeAndTime(t *testing.T) {
	f := newFixture(t)
	content := strings.Repeat("x", 10*bytesPerToken+1)
	f.write("code/app/CLAUDE.md", content)
	modified := testNow.Add(-time.Hour)
	if err := os.Chtimes(f.path("code/app/CLAUDE.md"), modified, modified); err != nil {
		t.Fatal(err)
	}
	got := f.file(f.discover(), "code/app/CLAUDE.md")
	if got.Bytes != int64(len(content)) || got.Tokens != 10 || !got.ModifiedAt.Equal(modified) {
		t.Errorf("bytes %d, tokens %d, modified %v", got.Bytes, got.Tokens, got.ModifiedAt)
	}
}

// TestAFileThatOneImporterMayReadIsReadable: its owner does not use it, one
// repository may read it and another may not. The importers are gone through in
// no fixed order, so the report is made many times.
func TestAFileThatOneImporterMayReadIsReadable(t *testing.T) {
	f := newFixture(t)
	f.write("code/outer/CLAUDE.md", "@b/settings.env\n")
	f.write("code/outer/b/settings.env", "x")
	f.write("code/c/CLAUDE.md", "@../outer/b/settings.env\n")
	for _, id := range []string{"outer", "outer/b", "c"} {
		f.write("code/"+id+"/.git/HEAD", "ref")
	}
	for range 40 {
		r := f.buildRepos(context.Background(), "outer", "outer/b", "c")
		if !f.file(r, "code/outer/b/settings.env").Readable() {
			t.Fatal("not readable")
		}
	}
}

// TestEveryShellTagIsRead: a block with any of them holds commands.
func TestEveryShellTagIsRead(t *testing.T) {
	tags := []string{
		"", "sh", "shell", "bash", "zsh", "fish", "console", "terminal", "shellscript",
		"shellsession", "shell-session", "sh-session", "powershell", "pwsh", "ps1", "cmd", "bat",
	}
	for _, tag := range tags {
		if got := namedTasks("```" + tag + "\ntask a\n```"); !slices.Equal(got, []string{"a"}) {
			t.Errorf("tag %q: tasks %q", tag, got)
		}
	}
}

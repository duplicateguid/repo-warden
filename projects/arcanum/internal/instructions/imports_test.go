package instructions

import (
	"slices"
	"testing"
)

func TestImportChain(t *testing.T) {
	f := newFixture(t)
	f.write("code/app/CLAUDE.md", "@1.md")
	for rel, next := range map[string]string{"1.md": "2.md", "2.md": "3.md", "3.md": "4.md", "4.md": "5.md @1.md", "5.md": ""} {
		f.write("code/app/"+rel, "@"+next)
	}
	r := f.discover()
	f.file(r, "code/app/4.md")
	f.absent(r, "code/app/5.md")
	got := f.file(r, "code/app/1.md").Imports()
	if len(got) != 1 || !got[0].Exists || got[0].Path != f.path("code/app/2.md") {
		t.Errorf("imports = %+v", got)
	}
}

func TestImportCopilotLimits(t *testing.T) {
	f := newFixture(t)
	f.write(".claude/x.md", "x")
	f.write("code/app/CLAUDE.md", "@~/.claude/x.md @../outside.md @in.md")
	f.write("code/outside.md", "o")
	f.write("code/app/in.md", "i")
	f.write("code/app/.claude/rules/r.md", "@../../ruled.md")
	f.write("code/app/ruled.md", "r")
	r := f.discover()
	cases := map[string][]Tool{
		".claude/x.md":      {ToolClaude},
		"code/outside.md":   {ToolClaude},
		"code/app/in.md":    bothTools,
		"code/app/ruled.md": {ToolClaude},
	}
	for rel, want := range cases {
		if got := r.scopeViews["app"][f.file(r, rel).ID].tools; !slices.Equal(got, want) {
			t.Errorf("%s tools = %v, want %v", rel, got, want)
		}
	}
}

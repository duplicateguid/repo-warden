package instructions

import (
	"strings"
	"testing"
	"time"
)

func TestActiveTool(t *testing.T) {
	homes := func(claude, copilot bool) map[Tool]ToolHome {
		return map[Tool]ToolHome{ToolClaude: {Found: claude}, ToolCopilot: {Found: copilot}}
	}
	for _, test := range []struct {
		name       string
		configured Tool
		homes      map[Tool]ToolHome
		want       Tool
	}{
		{name: "unset, both found", homes: homes(true, true), want: ToolClaude},
		{name: "unset, only Copilot found", homes: homes(false, true), want: ToolCopilot},
		{name: "unset, neither found", homes: homes(false, false), want: ToolClaude},
		{name: "Copilot, both found", configured: ToolCopilot, homes: homes(true, true), want: ToolCopilot},
		{name: "Copilot, only Claude found", configured: ToolCopilot, homes: homes(true, false), want: ToolClaude},
		{name: "Claude, only Copilot found", configured: ToolClaude, homes: homes(false, true), want: ToolCopilot},
		{name: "Copilot, neither found", configured: ToolCopilot, homes: homes(false, false), want: ToolCopilot},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := activeTool(test.configured, test.homes); got != test.want {
				t.Errorf("activeTool = %q, want %q", got, test.want)
			}
		})
	}
}

func TestReportActiveTool(t *testing.T) {
	f := newFixture(t)
	f.write(".claude/CLAUDE.md", "# Rules\n")
	f.write(".copilot/copilot-instructions.md", "# Rules\n")
	opts := Options{Home: f.home, AgentTool: ToolCopilot}
	if got := Build(t.Context(), opts).ActiveTool; got != ToolCopilot {
		t.Errorf("ActiveTool = %q, want %q", got, ToolCopilot)
	}
}

func TestActiveToolIsTheReports(t *testing.T) {
	for _, dirs := range [][]string{nil, {claudeDirName}, {copilotDirName}, {claudeDirName, copilotDirName}} {
		for _, configured := range []Tool{"", ToolClaude, ToolCopilot} {
			f := newFixture(t)
			for _, dir := range dirs {
				f.write(dir+"/notes.md", "")
			}
			opts := Options{Home: f.home, AgentTool: configured}
			want := Build(t.Context(), opts).ActiveTool
			if got := ActiveTool(opts); got != want {
				t.Errorf("%q with %q: ActiveTool() = %q, the report has %q", configured, dirs, got, want)
			}
		}
	}
}

func TestFindingTool(t *testing.T) {
	const secret = "key AKIA1234567890ABCDEF\n"
	for _, test := range []struct {
		name  string
		files map[string]string
		kind  Kind
		want  Tool
	}{
		{
			name: "risk in a file only the repository's Claude sessions read", kind: KindRisk, want: ToolClaude,
			files: map[string]string{"code/app/CLAUDE.md": "@~/notes.md\n", "notes.md": secret},
		},
		{name: "risk in a file of Claude's", files: map[string]string{".claude/CLAUDE.md": secret}, kind: KindRisk, want: ToolClaude},
		{name: "risk in a file of Copilot's", files: map[string]string{".copilot/copilot-instructions.md": secret}, kind: KindRisk, want: ToolCopilot},
		{name: "broken in a file of Claude's", files: map[string]string{".claude/CLAUDE.md": "@./gone.md\n"}, kind: KindBroken, want: ToolClaude},
		{
			name: "weight", kind: KindWeight, want: ToolCopilot,
			files: map[string]string{".copilot/copilot-instructions.md": strings.Repeat("x", 9000*bytesPerToken)},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			f := newFixture(t)
			for path, text := range test.files {
				f.write(path, text)
			}
			opts := Options{
				Home: f.home, Repos: []RepoInput{{ID: "app", Path: f.repo}},
				Now: func() time.Time { return testNow },
			}
			requireTool(t, Build(t.Context(), opts).Findings, test.kind, test.want)
		})
	}
}

// requireTool fails unless there are findings of kind, all of them for want.
func requireTool(t *testing.T, findings []Finding, kind Kind, want Tool) {
	t.Helper()
	found := 0
	for _, finding := range findings {
		if finding.Kind != kind {
			continue
		}
		found++
		if finding.Tool != want {
			t.Errorf("%s: Tool = %q, want %q", finding.Text, finding.Tool, want)
		}
	}
	if found == 0 {
		t.Fatalf("no %s finding in %v", kind, findings)
	}
}

func TestOnlyTool(t *testing.T) {
	for _, test := range []struct {
		name  string
		tools []Tool
		want  Tool
	}{
		{name: "none"},
		{name: "one", tools: []Tool{ToolCopilot}, want: ToolCopilot},
		{name: "both", tools: []Tool{ToolClaude, ToolCopilot}},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := onlyTool(test.tools); got != test.want {
				t.Errorf("onlyTool = %q, want %q", got, test.want)
			}
		})
	}
}

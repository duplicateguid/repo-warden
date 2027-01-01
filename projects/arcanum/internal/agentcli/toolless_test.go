package agentcli

import (
	"slices"
	"strings"
	"testing"
)

// The command lines are those that were tried on the CLIs: a flag that is missing
// gives the agent a tool, or the user's hooks or servers.
func TestToollessArgv(t *testing.T) {
	const claudeFlags = `|--tools||--disallowedTools|mcp__*|--strict-mcp-config|--setting-sources||--safe-mode|--disable-slash-commands|--no-session-persistence`
	const copilotFlags = `|--silent|--no-custom-instructions|--available-tools=none_such|--disable-builtin-mcps|--deny-tool=shell|--deny-tool=write|--deny-tool=read|--deny-tool=url|--deny-tool=memory|--sync-session=off|--no-auto-update|--disallow-temp-dir`
	for _, tt := range []struct {
		name  string
		cli   CLI
		model string
		want  string
	}{
		{"claude with its own model", Claude, "", "claude|-p" + claudeFlags},
		{"claude with a model", Claude, "opus", "claude|-p|--model|opus" + claudeFlags},
		{"claude with a flag for a model", Claude, "--tools=Bash", "claude|-p" + claudeFlags},
		{"copilot with a model", Copilot, "gpt-5", "copilot|--model|gpt-5" + copilotFlags},
		{"copilot with an unsafe model", Copilot, "x; id", "copilot|--model|" + Copilot.DefaultModel() + copilotFlags},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := strings.Join(tt.cli.ToollessArgv(tt.model), "|"); got != tt.want {
				t.Errorf("argv = %s\nwant   %s", got, tt.want)
			}
		})
	}
}

func TestToollessEnv(t *testing.T) {
	inherited := []string{
		"HOME=/h", "LC_ALL=C", "https_proxy=p", "PATH=/bin", "PWD=/repo", "AWS_REGION=r", "ANTHROPIC_API_KEY=a", "GH_TOKEN=g",
		// Each of these would undo a flag.
		"CLAUDE_CODE_DISABLE_ATTACHMENTS=0", "CLAUDE_CODE_EXTRA_BODY={}", "CLAUDE_CODE_ENABLE_CFC=1",
		"COPILOT_HOME=/real", "COPILOT_ALLOW_ALL=true", "COPILOT_ALLOW_PROCESS_SPAWN=1",
		"COPILOT_CUSTOM_INSTRUCTIONS_DIRS=/x", "COPILOT_SKILLS_DIRS=/x", "COPILOT_PROVIDER_API_KEY_COMMAND=id",
		"NODE_OPTIONS=--require=x", "BUN_OPTIONS=x", "LD_PRELOAD=x", "OTEL_EXPORTER_OTLP_ENDPOINT=x",
	}
	for cli, want := range map[CLI][]string{
		Claude: {"HOME=/h", "LC_ALL=C", "https_proxy=p", "AWS_REGION=r", "ANTHROPIC_API_KEY=a", "CLAUDE_CODE_DISABLE_ATTACHMENTS=1"},
		Copilot: {"HOME=/h", "LC_ALL=C", "https_proxy=p", "GH_TOKEN=g",
			"COPILOT_HOME=/private", "COPILOT_ALLOW_PROCESS_SPAWN=0", "COPILOT_ALLOW_ALL=false"},
	} {
		if got := cli.ToollessEnv(inherited, "/private"); !slices.Equal(got, want) {
			t.Errorf("%s: env = %q\nwant %q", cli, got, want)
		}
	}
}

// What the user turned off stays off.
func TestToollessEnvKeepsTheOptOuts(t *testing.T) {
	optOuts := []string{
		"DISABLE_TELEMETRY=1", "DISABLE_ERROR_REPORTING=1", "CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC=1",
		"DO_NOT_TRACK=1", "DISABLE_AUTOUPDATER=1",
	}
	for _, cli := range Supported() {
		got := cli.ToollessEnv(optOuts, "/private")
		for _, entry := range optOuts {
			if !slices.Contains(got, entry) {
				t.Errorf("%s: %s was left out", cli, entry)
			}
		}
	}
}

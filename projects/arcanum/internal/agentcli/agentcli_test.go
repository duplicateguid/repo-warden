package agentcli

import (
	"slices"
	"strings"
	"testing"

	"udit.ca/arcanum/internal/copilotmodels"
)

func TestParseAndNormalize(t *testing.T) {
	tests := []struct {
		in     string
		want   CLI
		wantOK bool
	}{
		{"claude", Claude, true},
		{" Copilot ", Copilot, true},
		{"CLAUDE", Claude, true},
		{"", "", false},
		{"cursor", "", false},
	}
	for _, tt := range tests {
		got, ok := Parse(tt.in)
		if got != tt.want || ok != tt.wantOK {
			t.Errorf("Parse(%q) = %q, %v; want %q, %v", tt.in, got, ok, tt.want, tt.wantOK)
		}
	}
	if got := Normalize("cursor"); got != Default {
		t.Errorf("Normalize(unknown) = %q, want %q", got, Default)
	}
	if got := Normalize("copilot"); got != Copilot {
		t.Errorf("Normalize(copilot) = %q, want %q", got, Copilot)
	}
}

func TestSupportedListsDefaultFirst(t *testing.T) {
	got := Supported()
	if len(got) != 2 || got[0] != Default {
		t.Fatalf("Supported() = %v, want the default first", got)
	}
}

func TestCLIMetadata(t *testing.T) {
	if Claude.Label() != "Claude" || Copilot.Label() != "Copilot" {
		t.Errorf("unexpected labels: %q, %q", Claude.Label(), Copilot.Label())
	}
	if Claude.DefaultModel() != ClaudeDefaultModel {
		t.Errorf("Claude.DefaultModel() = %q", Claude.DefaultModel())
	}
	if Copilot.DefaultModel() != copilotmodels.Default {
		t.Errorf("Copilot.DefaultModel() = %q", Copilot.DefaultModel())
	}
	if !strings.Contains(Claude.CoAuthorTrailer(), "Claude <noreply@anthropic.com>") {
		t.Errorf("Claude trailer = %q", Claude.CoAuthorTrailer())
	}
	if !strings.Contains(Copilot.CoAuthorTrailer(), "Copilot <") {
		t.Errorf("Copilot trailer = %q", Copilot.CoAuthorTrailer())
	}
}

func TestSanitizeModel(t *testing.T) {
	tests := []struct {
		cli   CLI
		model string
		want  string
	}{
		{Claude, "opus", "opus"},
		{Claude, "  sonnet ", "sonnet"},
		{Claude, "", ClaudeDefaultModel},
		{Claude, "x; rm -rf /", ClaudeDefaultModel},
		{Claude, "--help", ClaudeDefaultModel},
		{Copilot, "", copilotmodels.Default},
		{Copilot, "$(id)", copilotmodels.Default},
		{Copilot, "gpt-5.6-sol", "gpt-5.6-sol"},
	}
	for _, tt := range tests {
		if got := tt.cli.SanitizeModel(tt.model); got != tt.want {
			t.Errorf("%s.SanitizeModel(%q) = %q, want %q", tt.cli, tt.model, got, tt.want)
		}
	}
}

func TestCommand(t *testing.T) {
	tests := []struct {
		name  string
		cli   CLI
		model string
		want  string
	}{
		{"claude default omits the model flag", Claude, ClaudeDefaultModel, `claude -p "$1" --dangerously-skip-permissions`},
		{"claude with a model", Claude, "opus", `claude -p "$1" --model opus --dangerously-skip-permissions`},
		{"claude unsafe model degrades to default", Claude, "evil; rm -rf /", `claude -p "$1" --dangerously-skip-permissions`},
		{"copilot with a model", Copilot, "auto", `copilot -p "$1" --model auto --allow-all`},
		{"copilot unsafe model degrades to default", Copilot, "evil; rm -rf /", `copilot -p "$1" --model ` + copilotmodels.Default + ` --allow-all`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.cli.Command(tt.model); got != tt.want {
				t.Errorf("Command() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestClaudeModelsReturnsACopy(t *testing.T) {
	models := ClaudeModels()
	if len(models) == 0 || models[0].ID != ClaudeDefaultModel {
		t.Fatalf("ClaudeModels() = %v, want the default first", models)
	}
	models[0].ID = "mutated"
	if ClaudeModels()[0].ID != ClaudeDefaultModel {
		t.Error("ClaudeModels() exposed its backing slice")
	}
}

func TestPromptCommand(t *testing.T) {
	const flags = `--tools "" --setting-sources "" --strict-mcp-config --no-session-persistence`
	tests := []struct {
		name  string
		cli   CLI
		model string
		want  string
	}{
		{"claude default omits the model flag", Claude, ClaudeDefaultModel, `claude -p "$1" ` + flags},
		{"claude with a model", Claude, "haiku", `claude -p "$1" --model haiku ` + flags},
		{"claude unsafe model degrades to default", Claude, "evil; rm -rf /", `claude -p "$1" ` + flags},
		{"copilot with a model", Copilot, "auto", `copilot -p "$1" --model auto --silent --no-custom-instructions`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tt.cli.PromptCommand(tt.model)
			if got != tt.want {
				t.Errorf("PromptCommand() = %q, want %q", got, tt.want)
			}
			if strings.Contains(got, "skip-permissions") || strings.Contains(got, "allow-all") {
				t.Errorf("PromptCommand() = %q must not pre-approve tools", got)
			}
		})
	}
}

func TestSessionArgv(t *testing.T) {
	const (
		prompt = `look at "$1"; then ask`
		id     = "0f8fad5b-d9cb-469f-a165-70867728950e"
	)
	tests := []struct {
		name string
		cli  CLI
		id   string
		want []string
	}{
		{"Claude", Claude, "", []string{"claude", prompt}},
		{"Claude with an id", Claude, id, []string{"claude", "--session-id", id, prompt}},
		{"Copilot", Copilot, "", []string{"copilot", "-i", prompt}},
		// It has no flag for one.
		{"Copilot with an id", Copilot, id, []string{"copilot", "-i", prompt}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.cli.SessionArgv(prompt, tt.id); !slices.Equal(got, tt.want) {
				t.Errorf("SessionArgv() = %q, want %q", got, tt.want)
			}
		})
	}
	if !Claude.HasSessionID() || Copilot.HasSessionID() {
		t.Error("only a session of Claude can be given an id")
	}
	if got := Claude.ResumeArgv(id); !slices.Equal(got, []string{"claude", "--resume", id}) {
		t.Errorf("ResumeArgv() = %q", got)
	}
}

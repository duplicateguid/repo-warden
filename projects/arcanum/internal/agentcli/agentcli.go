// Package agentcli describes the AI coding CLIs arcanum can drive for agent
// workflows such as CVE remediation, and builds the shell command line used to
// invoke each one non-interactively.
//
// Which CLI runs is a user setting (config.yaml `agent_cli`). Everything that
// differs between the supported CLIs (binary name, flags, model handling, the
// commit co-author trailer) lives here so callers never branch on the CLI
// themselves.
//
// Entry points: Parse, Normalize, CLI.Command, CLI.PromptCommand,
// CLI.SessionArgv, CLI.ResumeArgv, and CLI.ToollessArgv with CLI.ToollessEnv.
package agentcli

import (
	"fmt"
	"strings"

	"udit.ca/arcanum/internal/copilotmodels"
)

// CLI identifies a supported AI coding CLI.
type CLI string

const (
	// Claude is Anthropic's Claude Code CLI (`claude`).
	Claude CLI = "claude"
	// Copilot is the GitHub Copilot CLI (`copilot`).
	Copilot CLI = "copilot"
)

// Default is the CLI used when none is configured.
const Default = Claude

// ClaudeDefaultModel is the sentinel that leaves model selection to the Claude
// CLI's own configuration: no --model flag is passed.
const ClaudeDefaultModel = "default"

// Model is a model choice offered for a CLI, with a display label.
type Model struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// claudeModels are the model aliases the Claude CLI accepts for --model. The
// aliases always resolve to the newest model in each family, so this list does
// not need to track version numbers.
var claudeModels = []Model{
	{ID: ClaudeDefaultModel, Name: "CLI default"},
	{ID: "opus", Name: "Opus"},
	{ID: "sonnet", Name: "Sonnet"},
	{ID: "haiku", Name: "Haiku"},
}

// Supported lists every CLI arcanum can drive, default first.
func Supported() []CLI {
	return []CLI{Claude, Copilot}
}

// Parse reports the CLI named by s, ignoring case and surrounding whitespace.
func Parse(s string) (CLI, bool) {
	switch CLI(strings.ToLower(strings.TrimSpace(s))) {
	case Claude:
		return Claude, true
	case Copilot:
		return Copilot, true
	}
	return "", false
}

// Normalize returns the CLI named by s, or Default when s names none.
func Normalize(s string) CLI {
	if cli, ok := Parse(s); ok {
		return cli
	}
	return Default
}

// Label is the human-readable product name.
func (c CLI) Label() string {
	if c == Copilot {
		return "Copilot"
	}
	return "Claude"
}

// DefaultModel is the model used when none is configured for the CLI.
func (c CLI) DefaultModel() string {
	if c == Copilot {
		return copilotmodels.Default
	}
	return ClaudeDefaultModel
}

// CoAuthorTrailer is the git trailer crediting the CLI on commits it produced.
func (c CLI) CoAuthorTrailer() string {
	if c == Copilot {
		return "Co-authored-by: Copilot <223556219+Copilot@users.noreply.github.com>"
	}
	return "Co-authored-by: Claude <noreply@anthropic.com>"
}

// SanitizeModel returns model when it is safe to place on a command line, and
// the CLI's default otherwise. Model identifiers come from user-editable config
// and are interpolated into a shell command, so anything that is not a plain
// identifier is rejected rather than escaped.
func (c CLI) SanitizeModel(model string) string {
	model = strings.TrimSpace(model)
	if model == "" || !copilotmodels.IsValid(model) {
		return c.DefaultModel()
	}
	return model
}

// Command assembles the shell command line that runs the CLI non-interactively
// with every tool pre-approved. The prompt is never interpolated: it is
// referenced as the positional parameter "$1", which bash substitutes verbatim
// without word splitting, globbing, command substitution or variable
// expansion. The model is sanitized here as well, so an unsafe value degrades
// to the default instead of reaching the shell.
func (c CLI) Command(model string) string {
	model = c.SanitizeModel(model)
	if c == Copilot {
		return fmt.Sprintf("copilot -p \"$1\" --model %s --allow-all", model)
	}
	if model == ClaudeDefaultModel {
		return "claude -p \"$1\" --dangerously-skip-permissions"
	}
	return fmt.Sprintf("claude -p \"$1\" --model %s --dangerously-skip-permissions", model)
}

// claudePromptFlags run the Claude CLI as a plain text generator: no built-in
// tools, no MCP servers, no user/project settings (so no hooks) and no saved
// session.
const claudePromptFlags = `--tools "" --setting-sources "" --strict-mcp-config --no-session-persistence`

// PromptCommand assembles the shell command line that asks the CLI one
// question and prints the answer, with no tools approved. It is for short text
// generation (such as suggesting a card label), never for agent workflows. As
// with Command, the prompt is the positional parameter "$1" and the model is
// sanitized.
func (c CLI) PromptCommand(model string) string {
	model = c.SanitizeModel(model)
	if c == Copilot {
		return fmt.Sprintf("copilot -p \"$1\" --model %s --silent --no-custom-instructions", model)
	}
	if model == ClaudeDefaultModel {
		return "claude -p \"$1\" " + claudePromptFlags
	}
	return fmt.Sprintf("claude -p \"$1\" --model %s %s", model, claudePromptFlags)
}

// SessionArgv is the command line of an interactive session that the user takes
// over, with prompt as its first message. It is no shell command: the prompt is
// an argument of its own. No flag is passed besides, so the model, the settings
// and the permission prompts are the user's own, unlike with Command.
//
// The session gets sessionID, a UUID, for ResumeArgv, if that is not empty and
// HasSessionID holds.
func (c CLI) SessionArgv(prompt, sessionID string) []string {
	if c == Copilot {
		return []string{string(Copilot), "-i", prompt}
	}
	if sessionID == "" {
		return []string{string(Claude), prompt}
	}
	return []string{string(Claude), "--session-id", sessionID, prompt}
}

// HasSessionID reports whether a session of the CLI can be given an id, and so be
// resumed by it.
func (c CLI) HasSessionID() bool { return c == Claude }

// ResumeArgv is the command line that goes on with the session that has the id. It
// is for a CLI with HasSessionID only.
func (c CLI) ResumeArgv(sessionID string) []string {
	return []string{string(c), "--resume", sessionID}
}

// ClaudeModels returns the model choices offered for the Claude CLI.
func ClaudeModels() []Model {
	out := make([]Model, len(claudeModels))
	copy(out, claudeModels)
	return out
}

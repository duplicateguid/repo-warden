package agentcli

import (
	"slices"
	"strings"
)

// The Copilot tools that are denied by name, besides none being made available.
var copilotDeniedTools = []string{"shell", "write", "read", "url", "memory"}

// ToollessArgv is the command line that asks the CLI one question, read from
// standard input, with no tool, MCP server, plugin, hook, skill or saved session.
// It is no shell command. It is for text that is not trusted, unlike
// PromptCommand, and holds only together with ToollessEnv and an empty working
// directory of its own: each CLI also takes instructions, hooks and MCP servers
// from where it runs.
func (c CLI) ToollessArgv(model string) []string {
	model = c.SanitizeModel(model)
	if c == Copilot {
		argv := []string{
			string(Copilot), "--model", model, "--silent", "--no-custom-instructions",
			// A name that no tool has. An empty list meant every tool before 1.0.115.
			"--available-tools=none_such", "--disable-builtin-mcps",
		}
		for _, tool := range copilotDeniedTools {
			argv = append(argv, "--deny-tool="+tool)
		}
		return append(argv, "--sync-session=off", "--no-auto-update", "--disallow-temp-dir")
	}
	argv := []string{string(Claude), "-p"}
	if model != ClaudeDefaultModel {
		argv = append(argv, "--model", model)
	}
	return append(argv, "--tools", "", "--disallowedTools", "mcp__*", "--strict-mcp-config",
		"--setting-sources", "", "--safe-mode", "--disable-slash-commands", "--no-session-persistence")
}

// The variables that a tool-less run inherits, in upper case. All others are left
// out, since some undo what the flags say: CLAUDE_CODE_EXTRA_BODY can add tools to
// the request, COPILOT_CUSTOM_INSTRUCTIONS_DIRS and COPILOT_SKILLS_DIRS add
// instructions, COPILOT_PROVIDER_API_KEY_COMMAND runs a command, NODE_OPTIONS and
// BUN_OPTIONS load code, and the OTEL ones can send the prompt elsewhere.
var (
	// toollessEnv is what a program needs to run, to reach the network and, for
	// Copilot, to ask the keyring for its sign-in.
	toollessEnv = []string{
		"HOME", "USER", "LOGNAME", "LANG", "LANGUAGE", "TZ", "TMPDIR",
		"XDG_CONFIG_HOME", "XDG_CACHE_HOME", "XDG_DATA_HOME", "XDG_STATE_HOME", "XDG_RUNTIME_DIR",
		"DBUS_SESSION_BUS_ADDRESS",
		"HTTP_PROXY", "HTTPS_PROXY", "ALL_PROXY", "NO_PROXY",
		"SSL_CERT_FILE", "SSL_CERT_DIR", "NODE_EXTRA_CA_CERTS",
		// The user's opt-outs: each only turns something off.
		"DISABLE_TELEMETRY", "DISABLE_ERROR_REPORTING", "CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC",
		"DO_NOT_TRACK", "DISABLE_AUTOUPDATER",
		// Windows.
		"USERPROFILE", "USERNAME", "APPDATA", "LOCALAPPDATA", "PROGRAMDATA", "TEMP", "TMP",
		"SYSTEMROOT", "SYSTEMDRIVE", "WINDIR", "COMSPEC", "PATHEXT",
	}
	toollessEnvPrefixes = []string{"LC_"}

	// The rest is how the user signs in, and which service answers.
	claudeEnv = []string{
		"CLAUDE_CONFIG_DIR", "CLAUDE_CODE_OAUTH_TOKEN",
		"CLAUDE_CODE_USE_BEDROCK", "CLAUDE_CODE_USE_VERTEX", "CLAUDE_CODE_USE_FOUNDRY",
		"CLAUDE_CODE_SKIP_BEDROCK_AUTH", "CLAUDE_CODE_SKIP_VERTEX_AUTH", "CLAUDE_CODE_SKIP_FOUNDRY_AUTH",
		"CLAUDE_CODE_CLIENT_CERT", "CLAUDE_CODE_CLIENT_KEY", "CLAUDE_CODE_CLIENT_KEY_PASSPHRASE", "CLAUDE_CODE_CERT_STORE",
		"ANTHROPIC_API_KEY", "ANTHROPIC_AUTH_TOKEN", "ANTHROPIC_BASE_URL", "ANTHROPIC_CUSTOM_HEADERS",
		"ANTHROPIC_MODEL", "ANTHROPIC_DEFAULT_OPUS_MODEL", "ANTHROPIC_DEFAULT_SONNET_MODEL", "ANTHROPIC_DEFAULT_HAIKU_MODEL",
		"ANTHROPIC_BEDROCK_BASE_URL", "ANTHROPIC_VERTEX_BASE_URL", "ANTHROPIC_VERTEX_PROJECT_ID",
		"ANTHROPIC_FOUNDRY_API_KEY", "ANTHROPIC_FOUNDRY_BASE_URL", "ANTHROPIC_FOUNDRY_RESOURCE",
		"GOOGLE_APPLICATION_CREDENTIALS", "GOOGLE_CLOUD_PROJECT", "CLOUD_ML_REGION",
	}
	claudeEnvPrefixes = []string{"AWS_", "VERTEX_REGION_"}

	copilotEnv = []string{
		"COPILOT_GITHUB_TOKEN", "GH_TOKEN", "GITHUB_TOKEN", "GH_HOST", "COPILOT_GH_HOST",
		"COPILOT_CACHE_HOME", "COPILOT_SYSTEM_PROXY", "COPILOT_PROXY_KERBEROS", "COPILOT_OFFLINE",
		"COPILOT_PROVIDER_BASE_URL", "COPILOT_PROVIDER_TYPE", "COPILOT_PROVIDER_API_KEY",
		"COPILOT_PROVIDER_BEARER_TOKEN", "COPILOT_PROVIDER_WIRE_API", "COPILOT_PROVIDER_TRANSPORT",
		"COPILOT_PROVIDER_AZURE_API_VERSION", "COPILOT_PROVIDER_MODEL_ID", "COPILOT_PROVIDER_WIRE_MODEL",
		"COPILOT_PROVIDER_MAX_PROMPT_TOKENS", "COPILOT_PROVIDER_MAX_OUTPUT_TOKENS", "COPILOT_PROVIDER_HEADERS",
	}
)

// ToollessEnv is the environment for ToollessArgv: what the CLI needs of inherited,
// and the switches that no flag stands for. home is an empty private directory,
// which Copilot has in place of the user's own, since it contacts the MCP servers
// and runs the hooks that are configured there. The caller adds PATH.
func (c CLI) ToollessEnv(inherited []string, home string) []string {
	names, prefixes := claudeEnv, slices.Concat(toollessEnvPrefixes, claudeEnvPrefixes)
	if c == Copilot {
		names, prefixes = copilotEnv, toollessEnvPrefixes
	}
	var env []string
	for _, entry := range inherited {
		name, _, _ := strings.Cut(entry, "=")
		name = strings.ToUpper(name)
		if slices.Contains(toollessEnv, name) || slices.Contains(names, name) ||
			slices.ContainsFunc(prefixes, func(prefix string) bool { return strings.HasPrefix(name, prefix) }) {
			env = append(env, entry)
		}
	}
	if c == Copilot {
		return append(env, "COPILOT_HOME="+home, "COPILOT_ALLOW_PROCESS_SPAWN=0", "COPILOT_ALLOW_ALL=false")
	}
	// Without it "@" and a path in the prompt become the content of that file, even
	// with no tools.
	return append(env, "CLAUDE_CODE_DISABLE_ATTACHMENTS=1")
}

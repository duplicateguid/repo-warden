package config

import "udit.ca/arcanum/internal/notification"

// DefaultRefreshInterval is the default auto-refresh interval in minutes.
const DefaultRefreshInterval = 30

// DefaultMaxSessionSizeMB is the default per-repo session size limit in MB.
const DefaultMaxSessionSizeMB = 2.0

// DefaultClusterPollInterval is the default cluster health polling interval in seconds.
const DefaultClusterPollInterval = 300

// DefaultZellijReapIntervalMinutes is how often the daemon sweeps for orphaned
// Zellij sessions. Set to 0 or less in config to disable the reaper; a file that
// leaves the key out keeps this default.
const DefaultZellijReapIntervalMinutes = 5

// DefaultZellijReapMinAgeMinutes is the minimum age an orphaned Zellij server
// must reach before it is reaped, guarding against racing a launching session.
const DefaultZellijReapMinAgeMinutes = 2

// DefaultWorktreeStaleAfterDays is how many days after its last commit a
// worktree with unpushed or uncommitted work and no live session is at risk.
const DefaultWorktreeStaleAfterDays = 7

// DefaultFamiliarPollInterval is how often, in seconds, the live agent
// sessions are read.
const DefaultFamiliarPollInterval = 3

// DefaultTheme is the default UI theme, the one the default skin ships with.
const DefaultTheme = "arcanum"

// DefaultPRCacheTTLMinutes is the default cache duration for the cross-repo PR list (2 hours).
const DefaultPRCacheTTLMinutes = 120

// PRLayout is a selectable layout of the Pull Requests list: the baseline
// "current" one, or an alternative treatment (Refined List, Card, and
// Status-Forward Grid).
type PRLayout string

const (
	PRLayoutCurrent PRLayout = "current"
	PRLayoutA       PRLayout = "a"
	PRLayoutB       PRLayout = "b"
	PRLayoutC       PRLayout = "c"
)

// DefaultPRLayout is the default Pull Requests list layout.
const DefaultPRLayout = string(PRLayoutCurrent)

// ValidPRLayouts lists the allowed values for Config.PRLayout.
var ValidPRLayouts = []string{string(PRLayoutCurrent), string(PRLayoutA), string(PRLayoutB), string(PRLayoutC)}

// validPRLayoutSet mirrors ValidPRLayouts as a set for O(1) membership checks
// in NormalizePRLayout, which runs on every config load and update.
var validPRLayoutSet = func() map[string]struct{} {
	m := make(map[string]struct{}, len(ValidPRLayouts))
	for _, v := range ValidPRLayouts {
		m[v] = struct{}{}
	}
	return m
}()

// ValidThemes lists the allowed values for Theme.
var ValidThemes = []string{"tokyo-night", "neon-arcana", "ember-obsidian", "synthwave", "rose-pine", "arcanum", "obligatory-light"}

// DefaultPRDisplay returns PRDisplayFields with all fields enabled.
func DefaultPRDisplay() PRDisplayFields {
	return PRDisplayFields{
		ReviewDecision: true,
		CIStatus:       true,
		DiffStats:      true,
		Age:            true,
		TargetBranch:   true,
		Draft:          true,
	}
}

// DefaultServerPort is the port the server uses when the config names none.
const DefaultServerPort = 8420

func defaultConfig() *Config {
	cfg := &Config{
		ServerPort:                DefaultServerPort,
		ListenAddress:             "127.0.0.1",
		RefreshInterval:           DefaultRefreshInterval,
		MaxSessionSizeMB:          DefaultMaxSessionSizeMB,
		PRDisplay:                 DefaultPRDisplay(),
		ClusterPollInterval:       DefaultClusterPollInterval,
		ZellijReapIntervalMinutes: DefaultZellijReapIntervalMinutes,
		ZellijReapMinAgeMinutes:   DefaultZellijReapMinAgeMinutes,
		WorktreeStaleAfterDays:    DefaultWorktreeStaleAfterDays,
		FamiliarPollInterval:      DefaultFamiliarPollInterval,
		Theme:                     DefaultTheme,
		NotificationPrefs:         notification.DefaultPreferences(),
		PRCacheTTLMinutes:         DefaultPRCacheTTLMinutes,
		PRLayout:                  DefaultPRLayout,
		Appearance:                DefaultAppearance(),
		AgentCLI:                  DefaultAgentCLI,
		Claude:                    ClaudeConfig{Model: DefaultClaudeModel},
		Copilot:                   CopilotConfig{Model: DefaultCopilotModel},
		DailyScan:                 true,
		Instructions:              InstructionsConfig{}.Normalized(),
	}
	useEmptyLists(cfg)
	return cfg
}

// useEmptyLists gives each list that the API always sends an empty value rather
// than nil, which would be sent as null.
func useEmptyLists(cfg *Config) {
	if cfg.Repos == nil {
		cfg.Repos = []RepoEntry{}
	}
	if cfg.ScanRoots == nil {
		cfg.ScanRoots = []string{}
	}
	if cfg.PinnedRepos == nil {
		cfg.PinnedRepos = []string{}
	}
}

// NormalizePRLayout returns layout if it is a recognised PR list layout,
// otherwise it falls back to DefaultPRLayout. This keeps unknown or legacy
// values from leaking into the UI.
func NormalizePRLayout(layout string) string {
	if _, ok := validPRLayoutSet[layout]; ok {
		return layout
	}
	return DefaultPRLayout
}

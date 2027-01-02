package config

import (
	"math"
	"time"

	"udit.ca/arcanum/internal/notification"
)

// Config is the contents of config.yaml, and of GET and PUT /api/config. A field
// marked optional for TypeScript is always sent, but a client may leave it out of
// an update.
type Config struct {
	Repos                     []RepoEntry              `yaml:"repos" json:"repos"`
	ScanRoots                 []string                 `yaml:"scan_roots" json:"scan_roots"`
	PinnedRepos               []string                 `yaml:"pinned_repos" json:"pinned_repos"`
	AutoSyncExcludedRepos     []string                 `yaml:"auto_sync_excluded_repos,omitempty" json:"auto_sync_excluded_repos" ts:"string[] | null,optional"`
	ServerPort                int                      `yaml:"server_port" json:"server_port"`
	ListenAddress             string                   `yaml:"listen_address" json:"listen_address" ts:"-"`
	TLS                       TLSConfig                `yaml:"tls,omitempty" json:"tls,omitempty" ts:"-"`
	AllowedOrigins            []string                 `yaml:"allowed_origins,omitempty" json:"allowed_origins,omitempty" ts:"-"`
	RefreshInterval           int                      `yaml:"refresh_interval" json:"refresh_interval"`
	MaxSessionSizeMB          float64                  `yaml:"max_session_size_mb" json:"max_session_size_mb"`
	TerminalEmulator          string                   `yaml:"terminal_emulator" json:"terminal_emulator"`
	PRDisplay                 PRDisplayFields          `yaml:"pr_display" json:"pr_display"`
	Cantrips                  map[string]Cantrip       `yaml:"cantrips,omitempty" json:"cantrips,omitempty"`
	Codex                     CodexConfig              `yaml:"codex,omitempty" json:"codex,omitempty" ts:"-"`
	ClusterPollInterval       int                      `yaml:"cluster_poll_interval" json:"cluster_poll_interval"`
	ZellijReapIntervalMinutes int                      `yaml:"zellij_reap_interval_minutes" json:"zellij_reap_interval_minutes" ts:"-"`
	ZellijReapMinAgeMinutes   int                      `yaml:"zellij_reap_min_age_minutes" json:"zellij_reap_min_age_minutes" ts:"-"`
	WorktreeStaleAfterDays    int                      `yaml:"worktree_stale_after_days" json:"worktree_stale_after_days" ts:"-"`
	FamiliarPollInterval      int                      `yaml:"familiar_poll_interval" json:"familiar_poll_interval" ts:"-"`
	Theme                     string                   `yaml:"theme" json:"theme"`
	NotificationPrefs         notification.Preferences `yaml:"notification_preferences,omitempty" json:"notification_preferences" ts:"-"`
	AutoUpdate                *bool                    `yaml:"auto_update,omitempty" json:"auto_update,omitempty"`
	PRCacheTTLMinutes         int                      `yaml:"pr_cache_ttl_minutes" json:"pr_cache_ttl_minutes" ts:",optional"`
	PRExpandedView            *bool                    `yaml:"pr_expanded_view,omitempty" json:"pr_expanded_view" ts:",optional"`
	PRLayout                  string                   `yaml:"pr_layout" json:"pr_layout" ts:"PRLayout,optional"`
	Appearance                AppearanceConfig         `yaml:"appearance,omitempty" json:"appearance" ts:",optional"`
	// AgentCLI selects the AI coding CLI arcanum drives for agent workflows
	// such as the Security tab's "Fix CVEs": "claude" (default) or "copilot".
	AgentCLI string        `yaml:"agent_cli,omitempty" json:"agent_cli" ts:"AgentCli,optional"`
	Claude   ClaudeConfig  `yaml:"claude,omitempty" json:"claude" ts:",optional"`
	Copilot  CopilotConfig `yaml:"copilot,omitempty" json:"copilot" ts:",optional"`
	// RepoLabels holds the card label of each repository, keyed by repo path.
	RepoLabels map[string]RepoLabel `yaml:"repo_labels,omitempty" json:"repo_labels,omitempty" ts:"-"`
	// WorktreeAutoPrune makes the scheduled sync and `arc sync` remove landed
	// and orphaned worktrees. Off by default: a removed worktree takes its
	// git-ignored files with it.
	WorktreeAutoPrune bool `yaml:"worktree_auto_prune" json:"worktree_auto_prune" ts:",optional"`
	// DailyScan has the server scan, in the background, each repository whose
	// last security scan is more than a day old. On by default.
	DailyScan bool `yaml:"daily_scan" json:"daily_scan" ts:",optional"`
	// AssistedRebase has a sync of the daemon that stops a rebase on a conflict
	// hand it to the agent of agent_cli instead of aborting it. The result is
	// checked before it is pushed, and rolled back otherwise. Off by default.
	// `arc sync` always rolls back.
	AssistedRebase bool `yaml:"assisted_rebase" json:"assisted_rebase" ts:",optional"`
	// Editor is the command "Open in editor" starts, with any arguments; see
	// EditorArgv. Empty means $VISUAL, then $EDITOR.
	Editor string `yaml:"editor" json:"editor" ts:",optional"`
	// Instructions holds the settings of the instruction files report.
	Instructions InstructionsConfig `yaml:"instructions,omitempty" json:"instructions" ts:",optional"`
	// Jobs holds the settings of the background jobs.
	Jobs JobsConfig `yaml:"jobs,omitempty" json:"jobs" ts:",optional"`
}

// IsAutoUpdateEnabled returns whether auto-update is enabled (defaults to true).
func (c *Config) IsAutoUpdateEnabled() bool {
	if c.AutoUpdate == nil {
		return true
	}
	return *c.AutoUpdate
}

// TLSConfig controls HTTPS certificate settings.
type TLSConfig struct {
	// Enabled is nil when the key is absent, leaving the default to apply.
	Enabled  *bool  `yaml:"enabled,omitempty" json:"enabled"`
	CertFile string `yaml:"cert_file"         json:"cert_file"`
	KeyFile  string `yaml:"key_file"          json:"key_file"`
}

// IsEnabled returns whether TLS is enabled (defaults to true).
func (t TLSConfig) IsEnabled() bool {
	if t.Enabled == nil {
		return true
	}
	return *t.Enabled
}

// ResolveEnabled returns whether TLS should be enabled, taking the runtime
// environment into account. An explicit value in config always wins. When
// unset, TLS defaults to enabled except under WSL, where cross-OS HTTPS trust
// (Linux server, Windows browser) is impractical, so it defaults to HTTP.
func (t TLSConfig) ResolveEnabled(isWSL bool) bool {
	if t.Enabled != nil {
		return *t.Enabled
	}
	return !isWSL
}

// CodexConfig configures the plugin registry source.
type CodexConfig struct {
	Source string `yaml:"source,omitempty" json:"source,omitempty"`
}

// Cantrip defines a lightweight inline script that can be run against repos.
type Cantrip struct {
	Description string `yaml:"description" json:"description"`
	Run         string `yaml:"run"         json:"run"`
	Scope       string `yaml:"scope"       json:"scope"`                          // "all" | "single"
	Group       string `yaml:"group,omitempty"       json:"group,omitempty"`      // UI grouping
	Output      string `yaml:"output,omitempty"      json:"output,omitempty"`     // "silent" | "terminal" (default: "silent")
	Trigger     string `yaml:"trigger,omitempty"     json:"trigger,omitempty"`    // "manual" | "auto" | "badge" (default: "manual")
	Ecosystem   string `yaml:"ecosystem,omitempty"   json:"ecosystem,omitempty"`  // ecosystem tag filter
	Condition   string `yaml:"condition,omitempty"    json:"condition,omitempty"` // shell cmd; exit 0 = show
	Reason      string `yaml:"reason,omitempty"       json:"reason,omitempty"`    // shown in place of the cantrip when the condition fails
	Confirm     bool   `yaml:"confirm,omitempty"      json:"confirm,omitempty"`   // require confirmation
	Detach      bool   `yaml:"detach,omitempty"       json:"detach,omitempty"`    // fire-and-forget; don't wait for exit
	Repos       string `yaml:"repos,omitempty"       json:"repos,omitempty"`      // glob filter on repo names
	Core        bool   `yaml:"-"                      json:"core,omitempty"`      // true for built-in cantrips
}

// PRDisplayFields controls which optional fields appear in the PR badge.
// All fields default to true.
type PRDisplayFields struct {
	ReviewDecision bool `yaml:"review_decision" json:"review_decision"`
	CIStatus       bool `yaml:"ci_status" json:"ci_status"`
	DiffStats      bool `yaml:"diff_stats" json:"diff_stats"`
	Age            bool `yaml:"age" json:"age"`
	TargetBranch   bool `yaml:"target_branch" json:"target_branch"`
	Draft          bool `yaml:"draft" json:"draft"`
}

// WorktreeStaleAfter returns the configured at-risk age of a worktree, falling
// back to the default when unset or not positive.
func (c *Config) WorktreeStaleAfter() time.Duration {
	days := c.WorktreeStaleAfterDays
	if days <= 0 {
		days = DefaultWorktreeStaleAfterDays
	}
	return time.Duration(days) * 24 * time.Hour
}

// RefreshEvery returns how often the scheduled sync runs, or 0 when it is off.
// An interval too long for a time.Duration is the longest one there is.
func (c *Config) RefreshEvery() time.Duration {
	minutes := time.Duration(max(c.RefreshInterval, 0))
	return min(minutes, math.MaxInt64/time.Minute) * time.Minute
}

// FamiliarPollEvery returns the configured session polling interval, falling
// back to the default when unset or not positive.
func (c *Config) FamiliarPollEvery() time.Duration {
	seconds := c.FamiliarPollInterval
	if seconds <= 0 {
		seconds = DefaultFamiliarPollInterval
	}
	return time.Duration(seconds) * time.Second
}

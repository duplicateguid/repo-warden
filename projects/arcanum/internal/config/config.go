package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
	"udit.ca/arcanum/internal/agentcli"
	"udit.ca/arcanum/internal/copilotmodels"
	"udit.ca/arcanum/internal/notification"
)

// ErrLoadFmt is the format string used when config loading fails.
const ErrLoadFmt = "loading config: %w"

// ErrBlankConfig reports a config file that exists but holds nothing yet, as
// one caught while another program is rewriting it.
var ErrBlankConfig = errors.New("config file is empty")

type Config struct {
	Repos                     []RepoEntry              `yaml:"repos" json:"repos"`
	ScanRoots                 []string                 `yaml:"scan_roots" json:"scan_roots"`
	PinnedRepos               []string                 `yaml:"pinned_repos" json:"pinned_repos"`
	AutoSyncExcludedRepos     []string                 `yaml:"auto_sync_excluded_repos,omitempty" json:"auto_sync_excluded_repos"`
	ServerPort                int                      `yaml:"server_port" json:"server_port"`
	ListenAddress             string                   `yaml:"listen_address" json:"listen_address"`
	TLS                       TLSConfig                `yaml:"tls,omitempty" json:"tls,omitempty"`
	AllowedOrigins            []string                 `yaml:"allowed_origins,omitempty" json:"allowed_origins,omitempty"`
	RefreshInterval           int                      `yaml:"refresh_interval" json:"refresh_interval"`
	MaxSessionSizeMB          float64                  `yaml:"max_session_size_mb" json:"max_session_size_mb"`
	TerminalEmulator          string                   `yaml:"terminal_emulator" json:"terminal_emulator"`
	PRDisplay                 PRDisplayFields          `yaml:"pr_display" json:"pr_display"`
	Cantrips                  map[string]Cantrip       `yaml:"cantrips,omitempty" json:"cantrips,omitempty"`
	Codex                     CodexConfig              `yaml:"codex,omitempty" json:"codex,omitempty"`
	ClusterPollInterval       int                      `yaml:"cluster_poll_interval" json:"cluster_poll_interval"`
	ZellijReapIntervalMinutes int                      `yaml:"zellij_reap_interval_minutes" json:"zellij_reap_interval_minutes"`
	ZellijReapMinAgeMinutes   int                      `yaml:"zellij_reap_min_age_minutes" json:"zellij_reap_min_age_minutes"`
	WorktreeStaleAfterDays    int                      `yaml:"worktree_stale_after_days" json:"worktree_stale_after_days"`
	FamiliarPollInterval      int                      `yaml:"familiar_poll_interval" json:"familiar_poll_interval"`
	Theme                     string                   `yaml:"theme" json:"theme"`
	NotificationPrefs         notification.Preferences `yaml:"notification_preferences,omitempty" json:"notification_preferences"`
	AutoUpdate                *bool                    `yaml:"auto_update,omitempty" json:"auto_update,omitempty"`
	PRCacheTTLMinutes         int                      `yaml:"pr_cache_ttl_minutes" json:"pr_cache_ttl_minutes"`
	PRExpandedView            *bool                    `yaml:"pr_expanded_view,omitempty" json:"pr_expanded_view"`
	PRLayout                  string                   `yaml:"pr_layout" json:"pr_layout"`
	Appearance                AppearanceConfig         `yaml:"appearance,omitempty" json:"appearance"`
	// AgentCLI selects the AI coding CLI arcanum drives for agent workflows
	// such as the Security tab's "Fix CVEs": "claude" (default) or "copilot".
	AgentCLI string        `yaml:"agent_cli,omitempty" json:"agent_cli"`
	Claude   ClaudeConfig  `yaml:"claude,omitempty" json:"claude"`
	Copilot  CopilotConfig `yaml:"copilot,omitempty" json:"copilot"`
	// RepoLabels holds the card label of each repository, keyed by repo path.
	RepoLabels map[string]RepoLabel `yaml:"repo_labels,omitempty" json:"repo_labels,omitempty"`
	// WorktreeAutoPrune makes the scheduled sync and `arc sync` remove landed
	// and orphaned worktrees. Off by default: a removed worktree takes its
	// git-ignored files with it.
	WorktreeAutoPrune bool `yaml:"worktree_auto_prune" json:"worktree_auto_prune"`
}

// RepoLabel is the short line shown under a repository's name on a Tarot card.
// Custom is typed by the user and wins; Suggested was written by the AI CLI.
type RepoLabel struct {
	Custom    string `yaml:"custom,omitempty" json:"custom"`
	Suggested string `yaml:"suggested,omitempty" json:"suggested"`
}

// IsEmpty reports whether the label carries neither a custom nor a suggested text.
func (l RepoLabel) IsEmpty() bool {
	return l.Custom == "" && l.Suggested == ""
}

// RepoLabel returns the stored label for a repo path, or the zero label.
func (c *Config) RepoLabel(repoPath string) RepoLabel {
	return c.RepoLabels[repoPath]
}

// SetRepoLabel stores a repo's label, dropping the entry when it is empty. The
// map is replaced, not mutated, so a copy of the Config taken earlier keeps its
// own labels.
func (c *Config) SetRepoLabel(repoPath string, label RepoLabel) {
	next := make(map[string]RepoLabel, len(c.RepoLabels)+1)
	for k, v := range c.RepoLabels {
		next[k] = v
	}
	if label.IsEmpty() {
		delete(next, repoPath)
	} else {
		next[repoPath] = label
	}
	if len(next) == 0 {
		next = nil
	}
	c.RepoLabels = next
}

// ClaudeConfig holds the Claude CLI settings arcanum uses when it drives agent
// workflows on the user's behalf.
type ClaudeConfig struct {
	// Model is passed to the Claude CLI as --model: an alias such as "opus" or
	// "sonnet", or a full model id. "default" passes no flag at all, leaving
	// the choice to the CLI's own configuration.
	Model string `yaml:"model,omitempty" json:"model"`
}

// DefaultAgentCLI is the agent CLI used when none is configured.
const DefaultAgentCLI = string(agentcli.Default)

// DefaultClaudeModel is the Claude model used when none is configured.
const DefaultClaudeModel = agentcli.ClaudeDefaultModel

// GetAgentCLI returns the configured agent CLI, falling back to the default
// when it is unset or names an unsupported CLI.
func (c *Config) GetAgentCLI() agentcli.CLI {
	return agentcli.Normalize(c.AgentCLI)
}

// ClaudeModel returns the configured Claude model, falling back to the default
// when unset.
func (c *Config) ClaudeModel() string {
	if c.Claude.Model == "" {
		return DefaultClaudeModel
	}
	return c.Claude.Model
}

// CopilotConfig holds the Copilot CLI settings arcanum uses when it drives
// agent workflows on the user's behalf.
type CopilotConfig struct {
	// Model is the AI model arcanum passes to the Copilot CLI when it drives
	// agent workflows. It must be one of the models the installed CLI actually
	// offers; "auto" delegates the choice to the CLI. A model that is no longer
	// offered is auto-corrected at runtime to the newest model in the same
	// family.
	Model string `yaml:"model,omitempty" json:"model"`
}

// DefaultCopilotModel is the model used when none is configured. Agent work
// such as CVE remediation benefits from a high-capability model, so this pins
// one rather than deferring to "auto".
const DefaultCopilotModel = copilotmodels.Default

// CopilotModel returns the configured Copilot model, falling back to the
// default when unset.
func (c *Config) CopilotModel() string {
	if c.Copilot.Model == "" {
		return DefaultCopilotModel
	}
	return c.Copilot.Model
}

// AppearanceConfig controls the font family and font size for the three
// distinct typographic surfaces of the dashboard: the general UI (sans),
// code/log output panes (monospace), and the integrated terminal.
//
// Font values are catalog identifiers resolved to concrete font-family
// stacks on the client; sizes are in pixels. Zero values mean "unset" and
// fall back to the Default* constants via the getter methods.
type AppearanceConfig struct {
	UIFont           string `yaml:"ui_font,omitempty" json:"ui_font"`
	UIFontSize       int    `yaml:"ui_font_size,omitempty" json:"ui_font_size"`
	CodeFont         string `yaml:"code_font,omitempty" json:"code_font"`
	CodeFontSize     int    `yaml:"code_font_size,omitempty" json:"code_font_size"`
	TerminalFont     string `yaml:"terminal_font,omitempty" json:"terminal_font"`
	TerminalFontSize int    `yaml:"terminal_font_size,omitempty" json:"terminal_font_size"`
	// CardFont and CardFontSize set the typeface of the name, label and
	// numerals on Tarot cards. Empty and zero mean unset.
	CardFont        string `yaml:"card_font,omitempty" json:"card_font"`
	CardFontSize    int    `yaml:"card_font_size,omitempty" json:"card_font_size"`
	SidebarIconSize string `yaml:"sidebar_icon_size,omitempty" json:"sidebar_icon_size"`
	WorkspaceWidth  string `yaml:"workspace_width,omitempty" json:"workspace_width"`
	Density         string `yaml:"density,omitempty" json:"density"`
	// ShowVersion controls whether the resolved repo version is shown on repo
	// cards. Nil means unset and defaults to true via GetShowVersion.
	ShowVersion *bool `yaml:"show_version,omitempty" json:"show_version"`
	// Skin is the id of the overall look of the dashboard. Loading and updating
	// a config always settle it: see NormalizeSkin.
	Skin string `yaml:"skin,omitempty" json:"skin"`
	// CardStyle is the repository card style that Skin replaced. It is still
	// read, to choose the skin when none is set, and is empty otherwise.
	CardStyle string `yaml:"card_style,omitempty" json:"card_style"`
	// LabelCustom, LabelAI and LabelState switch the three sources of a Tarot
	// card's label on or off. The first one that has a text wins, in that
	// order. Nil means unset and defaults to true.
	LabelCustom *bool `yaml:"label_custom,omitempty" json:"label_custom"`
	LabelAI     *bool `yaml:"label_ai,omitempty" json:"label_ai"`
	LabelState  *bool `yaml:"label_state,omitempty" json:"label_state"`
	// BackgroundGlyphs selects the animated background's glyph set: "auto"
	// (arcane with Tarot cards, classic otherwise), "classic" or "arcane".
	BackgroundGlyphs string `yaml:"background_glyphs,omitempty" json:"background_glyphs"`
}

// DefaultBackgroundGlyphs is the background glyph setting used when none is configured.
const DefaultBackgroundGlyphs = "auto"

// GetBackgroundGlyphs returns the configured background glyph set or the default when unset.
func (a AppearanceConfig) GetBackgroundGlyphs() string {
	if a.BackgroundGlyphs == "" {
		return DefaultBackgroundGlyphs
	}
	return a.BackgroundGlyphs
}

// boolOr returns *v, or fallback when v is nil.
func boolOr(v *bool, fallback bool) bool {
	if v == nil {
		return fallback
	}
	return *v
}

// GetLabelCustom reports whether a label typed by the user is shown on Tarot cards.
func (a AppearanceConfig) GetLabelCustom() bool { return boolOr(a.LabelCustom, true) }

// GetLabelAI reports whether a label suggested by the AI CLI is shown on Tarot cards.
func (a AppearanceConfig) GetLabelAI() bool { return boolOr(a.LabelAI, true) }

// GetLabelState reports whether the state title is shown when no other label applies.
func (a AppearanceConfig) GetLabelState() bool { return boolOr(a.LabelState, true) }

// GetUIFont returns the configured UI font id or the default when unset.
func (a AppearanceConfig) GetUIFont() string {
	if a.UIFont == "" {
		return DefaultUIFont
	}
	return a.UIFont
}

// GetUIFontSize returns the configured UI font size or the default when unset.
func (a AppearanceConfig) GetUIFontSize() int {
	if a.UIFontSize == 0 {
		return DefaultUIFontSize
	}
	return a.UIFontSize
}

// GetCodeFont returns the configured code/output font id or the default when unset.
func (a AppearanceConfig) GetCodeFont() string {
	if a.CodeFont == "" {
		return DefaultCodeFont
	}
	return a.CodeFont
}

// GetCodeFontSize returns the configured code/output font size or the default when unset.
func (a AppearanceConfig) GetCodeFontSize() int {
	if a.CodeFontSize == 0 {
		return DefaultCodeFontSize
	}
	return a.CodeFontSize
}

// GetTerminalFont returns the configured terminal font id or the default when unset.
func (a AppearanceConfig) GetTerminalFont() string {
	if a.TerminalFont == "" {
		return DefaultTerminalFont
	}
	return a.TerminalFont
}

// GetTerminalFontSize returns the configured terminal font size or the default when unset.
func (a AppearanceConfig) GetTerminalFontSize() int {
	if a.TerminalFontSize == 0 {
		return DefaultTerminalFontSize
	}
	return a.TerminalFontSize
}

// GetCardFont returns the configured Tarot card font id or the default when unset.
func (a AppearanceConfig) GetCardFont() string {
	if a.CardFont == "" {
		return DefaultCardFont
	}
	return a.CardFont
}

// GetCardFontSize returns the configured Tarot card name size or the default when unset.
func (a AppearanceConfig) GetCardFontSize() int {
	if a.CardFontSize == 0 {
		return DefaultCardFontSize
	}
	return a.CardFontSize
}

// GetSidebarIconSize returns the configured sidebar icon size or the default when unset.
func (a AppearanceConfig) GetSidebarIconSize() string {
	if a.SidebarIconSize == "" {
		return DefaultSidebarIconSize
	}
	return a.SidebarIconSize
}

// GetWorkspaceWidth returns the configured workspace width preset or the default when unset.
func (a AppearanceConfig) GetWorkspaceWidth() string {
	if a.WorkspaceWidth == "" {
		return DefaultWorkspaceWidth
	}
	return a.WorkspaceWidth
}

// GetDensity returns the configured spacing density or the default when unset.
func (a AppearanceConfig) GetDensity() string {
	if a.Density == "" {
		return DefaultDensity
	}
	return a.Density
}

// skinIDPattern is the shape of a skin id: a lower-case slug of at most 32
// characters.
var skinIDPattern = regexp.MustCompile(`^[a-z][a-z0-9-]{0,31}$`)

// NormalizeSkin returns skin as given if it is shaped like a skin id. The server
// does not list the skins: the dashboard holds them and, for an id it does not
// know, draws its default skin, or the one matching cardStyle when that is set.
// An empty or malformed skin follows cardStyle, the setting skins replaced:
// "tarot" is the Tarot skin and any other value was drawn as Ledger. With neither
// set it returns DefaultSkin.
func NormalizeSkin(skin, cardStyle string) string {
	switch {
	case skinIDPattern.MatchString(skin):
		return skin
	case cardStyle == "":
		return DefaultSkin
	case cardStyle == SkinTarot:
		return SkinTarot
	default:
		return SkinLedger
	}
}

// ReplacedBy returns the appearance an update installs over a: next as a whole,
// with its skin settled. An update naming neither a skin nor a card style keeps
// the skin of a, so a client that knows neither cannot change it.
func (a AppearanceConfig) ReplacedBy(next AppearanceConfig) AppearanceConfig {
	if next.Skin == "" && next.CardStyle == "" {
		next.Skin = a.Skin
	}
	next.Skin = NormalizeSkin(next.Skin, next.CardStyle)
	return next
}

// GetShowVersion returns whether the repo version is shown on cards, defaulting
// to true when unset.
func (a AppearanceConfig) GetShowVersion() bool {
	if a.ShowVersion == nil {
		return DefaultShowVersion
	}
	return *a.ShowVersion
}

// DefaultAppearance returns an AppearanceConfig populated with default values.
func DefaultAppearance() AppearanceConfig {
	return AppearanceConfig{
		UIFont:           DefaultUIFont,
		UIFontSize:       DefaultUIFontSize,
		CodeFont:         DefaultCodeFont,
		CodeFontSize:     DefaultCodeFontSize,
		TerminalFont:     DefaultTerminalFont,
		TerminalFontSize: DefaultTerminalFontSize,
		CardFont:         DefaultCardFont,
		CardFontSize:     DefaultCardFontSize,
		SidebarIconSize:  DefaultSidebarIconSize,
		WorkspaceWidth:   DefaultWorkspaceWidth,
		Density:          DefaultDensity,
		ShowVersion:      func() *bool { b := DefaultShowVersion; return &b }(),
		Skin:             DefaultSkin,
	}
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

// RepoEntry holds a tracked repository path and its detected metadata.
type RepoEntry struct {
	Path           string              `yaml:"path"                      json:"path"`
	Ecosystems     []string            `yaml:"ecosystems,omitempty"      json:"ecosystems,omitempty"`
	EcosystemPaths map[string][]string `yaml:"ecosystem_paths,omitempty" json:"ecosystemPaths,omitempty"`
}

// UnmarshalYAML allows a RepoEntry to be unmarshaled from either a plain
// string (legacy format) or a mapping (new format).
func (r *RepoEntry) UnmarshalYAML(value *yaml.Node) error {
	if value.Kind == yaml.ScalarNode {
		r.Path = value.Value
		return nil
	}
	// Alias avoids infinite recursion.
	type plain RepoEntry
	return value.Decode((*plain)(r))
}

// UnmarshalJSON allows a RepoEntry to be unmarshaled from either a plain
// JSON string (legacy API format) or an object (new format).
func (r *RepoEntry) UnmarshalJSON(data []byte) error {
	// Try plain string first.
	var s string
	if json.Unmarshal(data, &s) == nil {
		r.Path = s
		return nil
	}
	// Fall back to object.
	type plain RepoEntry
	return json.Unmarshal(data, (*plain)(r))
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
	Reason      string `yaml:"reason,omitempty"       json:"reason,omitempty"`    // shown when the condition fails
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

func defaultConfigPath() string {
	return filepath.Join(ConfigDir(), "config.yaml")
}

// ConfigDir returns the path to the arcanum configuration directory.
func ConfigDir() string {
	home, err := os.UserHomeDir()
	if err != nil {
		home = "."
	}

	configDir := os.Getenv("XDG_CONFIG_HOME")
	if configDir == "" {
		configDir = filepath.Join(home, ".config")
	}
	return filepath.Join(configDir, "arcanum")
}

// RunesDir returns the path to the rune plugins directory.
func RunesDir() string {
	return filepath.Join(ConfigDir(), "runes")
}

// AspectsDir returns the path to the aspect plugins directory.
func AspectsDir() string {
	return filepath.Join(ConfigDir(), "aspects")
}

// TLSDir returns the path to the TLS certificate directory.
func TLSDir() string {
	return filepath.Join(ConfigDir(), "tls")
}

func Load() (*Config, error) {
	return LoadFrom(defaultConfigPath())
}

// DefaultRefreshInterval is the default auto-refresh interval in minutes.
const DefaultRefreshInterval = 30

// DefaultMaxSessionSizeMB is the default per-repo session size limit in MB.
const DefaultMaxSessionSizeMB = 2.0

// DefaultClusterPollInterval is the default cluster health polling interval in seconds.
const DefaultClusterPollInterval = 300

// DefaultZellijReapIntervalMinutes is how often the daemon sweeps for orphaned
// Zellij sessions. Set to 0 in config to disable the reaper.
const DefaultZellijReapIntervalMinutes = 5

// DefaultZellijReapMinAgeMinutes is the minimum age an orphaned Zellij server
// must reach before it is reaped, guarding against racing a launching session.
const DefaultZellijReapMinAgeMinutes = 2

// DefaultWorktreeStaleAfterDays is how many days after its last commit a
// worktree with unpushed or uncommitted work and no live session is at risk.
const DefaultWorktreeStaleAfterDays = 7

// WorktreeStaleAfter returns the configured at-risk age of a worktree, falling
// back to the default when unset or not positive.
func (c *Config) WorktreeStaleAfter() time.Duration {
	days := c.WorktreeStaleAfterDays
	if days <= 0 {
		days = DefaultWorktreeStaleAfterDays
	}
	return time.Duration(days) * 24 * time.Hour
}

// DefaultFamiliarPollInterval is how often, in seconds, the live agent
// sessions are read.
const DefaultFamiliarPollInterval = 3

// FamiliarPollEvery returns the configured session polling interval, falling
// back to the default when unset or not positive.
func (c *Config) FamiliarPollEvery() time.Duration {
	seconds := c.FamiliarPollInterval
	if seconds <= 0 {
		seconds = DefaultFamiliarPollInterval
	}
	return time.Duration(seconds) * time.Second
}

// DefaultTheme is the default UI theme, the one the default skin ships with.
const DefaultTheme = "arcanum"

// DefaultPRCacheTTLMinutes is the default cache duration for the cross-repo PR list (2 hours).
const DefaultPRCacheTTLMinutes = 120

// Appearance defaults for font family ids and pixel sizes across the three
// configurable surfaces (UI / code & output / terminal).
const (
	// DefaultUIFont is the default general-UI (sans) font id: Inter, which ships with the dashboard.
	DefaultUIFont = "inter"
	// DefaultUIFontSize is the default UI font size in pixels.
	DefaultUIFontSize = 16
	// DefaultCodeFont is the default code/output (monospace) font id.
	DefaultCodeFont = "jetbrains-mono"
	// DefaultCodeFontSize is the default code/output font size in pixels.
	DefaultCodeFontSize = 13
	// DefaultTerminalFont is the default integrated-terminal font id.
	DefaultTerminalFont = "jetbrains-mono"
	// DefaultTerminalFontSize is the default terminal font size in pixels.
	DefaultTerminalFontSize = 13
	// DefaultCardFont is the default Tarot card font id: IM Fell English,
	// which the dashboard bundles.
	DefaultCardFont = "im-fell"
	// DefaultCardFontSize is the default Tarot card name size in pixels.
	DefaultCardFontSize = 18
	// DefaultSidebarIconSize is the default floating-sidebar icon scale.
	DefaultSidebarIconSize = "small"
	// DefaultWorkspaceWidth is the default content-panel width preset.
	DefaultWorkspaceWidth = "comfortable"
	// DefaultDensity is the default spacing density for lists, grids, and cards.
	DefaultDensity = "comfortable"
	// DefaultShowVersion is the default for showing the repo version on cards.
	DefaultShowVersion = true
)

// Skin ids, the overall looks of the dashboard. Any skin works with any theme.
const (
	// SkinLedger is the wide-card look arcanum had before skins.
	SkinLedger = "ledger"
	// SkinTarot draws the dashboard as printed tarot cards.
	SkinTarot = "tarot"
	// DefaultSkin is the skin used when none is configured.
	DefaultSkin = SkinTarot
)

// DefaultPRLayout is the default Pull Requests list layout.
const DefaultPRLayout = "current"

// ValidPRLayouts lists the allowed values for PRLayout: the baseline "current"
// layout plus the three alternative treatments (Refined List, Card, and
// Status-Forward Grid).
var ValidPRLayouts = []string{"current", "a", "b", "c"}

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

func LoadFrom(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return defaultConfig(), nil
		}
		return nil, err
	}
	return parse(data)
}

// Reload re-reads the config file of a running process. See ReloadFrom.
func Reload() (*Config, error) {
	return ReloadFrom(defaultConfigPath())
}

// ReloadFrom is LoadFrom for a process that already holds a config: a missing
// or blank file is an error, because answering it with the defaults would
// replace the live settings with them.
func ReloadFrom(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if len(bytes.TrimSpace(data)) == 0 {
		return nil, ErrBlankConfig
	}
	return parse(data)
}

func defaultConfig() *Config {
	return &Config{
		ServerPort:                8420,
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
	}
}

// parse applies the contents of a config file on top of the defaults.
func parse(data []byte) (*Config, error) {
	cfg := defaultConfig()
	clearSeededNotificationPrefs(cfg)
	clearSeededSkin(cfg)

	if err := yaml.Unmarshal(data, cfg); err != nil {
		return nil, err
	}

	if cfg.ServerPort == 0 {
		cfg.ServerPort = 8420
	}

	// A missing key (zero value) means "use the default"; set a negative value
	// to disable the reaper. This keeps the reaper on for pre-existing configs.
	if cfg.ZellijReapIntervalMinutes == 0 {
		cfg.ZellijReapIntervalMinutes = DefaultZellijReapIntervalMinutes
	}
	if cfg.ZellijReapMinAgeMinutes == 0 {
		cfg.ZellijReapMinAgeMinutes = DefaultZellijReapMinAgeMinutes
	}

	cfg.PRLayout = NormalizePRLayout(cfg.PRLayout)
	cfg.Appearance.Skin = NormalizeSkin(cfg.Appearance.Skin, cfg.Appearance.CardStyle)

	if cfg.Copilot.Model == "" {
		cfg.Copilot.Model = DefaultCopilotModel
	}
	cfg.AgentCLI = string(cfg.GetAgentCLI())
	if cfg.Claude.Model == "" {
		cfg.Claude.Model = DefaultClaudeModel
	}

	return cfg, nil
}

// clearSeededNotificationPrefs prevents the default schema version from hiding
// migrations needed by an older config file. Categories remain seeded so legacy
// global settings can be promoted onto them.
func clearSeededNotificationPrefs(cfg *Config) {
	cfg.NotificationPrefs.SchemaVersion = 0
}

// clearSeededSkin lets the file say whether it names a skin, so that the default
// does not outrank the card_style of a config written before skins.
func clearSeededSkin(cfg *Config) {
	cfg.Appearance.Skin = ""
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

func Save(cfg *Config) error {
	return SaveTo(cfg, defaultConfigPath())
}

func SaveTo(cfg *Config, path string) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}

	data, err := yaml.Marshal(cfg)
	if err != nil {
		return err
	}

	return writeFileAtomic(path, data, 0o644)
}

// AutoSyncExcludedDetail is the sync-result detail reported for a repo that is
// skipped because it is excluded from auto-sync.
const AutoSyncExcludedDetail = "excluded from auto-sync"

// IsAutoSyncExcluded reports whether the repo with the given ID is excluded
// from the scheduled auto-sync and the manual "Sync all".
func (c *Config) IsAutoSyncExcluded(id string) bool {
	return slices.Contains(c.AutoSyncExcludedRepos, id)
}

// RepoPaths returns a string slice of all tracked repo paths.
// This is a convenience helper for call sites that only need paths.
func (c *Config) RepoPaths() []string {
	paths := make([]string, len(c.Repos))
	for i, r := range c.Repos {
		paths[i] = r.Path
	}
	return paths
}

// RepoEcosystemInfo bundles a repo's ecosystem tags and ecosystem-to-paths
// mapping so both can be retrieved from a single path-indexed lookup.
type RepoEcosystemInfo struct {
	Ecosystems []string
	Paths      map[string][]string
}

// RepoEcosystemIndex builds a path-indexed map of ecosystem metadata for every
// tracked repo in a single O(N) pass.
//
// Callers that need ecosystem data for many repos at once (e.g. the list-repos
// handler) should build this index once and look up each path in O(1), instead
// of calling RepoEcosystems / RepoEcosystemPaths per repo — each of which scans
// the whole Repos slice, giving O(N^2) overall.
func (c *Config) RepoEcosystemIndex() map[string]RepoEcosystemInfo {
	index := make(map[string]RepoEcosystemInfo, len(c.Repos))
	for _, r := range c.Repos {
		index[r.Path] = RepoEcosystemInfo{
			Ecosystems: r.Ecosystems,
			Paths:      r.EcosystemPaths,
		}
	}
	return index
}

// RepoEcosystems returns the ecosystem tags for a repo path, or nil.
func (c *Config) RepoEcosystems(repoPath string) []string {
	for _, r := range c.Repos {
		if r.Path == repoPath {
			return r.Ecosystems
		}
	}
	return nil
}

// RepoEcosystemPaths returns the ecosystem-to-paths mapping for a repo, or nil.
func (c *Config) RepoEcosystemPaths(repoPath string) map[string][]string {
	for _, r := range c.Repos {
		if r.Path == repoPath {
			return r.EcosystemPaths
		}
	}
	return nil
}

// SetRepoEcosystems updates the ecosystem tags and paths for a tracked repo.
// Returns true if the repo was found and updated.
func (c *Config) SetRepoEcosystems(repoPath string, ecosystems []string, paths map[string][]string) bool {
	for i, r := range c.Repos {
		if r.Path == repoPath {
			c.Repos[i].Ecosystems = ecosystems
			c.Repos[i].EcosystemPaths = paths
			return true
		}
	}
	return false
}

// AddRepo adds a repo path if not already tracked. Returns true if added.
func (c *Config) AddRepo(repoPath string) bool {
	abs, err := filepath.Abs(repoPath)
	if err != nil {
		abs = repoPath
	}

	for _, existing := range c.Repos {
		if existing.Path == abs {
			return false
		}
	}

	c.Repos = append(c.Repos, RepoEntry{Path: abs})
	return true
}

// ExpandPath resolves a user-supplied filesystem path the way a shell would:
// a leading "~" becomes the home directory and the result is made absolute.
// Paths typed into the web UI never pass through a shell, so without this
// "~/Git" would be taken as a directory literally named "~".
func ExpandPath(path string) string {
	path = strings.TrimSpace(path)
	if path == "" {
		return ""
	}
	if path == "~" || strings.HasPrefix(path, "~"+string(filepath.Separator)) || strings.HasPrefix(path, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			path = filepath.Join(home, path[1:])
		}
	}
	if abs, err := filepath.Abs(path); err == nil {
		return abs
	}
	return path
}

// ModTime reports when the config file was last written, or the zero time
// when it does not exist. The daemon uses it to notice edits made behind its
// back, such as `arc scan` run from a terminal.
func ModTime() time.Time {
	info, err := os.Stat(defaultConfigPath())
	if err != nil {
		return time.Time{}
	}
	return info.ModTime()
}

// AddScanRoot adds a scan root if not already present. Returns true if added.
func (c *Config) AddScanRoot(root string) bool {
	abs, err := filepath.Abs(root)
	if err != nil {
		abs = root
	}

	for _, existing := range c.ScanRoots {
		if existing == abs {
			return false
		}
	}

	c.ScanRoots = append(c.ScanRoots, abs)
	return true
}

// RemoveRepo removes a repo path from the tracked list. Returns true if removed.
func (c *Config) RemoveRepo(repoPath string) bool {
	abs, err := filepath.Abs(repoPath)
	if err != nil {
		abs = repoPath
	}

	for i, existing := range c.Repos {
		if existing.Path == abs {
			c.Repos = append(c.Repos[:i], c.Repos[i+1:]...)
			return true
		}
	}
	return false
}

// PruneReposUnder removes tracked repos that fall under scanRoot but were not
// found in foundRepos. Returns the list of removed paths.
func (c *Config) PruneReposUnder(scanRoot string, foundRepos []string) []string {
	absRoot, err := filepath.Abs(scanRoot)
	if err != nil {
		absRoot = scanRoot
	}
	// Ensure trailing separator for prefix matching.
	prefix := absRoot + string(filepath.Separator)

	found := make(map[string]bool, len(foundRepos))
	for _, r := range foundRepos {
		found[r] = true
	}

	var removed []string
	kept := c.Repos[:0:0]
	for _, entry := range c.Repos {
		underScanRoot := entry.Path == absRoot || strings.HasPrefix(entry.Path, prefix)
		if underScanRoot && !found[entry.Path] {
			removed = append(removed, entry.Path)
		} else {
			kept = append(kept, entry)
		}
	}
	c.Repos = kept
	return removed
}

// FindRepo looks up a repo by name (basename of path) or full path.
func (c *Config) FindRepo(nameOrPath string) string {
	for _, entry := range c.Repos {
		if entry.Path == nameOrPath {
			return entry.Path
		}
		if filepath.Base(entry.Path) == nameOrPath {
			return entry.Path
		}
		if strings.HasSuffix(entry.Path, "/"+nameOrPath) {
			return entry.Path
		}
	}
	return ""
}

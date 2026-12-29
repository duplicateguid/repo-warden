package config

import "regexp"

// AppearanceConfig controls the font family and font size for the three
// distinct typographic surfaces of the dashboard: the general UI (sans),
// code/log output panes (monospace), and the integrated terminal.
//
// Font values are catalog identifiers resolved to concrete font-family
// stacks on the client; sizes are in pixels. Zero values mean "unset" and
// fall back to the Default* constants.
type AppearanceConfig struct {
	UIFont           string `yaml:"ui_font,omitempty" json:"ui_font"`
	UIFontSize       int    `yaml:"ui_font_size,omitempty" json:"ui_font_size"`
	CodeFont         string `yaml:"code_font,omitempty" json:"code_font"`
	CodeFontSize     int    `yaml:"code_font_size,omitempty" json:"code_font_size"`
	TerminalFont     string `yaml:"terminal_font,omitempty" json:"terminal_font"`
	TerminalFontSize int    `yaml:"terminal_font_size,omitempty" json:"terminal_font_size"`
	// CardFont and CardFontSize set the typeface of the name, label and
	// numerals on Tarot cards. Empty and zero mean unset.
	CardFont        string `yaml:"card_font,omitempty" json:"card_font" ts:",optional"`
	CardFontSize    int    `yaml:"card_font_size,omitempty" json:"card_font_size" ts:",optional"`
	SidebarIconSize string `yaml:"sidebar_icon_size,omitempty" json:"sidebar_icon_size"`
	WorkspaceWidth  string `yaml:"workspace_width,omitempty" json:"workspace_width"`
	Density         string `yaml:"density,omitempty" json:"density"`
	// ShowVersion controls whether the resolved repo version is shown on repo
	// cards. Nil means unset and defaults to true.
	ShowVersion *bool `yaml:"show_version,omitempty" json:"show_version" ts:",optional"`
	// Skin is the id of the overall look of the dashboard. Loading and updating
	// a config always settle it: see NormalizeSkin.
	Skin string `yaml:"skin,omitempty" json:"skin" ts:",optional"`
	// CardStyle is the repository card style that Skin replaced. It is still
	// read, to choose the skin when none is set, and is empty otherwise.
	CardStyle string `yaml:"card_style,omitempty" json:"card_style" ts:",optional"`
	// LabelCustom, LabelAI and LabelState switch the three sources of a Tarot
	// card's label on or off. The first one that has a text wins, in that
	// order. Nil means unset and defaults to true.
	LabelCustom *bool `yaml:"label_custom,omitempty" json:"label_custom" ts:",optional"`
	LabelAI     *bool `yaml:"label_ai,omitempty" json:"label_ai" ts:",optional"`
	LabelState  *bool `yaml:"label_state,omitempty" json:"label_state" ts:",optional"`
	// BackgroundGlyphs selects the animated background's glyph set: "auto"
	// (arcane with Tarot cards, classic otherwise), "classic" or "arcane".
	BackgroundGlyphs string `yaml:"background_glyphs,omitempty" json:"background_glyphs" ts:",optional"`
}

// DefaultBackgroundGlyphs is the background glyph setting used when none is configured.
const DefaultBackgroundGlyphs = "auto"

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

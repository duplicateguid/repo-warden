package ui

import "github.com/charmbracelet/lipgloss"

// User-facing messages reused across commands.
const (
	MsgNoRepos = "No tracked repositories."
	MsgRunScan = "Run 'arc scan <path>' to discover repos."
)

// Tokyo Night color palette — matches the web dashboard theme.
var (
	// Backgrounds
	BgDark = lipgloss.Color("#1a1b26")

	// Foregrounds
	FgPrimary = lipgloss.Color("#c0caf5")
	FgDim     = lipgloss.Color("#a9b1d6")
	FgMuted   = lipgloss.Color("#565f89")

	// Accents
	Blue   = lipgloss.Color("#7aa2f7")
	Cyan   = lipgloss.Color("#7dcfff")
	Green  = lipgloss.Color("#9ece6a")
	Yellow = lipgloss.Color("#e0af68")
	Red    = lipgloss.Color("#f7768e")
	Purple = lipgloss.Color("#bb9af7")
)

// Reusable styles
var (
	Bold = lipgloss.NewStyle().
		Bold(true).
		Foreground(FgPrimary)

	Dim = lipgloss.NewStyle().
		Foreground(FgMuted)

	Success = lipgloss.NewStyle().
		Foreground(Green)

	Warning = lipgloss.NewStyle().
		Foreground(Yellow)

	Error = lipgloss.NewStyle().
		Foreground(Red)

	Info = lipgloss.NewStyle().
		Foreground(Blue)

	Accent = lipgloss.NewStyle().
		Foreground(Purple)

	CyanText = lipgloss.NewStyle().
			Foreground(Cyan)

	// Status badge styles
	StatusClean = lipgloss.NewStyle().
			Foreground(BgDark).
			Background(Green).
			Bold(true).
			Padding(0, 1)

	StatusUncommitted = lipgloss.NewStyle().
				Foreground(BgDark).
				Background(Yellow).
				Bold(true).
				Padding(0, 1)

	StatusAhead = lipgloss.NewStyle().
			Foreground(BgDark).
			Background(Cyan).
			Bold(true).
			Padding(0, 1)

	StatusBehind = lipgloss.NewStyle().
			Foreground(BgDark).
			Background(Blue).
			Bold(true).
			Padding(0, 1)

	StatusDiverged = lipgloss.NewStyle().
			Foreground(BgDark).
			Background(Purple).
			Bold(true).
			Padding(0, 1)

	StatusConflict = lipgloss.NewStyle().
			Foreground(BgDark).
			Background(Red).
			Bold(true).
			Padding(0, 1)

	StatusUnknown = lipgloss.NewStyle().
			Foreground(FgPrimary).
			Background(FgMuted).
			Bold(true).
			Padding(0, 1)
)

// StatusBadge returns a styled status badge string.
func StatusBadge(status string) string {
	switch status {
	case "clean":
		return StatusClean.Render("✓ Clean")
	case "uncommitted":
		return StatusUncommitted.Render("● Uncommitted")
	case "ahead":
		return StatusAhead.Render("↑ Ahead")
	case "behind":
		return StatusBehind.Render("↓ Behind")
	case "diverged":
		return StatusDiverged.Render("⇅ Diverged")
	case "conflict":
		return StatusConflict.Render("✗ Conflict")
	default:
		return StatusUnknown.Render("? Unknown")
	}
}

// Banner renders the Arcanum header banner.
func Banner() string {
	logo := lipgloss.NewStyle().
		Bold(true).
		Foreground(Cyan).
		Render("  Arcanum — Git Repository Manager")

	return logo
}

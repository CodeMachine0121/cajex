package tui

import "charm.land/lipgloss/v2"

// Colour tokens (docs/spec.html palette).
var (
	colourAmber         = lipgloss.Color("#f59e0b")
	colourCyan          = lipgloss.Color("#38bdf8")
	colourEmerald       = lipgloss.Color("#10b981")
	colourRose          = lipgloss.Color("#f43f5e")
	colourText          = lipgloss.Color("#f1f5f9")
	colourTextSecondary = lipgloss.Color("#94a3b8")
	colourTextMuted     = lipgloss.Color("#64748b")
	colourBorder        = lipgloss.Color("#475569")
	colourBar           = lipgloss.Color("#1e293b")
	colourOnAmber       = lipgloss.Color("#0b1220")
	colourBackground    = lipgloss.Color("#0b1220") // the page background of the mock-ups

	// Review page: bands behind changed lines, search marks and the fold row.
	colourRemovedSoft   = lipgloss.Color("#3a1621")
	colourRemovedStrong = lipgloss.Color("#7a1f35")
	colourAddedSoft     = lipgloss.Color("#0f3a2c")
	colourAddedStrong   = lipgloss.Color("#17694a")
	colourSearchMatch   = lipgloss.Color("#6b4e0e")
	colourSearchCurrent = lipgloss.Color("#a16207")
	colourFold          = lipgloss.Color("#172033")
	colourButtonGrey    = lipgloss.Color("#94a3b8")

	// Review page: syntax colours, tuned to keep 4.5:1 contrast on the soft bands and the page; text on a strong band or a
	// search mark is plain text.
	colourSyntaxKeyword  = lipgloss.Color("#38bdf8")
	colourSyntaxString   = lipgloss.Color("#86efac")
	colourSyntaxNumber   = lipgloss.Color("#fda4af")
	colourSyntaxComment  = lipgloss.Color("#94a3b8")
	colourSyntaxType     = lipgloss.Color("#c4b5fd")
	colourSyntaxFunction = lipgloss.Color("#f1f5f9")
	colourSyntaxPlain    = lipgloss.Color("#e2e8f0")
)

var (
	styleAmber     = lipgloss.NewStyle().Foreground(colourAmber)
	styleAmberBold = lipgloss.NewStyle().Foreground(colourAmber).Bold(true)
	styleCyan      = lipgloss.NewStyle().Foreground(colourCyan)
	styleEmerald   = lipgloss.NewStyle().Foreground(colourEmerald)
	styleRose      = lipgloss.NewStyle().Foreground(colourRose)
	styleRoseBold  = lipgloss.NewStyle().Foreground(colourRose).Bold(true)
	styleText      = lipgloss.NewStyle().Foreground(colourText)
	styleTextBold  = lipgloss.NewStyle().Foreground(colourText).Bold(true)
	styleSecondary = lipgloss.NewStyle().Foreground(colourTextSecondary)
	styleMuted     = lipgloss.NewStyle().Foreground(colourTextMuted)
	styleBorder    = lipgloss.NewStyle().Foreground(colourBorder)
	// styleSelection marks the text the Developer selects with the mouse, as a terminal does.
	styleSelection = lipgloss.NewStyle().Reverse(true)
)

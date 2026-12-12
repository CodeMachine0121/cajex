package canvas

import "charm.land/lipgloss/v2"

// Colour tokens (docs/spec.html palette).
var (
	ColourAmber         = lipgloss.Color("#f59e0b")
	ColourCyan          = lipgloss.Color("#38bdf8")
	ColourEmerald       = lipgloss.Color("#10b981")
	ColourRose          = lipgloss.Color("#f43f5e")
	ColourText          = lipgloss.Color("#f1f5f9")
	ColourTextSecondary = lipgloss.Color("#94a3b8")
	ColourTextMuted     = lipgloss.Color("#64748b")
	ColourBorder        = lipgloss.Color("#475569")
	ColourBar           = lipgloss.Color("#1e293b")
	ColourOnAmber       = lipgloss.Color("#0b1220")
	ColourBackground    = lipgloss.Color("#0b1220") // the page background of the mock-ups

	// Review page: bands behind changed lines, search marks and the fold row.
	ColourRemovedSoft   = lipgloss.Color("#3a1621")
	ColourRemovedStrong = lipgloss.Color("#7a1f35")
	ColourAddedSoft     = lipgloss.Color("#0f3a2c")
	ColourAddedStrong   = lipgloss.Color("#17694a")
	ColourSearchMatch   = lipgloss.Color("#6b4e0e")
	ColourSearchCurrent = lipgloss.Color("#a16207")
	ColourFold          = lipgloss.Color("#172033")
	ColourButtonGrey    = lipgloss.Color("#94a3b8")

	// Review page: syntax colours, tuned to keep 4.5:1 contrast on the soft bands and the page; text on a strong band or a
	// search mark is plain text.
	ColourSyntaxKeyword  = lipgloss.Color("#38bdf8")
	ColourSyntaxString   = lipgloss.Color("#86efac")
	ColourSyntaxNumber   = lipgloss.Color("#fda4af")
	ColourSyntaxComment  = lipgloss.Color("#94a3b8")
	ColourSyntaxType     = lipgloss.Color("#c4b5fd")
	ColourSyntaxFunction = lipgloss.Color("#f1f5f9")
	ColourSyntaxPlain    = lipgloss.Color("#e2e8f0")
)

var (
	StyleAmber     = lipgloss.NewStyle().Foreground(ColourAmber)
	StyleAmberBold = lipgloss.NewStyle().Foreground(ColourAmber).Bold(true)
	StyleCyan      = lipgloss.NewStyle().Foreground(ColourCyan)
	StyleEmerald   = lipgloss.NewStyle().Foreground(ColourEmerald)
	StyleRose      = lipgloss.NewStyle().Foreground(ColourRose)
	StyleRoseBold  = lipgloss.NewStyle().Foreground(ColourRose).Bold(true)
	StyleText      = lipgloss.NewStyle().Foreground(ColourText)
	StyleTextBold  = lipgloss.NewStyle().Foreground(ColourText).Bold(true)
	StyleSecondary = lipgloss.NewStyle().Foreground(ColourTextSecondary)
	StyleMuted     = lipgloss.NewStyle().Foreground(ColourTextMuted)
	StyleBorder    = lipgloss.NewStyle().Foreground(ColourBorder)
	// styleSelection marks the text the Developer selects with the mouse, as a terminal does.
	StyleSelection = lipgloss.NewStyle().Reverse(true)
	// StyleQRCode is black on white whatever the terminal theme, so a camera reads the code on dark and light terminals.
	StyleQRCode = lipgloss.NewStyle().Foreground(lipgloss.Color("#000000")).Background(lipgloss.Color("#ffffff"))
)

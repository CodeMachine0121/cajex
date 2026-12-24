package tui

import (
	"slices"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/CodeMachine0121/cajex/internal/utilities/terminaltext"
	"github.com/CodeMachine0121/cajex/tui/canvas"
	"github.com/CodeMachine0121/cajex/tui/page"
)

// statusLifetime is how long the bottom line shows a status.
const statusLifetime = 5 * time.Second

// statusExpiredMsg ends the status with this sequence number.
type statusExpiredMsg struct{ sequence int }

// statusVo is what the window says about the last thing that happened.
type statusVo struct {
	text  string
	level page.StatusLevelVo
}

// View paints the status as one line. The text can carry file names from git and error text from the Daemon, so
// everything a terminal would act on (clipboard writes, cursor moves, line breaks) is removed first.
func (s statusVo) View() string {
	var sanitizer terminaltext.TerminalTextSanitizer
	text := sanitizer.SanitizeLine(s.text)
	switch s.level {
	case page.LevelSuccess:
		return canvas.StyleEmerald.Render("✓ " + text)
	case page.LevelError:
		return canvas.StyleRose.Render("✗ " + text)
	default:
		return canvas.StyleAmber.Render(text)
	}
}

// BottomHintsVo is what the bottom line tells about the keys.
type BottomHintsVo struct {
	// Keys are the keys of the place that has focus, Globals the ones that work everywhere; Policy says how both share
	// a line that is too short.
	Keys    []page.KeyHintVo
	Globals []page.KeyHintVo
	Policy  page.HintPolicyVo
	// IsTyping is true while every key goes to the terminal named TypingInto.
	IsTyping   bool
	TypingInto string
}

// BottomLineDomain is the last row of the window: the status, until it expires, and the keys that work now.
type BottomLineDomain struct {
	status   statusVo
	sequence int
}

// Show shows a status in place of the one before; the command ends it after its lifetime.
func (b *BottomLineDomain) Show(text string, level page.StatusLevelVo) tea.Cmd {
	b.sequence++
	b.status = statusVo{text: text, level: level}
	sequence := b.sequence
	return tea.Tick(statusLifetime, func(time.Time) tea.Msg { return statusExpiredMsg{sequence: sequence} })
}

// Expire removes the status with this sequence number; a newer one stays.
func (b *BottomLineDomain) Expire(sequence int) {
	if sequence == b.sequence {
		b.status = statusVo{}
	}
}

// View draws the line. Keys that do not fit are dropped whole from the end: a line that truncates keeps room for the
// first global key and cuts the others, any other shows the global ones only when all of them fit.
func (b *BottomLineDomain) View(hints BottomHintsVo, width int) string {
	line := func(hints string) string {
		if b.status.text != "" {
			return " " + b.status.View() + canvas.StyleMuted.Render(" · ") + hints
		}
		return " " + hints
	}
	if hints.IsTyping {
		typing := "Every key goes to " + hints.TypingInto + ". " + canvas.StyleAmberBold.Render("ctrl+g") + canvas.StyleSecondary.Render(" back to Cajex")
		return ansi.Truncate(line(typing), width, "…")
	}
	var kept []page.KeyHintVo
	if hints.Policy == page.HintsTruncate {
		kept = hints.Globals[:min(len(hints.Globals), 1)]
	}
	keys, dropsKeys := hints.Keys, hints.Policy != page.HintsTruncate || len(kept) > 0
	for dropsKeys && len(keys) > 1 && ansi.StringWidth(line(renderHints(slices.Concat(keys, kept), canvas.StyleAmberBold))) > width {
		keys = keys[:len(keys)-1]
	}
	text := renderHints(keys, canvas.StyleAmberBold)
	if len(hints.Globals) > 0 && hints.Policy != page.HintsOnly {
		withGlobals := text
		if text != "" {
			withGlobals += canvas.StyleMuted.Render(" · ")
		}
		withGlobals += renderHints(hints.Globals, canvas.StyleTextBold)
		if hints.Policy == page.HintsTruncate || ansi.StringWidth(line(withGlobals)) <= width {
			text = withGlobals
		}
	}
	return ansi.Truncate(line(text), width, "…")
}

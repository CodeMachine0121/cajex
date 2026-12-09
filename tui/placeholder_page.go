package tui

import (
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// PlaceholderPage is a page whose feature has not landed yet: it only says so.
type PlaceholderPage struct {
	title string
}

// NewPlaceholderPage creates the page for a feature that is not built yet.
func NewPlaceholderPage(title string) *PlaceholderPage {
	return &PlaceholderPage{title: title}
}

func (p *PlaceholderPage) Title() string                     { return p.title }
func (p *PlaceholderPage) Show(PageTargetVo) tea.Cmd         { return nil }
func (p *PlaceholderPage) Hide() tea.Cmd                     { return nil }
func (p *PlaceholderPage) Update(tea.Msg) tea.Cmd            { return nil }
func (p *PlaceholderPage) HandleKey(tea.KeyPressMsg) tea.Cmd { return nil }
func (p *PlaceholderPage) HandlePaste(string) tea.Cmd        { return nil }
func (p *PlaceholderPage) Typing() (string, bool)            { return "", false }
func (p *PlaceholderPage) StopTyping() tea.Cmd               { return nil }
func (p *PlaceholderPage) RunAction(string) (tea.Cmd, bool)  { return nil, false }
func (p *PlaceholderPage) KeyHints() []KeyHintVo             { return nil }
func (p *PlaceholderPage) HelpKeys() []KeyHintVo             { return nil }

// View centres "<Title> is not available yet" in the area.
func (p *PlaceholderPage) View(width, height int) string {
	text := styleMuted.Render(p.title + " is not available yet")
	lines := make([]string, height)
	for index := range lines {
		lines[index] = strings.Repeat(" ", width)
	}
	if height > 0 {
		pad := max((width-ansi.StringWidth(text))/2, 0)
		lines[height/2] = fit(strings.Repeat(" ", pad)+text, width)
	}
	return strings.Join(lines, "\n")
}

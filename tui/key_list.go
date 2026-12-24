package tui

import (
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/CodeMachine0121/cajex/tui/canvas"
	"github.com/CodeMachine0121/cajex/tui/page"
)

// KeyListDomain is the pop-up with every key of the page on screen and those that work everywhere.
type KeyListDomain struct {
	shown IPage
	scope KeyScopeDomain
}

// NewKeyListDomain lists the keys of the page on screen.
func NewKeyListDomain(shown IPage, scope KeyScopeDomain) *KeyListDomain {
	return &KeyListDomain{shown: shown, scope: scope}
}

func (k *KeyListDomain) Focus() FocusVo { return FocusKeyList }

func (k *KeyListDomain) KeyHints() []page.KeyHintVo { return hintsClose }

// HandleKey closes the list with esc.
func (k *KeyListDomain) HandleKey(key tea.KeyPressMsg) (page.PopUpAnswerVo, tea.Cmd) {
	if key.String() == "esc" {
		return page.PopUpDismissed, nil
	}
	return page.PopUpPending, nil
}

func (k *KeyListDomain) View(width, _ int) []string {
	lines := []string{canvas.StyleMuted.Render(strings.ToUpper(k.shown.Title()) + " PAGE")}
	for _, hint := range k.shown.HelpKeys() {
		lines = append(lines, " "+canvas.StyleAmberBold.Render(hint.Key)+canvas.StyleSecondary.Render(" "+hint.Label))
	}
	lines = append(lines, "", canvas.StyleMuted.Render("EVERYWHERE"))
	for _, hint := range k.scope.HelpGlobalHints() {
		lines = append(lines, " "+canvas.StyleTextBold.Render(hint.Key)+canvas.StyleSecondary.Render(" "+hint.Label))
	}
	return canvas.PopUp("Keys", lines, popUpWidth(width))
}

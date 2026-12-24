package tui

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"

	"github.com/CodeMachine0121/cajex/tui/page"
)

func chord(code rune, mod tea.KeyMod) tea.KeyPressMsg {
	return tea.KeyPressMsg{Code: code, Mod: mod}
}

func plain(character rune) tea.KeyPressMsg {
	return tea.KeyPressMsg{Code: character, Text: string(character)}
}

func TestKeyScopeDomain_Resolve(t *testing.T) {
	altOne, altTwo, altThree := chord('1', tea.ModAlt), chord('2', tea.ModAlt), chord('3', tea.ModAlt)
	altZero := chord('0', tea.ModAlt)
	ctrlG, ctrlBracket := chord('g', tea.ModCtrl), chord(']', tea.ModCtrl)
	ctrlK, ctrlP, ctrlC := chord('k', tea.ModCtrl), chord('p', tea.ModCtrl), chord('c', tea.ModCtrl)
	enter := tea.KeyPressMsg{Code: tea.KeyEnter}

	tests := []struct {
		name     string
		focus    FocusVo
		key      tea.KeyPressMsg
		expected KeyTargetVo
	}{
		{"alt+1 switches page while navigating", FocusNavigate, altOne, KeyTargetVo{Kind: TargetPage, Page: 1}},
		{"alt+2 switches page while typing", FocusTyping, altTwo, KeyTargetVo{Kind: TargetPage, Page: 2}},
		{"alt+3 switches page and closes an open palette", FocusPalette, altThree, KeyTargetVo{Kind: TargetPage, Page: 3}},
		{"alt+2 switches page from the project switcher", FocusProjectSwitcher, altTwo, KeyTargetVo{Kind: TargetPage, Page: 2}},
		{"alt+2 switches page from a form", FocusForm, altTwo, KeyTargetVo{Kind: TargetPage, Page: 2}},
		{"alt+2 switches page from the key list", FocusKeyList, altTwo, KeyTargetVo{Kind: TargetPage, Page: 2}},
		{"alt+2 switches page from the messages panel", FocusMessages, altTwo, KeyTargetVo{Kind: TargetPage, Page: 2}},
		{"alt+2 does nothing while the Daemon is away", FocusAway, altTwo, KeyTargetVo{}},

		{"alt+1 switches page while a page types into its own input", FocusPageInput, altOne, KeyTargetVo{Kind: TargetPage, Page: 1}},
		{"alt+3 switches page while a page types into its own input", FocusPageInput, altThree, KeyTargetVo{Kind: TargetPage, Page: 3}},
		{"ctrl+c quits while a page types into its own input", FocusPageInput, ctrlC, KeyTargetVo{Kind: TargetGlobal, Action: page.ActionQuit}},
		{"q is a letter while a page types into its own input", FocusPageInput, plain('q'), KeyTargetVo{Kind: TargetPageKey}},
		{"? is a letter while a page types into its own input", FocusPageInput, plain('?'), KeyTargetVo{Kind: TargetPageKey}},
		{"ctrl+k goes to the page while it types into its own input", FocusPageInput, ctrlK, KeyTargetVo{Kind: TargetPageKey}},
		{"ctrl+g leaves typing", FocusTyping, ctrlG, KeyTargetVo{Kind: TargetLeave}},
		{"ctrl+] leaves typing", FocusTyping, ctrlBracket, KeyTargetVo{Kind: TargetLeave}},
		{"ctrl+g leaves typing even with caps lock on", FocusTyping, chord('g', tea.ModCtrl|tea.ModCapsLock), KeyTargetVo{Kind: TargetLeave}},
		{"ctrl+] leaves typing with num lock on", FocusTyping, chord(']', tea.ModCtrl|tea.ModNumLock), KeyTargetVo{Kind: TargetLeave}},
		{"ctrl+shift+g is not the leave key", FocusTyping, chord('g', tea.ModCtrl|tea.ModShift), KeyTargetVo{Kind: TargetForwardToAgent}},
		{"plain g is not the leave key", FocusTyping, plain('g'), KeyTargetVo{Kind: TargetForwardToAgent}},
		{"ctrl+g while navigating does nothing", FocusNavigate, ctrlG, KeyTargetVo{Kind: TargetPageKey}},

		{"q goes to the agent while typing", FocusTyping, plain('q'), KeyTargetVo{Kind: TargetForwardToAgent}},
		{"a goes to the agent while typing", FocusTyping, plain('a'), KeyTargetVo{Kind: TargetForwardToAgent}},
		{"ctrl+c goes to the agent while typing", FocusTyping, ctrlC, KeyTargetVo{Kind: TargetForwardToAgent}},
		{"ctrl+k goes to the agent while typing", FocusTyping, ctrlK, KeyTargetVo{Kind: TargetForwardToAgent}},
		{"enter goes to the agent while typing", FocusTyping, enter, KeyTargetVo{Kind: TargetForwardToAgent}},

		{"ctrl+k opens the palette while navigating", FocusNavigate, ctrlK, KeyTargetVo{Kind: TargetGlobal, Action: page.ActionShowPalette}},
		{"ctrl+p opens the project switcher while navigating", FocusNavigate, ctrlP, KeyTargetVo{Kind: TargetGlobal, Action: page.ActionSwitchProject}},
		{"? opens the key list while navigating", FocusNavigate, plain('?'), KeyTargetVo{Kind: TargetGlobal, Action: page.ActionShowKeys}},
		{"R opens remote settings while navigating", FocusNavigate, plain('R'), KeyTargetVo{Kind: TargetGlobal, Action: page.ActionRemoteSettings}},
		{"R goes to the agent while typing", FocusTyping, plain('R'), KeyTargetVo{Kind: TargetForwardToAgent}},
		{"R is typed in the palette", FocusPalette, plain('R'), KeyTargetVo{Kind: TargetPopUp}},
		{"space belongs to remote settings pop-up", FocusRemoteSettings, tea.KeyPressMsg{Code: tea.KeySpace, Text: " "}, KeyTargetVo{Kind: TargetPopUp}},
		{"ctrl+c quits from remote settings pop-up", FocusRemoteSettings, ctrlC, KeyTargetVo{Kind: TargetGlobal, Action: page.ActionQuit}},
		{"alt+2 switches page from remote settings pop-up", FocusRemoteSettings, altTwo, KeyTargetVo{Kind: TargetPage, Page: 2}},
		{"q quits while navigating", FocusNavigate, plain('q'), KeyTargetVo{Kind: TargetGlobal, Action: page.ActionQuit}},
		{"ctrl+c quits while navigating", FocusNavigate, ctrlC, KeyTargetVo{Kind: TargetGlobal, Action: page.ActionQuit}},
		{"a belongs to the page while navigating", FocusNavigate, plain('a'), KeyTargetVo{Kind: TargetPageKey}},
		{"enter belongs to the page while navigating", FocusNavigate, enter, KeyTargetVo{Kind: TargetPageKey}},

		{"alt+0 opens the agent switcher while navigating", FocusNavigate, altZero, KeyTargetVo{Kind: TargetGlobal, Action: page.ActionSwitchAgent}},
		{"alt+0 goes to the agent while typing", FocusTyping, altZero, KeyTargetVo{Kind: TargetForwardToAgent}},
		{"alt+0 belongs to the page while it types into its own input", FocusPageInput, altZero, KeyTargetVo{Kind: TargetPageKey}},
		{"alt+0 belongs to the page while it asks in a pop-up", FocusPagePopUp, altZero, KeyTargetVo{Kind: TargetPageKey}},
		{"ctrl+k opens the palette over a pop-up of the page", FocusPagePopUp, chord('k', tea.ModCtrl), KeyTargetVo{Kind: TargetGlobal, Action: page.ActionShowPalette}},
		{"alt+2 switches page from a pop-up of the page", FocusPagePopUp, altTwo, KeyTargetVo{Kind: TargetPage, Page: 2}},
		{"alt+0 belongs to the palette", FocusPalette, altZero, KeyTargetVo{Kind: TargetPopUp}},
		{"alt+0 belongs to the key list", FocusKeyList, altZero, KeyTargetVo{Kind: TargetPopUp}},
		{"alt+0 belongs to the messages panel", FocusMessages, altZero, KeyTargetVo{Kind: TargetPopUp}},
		{"alt+0 does nothing while the Daemon is away", FocusAway, altZero, KeyTargetVo{}},
		{"q is typed in the agent switcher", FocusAgentSwitcher, plain('q'), KeyTargetVo{Kind: TargetPopUp}},
		{"ctrl+c quits from the agent switcher", FocusAgentSwitcher, ctrlC, KeyTargetVo{Kind: TargetGlobal, Action: page.ActionQuit}},
		{"alt+2 switches page from the agent switcher", FocusAgentSwitcher, altTwo, KeyTargetVo{Kind: TargetPage, Page: 2}},

		{"q is typed in the palette", FocusPalette, plain('q'), KeyTargetVo{Kind: TargetPopUp}},
		{"ctrl+p is typed in the palette", FocusPalette, ctrlP, KeyTargetVo{Kind: TargetPopUp}},
		{"? is typed in the project switcher", FocusProjectSwitcher, plain('?'), KeyTargetVo{Kind: TargetPopUp}},
		{"q is typed in a form", FocusForm, plain('q'), KeyTargetVo{Kind: TargetPopUp}},
		{"ctrl+g belongs to the pop-up in a form", FocusForm, ctrlG, KeyTargetVo{Kind: TargetPopUp}},
		{"ctrl+c quits from the palette", FocusPalette, ctrlC, KeyTargetVo{Kind: TargetGlobal, Action: page.ActionQuit}},
		{"ctrl+c quits from a form", FocusForm, ctrlC, KeyTargetVo{Kind: TargetGlobal, Action: page.ActionQuit}},
		{"enter belongs to the resume confirm pop-up", FocusResumeConfirm, enter, KeyTargetVo{Kind: TargetPopUp}},
		{"ctrl+c quits from the resume confirm pop-up", FocusResumeConfirm, ctrlC, KeyTargetVo{Kind: TargetGlobal, Action: page.ActionQuit}},

		{"ctrl+k replaces the key list with the palette", FocusKeyList, ctrlK, KeyTargetVo{Kind: TargetGlobal, Action: page.ActionShowPalette}},
		{"ctrl+p replaces the messages panel with the project switcher", FocusMessages, ctrlP, KeyTargetVo{Kind: TargetGlobal, Action: page.ActionSwitchProject}},
		{"? toggles the key list", FocusKeyList, plain('?'), KeyTargetVo{Kind: TargetGlobal, Action: page.ActionShowKeys}},
		{"q quits from the key list", FocusKeyList, plain('q'), KeyTargetVo{Kind: TargetGlobal, Action: page.ActionQuit}},
		{"esc belongs to the key list", FocusKeyList, tea.KeyPressMsg{Code: tea.KeyEscape}, KeyTargetVo{Kind: TargetPopUp}},
		{"v belongs to the messages panel", FocusMessages, plain('v'), KeyTargetVo{Kind: TargetPopUp}},

		{"q quits the away screen", FocusAway, plain('q'), KeyTargetVo{Kind: TargetGlobal, Action: page.ActionQuit}},
		{"ctrl+c quits the away screen", FocusAway, ctrlC, KeyTargetVo{Kind: TargetGlobal, Action: page.ActionQuit}},
		{"r retries from the away screen", FocusAway, plain('r'), KeyTargetVo{Kind: TargetGlobal, Action: page.ActionRefresh}},
		{"anything else does nothing on the away screen", FocusAway, ctrlK, KeyTargetVo{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.expected, KeyScopeDomain{}.Resolve(tt.focus, tt.key))
		})
	}
}

func TestKeyScopeDomain_MacOptionKeys(t *testing.T) {
	tests := []struct {
		name          string
		macOptionKeys bool
		focus         FocusVo
		key           tea.KeyPressMsg
		expected      KeyTargetVo
	}{
		{"Option+1 (¡) switches page on a Mac", true, FocusNavigate, plain('¡'), KeyTargetVo{Kind: TargetPage, Page: 1}},
		{"Option+2 (™) switches page on a Mac while typing", true, FocusTyping, plain('™'), KeyTargetVo{Kind: TargetPage, Page: 2}},
		{"Option+3 (£) switches page on a Mac from a form", true, FocusForm, plain('£'), KeyTargetVo{Kind: TargetPage, Page: 3}},
		{"Option+2 does nothing on a Mac while the Daemon is away", true, FocusAway, plain('™'), KeyTargetVo{}},
		{"alt+2 still switches page on a Mac", true, FocusNavigate, chord('2', tea.ModAlt), KeyTargetVo{Kind: TargetPage, Page: 2}},
		{"Option+0 (º) opens the agent switcher on a Mac", true, FocusNavigate, plain('º'), KeyTargetVo{Kind: TargetGlobal, Action: page.ActionSwitchAgent}},
		{"º is typed into the agent on a Mac", true, FocusTyping, plain('º'), KeyTargetVo{Kind: TargetForwardToAgent}},
		{"º belongs to the page while it asks in a pop-up on a Mac", true, FocusPagePopUp, plain('º'), KeyTargetVo{Kind: TargetPageKey}},
		{"º is typed in the agent switcher on a Mac", true, FocusAgentSwitcher, plain('º'), KeyTargetVo{Kind: TargetPopUp}},
		{"º belongs to the page elsewhere", false, FocusNavigate, plain('º'), KeyTargetVo{Kind: TargetPageKey}},
		{"£ is typed into the agent elsewhere", false, FocusTyping, plain('£'), KeyTargetVo{Kind: TargetForwardToAgent}},
		{"¡ belongs to the page elsewhere", false, FocusNavigate, plain('¡'), KeyTargetVo{Kind: TargetPageKey}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.expected, NewKeyScopeDomain(tt.macOptionKeys).Resolve(tt.focus, tt.key))
		})
	}
}

func TestKeyScopeDomain_AltKeyHints(t *testing.T) {
	tests := []struct {
		name          string
		macOptionKeys bool
		expected      []page.KeyHintVo
	}{
		{"A Mac names them after Option", true, []page.KeyHintVo{{Key: "opt+0", Label: "agents"}, {Key: "opt+1-3", Label: "pages"}}},
		{"Windows and Linux name them after Alt", false, []page.KeyHintVo{{Key: "alt+0", Label: "agents"}, {Key: "alt+1-3", Label: "pages"}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			scope := NewKeyScopeDomain(tt.macOptionKeys)

			assert.Subset(t, scope.GlobalHints(FocusNavigate), tt.expected, "bottom line")
			assert.Subset(t, scope.HelpGlobalHints(), tt.expected, "key list")
			assert.Equal(t, "ctrl+k", scope.KeyLabel("ctrl+k"), "a key without Alt has one name")
		})
	}
}

package tui

import (
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/CodeMachine0121/cajex/tui/page"
	"github.com/CodeMachine0121/cajex/tui/screen"
)

// FocusVo is the one place that has focus; the place with focus gets the key.
type FocusVo int

// The places that can have focus.
const (
	FocusNavigate FocusVo = iota
	FocusTyping
	FocusPalette
	FocusProjectSwitcher
	FocusAgentSwitcher
	FocusForm
	FocusResumeConfirm
	FocusConfirm
	FocusRemoval
	FocusKeyList
	FocusMessages
	FocusRemoteSettings
	FocusAway
	// FocusPageInput is a page typing into a text input of its own: every key but the page and quit keys goes to it.
	FocusPageInput
	// FocusPagePopUp is a page asking something in a pop-up of its own: the keys that work everywhere still do, but
	// nothing goes to an agent.
	FocusPagePopUp
)

// KeyTargetKind says who a key is for.
type KeyTargetKind int

// The targets a key can resolve to.
const (
	TargetNone KeyTargetKind = iota
	TargetForwardToAgent
	TargetLeave
	TargetPage
	TargetGlobal
	TargetPopUp
	TargetPageKey
)

// KeyTargetVo is the one place a key goes to.
type KeyTargetVo struct {
	Kind KeyTargetKind
	// Page is the 1-based page to show, for TargetPage.
	Page int
	// Action is the id of the action to run, for TargetGlobal.
	Action string
}

// KeyScopeDomain decides, from the focus and the key alone, who handles a key; no handler decides for itself whether
// a key is "for it".
type KeyScopeDomain struct {
	macOptionKeys bool
}

// NewKeyScopeDomain creates the scope; macOptionKeys also reads what a Mac terminal types for Option+0-3 as alt+0-3.
func NewKeyScopeDomain(macOptionKeys bool) KeyScopeDomain {
	return KeyScopeDomain{macOptionKeys: macOptionKeys}
}

var pageKeys = map[string]int{"alt+1": 1, "alt+2": 2, "alt+3": 3}

// macOptionPageKeys are the characters a Mac terminal types for Option+1, Option+2 and Option+3 (US layout) when
// Option is not set to send Meta.
var macOptionPageKeys = map[string]int{"¡": 1, "™": 2, "£": 3}

// navigationKeys work everywhere while navigating only: any other place with focus gets them as ordinary keys, because
// "º", what a Mac terminal types for Option+0, is a letter.
var (
	navigationKeys          = map[string]string{"alt+0": page.ActionSwitchAgent}
	macOptionNavigationKeys = map[string]string{"º": page.ActionSwitchAgent}
)

var globalKeys = map[string]string{"ctrl+k": page.ActionShowPalette, "ctrl+p": page.ActionSwitchProject, "R": page.ActionRemoteSettings, "?": page.ActionShowKeys, "q": page.ActionQuit, "ctrl+c": page.ActionQuit}

// GlobalHints are the keys that work everywhere, as the bottom line shows them: the one a short line keeps comes first.
// alt+0 is not one of them while a page shows a pop-up of its own.
func (s KeyScopeDomain) GlobalHints(focus FocusVo) []page.KeyHintVo {
	hints := []page.KeyHintVo{{Key: "ctrl+p", Label: "projects"}, {Key: "ctrl+k", Label: "commands"}, {Key: s.KeyLabel("alt+1-3"), Label: "pages"}}
	if focus == FocusPagePopUp {
		return hints
	}
	return append([]page.KeyHintVo{{Key: s.KeyLabel("alt+0"), Label: "agents"}}, hints...)
}

// HelpGlobalHints are the keys that work everywhere, as the key list shows them.
func (s KeyScopeDomain) HelpGlobalHints() []page.KeyHintVo {
	return []page.KeyHintVo{{Key: "ctrl+k", Label: "commands"}, {Key: "ctrl+p", Label: "projects"}, {Key: s.KeyLabel("alt+0"), Label: "agents"}, {Key: "R", Label: "remote access"}, {Key: s.KeyLabel("alt+1-3"), Label: "pages"}, {Key: "?", Label: "keys"}, {Key: "q", Label: "quit"}}
}

// KeyLabel names a key the way the Developer's keyboard labels it: Alt is Option on a Mac.
func (s KeyScopeDomain) KeyLabel(key string) string {
	if withoutAlt, hasAlt := strings.CutPrefix(key, "alt+"); hasAlt && s.macOptionKeys {
		return "opt+" + withoutAlt
	}
	return key
}

// IsLeaveKey is true for ctrl+g and ctrl+] in every encoding Bubble Tea decodes them from (the plain control byte, the
// kitty keyboard protocol and modifyOtherKeys), ignoring the lock modifiers.
func (KeyScopeDomain) IsLeaveKey(key tea.KeyPressMsg) bool {
	return (key.Code == 'g' || key.Code == ']') && key.Mod&^screen.LockModifiers == tea.ModCtrl
}

// Resolve maps the focus and the key to its target.
func (s KeyScopeDomain) Resolve(focus FocusVo, key tea.KeyPressMsg) KeyTargetVo {
	text := key.String()
	number, isPageKey := pageKeys[text]
	if !isPageKey && s.macOptionKeys {
		number, isPageKey = macOptionPageKeys[text]
	}
	if isPageKey && focus != FocusAway {
		return KeyTargetVo{Kind: TargetPage, Page: number}
	}
	action, isGlobal := globalKeys[text]
	switch focus {
	case FocusAway:
		switch text {
		case "q", "ctrl+c":
			return KeyTargetVo{Kind: TargetGlobal, Action: page.ActionQuit}
		case "r":
			return KeyTargetVo{Kind: TargetGlobal, Action: page.ActionRefresh}
		}
		return KeyTargetVo{}
	case FocusTyping:
		if s.IsLeaveKey(key) {
			return KeyTargetVo{Kind: TargetLeave}
		}
		return KeyTargetVo{Kind: TargetForwardToAgent}
	case FocusPageInput:
		if text == "ctrl+c" {
			return KeyTargetVo{Kind: TargetGlobal, Action: page.ActionQuit}
		}
		return KeyTargetVo{Kind: TargetPageKey}
	case FocusPalette, FocusProjectSwitcher, FocusAgentSwitcher, FocusForm, FocusResumeConfirm, FocusConfirm, FocusRemoteSettings:
		if text == "ctrl+c" {
			return KeyTargetVo{Kind: TargetGlobal, Action: page.ActionQuit}
		}
		return KeyTargetVo{Kind: TargetPopUp}
	case FocusRemoval:
		// It opens while the Developer types, so a ctrl+c meant for an agent must not quit the window.
		return KeyTargetVo{Kind: TargetPopUp}
	case FocusKeyList, FocusMessages:
		if isGlobal {
			return KeyTargetVo{Kind: TargetGlobal, Action: action}
		}
		return KeyTargetVo{Kind: TargetPopUp}
	case FocusPagePopUp:
		if isGlobal {
			return KeyTargetVo{Kind: TargetGlobal, Action: action}
		}
		return KeyTargetVo{Kind: TargetPageKey}
	default:
		if !isGlobal {
			action, isGlobal = navigationKeys[text]
		}
		if !isGlobal && s.macOptionKeys {
			action, isGlobal = macOptionNavigationKeys[text]
		}
		if isGlobal {
			return KeyTargetVo{Kind: TargetGlobal, Action: action}
		}
		return KeyTargetVo{Kind: TargetPageKey}
	}
}

package tui

import (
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
	FocusStrip
	FocusPalette
	FocusProjectSwitcher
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

// NewKeyScopeDomain creates the scope; macOptionKeys also reads what a Mac terminal types for Option+1-3 as alt+1-3.
func NewKeyScopeDomain(macOptionKeys bool) KeyScopeDomain {
	return KeyScopeDomain{macOptionKeys: macOptionKeys}
}

var pageKeys = map[string]int{"alt+1": 1, "alt+2": 2, "alt+3": 3}

// macOptionPageKeys are the characters a Mac terminal types for Option+1, Option+2 and Option+3 (US layout) when
// Option is not set to send Meta.
var macOptionPageKeys = map[string]int{"¡": 1, "™": 2, "£": 3}

var globalKeys = map[string]string{"ctrl+k": page.ActionShowPalette, "ctrl+p": page.ActionSwitchProject, "R": page.ActionRemoteSettings, "?": page.ActionShowKeys, "q": page.ActionQuit, "ctrl+c": page.ActionQuit}

// GlobalHints are the keys that work everywhere, as the bottom line shows them.
func (s KeyScopeDomain) GlobalHints() []page.KeyHintVo {
	return []page.KeyHintVo{{Key: "ctrl+p", Label: "projects"}, {Key: "ctrl+k", Label: "commands"}, s.pageKeysHint()}
}

// HelpGlobalHints are the keys that work everywhere, as the key list shows them.
func (s KeyScopeDomain) HelpGlobalHints() []page.KeyHintVo {
	return []page.KeyHintVo{{Key: "ctrl+k", Label: "commands"}, {Key: "ctrl+p", Label: "projects"}, {Key: "R", Label: "remote access"}, s.pageKeysHint(), {Key: "?", Label: "keys"}, {Key: "q", Label: "quit"}}
}

// pageKeysHint names the page keys the way the Developer's keyboard labels them: Option on a Mac, Alt elsewhere.
func (s KeyScopeDomain) pageKeysHint() page.KeyHintVo {
	if s.macOptionKeys {
		return page.KeyHintVo{Key: "opt+1-3", Label: "pages"}
	}
	return page.KeyHintVo{Key: "alt+1-3", Label: "pages"}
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
	case FocusPalette, FocusProjectSwitcher, FocusForm, FocusResumeConfirm, FocusConfirm, FocusRemoteSettings:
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
	default:
		if isGlobal {
			return KeyTargetVo{Kind: TargetGlobal, Action: action}
		}
		return KeyTargetVo{Kind: TargetPageKey}
	}
}

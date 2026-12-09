package tui

import tea "charm.land/bubbletea/v2"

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
	FocusKeyList
	FocusMessages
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
	TargetOverlay
	TargetPageKey
)

// The global action ids a key can resolve to.
const (
	GlobalPalette  = "palette"
	GlobalProjects = "projects"
	GlobalKeys     = "keys"
	GlobalQuit     = "quit"
	GlobalRefresh  = "refresh"
)

// KeyTargetVo is the one place a key goes to.
type KeyTargetVo struct {
	Kind KeyTargetKind
	// Page is the 1-based page to show, for TargetPage.
	Page int
	// Action is the global action id, for TargetGlobal.
	Action string
}

// KeyScopeDomain decides, from the focus and the key alone, who handles a key; no handler decides for itself whether
// a key is "for it".
type KeyScopeDomain struct{}

var pageKeys = map[string]int{"alt+1": 1, "alt+2": 2, "alt+3": 3}

var globalKeys = map[string]string{"ctrl+k": GlobalPalette, "ctrl+p": GlobalProjects, "?": GlobalKeys, "q": GlobalQuit, "ctrl+c": GlobalQuit}

// IsLeaveKey is true for ctrl+g and ctrl+] in every encoding Bubble Tea decodes them from (the plain control byte, the
// kitty keyboard protocol and modifyOtherKeys), ignoring the lock modifiers.
func (KeyScopeDomain) IsLeaveKey(key tea.KeyPressMsg) bool {
	return (key.Code == 'g' || key.Code == ']') && key.Mod&^(tea.ModCapsLock|tea.ModNumLock|tea.ModScrollLock) == tea.ModCtrl
}

// Resolve maps the focus and the key to its target.
func (s KeyScopeDomain) Resolve(focus FocusVo, key tea.KeyPressMsg) KeyTargetVo {
	text := key.String()
	if page, isPageKey := pageKeys[text]; isPageKey && focus != FocusAway {
		return KeyTargetVo{Kind: TargetPage, Page: page}
	}
	action, isGlobal := globalKeys[text]
	switch focus {
	case FocusAway:
		switch text {
		case "q", "ctrl+c":
			return KeyTargetVo{Kind: TargetGlobal, Action: GlobalQuit}
		case "r":
			return KeyTargetVo{Kind: TargetGlobal, Action: GlobalRefresh}
		}
		return KeyTargetVo{}
	case FocusTyping:
		if s.IsLeaveKey(key) {
			return KeyTargetVo{Kind: TargetLeave}
		}
		return KeyTargetVo{Kind: TargetForwardToAgent}
	case FocusPageInput:
		if text == "ctrl+c" {
			return KeyTargetVo{Kind: TargetGlobal, Action: GlobalQuit}
		}
		return KeyTargetVo{Kind: TargetPageKey}
	case FocusPalette, FocusProjectSwitcher, FocusForm:
		if text == "ctrl+c" {
			return KeyTargetVo{Kind: TargetGlobal, Action: GlobalQuit}
		}
		return KeyTargetVo{Kind: TargetOverlay}
	case FocusKeyList, FocusMessages:
		if isGlobal {
			return KeyTargetVo{Kind: TargetGlobal, Action: action}
		}
		return KeyTargetVo{Kind: TargetOverlay}
	default:
		if isGlobal {
			return KeyTargetVo{Kind: TargetGlobal, Action: action}
		}
		return KeyTargetVo{Kind: TargetPageKey}
	}
}

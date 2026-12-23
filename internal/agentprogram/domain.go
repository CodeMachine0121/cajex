// Package agentprogram knows the Agent Programs Cajex can run as agents: which exist, what each offers, which are
// installed, and how a spawner's choice of program, model and Permission Level is checked. It never names a flag or a
// file of a program: that is each program's proxy's business.
package agentprogram

import (
	"path/filepath"
	"slices"
	"strings"
	"unicode"

	"github.com/CodeMachine0121/cajex/internal/domainerror"
	"github.com/CodeMachine0121/cajex/internal/utilities/terminaltext"
)

// Business errors of the agentprogram feature. Each refusal is told in its own words (Reworded); errors.Is still
// matches these.
var (
	ErrProgramUnsupported  = domainerror.New(domainerror.InvalidArgument, "not a supported agent program")
	ErrProgramNotInstalled = domainerror.New(domainerror.FailedPrecondition, "agent program is not installed")
	ErrModelNotAllowed     = domainerror.New(domainerror.InvalidArgument, "model not allowed")
	ErrNotAModelName       = domainerror.New(domainerror.InvalidArgument, "not a model name")
	// ErrNotReported: the program has no way to tell what it was asked. It is an answer, not a failure.
	ErrNotReported = domainerror.New(domainerror.FailedPrecondition, "the program does not report it")
	// ErrAllowanceNotFromAgents: the program's Allowance is not learned from its running agents.
	ErrAllowanceNotFromAgents    = domainerror.New(domainerror.FailedPrecondition, "the program's allowance is not learned from its agents")
	ErrPermissionLevelUnknown    = domainerror.New(domainerror.InvalidArgument, "permission level must be one of ask_every_time, approve_edits, auto, approve_everything")
	ErrPermissionLevelTooHigh    = domainerror.New(domainerror.PermissionDenied, "permission level is too high")
	ErrPermissionLevelNotOffered = domainerror.New(domainerror.InvalidArgument, "permission level is not offered")
)

// AgentProgramKind is one of the five supported Agent Programs, by id.
type AgentProgramKind string

const (
	AgentProgramClaudeCode  AgentProgramKind = "claude-code"
	AgentProgramCodex       AgentProgramKind = "codex"
	AgentProgramOpenCode    AgentProgramKind = "opencode"
	AgentProgramJunie       AgentProgramKind = "junie"
	AgentProgramAntigravity AgentProgramKind = "antigravity"
)

// AgentProgramKinds are the supported Agent Programs in the order a picker shows them.
var AgentProgramKinds = []AgentProgramKind{
	AgentProgramClaudeCode, AgentProgramCodex, AgentProgramOpenCode, AgentProgramJunie, AgentProgramAntigravity,
}

// PermissionLevel says how freely an agent may act. The four levels are ordered.
type PermissionLevel string

const (
	PermissionLevelAskEveryTime      PermissionLevel = "ask_every_time"
	PermissionLevelApproveEdits      PermissionLevel = "approve_edits"
	PermissionLevelAuto              PermissionLevel = "auto"
	PermissionLevelApproveEverything PermissionLevel = "approve_everything"
)

// permissionLevelOrder lists the levels lowest first.
var permissionLevelOrder = []PermissionLevel{
	PermissionLevelAskEveryTime, PermissionLevelApproveEdits, PermissionLevelAuto, PermissionLevelApproveEverything,
}

// AgentProgramCapabilitiesVo is the fixed row of facts about one Agent Program.
type AgentProgramCapabilitiesVo struct {
	DisplayName string
	// UsualNames are the program names it is installed under, looked up on PATH.
	UsualNames []string
	// OfferedLevels are the Permission Levels it offers, lowest first.
	OfferedLevels []PermissionLevel
	// TurnReminder is false for a program that cannot receive Turn Reminders: its agents are Degraded Agents.
	TurnReminder bool
	// AsksFolderTrust is true for a program that asks whether to trust a folder it has not seen.
	AsksFolderTrust bool
	// Resumable is true for a program that reports its session so Cajex can resume it later.
	Resumable bool
	// AllowanceFromAgents is true for a program whose Allowance only its running agents can tell.
	AllowanceFromAgents bool
}

// capabilities is the capability table: the one place program facts live.
var capabilities = map[AgentProgramKind]AgentProgramCapabilitiesVo{
	AgentProgramClaudeCode: {
		DisplayName: "Claude Code", UsualNames: []string{"claude"}, OfferedLevels: permissionLevelOrder,
		TurnReminder: true, AsksFolderTrust: true, Resumable: true, AllowanceFromAgents: true,
	},
	AgentProgramCodex: {
		DisplayName: "Codex", UsualNames: []string{"codex"}, OfferedLevels: permissionLevelOrder,
		TurnReminder: true, AsksFolderTrust: true, Resumable: true,
	},
	AgentProgramOpenCode: {
		DisplayName: "OpenCode", UsualNames: []string{"opencode", "opencode-cli"},
		OfferedLevels: []PermissionLevel{PermissionLevelAskEveryTime, PermissionLevelApproveEdits, PermissionLevelApproveEverything},
		TurnReminder:  false, AsksFolderTrust: false, Resumable: true,
	},
	AgentProgramJunie: {
		DisplayName: "Junie", UsualNames: []string{"junie"},
		OfferedLevels: []PermissionLevel{PermissionLevelApproveEdits, PermissionLevelApproveEverything},
		TurnReminder:  false, AsksFolderTrust: true, Resumable: true,
	},
	AgentProgramAntigravity: {
		DisplayName: "Antigravity", UsualNames: []string{"agy"}, OfferedLevels: permissionLevelOrder,
		TurnReminder: true, AsksFolderTrust: true, Resumable: true,
	},
}

// NewAgentProgramKind recognises an Agent Program from its id ("codex"), its display name ("Claude Code"), one of the
// names it is installed under ("agy") or a place whose program carries one of those names
// ("/Applications/OpenCode.app/Contents/Resources/opencode-cli"). found is false for anything else.
func NewAgentProgramKind(nameOrPlace string) (kind AgentProgramKind, found bool) {
	text := strings.TrimSpace(nameOrPlace)
	normalised := strings.ReplaceAll(strings.ToLower(text), " ", "-")
	base := filepath.Base(text)
	for _, candidate := range AgentProgramKinds {
		if normalised == string(candidate) || slices.Contains(capabilities[candidate].UsualNames, base) {
			return candidate, true
		}
	}
	return "", false
}

// Capabilities is the program's row of the capability table.
func (k AgentProgramKind) Capabilities() AgentProgramCapabilitiesVo {
	return capabilities[k]
}

// DisplayName is how the Developer reads the program's name.
func (k AgentProgramKind) DisplayName() string {
	return capabilities[k].DisplayName
}

// Offers reports whether the program offers the level.
func (k AgentProgramKind) Offers(level PermissionLevel) bool {
	return slices.Contains(capabilities[k].OfferedLevels, level)
}

// HighestOfferedUpTo is the highest level the program offers that is not above ceiling; found is false when it offers
// none that low.
func (k AgentProgramKind) HighestOfferedUpTo(ceiling PermissionLevel) (PermissionLevel, bool) {
	offered := capabilities[k].OfferedLevels
	for index := len(offered) - 1; index >= 0; index-- {
		if !offered[index].Exceeds(ceiling) {
			return offered[index], true
		}
	}
	return "", false
}

// offeredText lists the levels the program offers in words: "approve edits, approve everything".
func (k AgentProgramKind) offeredText() string {
	words := make([]string, 0, len(capabilities[k].OfferedLevels))
	for _, level := range capabilities[k].OfferedLevels {
		words = append(words, level.Text())
	}
	return strings.Join(words, ", ")
}

// ModelNameVo is a text an Agent Program can be given as its model. Whether the program knows the model is the
// program's business; Cajex holds no list of models.
type ModelNameVo struct {
	value string
}

// NewModelNameVo trims the text and refuses what a program could read as something other than a model: a leading "-",
// an "=", a blank or a control character inside. An empty text names no model and is accepted.
func NewModelNameVo(raw string) (ModelNameVo, error) {
	name := strings.TrimSpace(raw)
	if strings.HasPrefix(name, "-") || strings.Contains(name, "=") || strings.ContainsFunc(name, unicode.IsSpace) || strings.ContainsFunc(name, unicode.IsControl) {
		return ModelNameVo{}, ErrNotAModelName.Reworded(terminaltext.TerminalTextSanitizer{}.SanitizeLine(name) + " is not a model name")
	}
	return ModelNameVo{value: name}, nil
}

// String is the model's name, empty when none is named.
func (m ModelNameVo) String() string {
	return m.value
}

// NewPermissionLevel parses a level by its id ("approve_edits") or its words ("approve edits"), trimmed and in any
// case; empty is found false, anything else is ErrPermissionLevelUnknown.
func NewPermissionLevel(text string) (level PermissionLevel, found bool, err error) {
	normalised := strings.ReplaceAll(strings.ToLower(strings.TrimSpace(text)), " ", "_")
	if normalised == "" {
		return "", false, nil
	}
	if !slices.Contains(permissionLevelOrder, PermissionLevel(normalised)) {
		return "", false, ErrPermissionLevelUnknown
	}
	return PermissionLevel(normalised), true, nil
}

// Exceeds reports whether the level is above the other.
func (l PermissionLevel) Exceeds(other PermissionLevel) bool {
	return slices.Index(permissionLevelOrder, l) > slices.Index(permissionLevelOrder, other)
}

// Lower is the lower of the two levels.
func (l PermissionLevel) Lower(other PermissionLevel) PermissionLevel {
	if l.Exceeds(other) {
		return other
	}
	return l
}

// Text is the level in words: "ask every time", "approve edits", "auto", "approve everything".
func (l PermissionLevel) Text() string {
	return strings.ReplaceAll(string(l), "_", " ")
}

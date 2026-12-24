// Package agentprogram knows the Agent Programs Cajex can run as agents: which exist, what each offers, which are
// installed, and how a spawner's choice of program, model and Permission Level is checked. It never names a flag or a
// file of a program: that is each program's proxy's business.
package agentprogram

import (
	"fmt"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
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
	// ReceivesTurnReminders is false for a program that cannot receive Turn Reminders: its agents are Degraded Agents.
	ReceivesTurnReminders bool
	// AsksFolderTrust is true for a program that asks whether to trust a folder it has not seen.
	AsksFolderTrust bool
	// Resumable is true for a program that reports its session so Cajex can resume it later.
	Resumable bool
	// LearnsAllowanceFromAgents is true for a program whose Allowance only its running agents can tell.
	LearnsAllowanceFromAgents bool
	// Wake tells whether an idle agent on the program can be made to start a turn from outside.
	Wake WakeSupportVo
	// HasHookServer is true for a program that runs its hooks below a second process of its own, the direct child of the
	// process Cajex started.
	HasHookServer bool
	// HidesIdleness is true for a program that has no hook for a turn the Developer interrupts, nor for a conversation it
	// was resumed into: that it waits is read from its screen.
	HidesIdleness bool
}

// WakeSupportVo is what is known of waking agents on one Agent Program.
type WakeSupportVo struct {
	Supported bool
	// WasTried is false while it has never been tried on a real installation.
	WasTried bool
	// MinimumVersion is the first version that can be woken; empty when it is not known.
	MinimumVersion string
}

// capabilities is the capability table: the one place program facts live.
var capabilities = map[AgentProgramKind]AgentProgramCapabilitiesVo{
	AgentProgramClaudeCode: {
		DisplayName: "Claude Code", UsualNames: []string{"claude"}, OfferedLevels: permissionLevelOrder,
		ReceivesTurnReminders: true, AsksFolderTrust: true, Resumable: true, LearnsAllowanceFromAgents: true,
		Wake: WakeSupportVo{Supported: true, WasTried: true, MinimumVersion: "2.1.335"},
	},
	AgentProgramCodex: {
		DisplayName: "Codex", UsualNames: []string{"codex"}, OfferedLevels: permissionLevelOrder,
		ReceivesTurnReminders: true, AsksFolderTrust: true, Resumable: true,
		Wake: WakeSupportVo{Supported: true},
	},
	AgentProgramOpenCode: {
		DisplayName: "OpenCode", UsualNames: []string{"opencode", "opencode-cli"},
		OfferedLevels:         []PermissionLevel{PermissionLevelAskEveryTime, PermissionLevelApproveEdits, PermissionLevelApproveEverything},
		ReceivesTurnReminders: true, AsksFolderTrust: false, Resumable: true, HasHookServer: true,
		Wake: WakeSupportVo{Supported: true, WasTried: true, MinimumVersion: "2.0"},
	},
	AgentProgramJunie: {
		DisplayName: "Junie", UsualNames: []string{"junie"},
		OfferedLevels:         []PermissionLevel{PermissionLevelApproveEdits, PermissionLevelApproveEverything},
		ReceivesTurnReminders: false, AsksFolderTrust: true, Resumable: true,
	},
	AgentProgramAntigravity: {
		DisplayName: "Antigravity", UsualNames: []string{"agy"}, OfferedLevels: permissionLevelOrder,
		ReceivesTurnReminders: true, AsksFolderTrust: true, Resumable: true, HidesIdleness: true,
		Wake: WakeSupportVo{Supported: true, WasTried: true},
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

// IsRunBy reports whether an executable is the program: it carries one of the names the program is installed under, by
// itself or followed by the platform it was built for ("codex-aarch64-apple-darwin").
func (k AgentProgramKind) IsRunBy(executable string) bool {
	base := filepath.Base(executable)
	return slices.ContainsFunc(capabilities[k].UsualNames, func(name string) bool {
		return base == name || strings.HasPrefix(base, name+"-")
	})
}

// Capabilities is the program's row of the capability table.
func (k AgentProgramKind) Capabilities() AgentProgramCapabilitiesVo {
	return capabilities[k]
}

// DisplayName is how the Developer reads the program's name.
func (k AgentProgramKind) DisplayName() string {
	return capabilities[k].DisplayName
}

// LevelUpTo is the highest level the program offers that is not above ceiling, else the lowest it offers: that one is
// above ceiling, for whoever set the ceiling to refuse.
func (k AgentProgramKind) LevelUpTo(ceiling PermissionLevel) PermissionLevel {
	offered := capabilities[k].OfferedLevels
	for _, level := range slices.Backward(offered) {
		if !level.Exceeds(ceiling) {
			return level
		}
	}
	return offered[0]
}

// CheckOffered refuses a level the program does not offer, naming those it does.
func (k AgentProgramKind) CheckOffered(level PermissionLevel) error {
	offered := capabilities[k].OfferedLevels
	if slices.Contains(offered, level) {
		return nil
	}
	words := make([]string, 0, len(offered))
	for _, one := range offered {
		words = append(words, one.Text())
	}
	return ErrPermissionLevelNotOffered.Reworded(fmt.Sprintf(
		"%s does not offer %s; it offers: %s", k.DisplayName(), level.Text(), strings.Join(words, ", ")))
}

// versionNumber finds the first dotted number in what a program prints about its version.
var versionNumber = regexp.MustCompile(`\d+(?:\.\d+)+`)

// ProgramVersionVo is the version of an installed Agent Program; without parts it is not known.
type ProgramVersionVo struct {
	parts []int
}

// NewProgramVersionVo reads the version out of what a program prints: "2.1.357 (Claude Code)", "opencode v2.3.2". A text
// without one is a version that is not known.
func NewProgramVersionVo(text string) ProgramVersionVo {
	version := ProgramVersionVo{}
	for part := range strings.SplitSeq(versionNumber.FindString(text), ".") {
		number, err := strconv.Atoi(part)
		if err != nil {
			return ProgramVersionVo{}
		}
		version.parts = append(version.parts, number)
	}
	return version
}

// IsBefore reports whether the version is known and older than the other; a missing part counts as 0.
func (v ProgramVersionVo) IsBefore(other ProgramVersionVo) bool {
	for index := range max(len(v.parts), len(other.parts)) {
		own, others := 0, 0
		if index < len(v.parts) {
			own = v.parts[index]
		}
		if index < len(other.parts) {
			others = other.parts[index]
		}
		if own != others {
			return len(v.parts) > 0 && own < others
		}
	}
	return false
}

// Outlook tells whether agents on a program with the support, of the version, are woken: only a version known to be too
// old is not.
func (w WakeSupportVo) Outlook(version ProgramVersionVo) WakeOutlook {
	if !w.Supported || version.IsBefore(NewProgramVersionVo(w.MinimumVersion)) {
		return WakeOutlookNotWoken
	}
	return WakeOutlookWoken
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

package window

import (
	"fmt"
	"strings"
	"time"

	"charm.land/lipgloss/v2"

	"github.com/charmbracelet/x/ansi"

	"github.com/CodeMachine0121/cajex/internal/utilities/terminaltext"
	"github.com/CodeMachine0121/cajex/tui/canvas"
)

// AgentStatus is the lifecycle state of an agent as the window shows it.
type AgentStatus string

// The lifecycle states an agent moves through.
const (
	AgentStatusStarting AgentStatus = "starting"
	AgentStatusRunning  AgentStatus = "running"
	AgentStatusExited   AgentStatus = "exited"
	AgentStatusQueued   AgentStatus = "queued"
	AgentStatusFrozen   AgentStatus = "frozen"
)

// Exit reasons the Daemon records when an agent exits.
const (
	ExitReasonProcessExited        = "process_exited"
	ExitReasonStopped              = "stopped"
	ExitReasonInterruptedByRestart = "interrupted_by_restart"
	ExitReasonStartFailed          = "start_failed"
	ExitReasonDaemonStopped        = "daemon_stopped"
)

// BoardDto is one open Board of the current project.
type BoardDto struct {
	ID   string
	Name string
}

// DisplayName is the Board's name made safe to draw.
func (b BoardDto) DisplayName() string {
	var sanitizer terminaltext.TerminalTextSanitizer
	return sanitizer.SanitizeLine(b.Name)
}

// CloseQuestion asks whether to close the Board with this many live agents.
func (b BoardDto) CloseQuestion(liveCount int) string {
	noun := "live agents"
	if liveCount == 1 {
		noun = "live agent"
	}
	return fmt.Sprintf("Close board %s? %d %s will be stopped.", b.DisplayName(), liveCount, noun)
}

// ProjectDto is one registered project.
type ProjectDto struct {
	ProjectID string
	Name      string
	RootPath  string
	Open      bool
	// CurrentBranch is the branch checked out in the project folder; empty when unknown or detached.
	CurrentBranch string
}

// DisplayName is the project's name made safe to draw: escape and control sequences are dropped so a name can never
// repaint the window.
func (p ProjectDto) DisplayName() string {
	var sanitizer terminaltext.TerminalTextSanitizer
	return sanitizer.SanitizeLine(p.Name)
}

// AgentDto is one agent. ParentAgentID is empty while the Daemon does not record who started an agent.
type AgentDto struct {
	AgentID            string
	ProjectID          string
	ParentAgentID      string
	Name               string
	Status             AgentStatus
	ExitCode           *int
	ExitReason         string
	CreatedAtUnixMilli int64
	// QueuePosition is the 1-based place in the project's Spawn Queue; 0 unless the agent is queued.
	QueuePosition int
	// WorkingDirectory is the folder the agent works in: the project folder, a folder inside it, or a worktree.
	WorkingDirectory string
	// ExitedAtUnixMilli is 0 while the agent has not exited.
	ExitedAtUnixMilli int64
	// LacksTurnReminders is true for a Degraded Agent (and for an agent with an unsupported program).
	LacksTurnReminders bool
	// CannotBeWoken is true once three tries to wake the idle agent failed, until it works again.
	CannotBeWoken bool
	// UnsupportedProgram marks an earlier agent that ran no supported Agent Program.
	UnsupportedProgram bool
	// Resumable is true when the Developer may resume this agent into its previous conversation.
	Resumable bool
	// BoardID is the Board the agent is on; empty for an agent started before Boards became flat (shown on no Board).
	BoardID string
}

// DisplayName is the agent's name made safe to draw: escape and control sequences are dropped so a name can never
// repaint the window.
func (a AgentDto) DisplayName() string {
	var sanitizer terminaltext.TerminalTextSanitizer
	return sanitizer.SanitizeLine(a.Name)
}

// EndedByRestart reports whether the agent exited because of a Daemon restart or Daemon stop.
func (a AgentDto) EndedByRestart() bool {
	return a.Status == AgentStatusExited &&
		(a.ExitReason == ExitReasonInterruptedByRestart || a.ExitReason == ExitReasonDaemonStopped)
}

// WasStopped reports whether somebody stopped the agent: the Developer or another agent.
func (a AgentDto) WasStopped() bool {
	return a.Status == AgentStatusExited && a.ExitReason == ExitReasonStopped
}

// EndedBefore reports whether the agent had ended for good before the moment. One that can be resumed or was ended by a
// Daemon restart or stop had not: the Developer sees their team again after a restart.
func (a AgentDto) EndedBefore(moment time.Time) bool {
	return a.Status == AgentStatusExited && !a.Resumable && !a.EndedByRestart() && a.ExitedAtUnixMilli < moment.UnixMilli()
}

// TypingRefusal says why nothing can be typed into the agent now; empty when it runs.
func (a AgentDto) TypingRefusal() string {
	switch a.Status {
	case AgentStatusExited:
		return a.DisplayName() + " has ended"
	case AgentStatusQueued:
		return a.DisplayName() + " is waiting in the spawn queue"
	case AgentStatusFrozen:
		return a.DisplayName() + " is frozen"
	case AgentStatusStarting:
		return a.DisplayName() + " is still starting"
	}
	return ""
}

// ResumeLabel is the resume state shown on an exited agent's tile: "resumable" when it can be resumed,
// "cannot be resumed" when it was ended by a restart or Daemon stop and cannot be resumed, else empty.
func (a AgentDto) ResumeLabel() string {
	if a.Status != AgentStatusExited {
		return ""
	}
	if a.Resumable {
		return "resumable"
	}
	if a.EndedByRestart() {
		return "cannot be resumed"
	}
	return ""
}

// IsLive reports whether the agent is starting, running or frozen.
func (a AgentDto) IsLive() bool {
	return a.Status == AgentStatusStarting || a.Status == AgentStatusRunning || a.Status == AgentStatusFrozen
}

// HasBoardWarning reports whether the agent puts its Board tab in the warning colour: frozen, failed exit (not
// stopped or ended by a clean Daemon stop), failed to start, or cut off by a Daemon crash.
func (a AgentDto) HasBoardWarning() bool {
	if a.Status == AgentStatusFrozen {
		return true
	}
	if a.Status != AgentStatusExited {
		return false
	}
	switch a.ExitReason {
	case ExitReasonStopped, ExitReasonDaemonStopped:
		return false
	case ExitReasonStartFailed, ExitReasonInterruptedByRestart:
		return true
	default:
		return a.ExitCode != nil && *a.ExitCode != 0
	}
}

// Note is what the tile title adds about how the agent can be reached: "unsupported program" for an earlier agent on
// another program, "cannot be woken" after three failed tries, "no turn reminder" for a Degraded Agent, else nothing.
func (a AgentDto) Note() string {
	switch {
	case a.UnsupportedProgram:
		return "unsupported program"
	case a.CannotBeWoken:
		return "cannot be woken"
	case a.LacksTurnReminders:
		return "no turn reminder"
	}
	return ""
}

// StatusWord is the status as a tile title shows it: RUN, START, QUEUE #n, FROZEN, EXIT n (EXIT when the code is unknown).
func (a AgentDto) StatusWord() string {
	switch a.Status {
	case AgentStatusRunning:
		return "RUN"
	case AgentStatusStarting:
		return "START"
	case AgentStatusQueued:
		return fmt.Sprintf("QUEUE #%d", a.QueuePosition)
	case AgentStatusFrozen:
		return "FROZEN"
	}
	if a.ExitCode == nil {
		return "EXIT"
	}
	return fmt.Sprintf("EXIT %d", *a.ExitCode)
}

// StatusStyle is the colour of the status word: emerald running, amber starting or queued, cyan frozen, rose for a
// failing exit, muted for a clean one.
func (a AgentDto) StatusStyle() lipgloss.Style {
	switch a.Status {
	case AgentStatusRunning:
		return canvas.StyleEmerald
	case AgentStatusStarting, AgentStatusQueued:
		return canvas.StyleAmber
	case AgentStatusFrozen:
		return canvas.StyleCyan
	}
	if a.ExitCode != nil && *a.ExitCode != 0 {
		return canvas.StyleRose
	}
	return canvas.StyleMuted
}

// StatusDot is ● in the status colour, ○ once the agent ended.
func (a AgentDto) StatusDot() string {
	if a.Status == AgentStatusExited {
		return canvas.StyleMuted.Render("○")
	}
	return a.StatusStyle().Render("●")
}

// AgentChoiceDto is one agent the Developer can go to.
type AgentChoiceDto struct {
	Agent AgentDto
	Board BoardDto
	// Depth is how many listed agents of its Board are above the agent; 0 at the top level.
	Depth int
	// StartedBy is the name, safe to draw, of the closest listed agent above it when that is on another Board; else empty.
	StartedBy string
	IsFocused bool
	HasTile   bool
}

// WorktreeDto is one worktree of the current project.
type WorktreeDto struct {
	WorktreeID   string
	Branch       string
	CheckoutPath string
	// OwnerName is the agent the worktree was made for; BaseBranch the branch it was made from.
	OwnerName  string
	BaseBranch string
	// RepositoryPlace is the place of the worktree's repository inside the Project Folder ("." for the folder itself).
	RepositoryPlace string
}

// RepositoryDto is one repository of the current project: its place inside the Project Folder and its top folder.
type RepositoryDto struct {
	Place  string
	Folder string
}

// ChangeCountsVo is how many lines a worktree's Changes added and removed: committed, uncommitted and new files.
type ChangeCountsVo struct {
	Added   int
	Removed int
}

// WindowSnapshotDto is everything one refresh learns from the Daemon.
type WindowSnapshotDto struct {
	// ProjectID is the project the worktrees and repositories were listed for ("" when none were asked for).
	ProjectID string
	Projects  []ProjectDto
	Agents    []AgentDto
	Boards    []BoardDto
	Worktrees []WorktreeDto
	// Repositories are the project's repositories, ordered by place; the Daemon searches for them on a slow cadence.
	Repositories []RepositoryDto
	// RepositoriesKnown is false until a search for the project's repositories has answered.
	RepositoriesKnown bool
	// FrozenProjectIDs are the projects that are frozen right now.
	FrozenProjectIDs []string
	// Warnings are the projects whose agents hit the message rate limit.
	Warnings []RateLimitWarningDto
	// RemovalRequests are the worktree removals, of every project, that wait for the Developer, oldest first.
	RemovalRequests []RemovalRequestDto
}

// WindowOverviewDto is what one refresh learns about every project.
type WindowOverviewDto struct {
	Projects         []ProjectDto
	Agents           []AgentDto
	FrozenProjectIDs []string
	Warnings         []RateLimitWarningDto
	RemovalRequests  []RemovalRequestDto
}

// ToSnapshot is the overview together with what was learned about one project; no details when none was asked for.
func (o WindowOverviewDto) ToSnapshot(details ProjectDetailsDto) WindowSnapshotDto {
	return WindowSnapshotDto{
		ProjectID: details.ProjectID, Projects: o.Projects, Agents: o.Agents, Boards: details.Boards, Worktrees: details.Worktrees,
		Repositories: details.Repositories, RepositoriesKnown: details.RepositoriesKnown,
		FrozenProjectIDs: o.FrozenProjectIDs, Warnings: o.Warnings, RemovalRequests: o.RemovalRequests,
	}
}

// ProjectDetailsDto is what one refresh learns about one project only.
type ProjectDetailsDto struct {
	ProjectID    string
	Boards       []BoardDto
	Worktrees    []WorktreeDto
	Repositories []RepositoryDto
	// RepositoriesKnown is false until a search for the project's repositories has answered.
	RepositoriesKnown bool
}

// RemovalRequestDto is a worktree removal an agent asked for.
type RemovalRequestDto struct {
	RequestID    string
	AgentName    string
	ProjectName  string
	Branch       string
	CheckoutPath string
	// LostFiles are the files whose uncommitted changes are lost.
	LostFiles            []string
	LosesUnmergedCommits bool
}

// RateLimitWarningDto says that a project's agents hit the message rate limit.
type RateLimitWarningDto struct {
	ProjectID    string
	RefusedCount int
}

// MessageDto is one message, result report or notice between two agents of a project.
type MessageDto struct {
	SenderAgentID    string
	SenderName       string
	RecipientAgentID string
	RecipientName    string
	// Kind says what it is in a word: "request", "reply", "note", "report", "quiet" or "cannot be woken".
	Kind            string
	Body            string
	SentAtUnixMilli int64
}

// SenderDisplayName is the sender's name made safe to draw.
func (m MessageDto) SenderDisplayName() string {
	var sanitizer terminaltext.TerminalTextSanitizer
	return sanitizer.SanitizeLine(m.SenderName)
}

// RecipientDisplayName is the recipient's name made safe to draw.
func (m MessageDto) RecipientDisplayName() string {
	var sanitizer terminaltext.TerminalTextSanitizer
	return sanitizer.SanitizeLine(m.RecipientName)
}

// BodyLines is the message text made safe and wrapped to the width: control and escape sequences an agent put in
// the text are dropped so it can never repaint the window.
func (m MessageDto) BodyLines(width int) []string {
	var sanitizer terminaltext.TerminalTextSanitizer
	return strings.Split(ansi.Wrap(sanitizer.Sanitize(m.Body), max(width, 1), ""), "\n")
}

// Heading is the row above the text: when it was sent, by whom to whom and what kind it is.
func (m MessageDto) Heading(isHighlighted bool) string {
	heading := canvas.Gutter(isHighlighted, true) +
		canvas.StyleMuted.Render(time.UnixMilli(m.SentAtUnixMilli).Format("15:04:05")) + " " +
		canvas.RowText(m.SenderDisplayName()+" → "+m.RecipientDisplayName(), isHighlighted, true)
	if m.Kind != "" {
		heading += " " + canvas.StyleMuted.Render(m.Kind)
	}
	return heading
}

// RegisterProjectDto is the input of adding a project.
type RegisterProjectDto struct {
	Path string
	Name string
}

// StartAgentDto is the input of starting an agent.
type StartAgentDto struct {
	ProjectID        string
	WorkingDirectory string
	// Command is the Agent Program's id.
	Command string
	Args    []string
	// PermissionLevel is the Root Agent's level.
	PermissionLevel string
	// Board is the optional Board name the new agent joins.
	Board string
}

// AgentProgramDto is one supported Agent Program as the picker shows it.
type AgentProgramDto struct {
	ID          string
	DisplayName string
	Installed   bool
	// OfferedLevels are the Permission Levels it offers, lowest first.
	OfferedLevels []string
	IsDefault     bool
	// WakesIdleAgents is true when its idle agents are woken by what arrives for them, WasWakeTried when that was seen
	// to work.
	WakesIdleAgents bool
	WasWakeTried    bool
}

// WakeNote is what the program picker says about waking the program's idle agents.
func (a AgentProgramDto) WakeNote() string {
	switch {
	case !a.WakesIdleAgents:
		return "not woken"
	case !a.WasWakeTried:
		return "woken, not yet tried"
	}
	return "woken"
}

// MergeOutcomeDto is how merging a worktree into its base branch ended: merged as one change, or a conflict that
// merged nothing.
type MergeOutcomeDto struct {
	Merged     bool
	BaseBranch string
	// MergedCommit is the full id of the change; empty on a conflict.
	MergedCommit string
	// ConflictingPaths are the files that conflict, sorted; empty when merged.
	ConflictingPaths []string
}

// mergedCommitShown is how many characters of a change id the summary shows, as git's short ids do.
const mergedCommitShown = 12

// conflictsShown is how many conflicting files the summary names before it only counts the rest.
const conflictsShown = 3

// Summary is the outcome as one line, naming the worktree by name: "merged cajex/a into main as 1a2b3c4d5e6f", or
// "conflict merging cajex/a into main, nothing was merged: a.go, b.go, c.go +2 more"; a merge that is neither (a Daemon
// that sent no outcome) says so.
func (o MergeOutcomeDto) Summary(name string) string {
	if o.Merged {
		return fmt.Sprintf("merged %s into %s as %s", name, o.BaseBranch, o.MergedCommit[:min(len(o.MergedCommit), mergedCommitShown)])
	}
	if len(o.ConflictingPaths) == 0 {
		return fmt.Sprintf("merging %s ended without an outcome, nothing was merged", name)
	}
	files := strings.Join(o.ConflictingPaths[:min(len(o.ConflictingPaths), conflictsShown)], ", ")
	if more := len(o.ConflictingPaths) - conflictsShown; more > 0 {
		files += fmt.Sprintf(" +%d more", more)
	}
	return fmt.Sprintf("conflict merging %s into %s, nothing was merged: %s", name, o.BaseBranch, files)
}

// ResumeOutcome says how resuming one agent of a Project ended.
type ResumeOutcome string

const (
	ResumeOutcomeResumed      ResumeOutcome = "resumed"
	ResumeOutcomeQueued       ResumeOutcome = "queued"
	ResumeOutcomeNotResumable ResumeOutcome = "not_resumable"
	ResumeOutcomeFailed       ResumeOutcome = "failed"
)

// ResumedAgentDto is one agent handled by ResumeProject.
type ResumedAgentDto struct {
	AgentID       string
	Name          string
	Outcome       ResumeOutcome
	QueuePosition int
	Reason        string
}

// DisplayName is the agent's name made safe to draw.
func (a ResumedAgentDto) DisplayName() string {
	var sanitizer terminaltext.TerminalTextSanitizer
	return sanitizer.SanitizeLine(a.Name)
}

// DisplayReason is the refusal or failure reason made safe to draw.
func (a ResumedAgentDto) DisplayReason() string {
	var sanitizer terminaltext.TerminalTextSanitizer
	return sanitizer.SanitizeLine(a.Reason)
}

// ResumeProjectDto is the result of resuming a Project's interrupted agents.
type ResumeProjectDto struct {
	Agents []ResumedAgentDto
}

// Notice summarises the resume result as one safe bottom-line notice:
// "resumed N · queued M · not resumable: <name> (<reason>), …" or "no agent to resume".
func (r ResumeProjectDto) Notice() string {
	if len(r.Agents) == 0 {
		return "no agent to resume"
	}
	resumed, queued := 0, 0
	var notResumable, failed []string
	for _, entry := range r.Agents {
		switch entry.Outcome {
		case ResumeOutcomeResumed:
			resumed++
		case ResumeOutcomeQueued:
			queued++
		case ResumeOutcomeNotResumable:
			notResumable = append(notResumable, entry.labelWithReason())
		case ResumeOutcomeFailed:
			failed = append(failed, entry.labelWithReason())
		}
	}
	parts := make([]string, 0, 4)
	if resumed > 0 {
		parts = append(parts, fmt.Sprintf("resumed %d", resumed))
	}
	if queued > 0 {
		parts = append(parts, fmt.Sprintf("queued %d", queued))
	}
	if len(notResumable) > 0 {
		parts = append(parts, "not resumable: "+strings.Join(notResumable, ", "))
	}
	if len(failed) > 0 {
		parts = append(parts, "failed: "+strings.Join(failed, ", "))
	}
	if len(parts) == 0 {
		return "no agent to resume"
	}
	return strings.Join(parts, " · ")
}

func (a ResumedAgentDto) labelWithReason() string {
	name, reason := a.DisplayName(), a.DisplayReason()
	if reason == "" {
		return name
	}
	return fmt.Sprintf("%s (%s)", name, reason)
}

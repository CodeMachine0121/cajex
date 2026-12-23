package tui

import (
	"fmt"
	"slices"

	"github.com/CodeMachine0121/cajex/internal/utilities/terminaltext"
	"github.com/CodeMachine0121/cajex/tui/window"
)

// namedLostFiles is the most lost files the question names, so it fits a small window.
const namedLostFiles = 6

// RemovalPromptDomain keeps the worktree removals agents asked for, which of them the window asks about, and which the
// Developer put off or already answered.
type RemovalPromptDomain struct {
	waiting []window.RemovalRequestDto
	settled map[string]bool
	shownID string
}

// NewRemovalPromptDomain starts with nothing waiting.
func NewRemovalPromptDomain() *RemovalPromptDomain {
	return &RemovalPromptDomain{settled: map[string]bool{}}
}

// Apply takes over what waits now; what the window knew of requests that ended is forgotten.
func (p *RemovalPromptDomain) Apply(waiting []window.RemovalRequestDto) {
	p.waiting = waiting
	settled := map[string]bool{}
	for _, request := range waiting {
		if p.settled[request.RequestID] {
			settled[request.RequestID] = true
		}
	}
	p.settled = settled
	if _, waits := p.Shown(); !waits {
		p.shownID = ""
	}
}

// Shown is the request the window asks about; false when it asks about none or that one no longer waits.
func (p *RemovalPromptDomain) Shown() (window.RemovalRequestDto, bool) {
	index := slices.IndexFunc(p.waiting, func(request window.RemovalRequestDto) bool { return request.RequestID == p.shownID })
	if p.shownID == "" || index < 0 {
		return window.RemovalRequestDto{}, false
	}
	return p.waiting[index], true
}

// ShowNext asks about the oldest request the Developer has not seen; false when there is none.
func (p *RemovalPromptDomain) ShowNext() bool {
	for _, request := range p.waiting {
		if !p.settled[request.RequestID] {
			p.shownID = request.RequestID
			return true
		}
	}
	return false
}

// Reopen asks about the oldest waiting request, also one that was put off; false when none waits.
func (p *RemovalPromptDomain) Reopen() bool {
	clear(p.settled)
	return p.ShowNext()
}

// Settle stops asking about the shown request: it was answered or put off.
func (p *RemovalPromptDomain) Settle() {
	if p.shownID != "" {
		p.settled[p.shownID] = true
	}
	p.shownID = ""
}

// Notice is what the top bar says about the waiting requests; empty when none waits.
func (p *RemovalPromptDomain) Notice() string {
	switch len(p.waiting) {
	case 0:
		return ""
	case 1:
		return "! 1 worktree removal waits"
	default:
		return fmt.Sprintf("! %d worktree removals wait", len(p.waiting))
	}
}

// Facts are the lines that tell the Developer what the shown request removes. Names come from agents and repositories, so nothing in them acts on the terminal.
func (p *RemovalPromptDomain) Facts() []string {
	request, _ := p.Shown()
	var sanitizer terminaltext.TerminalTextSanitizer
	return []string{
		sanitizer.SanitizeLine(request.AgentName + " asks to remove a worktree"),
		sanitizer.SanitizeLine("Project: " + request.ProjectName),
		sanitizer.SanitizeLine("Branch:  " + request.Branch),
		sanitizer.SanitizeLine("Folder:  " + request.CheckoutPath),
	}
}

// Losses are the lines on what the shown request loses; empty when nothing is lost.
func (p *RemovalPromptDomain) Losses() []string {
	request, _ := p.Shown()
	var sanitizer terminaltext.TerminalTextSanitizer
	var lines []string
	if request.LosesUnmergedCommits {
		lines = append(lines, "Lost: commits that were never merged")
	}
	if len(request.LostFiles) == 0 {
		return lines
	}
	lines = append(lines, fmt.Sprintf("Lost: uncommitted changes in %d file(s)", len(request.LostFiles)))
	for _, file := range request.LostFiles[:min(len(request.LostFiles), namedLostFiles)] {
		lines = append(lines, sanitizer.SanitizeLine("  "+file))
	}
	if more := len(request.LostFiles) - namedLostFiles; more > 0 {
		lines = append(lines, fmt.Sprintf("  and %d more", more))
	}
	return lines
}

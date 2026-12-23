package tui

import (
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/CodeMachine0121/cajex/internal/utilities/terminaltext"
	"github.com/CodeMachine0121/cajex/tui/window"
)

// removalReadTime is how long a question that opened by itself is on screen before y counts, so a y meant for the
// question before it approves nothing.
const removalReadTime = time.Second

// The most rows a fact takes, so what is lost always stays on screen.
const (
	factRows   = 1
	folderRows = 3
)

// namedLostFiles is the most lost files the question names, so it fits a small window.
const namedLostFiles = 6

// RemovalPromptDomain keeps the worktree removals agents asked for, which of them the window asks about, and which the
// Developer put off or already answered.
type RemovalPromptDomain struct {
	waiting []window.RemovalRequestDto
	settled map[string]bool
	shownID string
	// readyAt is when an approval counts: a question that opened by itself has to be on screen for a moment first.
	readyAt time.Time
}

// NewRemovalPromptDomain starts with nothing waiting.
func NewRemovalPromptDomain() *RemovalPromptDomain {
	return &RemovalPromptDomain{settled: map[string]bool{}}
}

// Apply takes over what waits now; what the window knew of requests that ended is forgotten. It reports whether the
// shown request ended.
func (p *RemovalPromptDomain) Apply(waiting []window.RemovalRequestDto) bool {
	p.waiting = waiting
	settled := map[string]bool{}
	for _, request := range waiting {
		if p.settled[request.RequestID] {
			settled[request.RequestID] = true
		}
	}
	p.settled = settled
	_, waits := p.Shown()
	ended := p.shownID != "" && !waits
	if ended {
		p.shownID = ""
	}
	return ended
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
func (p *RemovalPromptDomain) ShowNext(now time.Time) bool {
	for _, request := range p.waiting {
		if !p.settled[request.RequestID] {
			p.shownID, p.readyAt = request.RequestID, now.Add(removalReadTime)
			return true
		}
	}
	return false
}

// Reopen asks, because the Developer wants to answer, about the oldest waiting request, also one that was put off;
// false when none waits.
func (p *RemovalPromptDomain) Reopen() bool {
	clear(p.settled)
	return p.ShowNext(time.Time{})
}

// CanApprove reports whether the question has been on screen long enough for a y to be meant for it.
func (p *RemovalPromptDomain) CanApprove(now time.Time) bool { return !now.Before(p.readyAt) }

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

// removalLineVo is one line of the question: its text, the most rows it may take and whether it tells of a loss.
type removalLineVo struct {
	text   string
	rows   int
	isLoss bool
}

// Lines tell the Developer who asks and what is lost, then what is removed. The names come from agents and repositories,
// so nothing in them acts on the terminal or changes how the text around it reads.
func (p *RemovalPromptDomain) Lines() []removalLineVo {
	request, _ := p.Shown()
	var sanitizer terminaltext.TerminalTextSanitizer
	safe := func(name string) string {
		return strings.Map(func(character rune) rune {
			if unicode.Is(unicode.Cf, character) {
				return -1
			}
			return character
		}, sanitizer.SanitizeLine(name))
	}
	lines := []removalLineVo{{text: safe(request.AgentName) + " asks to remove a worktree", rows: factRows}}
	lose := func(text string) { lines = append(lines, removalLineVo{text: text, rows: 1, isLoss: true}) }
	if request.LosesUnmergedCommits {
		lose("Lost: commits that were never merged")
	}
	if count := len(request.LostFiles); count > 0 {
		lose(fmt.Sprintf("Lost: uncommitted changes in %d file(s)", count))
		for _, file := range request.LostFiles[:min(count, namedLostFiles)] {
			lose("  " + safe(file))
		}
		if more := count - namedLostFiles; more > 0 {
			lose(fmt.Sprintf("  and %d more", more))
		}
	}
	return append(lines,
		removalLineVo{text: "Project: " + safe(request.ProjectName), rows: factRows},
		removalLineVo{text: "Branch:  " + safe(request.Branch), rows: factRows},
		removalLineVo{text: "Folder:  " + safe(request.CheckoutPath), rows: folderRows})
}

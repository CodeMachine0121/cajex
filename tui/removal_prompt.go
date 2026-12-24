package tui

import (
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/CodeMachine0121/cajex/internal/utilities/plural"
	"github.com/CodeMachine0121/cajex/internal/utilities/terminaltext"
	"github.com/CodeMachine0121/cajex/tui/canvas"
	"github.com/CodeMachine0121/cajex/tui/page"
	"github.com/CodeMachine0121/cajex/tui/window"
)

// removalReadTime is how long a question that opened by itself is on screen before y counts, so a y meant for the
// question before it approves nothing. A question that interrupted typing takes no answer until no key came for as long.
const removalReadTime = time.Second

// The most rows a fact takes, so what is lost always stays on screen.
const (
	factRows   = 1
	folderRows = 3
)

// namedLostFiles is the most lost files the question names, so it fits a small window.
const namedLostFiles = 6

// removalAnswerKeys are the keys that answer the question or put it off.
var removalAnswerKeys = []string{"y", "Y", "n", "N", "esc"}

// removalVerdictVo is how the Developer answered a removal.
type removalVerdictVo int

const (
	removalRefused removalVerdictVo = iota
	removalApproved
)

// RemovalPromptDomain keeps the worktree removals agents asked for, which of them the window asks about, and which the
// Developer put off or already answered. It is the pop-up of the shown one.
type RemovalPromptDomain struct {
	clock  func() time.Time
	answer func(request window.RemovalRequestDto, verdict removalVerdictVo) tea.Cmd
	warn   func(text string) tea.Cmd
	// windowWidth and windowHeight are 0 until the window knows its size.
	windowWidth, windowHeight int

	waiting []window.RemovalRequestDto
	settled map[string]bool
	shownID string
	// readyAt is when an approval counts: a question that opened by itself has to be on screen for a moment first.
	readyAt time.Time
	// interruptsTyping is true for a question that opened while the Developer typed: the keys on their way were meant for
	// an agent, a Terminal or a search.
	interruptsTyping bool
}

// NewRemovalPromptDomain starts with nothing waiting. answer sends the Developer's verdict; warn says why a key was
// refused.
func NewRemovalPromptDomain(clock func() time.Time, answer func(request window.RemovalRequestDto, verdict removalVerdictVo) tea.Cmd, warn func(text string) tea.Cmd) *RemovalPromptDomain {
	return &RemovalPromptDomain{clock: clock, answer: answer, warn: warn, settled: map[string]bool{}}
}

// Resize keeps the size of the window: a question that does not fit it cannot be approved.
func (p *RemovalPromptDomain) Resize(width, height int) {
	p.windowWidth, p.windowHeight = width, height
}

func (p *RemovalPromptDomain) Focus() FocusVo { return FocusRemoval }

func (p *RemovalPromptDomain) KeyHints() []page.KeyHintVo { return hintsRemoval }

// HandleKey answers the shown removal with y or n, or puts it off with esc. Enter is no answer: it is pressed too
// easily. A question that interrupted typing takes an answer only after a pause, so no word answers it.
func (p *RemovalPromptDomain) HandleKey(key tea.KeyPressMsg) (page.PopUpAnswerVo, tea.Cmd) {
	request, waits := p.Shown()
	if !waits {
		return page.PopUpDismissed, nil
	}
	pressed, verdict, now := key.String(), removalRefused, p.clock()
	if isAnswer := slices.Contains(removalAnswerKeys, pressed); p.interruptsTyping && (!isAnswer || now.Before(p.readyAt)) {
		p.readyAt = now.Add(removalReadTime)
		return page.PopUpPending, p.warn("stop typing for a second, then answer")
	}
	switch pressed {
	case "y", "Y":
		if p.windowWidth < widestPopUp || len(p.View(p.windowWidth, p.windowHeight)) > p.windowHeight-chromeHeight {
			return page.PopUpPending, p.warn("the window is too small to show what is removed")
		}
		if now.Before(p.readyAt) {
			return page.PopUpPending, nil
		}
		verdict = removalApproved
	case "n", "N", "esc":
	default:
		return page.PopUpPending, nil
	}
	p.settled[p.shownID] = true
	p.shownID = ""
	if pressed == "esc" {
		return page.PopUpDismissed, nil
	}
	return page.PopUpAccepted, p.answer(request, verdict)
}

// View asks about the shown removal: who asks, what is lost and what goes. Every line keeps to its rows, a longer one
// ends in "…".
func (p *RemovalPromptDomain) View(width, _ int) []string {
	boxWidth := popUpWidth(width)
	inner := max(boxWidth-4, 1)
	var lines []string
	for _, line := range p.Lines() {
		style := canvas.StyleText
		if line.isLoss {
			style = canvas.StyleRose
		}
		for _, row := range strings.Split(ansi.Hardwrap(ansi.Truncate(line.text, inner*line.rows, "…"), inner, true), "\n") {
			lines = append(lines, " "+style.Render(row))
		}
	}
	lines = append(lines, "", " "+renderHints(hintsRemoval, canvas.StyleTextBold))
	return canvas.PopUp("Remove worktree?", lines, boxWidth)
}

// Follow takes over what waits now; what the window knew of requests that ended is forgotten. It reports whether the
// shown request ended.
func (p *RemovalPromptDomain) Follow(waiting []window.RemovalRequestDto) bool {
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

// ShowNext asks about the oldest request the Developer has not seen; false when there is none. interruptsTyping says
// that the Developer types meanwhile.
func (p *RemovalPromptDomain) ShowNext(now time.Time, interruptsTyping bool) bool {
	for _, request := range p.waiting {
		if !p.settled[request.RequestID] {
			p.shownID, p.readyAt, p.interruptsTyping = request.RequestID, now.Add(removalReadTime), interruptsTyping
			return true
		}
	}
	return false
}

// Reopen asks, because the Developer wants to answer, about the oldest waiting request, also one that was put off;
// false when none waits.
func (p *RemovalPromptDomain) Reopen() bool {
	clear(p.settled)
	return p.ShowNext(time.Time{}, false)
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
		lose("Lost: uncommitted changes in " + plural.Count(count, "file", "files"))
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

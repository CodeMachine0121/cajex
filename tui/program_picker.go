package tui

import (
	"slices"
	"strings"

	"github.com/CodeMachine0121/cajex/tui/window"
)

const (
	// pickerDefaultLevel is the Permission Level chosen beforehand.
	pickerDefaultLevel = "auto"
	// pickerNothingInstalled is what the picker says when nothing can be started.
	pickerNothingInstalled = "no agent program is installed"
	// pickerNotInstalled marks a program that cannot be chosen.
	pickerNotInstalled = "not installed"
)

// pickerLevelOrder lists the Permission Levels lowest first.
var pickerLevelOrder = []string{"ask_every_time", "approve_edits", "auto", "approve_everything"}

// ProgramPickerDomain is the choice of Agent Program and Permission Level before an agent starts: every supported
// program is listed, only an installed one can be confirmed, and the level moves among the chosen program's offered
// levels.
type ProgramPickerDomain struct {
	programs []window.AgentProgramDto
	cursor   int
	// preferredLevel is the level the Developer wants: auto beforehand, then whatever ChangeLevel last chose. It stays
	// when a program that does not offer it is passed over, so a program further on that offers it gets it back.
	preferredLevel string
	// level is preferredLevel fitted to the chosen program's offered levels.
	level  string
	notice string
}

// NewProgramPickerDomain chooses beforehand the Default Agent Program when it is installed, else the first installed
// one, and the level auto (or the program's highest offered below it).
func NewProgramPickerDomain(programs []window.AgentProgramDto) *ProgramPickerDomain {
	picker := &ProgramPickerDomain{programs: programs, preferredLevel: pickerDefaultLevel, level: pickerDefaultLevel}
	if chosen := slices.IndexFunc(programs, func(program window.AgentProgramDto) bool { return program.Default && program.Installed }); chosen >= 0 {
		picker.cursor = chosen
	} else if chosen := slices.IndexFunc(programs, func(program window.AgentProgramDto) bool { return program.Installed }); chosen >= 0 {
		picker.cursor = chosen
	} else {
		picker.notice = pickerNothingInstalled
	}
	picker.fitLevel()
	return picker
}

// Programs are the rows, in order.
func (p *ProgramPickerDomain) Programs() []window.AgentProgramDto { return p.programs }

// Cursor is the row chosen now.
func (p *ProgramPickerDomain) Cursor() int { return p.cursor }

// Level is the Permission Level chosen now.
func (p *ProgramPickerDomain) Level() string { return p.level }

// Notice is what the picker says below the rows: why nothing can start, or why the choice cannot be confirmed.
func (p *ProgramPickerDomain) Notice() string { return p.notice }

// Move chooses another row, wrapping around, and fits the preferred level to it: the level the Developer chose comes
// back on a program that offers it, even after programs that did not.
func (p *ProgramPickerDomain) Move(delta int) {
	if len(p.programs) == 0 {
		return
	}
	p.cursor = (p.cursor + delta + len(p.programs)) % len(p.programs)
	if p.notice != pickerNothingInstalled {
		p.notice = ""
	}
	p.fitLevel()
}

// ChangeLevel moves the level among the chosen program's offered levels, stopping at either end, and makes it the
// preferred level.
func (p *ProgramPickerDomain) ChangeLevel(delta int) {
	offered := p.offered()
	index := slices.Index(offered, p.level) + delta
	if index >= 0 && index < len(offered) {
		p.level = offered[index]
		p.preferredLevel = p.level
	}
}

// Confirm returns the chosen program when it is installed; otherwise it says why and returns false.
func (p *ProgramPickerDomain) Confirm() (window.AgentProgramDto, bool) {
	if p.notice == pickerNothingInstalled || len(p.programs) == 0 {
		return window.AgentProgramDto{}, false
	}
	chosen := p.programs[p.cursor]
	if !chosen.Installed {
		p.notice = chosen.DisplayName + " is not installed"
		return window.AgentProgramDto{}, false
	}
	return chosen, true
}

// LevelText is the level in words: "approve edits".
func (p *ProgramPickerDomain) LevelText() string {
	return strings.ReplaceAll(p.level, "_", " ")
}

// fitLevel sets the level to the preferred level when the chosen program offers it, else to its highest offered level
// not above the preferred one (its lowest when it offers none that low). It is shared by the constructor and Move.
func (p *ProgramPickerDomain) fitLevel() {
	offered := p.offered()
	if len(offered) == 0 {
		p.level = p.preferredLevel
		return
	}
	ceiling := slices.Index(pickerLevelOrder, p.preferredLevel)
	p.level = offered[0]
	for _, level := range offered {
		if slices.Index(pickerLevelOrder, level) <= ceiling {
			p.level = level
		}
	}
}

// offered is the chosen program's offered levels; it is shared by ChangeLevel and fitLevel.
func (p *ProgramPickerDomain) offered() []string {
	if len(p.programs) == 0 {
		return nil
	}
	return p.programs[p.cursor].OfferedLevels
}

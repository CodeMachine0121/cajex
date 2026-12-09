package terminals

import (
	"slices"
)

// TerminalTabsDomain is the tab row of the Terminals page: the terminals of the current project in the order they were
// opened, and which one is current.
type TerminalTabsDomain struct {
	tabs      []ShellDto
	currentID string
}

// NewTerminalTabsDomain starts with no tabs.
func NewTerminalTabsDomain() *TerminalTabsDomain {
	return &TerminalTabsDomain{}
}

func (d *TerminalTabsDomain) indexOf(shellID string) int {
	return slices.IndexFunc(d.tabs, func(tab ShellDto) bool { return tab.ShellID == shellID })
}

// settleCurrent keeps the current tab, or picks the one that now sits where it was (its right neighbour, else its left
// one), or the first tab when nothing was current.
func (d *TerminalTabsDomain) settleCurrent(previousIndex int) {
	switch {
	case len(d.tabs) == 0:
		d.currentID = ""
	case d.indexOf(d.currentID) >= 0:
	case previousIndex < 0:
		d.currentID = d.tabs[0].ShellID
	default:
		d.currentID = d.tabs[min(previousIndex, len(d.tabs)-1)].ShellID
	}
}

// Apply replaces the tabs with the Daemon's list (oldest first). The current tab stays by id; when it is gone the tab to
// its right becomes current, else the one to its left, so a terminal closed elsewhere behaves like closing it here.
func (d *TerminalTabsDomain) Apply(shells []ShellDto) {
	previousIndex := d.indexOf(d.currentID)
	d.tabs = slices.Clone(shells)
	d.settleCurrent(previousIndex)
}

// Add appends a newly opened terminal (when it is not already there) and makes it current.
func (d *TerminalTabsDomain) Add(shell ShellDto) {
	if index := d.indexOf(shell.ShellID); index >= 0 {
		d.tabs[index] = shell
	} else {
		d.tabs = append(d.tabs, shell)
	}
	d.currentID = shell.ShellID
}

// Remove drops a tab; when it was current the tab to its right becomes current, else the one to its left, else none.
func (d *TerminalTabsDomain) Remove(shellID string) {
	index := d.indexOf(shellID)
	if index < 0 {
		return
	}
	d.tabs = slices.Delete(d.tabs, index, index+1)
	if d.currentID == shellID {
		d.settleCurrent(index)
	}
}

// Move makes the previous (-1) or next (+1) tab current; the first and last tab stop it.
func (d *TerminalTabsDomain) Move(step int) {
	index := d.indexOf(d.currentID)
	if index < 0 {
		return
	}
	d.currentID = d.tabs[min(max(index+step, 0), len(d.tabs)-1)].ShellID
}

// Current is the tab that shows its shell.
func (d *TerminalTabsDomain) Current() (ShellDto, bool) {
	index := d.indexOf(d.currentID)
	if index < 0 {
		return ShellDto{}, false
	}
	return d.tabs[index], true
}

// Tabs lists the tabs in the order they were opened.
func (d *TerminalTabsDomain) Tabs() []ShellDto { return d.tabs }

// Reset forgets every tab; the current project changed.
func (d *TerminalTabsDomain) Reset() {
	d.tabs = nil
	d.currentID = ""
}

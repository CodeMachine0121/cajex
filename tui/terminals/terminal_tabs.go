package terminals

import (
	"slices"

	"github.com/CodeMachine0121/cajex/tui/canvas"
)

// TerminalTabsDomain is the tab row of the Terminals page: the tabs of the current project in the Daemon's order, the
// shells they show, which tab is current and, per tab, which of its Terminals is focused (kept while switching tabs).
type TerminalTabsDomain struct {
	tabs         []TerminalTabVo
	shells       map[string]ShellDto
	currentTabID string
	focused      map[string]string
	// closing holds the Terminals that were removed and whose end the Daemon has not confirmed yet.
	closing map[string]bool
}

// NewTerminalTabsDomain starts with no tabs.
func NewTerminalTabsDomain() *TerminalTabsDomain {
	return &TerminalTabsDomain{shells: map[string]ShellDto{}, focused: map[string]string{}, closing: map[string]bool{}}
}

func (d *TerminalTabsDomain) indexOf(tabID string) int {
	return slices.IndexFunc(d.tabs, func(tab TerminalTabVo) bool { return tab.TabID == tabID })
}

// indexOfSplit is the tab holding the shell a new one splits; -1 when it splits none or that shell has no tab.
func (d *TerminalTabsDomain) indexOfSplit(splitOf *ShellSplitDto) int {
	if splitOf == nil {
		return -1
	}
	return d.indexOfShell(splitOf.ShellID)
}

func (d *TerminalTabsDomain) indexOfShell(shellID string) int {
	return slices.IndexFunc(d.tabs, func(tab TerminalTabVo) bool { return slices.Contains(tab.Layout.ShellIDs(), shellID) })
}

// settle keeps the current tab, or picks the one that now sits where it was (its right neighbour, else its left one),
// or the first tab when nothing was current; every tab keeps its focused Terminal, or focuses its first one.
func (d *TerminalTabsDomain) settle(previousIndex int) {
	switch {
	case len(d.tabs) == 0:
		d.currentTabID = ""
	case d.indexOf(d.currentTabID) >= 0:
	case previousIndex < 0:
		d.currentTabID = d.tabs[0].TabID
	default:
		d.currentTabID = d.tabs[min(previousIndex, len(d.tabs)-1)].TabID
	}
	focused := map[string]string{}
	for _, tab := range d.tabs {
		shellIDs := tab.Layout.ShellIDs()
		focused[tab.TabID] = shellIDs[0]
		if slices.Contains(shellIDs, d.focused[tab.TabID]) {
			focused[tab.TabID] = d.focused[tab.TabID]
		}
	}
	d.focused = focused
}

// Apply replaces the tabs with the Daemon's (in order). A Terminal a tab names but the list does not is left out (its
// sibling fills its half, a tab left empty is gone), and a listed shell no tab names gets a tab of its own at the end.
// A Terminal that is being closed stays away. The current tab stays by id; when it is gone the tab to its right becomes
// current, else the one to its left.
func (d *TerminalTabsDomain) Apply(shells []ShellDto, tabs []TerminalTabVo) {
	previousIndex := d.indexOf(d.currentTabID)
	shells = slices.DeleteFunc(slices.Clone(shells), func(shell ShellDto) bool { return d.closing[shell.ShellID] })
	d.shells = map[string]ShellDto{}
	for _, shell := range shells {
		d.shells[shell.ShellID] = shell
	}
	placed := map[string]bool{}
	d.tabs = make([]TerminalTabVo, 0, len(tabs))
	for _, tab := range tabs {
		layout, left := tab.Layout.Keep(func(shellID string) bool {
			_, listed := d.shells[shellID]
			kept := listed && !placed[shellID]
			placed[shellID] = true
			return kept
		})
		if left {
			d.tabs = append(d.tabs, TerminalTabVo{TabID: tab.TabID, Layout: layout})
		}
	}
	for _, shell := range shells {
		if !placed[shell.ShellID] {
			d.tabs = append(d.tabs, TerminalTabVo{TabID: shell.ShellID, Layout: SplitLayoutVo{ShellID: shell.ShellID}})
		}
	}
	d.settle(previousIndex)
}

// Add shows a newly opened terminal and focuses it, in the second half of the one it split when that one still has a
// tab, else in a tab of its own at the end, which becomes current.
func (d *TerminalTabsDomain) Add(shell ShellDto, splitOf *ShellSplitDto) {
	d.shells[shell.ShellID] = shell
	if index := d.indexOfShell(shell.ShellID); index >= 0 {
		d.currentTabID = d.tabs[index].TabID
	} else if index = d.indexOfSplit(splitOf); index >= 0 {
		d.tabs[index].Layout, _ = d.tabs[index].Layout.Split(splitOf.ShellID, shell.ShellID, splitOf.Direction)
		d.currentTabID = d.tabs[index].TabID
	} else {
		tabID := shell.TabID
		if tabID == "" || d.indexOf(tabID) >= 0 {
			tabID = shell.ShellID
		}
		d.tabs = append(d.tabs, TerminalTabVo{TabID: tabID, Layout: SplitLayoutVo{ShellID: shell.ShellID}})
		d.currentTabID = tabID
	}
	d.focused[d.currentTabID] = shell.ShellID
}

// Update shows a terminal's new data (a new name) where it is.
func (d *TerminalTabsDomain) Update(shell ShellDto) {
	if _, held := d.shells[shell.ShellID]; held {
		d.shells[shell.ShellID] = shell
	}
}

// Remove drops a tab with its Terminals and returns the shells it held; when it was current the tab to its right
// becomes current, else the one to its left, else none. Lists that still carry one of them do not bring it back until
// CloseAnswered.
func (d *TerminalTabsDomain) Remove(tabID string) []string {
	index := d.indexOf(tabID)
	if index < 0 {
		return nil
	}
	shellIDs := d.tabs[index].Layout.ShellIDs()
	for _, shellID := range shellIDs {
		delete(d.shells, shellID)
		d.closing[shellID] = true
	}
	d.tabs = slices.Delete(d.tabs, index, index+1)
	d.settle(index)
	return shellIDs
}

// CloseAnswered says the Daemon answered the close of a removed Terminal: from now on its list counts again.
func (d *TerminalTabsDomain) CloseAnswered(shellID string) { delete(d.closing, shellID) }

// Move makes the previous (-1) or next (+1) tab current; the first and last tab stop it.
func (d *TerminalTabsDomain) Move(step int) {
	index := d.indexOf(d.currentTabID)
	if index < 0 {
		return
	}
	d.currentTabID = d.tabs[min(max(index+step, 0), len(d.tabs)-1)].TabID
}

// Select makes the tab current.
func (d *TerminalTabsDomain) Select(tabID string) {
	if d.indexOf(tabID) >= 0 {
		d.currentTabID = tabID
	}
}

// Current is the tab that shows its Terminals.
func (d *TerminalTabsDomain) Current() (TerminalTabVo, bool) {
	index := d.indexOf(d.currentTabID)
	if index < 0 {
		return TerminalTabVo{}, false
	}
	return d.tabs[index], true
}

// Focused is the Focused Terminal of the current tab.
func (d *TerminalTabsDomain) Focused() (ShellDto, bool) {
	current, found := d.Current()
	if !found {
		return ShellDto{}, false
	}
	return d.shells[d.focused[current.TabID]], true
}

// Focus focuses a Terminal of the current tab; a shell of another tab is not focused.
func (d *TerminalTabsDomain) Focus(shellID string) {
	if current, found := d.Current(); found && slices.Contains(current.Layout.ShellIDs(), shellID) {
		d.focused[current.TabID] = shellID
	}
}

// FocusNeighbour focuses the nearest Terminal of the current tab in a direction, as drawn in the area; false when there
// is none that way.
func (d *TerminalTabsDomain) FocusNeighbour(direction canvas.DirectionVo, area canvas.RectVo) bool {
	focused, found := d.Focused()
	if !found {
		return false
	}
	panes := d.Panes(area)
	rects := make([]canvas.RectVo, 0, len(panes))
	from := canvas.RectVo{}
	for _, pane := range panes {
		rects = append(rects, pane.Rect)
		if pane.ShellID == focused.ShellID {
			from = pane.Rect
		}
	}
	nearest, found := canvas.Nearest(from, rects, direction)
	if found {
		d.Focus(panes[nearest].ShellID)
	}
	return found
}

// Panes are where the Terminals of the current tab are drawn in the area; none without a current tab.
func (d *TerminalTabsDomain) Panes(area canvas.RectVo) []PaneVo {
	current, found := d.Current()
	if !found {
		return nil
	}
	return current.Layout.Panes(area)
}

// PaneOf is where a Terminal of the current tab is drawn in the area.
func (d *TerminalTabsDomain) PaneOf(shellID string, area canvas.RectVo) (PaneVo, bool) {
	panes := d.Panes(area)
	index := slices.IndexFunc(panes, func(pane PaneVo) bool { return pane.ShellID == shellID })
	if index < 0 {
		return PaneVo{}, false
	}
	return panes[index], true
}

// PaneAt is the Terminal of the current tab whose cell holds a cell of the area.
func (d *TerminalTabsDomain) PaneAt(column, row int, area canvas.RectVo) (PaneVo, bool) {
	panes := d.Panes(area)
	index := slices.IndexFunc(panes, func(pane PaneVo) bool { return pane.Rect.Contains(column, row) })
	if index < 0 {
		return PaneVo{}, false
	}
	return panes[index], true
}

// Shell is a terminal shown in a tab.
func (d *TerminalTabsDomain) Shell(shellID string) (ShellDto, bool) {
	shell, found := d.shells[shellID]
	return shell, found
}

// Label is what a tab reads: its Focused Terminal's tab label.
func (d *TerminalTabsDomain) Label(tab TerminalTabVo) string {
	return d.shells[d.focused[tab.TabID]].TabLabel()
}

// NameLine is the top line of a Terminal of a split tab: its name, and for the focused one, in amber, a reminder at the
// right end.
func (d *TerminalTabsDomain) NameLine(shellID, reminder string, width int) string {
	name := " " + d.shells[shellID].TabLabel()
	if focused, _ := d.Focused(); focused.ShellID != shellID {
		return canvas.StyleSecondary.Render(name)
	}
	return canvas.Spread(canvas.StyleAmberBold.Render(name), reminder, width)
}

// SplitRequest asks for a new Terminal in the half the direction splits off the Focused Terminal, as drawn in the area;
// false when either half would be too small.
func (d *TerminalTabsDomain) SplitRequest(direction SplitDirectionVo, area canvas.RectVo) (OpenShellDto, bool) {
	focused, _ := d.Focused()
	current, _ := d.Current()
	half, fits := current.Layout.ScreenOfSplit(focused.ShellID, direction, area)
	return OpenShellDto{Columns: half.Width, Rows: half.Height, SplitOf: &ShellSplitDto{ShellID: focused.ShellID, Direction: direction}}, fits
}

// Tabs lists the tabs in order.
func (d *TerminalTabsDomain) Tabs() []TerminalTabVo { return d.tabs }

// Reset forgets every tab; the current project changed.
func (d *TerminalTabsDomain) Reset() {
	d.tabs = nil
	d.shells = map[string]ShellDto{}
	d.currentTabID = ""
	d.focused = map[string]string{}
	d.closing = map[string]bool{}
}

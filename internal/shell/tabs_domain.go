package shell

import (
	"slices"

	"github.com/CodeMachine0121/cajex/internal/utilities/identifier"
)

const (
	tabIDPrefix      = "tab-"
	tabIdentityBytes = 4
	// SplitRatio is the share of a split's area its first half takes.
	SplitRatio = 0.5
)

// SplitDirection is which way a Terminal is split.
type SplitDirection string

const (
	// SplitSideBySide halves the area into left and right.
	SplitSideBySide SplitDirection = "side_by_side"
	// SplitStacked halves the area into top and bottom.
	SplitStacked SplitDirection = "stacked"
)

// ShellLayoutVo is a tab's tree: a leaf names one shell; a node splits its area between First (left or top) and Second
// (right or bottom), First taking Ratio of it.
type ShellLayoutVo struct {
	ShellID   string
	Direction SplitDirection
	Ratio     float64
	First     *ShellLayoutVo
	Second    *ShellLayoutVo
}

// IsLeaf says whether the layout names one shell.
func (l ShellLayoutVo) IsLeaf() bool { return l.First == nil }

// ShellIDs are the shells of the layout, left to right and top to bottom.
func (l ShellLayoutVo) ShellIDs() []string {
	if l.IsLeaf() {
		return []string{l.ShellID}
	}
	return append(l.First.ShellIDs(), l.Second.ShellIDs()...)
}

// split turns the leaf of ofShellID into a node: the old shell first, the new one second; false when the shell is not
// in the layout.
func (l ShellLayoutVo) split(ofShellID, newShellID string, direction SplitDirection) (ShellLayoutVo, bool) {
	if l.IsLeaf() {
		if l.ShellID != ofShellID {
			return l, false
		}
		return ShellLayoutVo{
			Direction: direction, Ratio: SplitRatio, First: &ShellLayoutVo{ShellID: ofShellID}, Second: &ShellLayoutVo{ShellID: newShellID},
		}, true
	}
	if first, found := l.First.split(ofShellID, newShellID, direction); found {
		l.First = &first
		return l, true
	}
	second, found := l.Second.split(ofShellID, newShellID, direction)
	l.Second = &second
	return l, found
}

// keep drops every leaf whose shell is not kept; the sibling of a dropped leaf takes its parent's place. False when no
// leaf is left.
func (l ShellLayoutVo) keep(kept func(shellID string) bool) (ShellLayoutVo, bool) {
	if l.IsLeaf() {
		return l, kept(l.ShellID)
	}
	first, firstLeft := l.First.keep(kept)
	second, secondLeft := l.Second.keep(kept)
	switch {
	case firstLeft && secondLeft:
		l.First, l.Second = &first, &second
		return l, true
	case firstLeft:
		return first, true
	default:
		return second, secondLeft
	}
}

// ShellTabVo is one tab: its identity, its place in the tab row and its tree.
type ShellTabVo struct {
	ID       string
	Position int
	Layout   ShellLayoutVo
}

// ShellTabChangeVo is what a change to the tabs leaves to remember: the tabs to save and the tabs to forget.
type ShellTabChangeVo struct {
	Saved   []ShellTab
	Deleted []string
}

// ShellTabsDomain is the ordered tabs of one Project and every change to them; the only code that changes a tab's tree.
type ShellTabsDomain struct {
	projectID string
	tabs      []ShellTabVo
}

// NewShellTabsDomain holds a Project's tabs, ordered by their position.
func NewShellTabsDomain(projectID string, tabs []ShellTabVo) *ShellTabsDomain {
	ordered := slices.Clone(tabs)
	slices.SortStableFunc(ordered, func(a, b ShellTabVo) int { return a.Position - b.Position })
	return &ShellTabsDomain{projectID: projectID, tabs: ordered}
}

// Place puts a shell in a new tab at the end of the row.
func (d *ShellTabsDomain) Place(shellID string) ShellTabChangeVo {
	position := 0
	if len(d.tabs) > 0 {
		position = d.tabs[len(d.tabs)-1].Position + 1
	}
	tab := ShellTabVo{ID: identifier.New(tabIDPrefix, tabIdentityBytes), Position: position, Layout: ShellLayoutVo{ShellID: shellID}}
	d.tabs = append(d.tabs, tab)
	return ShellTabChangeVo{Saved: []ShellTab{d.toEntity(tab)}}
}

// PlaceNew puts a new shell in the second half of the shell it splits, or in a tab of its own when it splits none
// (splitOf is nil) or that shell has gone meanwhile.
func (d *ShellTabsDomain) PlaceNew(shellID string, splitOf *ShellSplitDto) ShellTabChangeVo {
	if splitOf != nil {
		if change, split := d.Split(splitOf.ShellID, shellID, splitOf.Direction); split {
			return change
		}
	}
	return d.Place(shellID)
}

// Split puts a new shell in the second half of the shell it splits; false when that shell is in no tab.
func (d *ShellTabsDomain) Split(ofShellID, newShellID string, direction SplitDirection) (ShellTabChangeVo, bool) {
	for index, tab := range d.tabs {
		if layout, found := tab.Layout.split(ofShellID, newShellID, direction); found {
			d.tabs[index].Layout = layout
			return ShellTabChangeVo{Saved: []ShellTab{d.toEntity(d.tabs[index])}}, true
		}
	}
	return ShellTabChangeVo{}, false
}

// Remove takes a shell out of its tab: its sibling takes its half, and a tab left empty disappears.
func (d *ShellTabsDomain) Remove(shellID string) ShellTabChangeVo {
	return d.keep(func(candidate string) bool { return candidate != shellID })
}

// Keep drops the shells that are not among liveIDs (a shell that could not come back), and a shell a tab before
// already holds; a tab left empty disappears.
func (d *ShellTabsDomain) Keep(liveIDs []string) ShellTabChangeVo {
	seen := map[string]bool{}
	return d.keep(func(candidate string) bool {
		kept := slices.Contains(liveIDs, candidate) && !seen[candidate]
		seen[candidate] = true
		return kept
	})
}

func (d *ShellTabsDomain) keep(kept func(shellID string) bool) ShellTabChangeVo {
	var change ShellTabChangeVo
	tabs := make([]ShellTabVo, 0, len(d.tabs))
	for _, tab := range d.tabs {
		before := tab.Layout.ShellIDs()
		layout, left := tab.Layout.keep(kept)
		switch {
		case !left:
			change.Deleted = append(change.Deleted, tab.ID)
			continue
		case !slices.Equal(before, layout.ShellIDs()):
			tab.Layout = layout
			change.Saved = append(change.Saved, d.toEntity(tab))
		}
		tabs = append(tabs, tab)
	}
	d.tabs = tabs
	return change
}

// IsAlone says whether the shell is the only one of its tab, or in no tab at all.
func (d *ShellTabsDomain) IsAlone(shellID string) bool {
	index := d.indexOf(shellID)
	return index < 0 || len(d.tabs[index].Layout.ShellIDs()) == 1
}

// TabOf is the tab that holds the shell.
func (d *ShellTabsDomain) TabOf(shellID string) (string, bool) {
	index := d.indexOf(shellID)
	if index < 0 {
		return "", false
	}
	return d.tabs[index].ID, true
}

func (d *ShellTabsDomain) indexOf(shellID string) int {
	return slices.IndexFunc(d.tabs, func(tab ShellTabVo) bool { return slices.Contains(tab.Layout.ShellIDs(), shellID) })
}

// ToDtos shows the tabs to callers, in order, with only the shells that are shown (held by the Daemon): a shell kept
// for the next open stays in its tab but is not shown, and a tab showing none is left out.
func (d *ShellTabsDomain) ToDtos(shownIDs []string) []ShellTabDto {
	dtos := make([]ShellTabDto, 0, len(d.tabs))
	for _, tab := range d.tabs {
		if layout, left := tab.Layout.keep(func(shellID string) bool { return slices.Contains(shownIDs, shellID) }); left {
			dtos = append(dtos, ShellTabDto{TabID: tab.ID, Layout: layout})
		}
	}
	return dtos
}

// toEntity is the record that remembers a tab.
func (d *ShellTabsDomain) toEntity(tab ShellTabVo) ShellTab {
	return ShellTab{ID: tab.ID, ProjectID: d.projectID, Position: tab.Position, Layout: tab.Layout.ToRecord()}
}

// ToRecord is the plain tree the record store keeps.
func (l ShellLayoutVo) ToRecord() ShellLayoutRecord {
	record := ShellLayoutRecord{ShellID: l.ShellID, Direction: string(l.Direction), Ratio: l.Ratio}
	if !l.IsLeaf() {
		first, second := l.First.ToRecord(), l.Second.ToRecord()
		record.First, record.Second = &first, &second
	}
	return record
}

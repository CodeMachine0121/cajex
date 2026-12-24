package terminals

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/CodeMachine0121/cajex/tui/canvas"
)

func shells(names ...string) []ShellDto {
	list := make([]ShellDto, 0, len(names))
	for _, name := range names {
		list = append(list, ShellDto{ShellID: "sh-" + name, Name: name})
	}
	return list
}

func leafOf(shellID string) *SplitLayoutVo { return &SplitLayoutVo{ShellID: shellID} }

func splitOf(direction SplitDirectionVo, first, second *SplitLayoutVo) *SplitLayoutVo {
	return &SplitLayoutVo{Direction: direction, First: first, Second: second}
}

// tabOf is a tab holding a layout.
func tabOf(tabID string, layout *SplitLayoutVo) TerminalTabVo {
	return TerminalTabVo{TabID: tabID, Layout: *layout}
}

func tabNames(d *TerminalTabsDomain) []string {
	names := []string{}
	for _, tab := range d.Tabs() {
		names = append(names, d.Label(tab))
	}
	return names
}

func currentName(d *TerminalTabsDomain) string {
	current, found := d.Current()
	if !found {
		return ""
	}
	return d.Label(current)
}

func focusedName(d *TerminalTabsDomain) string {
	focused, _ := d.Focused()
	return focused.Name
}

func TestTerminalTabsDomain_Apply(t *testing.T) {
	tests := []struct {
		name            string
		setup           func(d *TerminalTabsDomain)
		shells          []ShellDto
		tabs            []TerminalTabVo
		expectedTabs    []string
		expectedCurrent string
	}{
		{name: "Success: the first list makes the first tab current", setup: func(*TerminalTabsDomain) {}, shells: shells("a", "b"), expectedTabs: []string{"a", "b"}, expectedCurrent: "a"},
		{name: "Success: the current tab stays by id", setup: func(d *TerminalTabsDomain) { d.Apply(shells("a", "b"), nil); d.Move(1) }, shells: shells("a", "b", "c"), expectedTabs: []string{"a", "b", "c"}, expectedCurrent: "b"},
		{name: "Success: a current tab closed elsewhere moves to its right neighbour", setup: func(d *TerminalTabsDomain) { d.Apply(shells("a", "b", "c"), nil); d.Move(1) }, shells: shells("a", "c"), expectedTabs: []string{"a", "c"}, expectedCurrent: "c"},
		{name: "Success: a last current tab closed elsewhere moves to its left neighbour", setup: func(d *TerminalTabsDomain) { d.Apply(shells("a", "b"), nil); d.Move(1) }, shells: shells("a"), expectedTabs: []string{"a"}, expectedCurrent: "a"},
		{name: "Success: an empty list leaves no current tab", setup: func(d *TerminalTabsDomain) { d.Apply(shells("a"), nil) }, shells: nil, expectedTabs: []string{}, expectedCurrent: ""},
		{
			name:  "Success: the Daemon's tabs come in its order, a split tab named after its first Terminal",
			setup: func(*TerminalTabsDomain) {}, shells: shells("a", "b", "c"),
			tabs:         []TerminalTabVo{tabOf("tab-2", leafOf("sh-c")), tabOf("tab-1", splitOf(SplitSideBySide, leafOf("sh-a"), leafOf("sh-b")))},
			expectedTabs: []string{"c", "a"}, expectedCurrent: "c",
		},
		{
			name:  "Success: a Terminal of a split that is no longer listed leaves its half to its sibling",
			setup: func(*TerminalTabsDomain) {}, shells: shells("a"),
			tabs:         []TerminalTabVo{tabOf("tab-1", splitOf(SplitSideBySide, leafOf("sh-a"), leafOf("sh-b")))},
			expectedTabs: []string{"a"}, expectedCurrent: "a",
		},
		{
			name:  "Success: a tab with none of its Terminals listed is gone, a listed shell in no tab gets its own",
			setup: func(*TerminalTabsDomain) {}, shells: shells("c"),
			tabs:         []TerminalTabVo{tabOf("tab-1", leafOf("sh-a"))},
			expectedTabs: []string{"c"}, expectedCurrent: "c",
		},
		{
			name:  "Success: a shell two tabs name stays in the first",
			setup: func(*TerminalTabsDomain) {}, shells: shells("a", "b"),
			tabs:         []TerminalTabVo{tabOf("tab-1", leafOf("sh-a")), tabOf("tab-2", splitOf(SplitStacked, leafOf("sh-a"), leafOf("sh-b")))},
			expectedTabs: []string{"a", "b"}, expectedCurrent: "a",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d := NewTerminalTabsDomain()
			tt.setup(d)

			d.Apply(tt.shells, tt.tabs)

			assert.Equal(t, tt.expectedTabs, tabNames(d))
			assert.Equal(t, tt.expectedCurrent, currentName(d))
		})
	}

	t.Run("Success: an exit seen by the list shows on the current tab", func(t *testing.T) {
		d := NewTerminalTabsDomain()
		d.Apply(shells("a"), nil)
		d.Apply([]ShellDto{{ShellID: "sh-a", Name: "a", Exited: true}}, nil)

		assert.Equal(t, "a · exited", currentName(d))
	})
	t.Run("Success: each tab keeps its Focused Terminal while switching, and falls back to its first when it goes", func(t *testing.T) {
		d := NewTerminalTabsDomain()
		split := []TerminalTabVo{tabOf("tab-1", splitOf(SplitSideBySide, leafOf("sh-a"), leafOf("sh-b"))), tabOf("tab-2", leafOf("sh-c"))}
		d.Apply(shells("a", "b", "c"), split)
		d.Focus("sh-b")
		d.Move(1)
		d.Move(-1)
		assert.Equal(t, "b", focusedName(d))
		assert.Equal(t, "b", currentName(d), "a tab reads its Focused Terminal")

		d.Apply(shells("a", "c"), split)

		assert.Equal(t, "a", focusedName(d))
	})
}

func TestTerminalTabsDomain_AddRemoveMoveReset(t *testing.T) {
	t.Run("Success: a new terminal goes in a tab of its own, last, current and focused", func(t *testing.T) {
		d := NewTerminalTabsDomain()
		d.Apply(shells("a"), nil)

		d.Add(ShellDto{ShellID: "sh-b", Name: "b", TabID: "tab-b"}, nil)

		assert.Equal(t, []string{"a", "b"}, tabNames(d))
		assert.Equal(t, "b", currentName(d))
		current, _ := d.Current()
		assert.Equal(t, "tab-b", current.TabID)
	})
	t.Run("Success: a split terminal takes the second half of the one it split and is focused", func(t *testing.T) {
		d := NewTerminalTabsDomain()
		d.Apply(shells("a", "c"), nil)

		d.Add(ShellDto{ShellID: "sh-b", Name: "b", TabID: "sh-a"}, &ShellSplitDto{ShellID: "sh-a", Direction: SplitStacked})

		current, _ := d.Current()
		assert.Equal(t, *splitOf(SplitStacked, leafOf("sh-a"), leafOf("sh-b")), current.Layout)
		assert.Equal(t, "b", focusedName(d))
		assert.Equal(t, []string{"b", "c"}, tabNames(d))
	})
	t.Run("Success: a split whose terminal is gone gets a tab of its own", func(t *testing.T) {
		d := NewTerminalTabsDomain()
		d.Apply(shells("a"), nil)

		d.Add(ShellDto{ShellID: "sh-b", Name: "b", TabID: "sh-a"}, &ShellSplitDto{ShellID: "sh-gone", Direction: SplitStacked})

		assert.Equal(t, []string{"a", "b"}, tabNames(d))
		current, _ := d.Current()
		assert.Equal(t, "sh-b", current.TabID, "a tab identity already taken is not reused")
	})
	t.Run("Success: adding a terminal that already has a tab only makes it current", func(t *testing.T) {
		d := NewTerminalTabsDomain()
		d.Apply(shells("a", "b"), nil)

		d.Add(ShellDto{ShellID: "sh-a", Name: "a"}, nil)

		assert.Equal(t, []string{"a", "b"}, tabNames(d))
		assert.Equal(t, "a", currentName(d))
	})
	t.Run("Success: a new name shows where the terminal is; an unknown one is ignored", func(t *testing.T) {
		d := NewTerminalTabsDomain()
		d.Apply(shells("a"), nil)

		d.Update(ShellDto{ShellID: "sh-a", Name: "tests"})
		d.Update(ShellDto{ShellID: "sh-zzz", Name: "ghost"})

		assert.Equal(t, []string{"tests"}, tabNames(d))
		_, found := d.Shell("sh-zzz")
		assert.False(t, found)
	})
	removals := []struct {
		name            string
		move            int
		removed         string
		expectedTabs    []string
		expectedCurrent string
	}{
		{name: "Success: removing the current tab picks the right neighbour", move: 1, removed: "sh-b", expectedTabs: []string{"a", "c"}, expectedCurrent: "c"},
		{name: "Success: removing the last current tab picks the left neighbour", move: 2, removed: "sh-c", expectedTabs: []string{"a", "b"}, expectedCurrent: "b"},
		{name: "Success: removing another tab keeps the current one", move: 1, removed: "sh-a", expectedTabs: []string{"b", "c"}, expectedCurrent: "b"},
		{name: "Success: removing an unknown tab changes nothing", move: 1, removed: "sh-zzz", expectedTabs: []string{"a", "b", "c"}, expectedCurrent: "b"},
	}
	for _, tt := range removals {
		t.Run(tt.name, func(t *testing.T) {
			d := NewTerminalTabsDomain()
			d.Apply(shells("a", "b", "c"), nil)
			for range tt.move {
				d.Move(1)
			}

			d.Remove(tt.removed)

			assert.Equal(t, tt.expectedTabs, tabNames(d))
			assert.Equal(t, tt.expectedCurrent, currentName(d))
		})
	}
	t.Run("Success: removing a split tab drops every Terminal in it", func(t *testing.T) {
		d := NewTerminalTabsDomain()
		d.Apply(shells("a", "b"), []TerminalTabVo{tabOf("tab-1", splitOf(SplitSideBySide, leafOf("sh-a"), leafOf("sh-b")))})

		removed := d.Remove("tab-1")

		assert.Equal(t, []string{"sh-a", "sh-b"}, removed)
		assert.Empty(t, d.Tabs())
		_, found := d.Shell("sh-b")
		assert.False(t, found)
		_, found = d.Focused()
		assert.False(t, found)
	})
	t.Run("Success: lists do not bring a removed Terminal back until the Daemon answered its close", func(t *testing.T) {
		d := NewTerminalTabsDomain()
		d.Apply(shells("a", "b"), nil)
		d.Remove("sh-a")

		d.Apply(shells("a", "b"), nil)
		assert.Equal(t, []string{"b"}, tabNames(d))
		d.CloseAnswered("sh-a")
		d.Apply(shells("a", "b"), nil)

		assert.Equal(t, []string{"a", "b"}, tabNames(d))
	})
	moves := []struct {
		name     string
		steps    []int
		expected string
	}{
		{name: "Success: ] moves to the next tab", steps: []int{1}, expected: "b"},
		{name: "Success: ] stops on the last tab", steps: []int{1, 1, 1, 1}, expected: "c"},
		{name: "Success: [ stops on the first tab", steps: []int{-1}, expected: "a"},
		{name: "Success: [ comes back", steps: []int{1, 1, -1}, expected: "b"},
	}
	for _, tt := range moves {
		t.Run(tt.name, func(t *testing.T) {
			d := NewTerminalTabsDomain()
			d.Apply(shells("a", "b", "c"), nil)

			for _, step := range tt.steps {
				d.Move(step)
			}

			assert.Equal(t, tt.expected, currentName(d))
		})
	}
	t.Run("Success: moving, selecting and focusing without tabs does nothing", func(t *testing.T) {
		d := NewTerminalTabsDomain()
		d.Move(1)
		d.Select("tab-1")
		d.Focus("sh-a")
		assert.False(t, d.FocusNeighbour(canvas.DirectionLeft, canvas.RectVo{Width: 100, Height: 40}))
		_, found := d.Current()
		assert.False(t, found)
	})
	t.Run("Success: a click picks a tab; an unknown one changes nothing", func(t *testing.T) {
		d := NewTerminalTabsDomain()
		d.Apply(shells("a", "b"), nil)

		d.Select("sh-b")
		d.Select("sh-zzz")

		assert.Equal(t, "b", currentName(d))
	})
	t.Run("Success: reset forgets every tab", func(t *testing.T) {
		d := NewTerminalTabsDomain()
		d.Apply(shells("a", "b"), nil)

		d.Reset()

		_, found := d.Current()
		assert.False(t, found)
		assert.Empty(t, d.Tabs())
	})
}

func TestTerminalTabsDomain_Focus(t *testing.T) {
	area := canvas.RectVo{X: 1, Y: 3, Width: 158, Height: 41}
	// "a" on the left, "b" over "c" on the right.
	nested := []TerminalTabVo{tabOf("tab-1", splitOf(SplitSideBySide, leafOf("sh-a"), splitOf(SplitStacked, leafOf("sh-b"), leafOf("sh-c"))))}
	tests := []struct {
		name     string
		from     string
		moves    []canvas.DirectionVo
		expected string
		moved    bool
	}{
		{name: "Success: left from the right half focuses the left one", from: "sh-b", moves: []canvas.DirectionVo{canvas.DirectionLeft}, expected: "a", moved: true},
		{name: "Success: right from the left focuses the top right one", from: "sh-a", moves: []canvas.DirectionVo{canvas.DirectionRight}, expected: "b", moved: true},
		{name: "Success: down from the top right focuses the one below", from: "sh-b", moves: []canvas.DirectionVo{canvas.DirectionDown}, expected: "c", moved: true},
		{name: "Success: the focus stops at the edge", from: "sh-a", moves: []canvas.DirectionVo{canvas.DirectionLeft}, expected: "a", moved: false},
		{name: "Success: up stops at the top", from: "sh-b", moves: []canvas.DirectionVo{canvas.DirectionUp}, expected: "b", moved: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d := NewTerminalTabsDomain()
			d.Apply(shells("a", "b", "c"), nested)
			d.Focus(tt.from)

			moved := false
			for _, direction := range tt.moves {
				moved = d.FocusNeighbour(direction, area)
			}

			assert.Equal(t, tt.moved, moved)
			assert.Equal(t, tt.expected, focusedName(d))
		})
	}
	t.Run("Success: the current tab's panes are found by shell and by cell", func(t *testing.T) {
		d := NewTerminalTabsDomain()
		d.Apply(shells("a", "b", "c"), nested)

		right, found := d.PaneOf("sh-c", area)
		assert.True(t, found)
		atCell, hit := d.PaneAt(right.Rect.X, right.Rect.Y, area)
		assert.True(t, hit)
		assert.Equal(t, "sh-c", atCell.ShellID)
		_, found = d.PaneOf("sh-zzz", area)
		assert.False(t, found)
		_, hit = d.PaneAt(0, 0, area)
		assert.False(t, hit, "the margin is no Terminal's")
		assert.Empty(t, NewTerminalTabsDomain().Panes(area))
	})
	t.Run("Success: a shell of another tab is not focused", func(t *testing.T) {
		d := NewTerminalTabsDomain()
		d.Apply(shells("a", "b"), nil)

		d.Focus("sh-b")

		assert.Equal(t, "a", focusedName(d))
	})
}

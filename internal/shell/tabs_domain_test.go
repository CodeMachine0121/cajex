package shell

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// everyShell are the shells the tests name, all shown.
var everyShell = []string{"sh-a", "sh-b", "sh-c", "sh-d", "sh-e", "sh-new"}

func leaf(shellID string) *ShellLayoutVo { return &ShellLayoutVo{ShellID: shellID} }

func node(direction SplitDirection, first, second *ShellLayoutVo) *ShellLayoutVo {
	return &ShellLayoutVo{Direction: direction, Ratio: SplitRatio, First: first, Second: second}
}

// layouts are the trees of the tabs, in order.
func layouts(d *ShellTabsDomain) []ShellLayoutVo {
	listed := []ShellLayoutVo{}
	for _, tab := range d.ToDtos(everyShell) {
		listed = append(listed, tab.Layout)
	}
	return listed
}

func TestShellTabsDomain_Split(t *testing.T) {
	tests := []struct {
		name      string
		tabs      []ShellTabVo
		of        string
		direction SplitDirection
		expected  []ShellLayoutVo
		split     bool
	}{
		{
			name: "Success: v splits a lone shell side by side, the new one on the right",
			tabs: []ShellTabVo{{ID: "tab-1", Layout: *leaf("sh-a")}}, of: "sh-a", direction: SplitSideBySide,
			expected: []ShellLayoutVo{*node(SplitSideBySide, leaf("sh-a"), leaf("sh-new"))}, split: true,
		},
		{
			name: "Success: s splits a lone shell stacked, the new one below",
			tabs: []ShellTabVo{{ID: "tab-1", Layout: *leaf("sh-a")}}, of: "sh-a", direction: SplitStacked,
			expected: []ShellLayoutVo{*node(SplitStacked, leaf("sh-a"), leaf("sh-new"))}, split: true,
		},
		{
			name: "Success: splits nest: the right half split stacked gives one on the left and two stacked on the right",
			tabs: []ShellTabVo{{ID: "tab-1", Layout: *node(SplitSideBySide, leaf("sh-a"), leaf("sh-b"))}}, of: "sh-b", direction: SplitStacked,
			expected: []ShellLayoutVo{*node(SplitSideBySide, leaf("sh-a"), node(SplitStacked, leaf("sh-b"), leaf("sh-new")))}, split: true,
		},
		{
			name: "Success: only the tab that holds the shell changes",
			tabs: []ShellTabVo{{ID: "tab-1", Layout: *leaf("sh-a")}, {ID: "tab-2", Position: 1, Layout: *leaf("sh-b")}}, of: "sh-b",
			direction: SplitSideBySide,
			expected:  []ShellLayoutVo{*leaf("sh-a"), *node(SplitSideBySide, leaf("sh-b"), leaf("sh-new"))}, split: true,
		},
		{
			name: "Fail: a split tab without the shell is left as it was",
			tabs: []ShellTabVo{{ID: "tab-1", Layout: *node(SplitSideBySide, leaf("sh-a"), leaf("sh-b"))}}, of: "sh-gone", direction: SplitStacked,
			expected: []ShellLayoutVo{*node(SplitSideBySide, leaf("sh-a"), leaf("sh-b"))}, split: false,
		},
		{
			name: "Fail: a shell in no tab is not split",
			tabs: []ShellTabVo{{ID: "tab-1", Layout: *leaf("sh-a")}}, of: "sh-gone", direction: SplitSideBySide,
			expected: []ShellLayoutVo{*leaf("sh-a")}, split: false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tabs := NewShellTabsDomain("alpha", tt.tabs)

			change, split := tabs.Split(tt.of, "sh-new", tt.direction)

			assert.Equal(t, tt.split, split)
			assert.Equal(t, tt.expected, layouts(tabs))
			if tt.split {
				require.Len(t, change.Saved, 1)
				tabID, _ := tabs.TabOf("sh-new")
				assert.Equal(t, tabID, change.Saved[0].ID)
				assert.Equal(t, "alpha", change.Saved[0].ProjectID)
			} else {
				assert.Empty(t, change.Saved)
			}
		})
	}
}

func TestShellTabsDomain_Remove(t *testing.T) {
	tests := []struct {
		name     string
		tabs     []ShellTabVo
		remove   string
		expected []ShellLayoutVo
		saved    []string
		deleted  []string
	}{
		{
			name: "Success: the sibling of a removed shell fills the whole tab",
			tabs: []ShellTabVo{{ID: "tab-1", Layout: *node(SplitSideBySide, leaf("sh-a"), leaf("sh-b"))}}, remove: "sh-b",
			expected: []ShellLayoutVo{*leaf("sh-a")}, saved: []string{"tab-1"},
		},
		{
			name:   "Success: in a nested split the sibling takes its parent's place",
			tabs:   []ShellTabVo{{ID: "tab-1", Layout: *node(SplitSideBySide, leaf("sh-a"), node(SplitStacked, leaf("sh-b"), leaf("sh-c")))}},
			remove: "sh-b", expected: []ShellLayoutVo{*node(SplitSideBySide, leaf("sh-a"), leaf("sh-c"))}, saved: []string{"tab-1"},
		},
		{
			name: "Success: the last shell of a tab takes the tab with it",
			tabs: []ShellTabVo{{ID: "tab-1", Layout: *leaf("sh-a")}, {ID: "tab-2", Position: 1, Layout: *leaf("sh-b")}}, remove: "sh-a",
			expected: []ShellLayoutVo{*leaf("sh-b")}, deleted: []string{"tab-1"},
		},
		{
			name: "Success: a shell in no tab changes nothing",
			tabs: []ShellTabVo{{ID: "tab-1", Layout: *leaf("sh-a")}}, remove: "sh-gone",
			expected: []ShellLayoutVo{*leaf("sh-a")},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tabs := NewShellTabsDomain("alpha", tt.tabs)

			change := tabs.Remove(tt.remove)

			assert.Equal(t, tt.expected, layouts(tabs))
			saved := []string{}
			for _, record := range change.Saved {
				saved = append(saved, record.ID)
			}
			assert.ElementsMatch(t, tt.saved, saved)
			assert.ElementsMatch(t, tt.deleted, change.Deleted)
		})
	}
}

func TestShellTabsDomain_Keep(t *testing.T) {
	tests := []struct {
		name     string
		tabs     []ShellTabVo
		live     []string
		expected []ShellLayoutVo
		deleted  []string
	}{
		{
			name:     "Success: every shell came back and the layout stays",
			tabs:     []ShellTabVo{{ID: "tab-1", Layout: *node(SplitSideBySide, leaf("sh-a"), node(SplitStacked, leaf("sh-b"), leaf("sh-c")))}},
			live:     []string{"sh-a", "sh-b", "sh-c"},
			expected: []ShellLayoutVo{*node(SplitSideBySide, leaf("sh-a"), node(SplitStacked, leaf("sh-b"), leaf("sh-c")))},
		},
		{
			name: "Success: a shell that could not come back is left out and its sibling fills its half",
			tabs: []ShellTabVo{{ID: "tab-1", Layout: *node(SplitSideBySide, leaf("sh-a"), node(SplitStacked, leaf("sh-b"), leaf("sh-c")))}},
			live: []string{"sh-a", "sh-c"}, expected: []ShellLayoutVo{*node(SplitSideBySide, leaf("sh-a"), leaf("sh-c"))},
		},
		{
			name: "Success: a tab with none left is gone",
			tabs: []ShellTabVo{{ID: "tab-1", Layout: *node(SplitStacked, leaf("sh-a"), leaf("sh-b"))}, {ID: "tab-2", Position: 1, Layout: *leaf("sh-c")}},
			live: []string{"sh-c"}, expected: []ShellLayoutVo{*leaf("sh-c")}, deleted: []string{"tab-1"},
		},
		{
			name: "Success: a shell two tabs name stays in the first only",
			tabs: []ShellTabVo{{ID: "tab-1", Layout: *leaf("sh-a")}, {ID: "tab-2", Position: 1, Layout: *node(SplitStacked, leaf("sh-a"), leaf("sh-b"))}},
			live: []string{"sh-a", "sh-b"}, expected: []ShellLayoutVo{*leaf("sh-a"), *leaf("sh-b")},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tabs := NewShellTabsDomain("alpha", tt.tabs)

			change := tabs.Keep(tt.live)

			assert.Equal(t, tt.expected, layouts(tabs))
			assert.ElementsMatch(t, tt.deleted, change.Deleted)
		})
	}
}

func TestShellTabsDomain_PlaceOrderAndQueries(t *testing.T) {
	tabs := NewShellTabsDomain("alpha", []ShellTabVo{
		{ID: "tab-2", Position: 4, Layout: *node(SplitSideBySide, leaf("sh-b"), leaf("sh-c"))},
		{ID: "tab-1", Position: 1, Layout: *leaf("sh-a")},
	})

	change := tabs.Place("sh-d")

	require.Len(t, change.Saved, 1)
	assert.Equal(t, 5, change.Saved[0].Position, "a new tab goes after the last one")
	assert.Equal(t, ShellLayoutRecord{ShellID: "sh-d"}, change.Saved[0].Layout)
	dtos := tabs.ToDtos(everyShell)
	require.Len(t, dtos, 3)
	assert.Equal(t, []string{"tab-1", "tab-2", change.Saved[0].ID}, []string{dtos[0].TabID, dtos[1].TabID, dtos[2].TabID})
	assert.NotEqual(t, change.Saved[0].ID, tabs.Place("sh-e").Saved[0].ID, "every tab has an identity of its own")
	assert.True(t, tabs.IsAlone("sh-a"))
	assert.False(t, tabs.IsAlone("sh-b"))
	assert.True(t, tabs.IsAlone("sh-gone"), "a shell in no tab is alone")
	tabID, found := tabs.TabOf("sh-c")
	assert.True(t, found)
	assert.Equal(t, "tab-2", tabID)
	_, found = tabs.TabOf("sh-gone")
	assert.False(t, found)
	assert.Equal(t, 0, NewShellTabsDomain("beta", nil).Place("sh-z").Saved[0].Position, "the first tab is at position 0")
}

func TestShellTab_RecordRoundTrip(t *testing.T) {
	tests := []struct {
		name     string
		layout   ShellLayoutVo
		expected ShellLayoutVo
	}{
		{name: "a leaf", layout: *leaf("sh-a"), expected: *leaf("sh-a")},
		{
			name:     "a nested split keeps directions and ratios",
			layout:   *node(SplitSideBySide, leaf("sh-a"), node(SplitStacked, leaf("sh-b"), leaf("sh-c"))),
			expected: *node(SplitSideBySide, leaf("sh-a"), node(SplitStacked, leaf("sh-b"), leaf("sh-c"))),
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			record := ShellTab{ID: "tab-1", ProjectID: "alpha", Position: 3, Layout: tt.layout.ToRecord()}

			assert.Equal(t, ShellTabVo{ID: "tab-1", Position: 3, Layout: tt.expected}, record.ToVo())
		})
	}
	t.Run("a node missing a half is read as the half it has", func(t *testing.T) {
		first := ShellLayoutRecord{Direction: "stacked", First: &ShellLayoutRecord{ShellID: "sh-a"}}
		second := ShellLayoutRecord{Direction: "stacked", Second: &ShellLayoutRecord{ShellID: "sh-b"}}

		assert.Equal(t, *leaf("sh-a"), first.ToVo())
		assert.Equal(t, *leaf("sh-b"), second.ToVo())
	})
}

func TestShellTabsDomain_ToDtosShowsOnlyShownShells(t *testing.T) {
	tabs := NewShellTabsDomain("alpha", []ShellTabVo{
		{ID: "tab-1", Layout: *node(SplitSideBySide, leaf("sh-a"), node(SplitStacked, leaf("sh-b"), leaf("sh-c")))},
		{ID: "tab-2", Position: 1, Layout: *leaf("sh-d")},
	})

	dtos := tabs.ToDtos([]string{"sh-a", "sh-c"})

	assert.Equal(t, []ShellTabDto{{TabID: "tab-1", Layout: *node(SplitSideBySide, leaf("sh-a"), leaf("sh-c"))}}, dtos,
		"a shell kept for the next open is not shown, and a tab showing none is left out")
	assert.Len(t, tabs.ToDtos(everyShell)[0].Layout.ShellIDs(), 3, "the tab itself keeps every shell")
}

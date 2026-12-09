package terminals

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func shells(names ...string) []ShellDto {
	list := make([]ShellDto, 0, len(names))
	for _, name := range names {
		list = append(list, ShellDto{ShellID: "sh-" + name, Name: name})
	}
	return list
}

func tabNames(d *TerminalTabsDomain) []string {
	names := []string{}
	for _, tab := range d.Tabs() {
		names = append(names, tab.Name)
	}
	return names
}

func currentName(d *TerminalTabsDomain) string {
	current, _ := d.Current()
	return current.Name
}

func TestTerminalTabsDomain_Apply(t *testing.T) {
	tests := []struct {
		name            string
		setup           func(d *TerminalTabsDomain)
		applied         []ShellDto
		expectedTabs    []string
		expectedCurrent string
	}{
		{name: "Success: the first list makes the first tab current", setup: func(*TerminalTabsDomain) {}, applied: shells("a", "b"), expectedTabs: []string{"a", "b"}, expectedCurrent: "a"},
		{name: "Success: the current tab stays by id", setup: func(d *TerminalTabsDomain) { d.Apply(shells("a", "b")); d.Move(1) }, applied: shells("a", "b", "c"), expectedTabs: []string{"a", "b", "c"}, expectedCurrent: "b"},
		{name: "Success: a current tab closed elsewhere moves to its right neighbour", setup: func(d *TerminalTabsDomain) { d.Apply(shells("a", "b", "c")); d.Move(1) }, applied: shells("a", "c"), expectedTabs: []string{"a", "c"}, expectedCurrent: "c"},
		{name: "Success: a last current tab closed elsewhere moves to its left neighbour", setup: func(d *TerminalTabsDomain) { d.Apply(shells("a", "b")); d.Move(1) }, applied: shells("a"), expectedTabs: []string{"a"}, expectedCurrent: "a"},
		{name: "Success: an empty list leaves no current tab", setup: func(d *TerminalTabsDomain) { d.Apply(shells("a")) }, applied: nil, expectedTabs: []string{}, expectedCurrent: ""},
		{name: "Success: the data of the current tab is refreshed", setup: func(d *TerminalTabsDomain) { d.Apply(shells("a")) }, applied: []ShellDto{{ShellID: "sh-a", Name: "a", Exited: true}}, expectedTabs: []string{"a"}, expectedCurrent: "a"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d := NewTerminalTabsDomain()
			tt.setup(d)

			d.Apply(tt.applied)

			assert.Equal(t, tt.expectedTabs, tabNames(d))
			assert.Equal(t, tt.expectedCurrent, currentName(d))
		})
	}

	t.Run("Success: an exit seen by the list shows on the current tab", func(t *testing.T) {
		d := NewTerminalTabsDomain()
		d.Apply(shells("a"))
		d.Apply([]ShellDto{{ShellID: "sh-a", Name: "a", Exited: true}})

		current, found := d.Current()

		assert.True(t, found)
		assert.True(t, current.Exited)
	})
}

func TestTerminalTabsDomain_AddRemoveMoveReset(t *testing.T) {
	t.Run("Success: a new tab goes last and becomes current", func(t *testing.T) {
		d := NewTerminalTabsDomain()
		d.Apply(shells("a"))

		d.Add(ShellDto{ShellID: "sh-b", Name: "b"})

		assert.Equal(t, []string{"a", "b"}, tabNames(d))
		assert.Equal(t, "b", currentName(d))
	})
	t.Run("Success: adding a tab that is already there only makes it current", func(t *testing.T) {
		d := NewTerminalTabsDomain()
		d.Apply(shells("a", "b"))

		d.Add(ShellDto{ShellID: "sh-a", Name: "a"})

		assert.Equal(t, []string{"a", "b"}, tabNames(d))
		assert.Equal(t, "a", currentName(d))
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
			d.Apply(shells("a", "b", "c"))
			for range tt.move {
				d.Move(1)
			}

			d.Remove(tt.removed)

			assert.Equal(t, tt.expectedTabs, tabNames(d))
			assert.Equal(t, tt.expectedCurrent, currentName(d))
		})
	}
	t.Run("Success: removing the only tab leaves none", func(t *testing.T) {
		d := NewTerminalTabsDomain()
		d.Apply(shells("a"))

		d.Remove("sh-a")

		_, found := d.Current()
		assert.False(t, found)
		assert.Empty(t, d.Tabs())
	})
	moves := []struct {
		name     string
		steps    []int
		expected string
	}{
		{name: "Success: right moves to the next tab", steps: []int{1}, expected: "b"},
		{name: "Success: right stops on the last tab", steps: []int{1, 1, 1, 1}, expected: "c"},
		{name: "Success: left stops on the first tab", steps: []int{-1}, expected: "a"},
		{name: "Success: left comes back", steps: []int{1, 1, -1}, expected: "b"},
	}
	for _, tt := range moves {
		t.Run(tt.name, func(t *testing.T) {
			d := NewTerminalTabsDomain()
			d.Apply(shells("a", "b", "c"))

			for _, step := range tt.steps {
				d.Move(step)
			}

			assert.Equal(t, tt.expected, currentName(d))
		})
	}
	t.Run("Success: moving without tabs does nothing", func(t *testing.T) {
		d := NewTerminalTabsDomain()
		d.Move(1)
		_, found := d.Current()
		assert.False(t, found)
	})
	t.Run("Success: reset forgets every tab", func(t *testing.T) {
		d := NewTerminalTabsDomain()
		d.Apply(shells("a", "b"))

		d.Reset()

		_, found := d.Current()
		assert.False(t, found)
		assert.Empty(t, d.Tabs())
	})
}

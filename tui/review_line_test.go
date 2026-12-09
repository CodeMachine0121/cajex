package tui

import (
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
)

func TestReviewLineDomain_Render(t *testing.T) {
	t.Run("Only the changed word carries the strong band and the rest of the line the soft one", func(t *testing.T) {
		line := &ReviewLineDomain{Kind: LineRemoved, Number: 1, Text: "timeout = 30", ChangedWords: []WordRangeDto{{Start: 10, End: 12}}}

		view := line.Render(20, 0, nil, nil)

		assert.Equal(t, "timeout = 30        ", ansi.Strip(view))
		assert.Contains(t, view, paint("30", colourText, colourRemovedStrong))
		assert.Contains(t, view, paint("timeout = ", colourText, colourRemovedSoft))
		assert.Contains(t, view, paint("        ", colourText, colourRemovedSoft), "the soft band fills the side to its last column")
	})
	t.Run("An added line has a green band", func(t *testing.T) {
		line := &ReviewLineDomain{Kind: LineAdded, Text: "ab", ChangedWords: []WordRangeDto{{Start: 1, End: 2}}}

		view := line.Render(4, 0, nil, nil)

		assert.Contains(t, view, paint("a", colourText, colourAddedSoft))
		assert.Contains(t, view, paint("b", colourText, colourAddedStrong))
	})
	t.Run("An unchanged line has no band at all", func(t *testing.T) {
		line := &ReviewLineDomain{Kind: LineUnchanged, Text: "plain"}

		view := line.Render(8, 0, nil, nil)

		assert.Equal(t, paint("plain   ", colourText, nil), view)
	})
	t.Run("Search marks beat a Changed Word and the current match beats a mark", func(t *testing.T) {
		line := &ReviewLineDomain{Kind: LineAdded, Text: "abcd", ChangedWords: []WordRangeDto{{Start: 0, End: 4}}}

		view := line.Render(4, 0, []CellMarkVo{{Start: 0, End: 2}}, &CellMarkVo{Start: 1, End: 2})

		assert.Contains(t, view, paint("a", colourText, colourSearchMatch))
		assert.Contains(t, view, paint("b", colourText, colourSearchCurrent))
		assert.Contains(t, view, paint("cd", colourText, colourAddedStrong))
	})
	t.Run("Syntax colours the text and leaves the band alone", func(t *testing.T) {
		line := &ReviewLineDomain{Kind: LineAdded, Text: "go x", Spans: []SyntaxSpanVo{{Start: 0, End: 2, Colour: colourSyntaxKeyword}}}

		view := line.Render(4, 0, nil, nil)

		assert.Contains(t, view, paint("go", colourSyntaxKeyword, colourAddedSoft))
		assert.Contains(t, view, paint(" x", colourText, colourAddedSoft))
	})
	t.Run("Syntax colour gives way to plain text on a strong band", func(t *testing.T) {
		line := &ReviewLineDomain{Kind: LineAdded, Text: "go", ChangedWords: []WordRangeDto{{Start: 0, End: 2}}, Spans: []SyntaxSpanVo{{Start: 0, End: 2, Colour: colourSyntaxKeyword}}}

		view := line.Render(2, 0, nil, nil)

		assert.Equal(t, paint("go", colourText, colourAddedStrong), view)
	})
	t.Run("A dimmed line is muted without bands or Changed Words", func(t *testing.T) {
		line := &ReviewLineDomain{Kind: LineRemoved, Text: "ab", Dimmed: true, ChangedWords: []WordRangeDto{{Start: 0, End: 1}}}

		view := line.Render(2, 0, nil, nil)

		assert.Equal(t, paint("ab", colourTextMuted, nil), view)
	})
	tests := []struct {
		name     string
		text     string
		width    int
		offset   int
		expected string
	}{
		{name: "A tab fills up to the next multiple of 4", text: "a\tb", width: 6, expected: "a   b "},
		{name: "A tab at a multiple of 4 is 4 columns", text: "abcd\te", width: 9, expected: "abcd    e"},
		{name: "Control characters become the replacement character", text: "a\x1b[31mb\x07c\x7f", width: 12, expected: "a�[31mb�c�  "},
		{name: "A wide character takes two columns", text: "日本語", width: 8, expected: "日本語  "},
		{name: "A line that does not fit ends with a cut mark", text: "0123456789", width: 5, expected: "0123›"},
		{name: "A line one column too long is cut", text: "012345", width: 5, expected: "0123›"},
		{name: "A line that fits exactly is not cut", text: "01234", width: 5, expected: "01234"},
		{name: "Scrolled sideways the line starts with a cut mark", text: "0123456789", width: 5, offset: 8, expected: "‹9   "},
		{name: "Scrolled into the middle shows both marks", text: "0123456789ABCDEF", width: 6, offset: 4, expected: "‹5678›"},
		{name: "A short line scrolled past its end still shows it continues left", text: "ab", width: 4, offset: 8, expected: "‹   "},
		{name: "A wide character cut by the edge is not drawn half", text: "a日b", width: 2, expected: "a›"},
		{name: "A wide character cut by the left edge becomes a space", text: "a日bcd", width: 4, offset: 2, expected: "‹bcd"},
		{name: "An empty line is blank", text: "", width: 3, expected: "   "},
		{name: "Zero width draws nothing", text: "abc", width: 0, expected: ""},
		{name: "A zero-width character takes no column", text: "a\u200bb", width: 3, expected: "ab "},
		{name: "A line break pair is one replacement character", text: "a\r\nb", width: 4, expected: "a�b "},
		{name: "A C1 control character is replaced", text: "a\u0085b", width: 3, expected: "a�b"},
		{name: "Combining marks stay with their letter", text: "éx", width: 3, expected: "éx "},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			line := &ReviewLineDomain{Kind: LineUnchanged, Text: tt.text}

			view := line.Render(tt.width, tt.offset, nil, nil)

			assert.Equal(t, tt.expected, ansi.Strip(view))
			assert.Equal(t, tt.width, ansi.StringWidth(view))
		})
	}
	t.Run("The cut marks are amber on the band", func(t *testing.T) {
		line := &ReviewLineDomain{Kind: LineAdded, Text: "0123456789ABCDEF"}

		view := line.Render(6, 4, nil, nil)

		assert.Contains(t, view, paint("‹", colourAmber, colourAddedSoft))
		assert.Contains(t, view, paint("›", colourAmber, colourAddedSoft))
	})
	t.Run("Changed Words land on the right cells after a tab", func(t *testing.T) {
		line := &ReviewLineDomain{Kind: LineAdded, Text: "\tab", ChangedWords: []WordRangeDto{{Start: 2, End: 3}}}

		view := line.Render(8, 0, nil, nil)

		assert.Contains(t, view, paint("b", colourText, colourAddedStrong))
		assert.Contains(t, view, paint("    a", colourText, colourAddedSoft))
	})
}

func TestReviewLineDomain_Prefix(t *testing.T) {
	tests := []struct {
		name     string
		line     ReviewLineDomain
		current  bool
		expected string
		marker   string
	}{
		{name: "A removed line shows a rose minus", line: ReviewLineDomain{Kind: LineRemoved, Number: 5}, expected: "   5 − ", marker: paint("−", colourRose, colourRemovedSoft)},
		{name: "An added line shows an emerald plus", line: ReviewLineDomain{Kind: LineAdded, Number: 15}, expected: "  15 + ", marker: paint("+", colourEmerald, colourAddedSoft)},
		{name: "An unchanged line shows no marker", line: ReviewLineDomain{Kind: LineUnchanged, Number: 7}, expected: "   7   "},
		{name: "The Current Line has an amber bar", line: ReviewLineDomain{Kind: LineUnchanged, Number: 7}, current: true, expected: "▌  7   ", marker: paint("▌", colourAmber, nil)},
		{name: "A dimmed line shows no marker or band", line: ReviewLineDomain{Kind: LineAdded, Number: 7, Dimmed: true}, expected: "   7   "},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			prefix := tt.line.Prefix(3, tt.current)

			assert.Equal(t, tt.expected, ansi.Strip(prefix))
			assert.Equal(t, 3+prefixPadding, ansi.StringWidth(prefix))
			if tt.marker != "" {
				assert.Contains(t, prefix, tt.marker)
			}
		})
	}
}

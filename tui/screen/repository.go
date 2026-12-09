package screen

// ISelectableText is a pane's text as the mouse selects it: lines of content (a screen's scrollback and the screen
// below it, a document's rows) and a view of them that scrolls.
type ISelectableText interface {
	// ViewTop is the content line on the view's first row.
	ViewTop() int
	// LineCount is how many lines the content has.
	LineCount() int
	// ScrollView moves the view by lines, negative toward the content's start, never past either end.
	ScrollView(lines int)
	// PlainLine is a content line as text without styles, one cell per column ("" past the content).
	PlainLine(index int) string
}

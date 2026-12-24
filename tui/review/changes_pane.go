package review

import (
	"fmt"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/CodeMachine0121/cajex/tui/canvas"
	"github.com/CodeMachine0121/cajex/tui/page"
	"github.com/CodeMachine0121/cajex/tui/screen"
)

const (
	// reviewChangesPane names the changes area as the pane a selection is made in.
	reviewChangesPane    = "changes"
	numberColumnsMinimum = 2
	// prefixPadding is the columns around a line number: the cursor bar, a space, the marker and a space.
	prefixPadding = 4
)

// ChangesPaneDomain is the right pane of the Review page: the open file's lines, the Current Line among them, the
// search and the text being selected. It knows the page's size, on which the split view and the rows on screen depend.
type ChangesPaneDomain struct {
	settings *ReviewSettingsDomain
	// picker covers the pane while it is open: no text can be selected under it.
	picker        *WorktreePickerDomain
	file          *OpenFileDomain
	cursor        *ReviewCursorDomain
	search        *ReviewSearchDomain
	selection     screen.MouseSelectionDomain
	width, height int
}

// NewChangesPaneDomain starts with no file, in the page's default size.
func NewChangesPaneDomain(settings *ReviewSettingsDomain, picker *WorktreePickerDomain, file *OpenFileDomain) *ChangesPaneDomain {
	return &ChangesPaneDomain{
		settings: settings, picker: picker, file: file, cursor: NewReviewCursorDomain(), search: NewReviewSearchDomain(),
		width: page.DefaultWidth, height: page.DefaultHeight,
	}
}

// File is the open file.
func (c *ChangesPaneDomain) File() *OpenFileDomain { return c.file }

// Search is the search in the open file.
func (c *ChangesPaneDomain) Search() *ReviewSearchDomain { return c.search }

// Selection is what the mouse does over the pane.
func (c *ChangesPaneDomain) Selection() *screen.MouseSelectionDomain { return &c.selection }

// Layout says where the parts of the page lie in its present size.
func (c *ChangesPaneDomain) Layout() ReviewLayoutVo {
	return ReviewLayoutVo{Width: c.width, Height: c.height, HasSearchLine: c.search.IsOpen()}
}

// Reset forgets the file, the search and the Current Line.
func (c *ChangesPaneDomain) Reset() {
	c.file.Reset()
	c.search.Clear()
	c.cursor.Reset()
}

// rows are the document's rows in the view the width allows; none without a document.
func (c *ChangesPaneDomain) rows() ReviewRowsVo {
	if c.file.Document() == nil {
		return nil
	}
	return c.file.Document().Rows(c.settings.View(c.width))
}

// keepPlace makes a change that may switch between split and unified, and puts the reader back on their line.
func (c *ChangesPaneDomain) keepPlace(change func()) {
	anchor := c.cursor.Anchor(c.rows())
	change()
	if c.file.Document() != nil {
		c.cursor.Restore(c.rows(), anchor, c.Layout().RowsHeight())
		c.search.Refresh(c.rows())
	}
}

// Resize gives the page a new size.
func (c *ChangesPaneDomain) Resize(width, height int) {
	c.keepPlace(func() { c.width, c.height = width, height })
}

// ToggleView switches between split and unified; false when the window is too narrow for split.
func (c *ChangesPaneDomain) ToggleView() bool {
	if !c.settings.HasRoomForSplit(c.width) {
		return false
	}
	c.keepPlace(func() { c.settings.ToggleView(c.width) })
	return true
}

// Open starts reading a file from its start.
func (c *ChangesPaneDomain) Open(path string, jump fileJumpVo) {
	c.file.Open(path, jump)
	c.cursor.Reset()
}

// Close leaves no file open: the Changes are empty, and so is what the search looks through.
func (c *ChangesPaneDomain) Close() {
	c.file.Close()
	c.search.Refresh(c.rows())
}

// Leave says the open file is no longer among the Changes; its lines stay.
func (c *ChangesPaneDomain) Leave() {
	c.file.Leave()
	if c.file.Document() != nil {
		c.search.Refresh(c.rows())
	}
}

// Fail shows why the file could not be read; there is nothing to search: the matches were the previous file's.
func (c *ChangesPaneDomain) Fail(err error) {
	c.file.Fail(err)
	c.search.Refresh(c.rows())
}

// Show shows the file that arrived and puts the Current Line on the reader's line after a reload, on the asked change
// after n / N, else on the first line of the file.
func (c *ChangesPaneDomain) Show(answer FileAnswerVo, document *FileDocumentDomain) {
	isReload, anchor := c.file.Document() != nil, c.cursor.Anchor(c.rows())
	jump, steps := c.file.TakeJump()
	answer.IgnoreWhitespace = c.settings.IgnoreWhitespace() // the setting now, not when the question was asked
	c.file.Show(answer, document)
	c.selection.Reset()
	rows, height := c.rows(), c.Layout().RowsHeight()
	switch {
	case c.file.Document() == nil:
	case isReload:
		c.cursor.Restore(rows, anchor, height)
	case jump == jumpLastChange:
		c.cursor.LastChange(rows, height)
	case jump == jumpFirstChange:
		c.cursor.FirstChange(rows, height)
		for range steps {
			c.cursor.NextChange(rows, height)
		}
	default:
		belowNotes := slices.IndexFunc(rows, func(row ReviewRowVo) bool { return row.Kind != RowNote })
		c.cursor.Reset()
		c.cursor.GoTo(rows, max(belowNotes, 0), height)
	}
	c.search.Refresh(rows)
	if c.file.HasLeft() {
		c.Leave() // the list said so before the lines arrived
	}
}

// HandleKey moves in the lines, or opens the fold under the Current Line; false for a key that does neither.
func (c *ChangesPaneDomain) HandleKey(text string) bool {
	rows, height := c.rows(), c.Layout().RowsHeight()
	switch text {
	case "j", "down":
		c.cursor.Move(rows, 1, height)
	case "k", "up":
		c.cursor.Move(rows, -1, height)
	case "ctrl+d":
		c.cursor.MoveHalfViews(rows, 1, height)
	case "ctrl+u":
		c.cursor.MoveHalfViews(rows, -1, height)
	case "g":
		c.cursor.GoTo(rows, 0, height)
	case "G":
		c.cursor.GoTo(rows, len(rows)-1, height)
	case "left":
		c.cursor.ScrollSideways(-sidewaysStep)
	case "right":
		c.cursor.ScrollSideways(sidewaysStep)
	case "enter":
		if index := c.cursor.Index(); index < len(rows) && rows[index].Kind == RowFold {
			c.file.Document().Expand(rows[index].Fold)
			c.cursor.Fit(c.rows(), height)
			c.search.Refresh(c.rows())
		}
	default:
		return false
	}
	return true
}

// GoToChange moves to the next (1) or previous (-1) change of the file; false when there is none.
func (c *ChangesPaneDomain) GoToChange(step int) bool {
	if step > 0 {
		return c.cursor.NextChange(c.rows(), c.Layout().RowsHeight())
	}
	return c.cursor.PrevChange(c.rows(), c.Layout().RowsHeight())
}

// GoToMatch moves to the next (1) or previous (-1) match of the search.
func (c *ChangesPaneDomain) GoToMatch(step int) {
	if step > 0 {
		c.search.Next()
	} else {
		c.search.Prev()
	}
	c.showCurrentMatch()
}

// showCurrentMatch moves the Current Line to the current match, opening first the fold that hides it. Without a
// document (another file is on its way, or the Changes are gone) the matches are still the previous file's: nothing
// moves.
func (c *ChangesPaneDomain) showCurrentMatch() {
	match, found := c.search.Current()
	if !found || c.file.Document() == nil {
		return
	}
	if match.InFold {
		c.file.Document().Expand(c.rows()[match.Row].Fold)
		c.search.Refresh(c.rows())
		match, _ = c.search.Current()
	}
	c.cursor.GoTo(c.rows(), match.Row, c.Layout().RowsHeight())
}

// OpenSearch opens an empty search line, which takes a row from the panes.
func (c *ChangesPaneDomain) OpenSearch() {
	c.search.Open()
	c.cursor.Fit(c.rows(), c.Layout().RowsHeight())
}

// CloseSearch ends the search and gives its row back.
func (c *ChangesPaneDomain) CloseSearch() {
	if !c.search.IsOpen() {
		return
	}
	c.search.Clear()
	c.cursor.Fit(c.rows(), c.Layout().RowsHeight())
}

// HandleSearchKey types into the search line; enter keeps the search and goes to its current match.
func (c *ChangesPaneDomain) HandleSearchKey(key tea.KeyPressMsg) {
	switch key.String() {
	case "esc":
		c.CloseSearch()
	case "enter":
		c.search.StopTyping()
		if c.search.Query() == "" {
			c.CloseSearch()
			return
		}
		c.showCurrentMatch()
	case "backspace":
		if query := []rune(c.search.Query()); len(query) > 0 {
			c.search.Set(string(query[:len(query)-1]), c.rows())
		}
	default:
		if key.Text != "" {
			c.TypeIntoSearch(key.Text)
		}
	}
}

// TypeIntoSearch adds text to what is searched for, on one line.
func (c *ChangesPaneDomain) TypeIntoSearch(text string) {
	c.search.Set(c.search.Query()+strings.ReplaceAll(text, "\n", " "), c.rows())
}

// HandleMousePress starts selecting text in the lines; elsewhere the press does nothing.
func (c *ChangesPaneDomain) HandleMousePress(press tea.MouseClickMsg) tea.Cmd {
	area, shown := c.linesArea()
	if !shown || !area.Contains(press.X, press.Y) {
		c.selection.Reset()
		return nil
	}
	return c.selection.Press(screen.MousePaneVo{ID: reviewChangesPane, Text: c, Area: area}, press)
}

// linesArea is where the lines are drawn on the page; false while none are.
func (c *ChangesPaneDomain) linesArea() (canvas.RectVo, bool) {
	layout := c.Layout()
	return layout.ChangesArea(), c.file.Document() != nil && !c.picker.IsOpen() && layout.HasRoomForPanes()
}

// ViewTop is the document row on the first row of the lines' area.
func (c *ChangesPaneDomain) ViewTop() int { return c.cursor.Top() }

// LineCount is how many rows the document has in the current view.
func (c *ChangesPaneDomain) LineCount() int { return len(c.rows()) }

// ScrollView scrolls the lines as the wheel does: the Current Line stays on screen.
func (c *ChangesPaneDomain) ScrollView(lines int) {
	c.cursor.Scroll(c.rows(), lines, c.Layout().RowsHeight())
}

// PlainLine is a document row as the pane draws it, without styles and without the Current Line's bar.
func (c *ChangesPaneDomain) PlainLine(index int) string {
	area, shown := c.linesArea()
	if !shown || index < 0 || index >= c.LineCount() {
		return ""
	}
	return strings.Replace(ansi.Strip(c.renderRow(index, area.Width)), "▌", " ", 1)
}

// View is the inside of the pane: the file bar, then the lines from the cursor's top on, with the text being selected
// marked, or a notice in the middle.
func (c *ChangesPaneDomain) View(width, height int) []string {
	var lines []string
	if c.file.Path() != "" {
		lines = append(lines, c.file.View(width))
		height--
	}
	if c.file.Document() != nil {
		rows := make([]string, 0, height)
		for index := c.cursor.Top(); index < min(c.LineCount(), c.cursor.Top()+height); index++ {
			rows = append(rows, c.renderRow(index, width))
		}
		return append(lines, c.selection.Highlight(reviewChangesPane, rows)...)
	}
	notice, blank := c.file.Notice(), make([]string, height)
	top := max((height-len(notice))/2, 0)
	for index, text := range notice[:min(len(notice), height-top)] {
		blank[top+index] = canvas.Centre(text, width)
	}
	return append(lines, blank...)
}

// renderRow draws a row of the document in exactly width columns.
func (c *ChangesPaneDomain) renderRow(index, width int) string {
	row, isCurrent := c.rows()[index], index == c.cursor.Index()
	switch row.Kind {
	case RowNote:
		bar := " "
		if isCurrent {
			bar = paint("▌", canvas.ColourAmber, nil)
		}
		return padTo(bar+paint(sanitizer.SanitizeLine(row.Note), canvas.ColourAmber, nil), width)
	case RowFold:
		bar := paint(" ", canvas.ColourText, canvas.ColourFold)
		if isCurrent {
			bar = paint("▌", canvas.ColourAmber, canvas.ColourFold)
		}
		text := paint(fmt.Sprintf("⋯ %d unchanged lines · enter to expand", row.Fold.Count), canvas.ColourTextSecondary, canvas.ColourFold)
		return padOn(bar+text, width, canvas.ColourFold)
	}
	if !c.settings.IsSplit(c.width) {
		return c.renderSide(index, sideLeft, row.Left, width)
	}
	leftWidth := (width - 1) / 2
	return c.renderSide(index, sideLeft, row.Left, leftWidth) + paint("│", canvas.ColourBorder, nil) +
		c.renderSide(index, sideRight, row.Right, width-1-leftWidth)
}

// renderSide is one side of a row in exactly width columns: its prefix, then the text; a missing side is blank. The bar
// of the Current Line stands on the left side.
func (c *ChangesPaneDomain) renderSide(index, side int, line *ReviewLineDomain, width int) string {
	isCurrent := side == sideLeft && index == c.cursor.Index()
	if line == nil {
		if isCurrent {
			return paint("▌", canvas.ColourAmber, nil) + strings.Repeat(" ", max(width-1, 0))
		}
		return strings.Repeat(" ", width)
	}
	numberWidth := max(len(fmt.Sprint(c.file.Document().MaxNumber())), numberColumnsMinimum)
	marks, current := c.search.MarksOf(index, side)
	textWidth := max(width-numberWidth-prefixPadding, 1)
	return padTo(line.Prefix(numberWidth, isCurrent)+line.Render(textWidth, c.cursor.Offset(), marks, current), width)
}

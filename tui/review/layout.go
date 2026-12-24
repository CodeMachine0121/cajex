package review

import "github.com/CodeMachine0121/cajex/tui/canvas"

const (
	// minimumPanesWidth and minimumPanesHeight are the smallest page area that has room for the panes.
	minimumPanesWidth  = 40
	minimumPanesHeight = 5
	// fileListWideWidth is the file list's width in a window of at least fileListWideThreshold columns.
	fileListWideWidth     = 40
	fileListWideThreshold = 110
	fileListNarrowMinimum = 26
	// toolbarHeight is the rows above the panes.
	toolbarHeight = 1
	// changesTopRows is what lies above the document's rows: the toolbar, the pane's top border and the file bar.
	changesTopRows = 3
)

// ReviewLayoutVo says where the parts of the page lie in an area of this size.
type ReviewLayoutVo struct {
	Width  int
	Height int
	// HasSearchLine is true while the search line takes the last row.
	HasSearchLine bool
}

// HasRoomForPanes is false in an area that shows the toolbar only.
func (l ReviewLayoutVo) HasRoomForPanes() bool {
	return l.Width >= minimumPanesWidth && l.Height >= minimumPanesHeight
}

// PanesHeight is the rows of both panes, borders included.
func (l ReviewLayoutVo) PanesHeight() int {
	if l.HasSearchLine {
		return l.Height - toolbarHeight - 1
	}
	return l.Height - toolbarHeight
}

// FileListWidth is the columns of the file list, borders included.
func (l ReviewLayoutVo) FileListWidth() int {
	if l.Width >= fileListWideThreshold {
		return fileListWideWidth
	}
	return max(fileListNarrowMinimum, l.Width/3)
}

// RowsHeight is how many rows of a document fit under the file bar, at least one.
func (l ReviewLayoutVo) RowsHeight() int { return max(l.PanesHeight()-3, 1) }

// ChangesArea is where the rows of a document are drawn: inside the border of the changes pane, under the file bar.
func (l ReviewLayoutVo) ChangesArea() canvas.RectVo {
	return canvas.RectVo{X: l.FileListWidth() + 1, Y: changesTopRows, Width: max(l.Width-l.FileListWidth()-2, 1), Height: l.RowsHeight()}
}

package review

import (
	"fmt"
	"image/color"
	"path"
	"slices"
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/CodeMachine0121/cajex/tui/canvas"
)

// FileListRowKindVo says what a row of the file list is.
type FileListRowKindVo int

// The kinds of row of the file list.
const (
	FileListFolder FileListRowKindVo = iota
	FileListFile
	FileListNote
)

// The notes under a file's row.
const (
	noteWhitespaceOnly     = "whitespace only"
	noteChangedSinceViewed = "changed since viewed"
	noteViewedBy           = "viewed by "
	noteLargeFile          = "large · confirm to open"
)

// FileListRowVo is one row of the file list.
type FileListRowVo struct {
	Kind   FileListRowKindVo
	Folder string
	File   *ChangedFileDto
	// Name is how a file's row names it: its base name, or the rename label.
	Name      string
	Note      string
	NoteAmber bool
}

// View draws the row, padded to width columns; the selected file stands on a bar.
func (r FileListRowVo) View(width int, isSelected bool) string {
	switch r.Kind {
	case FileListFolder:
		return padOn("  "+paint("▾", canvas.ColourTextSecondary, nil)+" "+paint(sanitizer.SanitizeLine(r.Folder)+"/", canvas.ColourTextSecondary, nil), width, nil)
	case FileListNote:
		colour := canvas.ColourTextMuted
		if r.NoteAmber {
			colour = canvas.ColourAmber
		}
		return padOn("      "+paint(r.Note, colour, nil), width, nil)
	}
	var background color.Color
	paintName := paint
	if isSelected {
		background, paintName = canvas.ColourBar, paintBold
	}
	space := paint(" ", canvas.ColourText, background)
	mark, tick, nameColour := space, space, canvas.ColourText
	binaryColour, addedColour, removedColour := canvas.ColourTextSecondary, canvas.ColourEmerald, canvas.ColourRose
	if isSelected {
		mark = paint("▌", canvas.ColourAmber, background)
	}
	if r.File.Viewed {
		tick, nameColour = paint("✓", canvas.ColourEmerald, background), canvas.ColourTextMuted
		binaryColour, addedColour, removedColour = canvas.ColourTextMuted, canvas.ColourTextMuted, canvas.ColourTextMuted
	}
	counts := paint("binary", binaryColour, background)
	if !r.File.Binary {
		counts = paintCounts(r.File.AddedLines, r.File.RemovedLines, addedColour, removedColour, background)
	}
	name := ansi.Truncate(sanitizer.SanitizeLine(r.Name), max(width-6-ansi.StringWidth(counts)-2, 1), "…")
	left := mark + space + tick + space + paintStatus(r.File.StatusLetter(), background) + space + paintName(name, nameColour, background)
	gap := max(width-ansi.StringWidth(left)-ansi.StringWidth(counts)-1, 1)
	return padOn(left+paint(strings.Repeat(" ", gap), canvas.ColourText, background)+counts, width, background)
}

// FileListDomain is the file list: files grouped under their folder, the selection kept by path, the viewed counts.
type FileListDomain struct {
	list       ChangeListDto
	ordered    []ChangedFileDto
	selected   string
	deselected bool
	confirmed  map[string]bool
	// before are the paths as they were before the last Apply, former those from before the open file left.
	before []string
	former []string
}

// NewFileListDomain starts empty.
func NewFileListDomain() *FileListDomain {
	return &FileListDomain{confirmed: map[string]bool{}}
}

// Reset forgets the list, the selection and every confirmation.
func (f *FileListDomain) Reset() { *f = *NewFileListDomain() }

// Apply replaces the list and keeps the selection on the same path; when that file is gone the selection stays on the
// same place in the list.
func (f *FileListDomain) Apply(list ChangeListDto) {
	selectedIndex := f.SelectedIndex()
	f.before = f.Paths()
	f.list = list
	f.ordered = list.FilesByFolder()
	if !f.deselected && !f.Has(f.selected) {
		f.selected = ""
		if len(f.ordered) > 0 {
			f.selected = f.ordered[max(min(selectedIndex, len(f.ordered)-1), 0)].Path
		}
	}
}

// Paths are the listed files' paths in the order shown.
func (f *FileListDomain) Paths() []string {
	paths := make([]string, 0, len(f.ordered))
	for _, file := range f.ordered {
		paths = append(paths, file.Path)
	}
	return paths
}

// Deselect highlights nothing until a file is selected again; Apply keeps it so.
func (f *FileListDomain) Deselect() { f.selected, f.deselected = "", true }

// Leave says the open file went with the last Apply: nothing is highlighted, and Neighbour still knows what was next to
// it.
func (f *FileListDomain) Leave() {
	f.former = f.before
	f.Deselect()
}

// Neighbour is the file next to an open one (step 1) or before it (step -1). When the open file left the Changes it is
// the nearest one that is still listed, in the order from before it left.
func (f *FileListDomain) Neighbour(filePath string, step int) (string, bool) {
	paths := f.Paths()
	if !f.Has(filePath) {
		paths = f.former
	}
	index := slices.Index(paths, filePath)
	for target := index + step; index >= 0 && target >= 0 && target < len(paths); target += step {
		if f.Has(paths[target]) {
			return paths[target], true
		}
	}
	return "", false
}

// Confirm remembers that the Developer agreed to open a large file.
func (f *FileListDomain) Confirm(filePath string) { f.confirmed[filePath] = true }

// Confirmed says whether a large file may be opened.
func (f *FileListDomain) Confirmed(filePath string) bool { return f.confirmed[filePath] }

// Has says whether the file is listed.
func (f *FileListDomain) Has(filePath string) bool { return f.indexOf(filePath) >= 0 }

func (f *FileListDomain) indexOf(filePath string) int {
	return slices.IndexFunc(f.ordered, func(file ChangedFileDto) bool { return file.Path == filePath })
}

// Lookup finds a listed file by path.
func (f *FileListDomain) Lookup(filePath string) (ChangedFileDto, bool) {
	index := f.indexOf(filePath)
	if index < 0 {
		return ChangedFileDto{}, false
	}
	return f.ordered[index], true
}

// Files are the listed files in the order they are shown.
func (f *FileListDomain) Files() []ChangedFileDto { return f.ordered }

// Selected is the selected file.
func (f *FileListDomain) Selected() (ChangedFileDto, bool) {
	index := f.indexOf(f.selected)
	if index < 0 {
		return ChangedFileDto{}, false
	}
	return f.ordered[index], true
}

// SelectedIndex is the selected file's place among the files, 0 when none.
func (f *FileListDomain) SelectedIndex() int { return max(f.indexOf(f.selected), 0) }

// Select selects a listed file.
func (f *FileListDomain) Select(filePath string) bool {
	if !f.Has(filePath) {
		return false
	}
	f.selected, f.deselected = filePath, false
	return true
}

// Next selects the next file; false after the last one.
func (f *FileListDomain) Next() bool { return f.step(1) }

// Prev selects the previous file; false before the first one.
func (f *FileListDomain) Prev() bool { return f.step(-1) }

func (f *FileListDomain) step(delta int) bool {
	target := f.indexOf(f.selected) + delta
	if f.indexOf(f.selected) < 0 {
		target = 0
		if delta < 0 {
			target = len(f.ordered) - 1
		}
	}
	if len(f.ordered) == 0 || target < 0 || target >= len(f.ordered) {
		return false
	}
	f.selected, f.deselected = f.ordered[target].Path, false
	return true
}

// Title is "Files · 1/7 viewed · 312 lines left".
func (f *FileListDomain) Title() string {
	unit := "lines"
	if f.list.LinesLeft == 1 {
		unit = "line"
	}
	return fmt.Sprintf("Files · %d/%d viewed · %d %s left", f.list.ViewedCount, f.list.FileCount, f.list.LinesLeft, unit)
}

// Rows are the rows of the list: folder headings, files and the notes under them.
func (f *FileListDomain) Rows() []FileListRowVo {
	var rows []FileListRowVo
	folder := "."
	for index := range f.ordered {
		file := &f.ordered[index]
		if dir := path.Dir(file.Path); dir != folder {
			folder = dir
			rows = append(rows, FileListRowVo{Kind: FileListFolder, Folder: dir})
		}
		rows = append(rows, FileListRowVo{Kind: FileListFile, File: file, Name: file.Label()})
		if file.WhitespaceOnly {
			rows = append(rows, FileListRowVo{Kind: FileListNote, Note: noteWhitespaceOnly})
		}
		if file.ChangedSinceViewed {
			rows = append(rows, FileListRowVo{Kind: FileListNote, Note: noteChangedSinceViewed, NoteAmber: true})
		}
		if file.ViewedByAgent != "" {
			rows = append(rows, FileListRowVo{Kind: FileListNote, Note: noteViewedBy + sanitizer.SanitizeLine(file.ViewedByAgent)})
		}
		if file.Large && !f.confirmed[file.Path] {
			rows = append(rows, FileListRowVo{Kind: FileListNote, Note: noteLargeFile, NoteAmber: true})
		}
	}
	return rows
}

// View draws the rows that fit into height lines; a selected file below them is scrolled to the last line.
func (f *FileListDomain) View(width, height int) []string {
	rows := f.Rows()
	selectedRow := slices.IndexFunc(rows, func(row FileListRowVo) bool {
		return row.Kind == FileListFile && f.selected != "" && row.File.Path == f.selected
	})
	top := max(selectedRow-height+1, 0)
	lines := make([]string, 0, height)
	for index := top; index < min(len(rows), top+height); index++ {
		lines = append(lines, rows[index].View(width, index == selectedRow))
	}
	return lines
}

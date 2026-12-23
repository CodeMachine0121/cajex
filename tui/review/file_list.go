package review

import (
	"fmt"
	"path"
	"slices"
	"sort"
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

// FileListDomain is the file list: files grouped under their folder, the selection kept by path, the viewed counts.
type FileListDomain struct {
	list      ChangeListDto
	ordered   []ChangedFileDto
	selected  string
	none      bool
	confirmed map[string]bool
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
	f.list = list
	f.ordered = displayOrder(list.Files)
	if !f.none && !f.Has(f.selected) {
		f.selected = ""
		if len(f.ordered) > 0 {
			f.selected = f.ordered[max(min(selectedIndex, len(f.ordered)-1), 0)].Path
		}
	}
}

// displayOrder puts the files of the top folder first, then each folder in byte order; files keep the Daemon's order.
func displayOrder(files []ChangedFileDto) []ChangedFileDto {
	ordered := slices.Clone(files)
	folderKey := func(file ChangedFileDto) string {
		if dir := path.Dir(file.Path); dir != "." {
			return "1" + dir
		}
		return "0"
	}
	sort.SliceStable(ordered, func(i, j int) bool { return folderKey(ordered[i]) < folderKey(ordered[j]) })
	return ordered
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
func (f *FileListDomain) Deselect() { f.selected, f.none = "", true }

// Confirm remembers that the Developer agreed to open a large file.
func (f *FileListDomain) Confirm(filePath string) { f.confirmed[filePath] = true }

// Confirmed says whether a large file may be opened.
func (f *FileListDomain) Confirmed(filePath string) bool { return f.confirmed[filePath] }

// Has says whether the file is listed.
func (f *FileListDomain) Has(filePath string) bool { return f.find(filePath) >= 0 }

func (f *FileListDomain) find(filePath string) int {
	return slices.IndexFunc(f.ordered, func(file ChangedFileDto) bool { return file.Path == filePath })
}

// Lookup finds a listed file by path.
func (f *FileListDomain) Lookup(filePath string) (ChangedFileDto, bool) {
	index := f.find(filePath)
	if index < 0 {
		return ChangedFileDto{}, false
	}
	return f.ordered[index], true
}

// Files are the listed files in the order they are shown.
func (f *FileListDomain) Files() []ChangedFileDto { return f.ordered }

// Selected is the selected file.
func (f *FileListDomain) Selected() (ChangedFileDto, bool) {
	index := f.find(f.selected)
	if index < 0 {
		return ChangedFileDto{}, false
	}
	return f.ordered[index], true
}

// SelectedIndex is the selected file's place among the files, 0 when none.
func (f *FileListDomain) SelectedIndex() int { return max(f.find(f.selected), 0) }

// Select selects a listed file.
func (f *FileListDomain) Select(filePath string) bool {
	if !f.Has(filePath) {
		return false
	}
	f.selected, f.none = filePath, false
	return true
}

// Next selects the next file; false after the last one.
func (f *FileListDomain) Next() bool { return f.step(1) }

// Prev selects the previous file; false before the first one.
func (f *FileListDomain) Prev() bool { return f.step(-1) }

func (f *FileListDomain) step(delta int) bool {
	target := f.find(f.selected) + delta
	if f.find(f.selected) < 0 {
		target = 0
		if delta < 0 {
			target = len(f.ordered) - 1
		}
	}
	if len(f.ordered) == 0 || target < 0 || target >= len(f.ordered) {
		return false
	}
	f.selected, f.none = f.ordered[target].Path, false
	return true
}

// Title is "Files · 1/7 viewed · 312 lines left".
func (f *FileListDomain) Title() string {
	return fmt.Sprintf("Files · %d/%d viewed · %d lines left", f.list.ViewedCount, f.list.FileCount, f.list.LinesLeft)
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

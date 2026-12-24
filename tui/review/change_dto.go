package review

import (
	"fmt"
	"path"
	"slices"
	"strings"
)

// ChangeRangeVo says which Changes of a Worktree are read.
type ChangeRangeVo int

// The ranges: the zero value is All.
const (
	ChangeRangeAll ChangeRangeVo = iota
	ChangeRangeCommitted
	ChangeRangeUncommitted
)

// ChangeKindVo is how a file changed.
type ChangeKindVo int

// The kinds of change a file can have.
const (
	ChangeKindModified ChangeKindVo = iota
	ChangeKindAdded
	ChangeKindDeleted
	ChangeKindRenamed
)

// LineKindVo is what a diff line is.
type LineKindVo int

// The kinds of diff line.
const (
	LineUnchanged LineKindVo = iota
	LineRemoved
	LineAdded
)

// ChangeQueryDto says which Worktree's Changes to read.
type ChangeQueryDto struct {
	ProjectID        string
	WorktreeID       string
	Range            ChangeRangeVo
	IgnoreWhitespace bool
}

// FileChangeQueryDto says which file of a Worktree's Changes to read.
type FileChangeQueryDto struct {
	ChangeQueryDto
	Path         string
	IncludeLarge bool
}

// ViewedQueryDto says which file to tick off or untick.
type ViewedQueryDto struct {
	ProjectID  string
	WorktreeID string
	Path       string
}

// ChangedFileDto is one file in the list of Changes.
type ChangedFileDto struct {
	Path               string
	OldPath            string
	Kind               ChangeKindVo
	Binary             bool
	OldSize            *int64
	NewSize            *int64
	AddedLines         int
	RemovedLines       int
	WhitespaceOnly     bool
	Large              bool
	Viewed             bool
	ChangedSinceViewed bool
	// ViewedByAgent is the agent that marked the file viewed; the Developer has not.
	ViewedByAgent string
}

// ChangeListDto is a Worktree's list of Changes with its totals.
type ChangeListDto struct {
	Files        []ChangedFileDto
	FileCount    int
	AddedLines   int
	RemovedLines int
	ViewedCount  int
	LinesLeft    int
}

// FilesByFolder are the files of the top folder first, then each folder in byte order; files keep the Daemon's order.
func (l ChangeListDto) FilesByFolder() []ChangedFileDto {
	folderOf := func(file ChangedFileDto) string {
		if folder := path.Dir(file.Path); folder != "." {
			return folder
		}
		return "" // the top folder sorts before any other
	}
	ordered := slices.Clone(l.Files)
	slices.SortStableFunc(ordered, func(left, right ChangedFileDto) int { return strings.Compare(folderOf(left), folderOf(right)) })
	return ordered
}

// Summary is "3 files", "1 file" or "no changes".
func (l ChangeListDto) Summary() string {
	switch l.FileCount {
	case 0:
		return "no changes"
	case 1:
		return "1 file"
	}
	return fmt.Sprintf("%d files", l.FileCount)
}

// WordRangeDto is a byte range of a line's text, end exclusive.
type WordRangeDto struct {
	Start int
	End   int
}

// Covers is true for a byte inside the range.
func (w WordRangeDto) Covers(position int) bool { return position >= w.Start && position < w.End }

// DiffLineDto is one line of a file's Changes.
type DiffLineDto struct {
	Kind           LineKindVo
	OldNumber      int
	NewNumber      int
	Text           string
	ChangedWords   []WordRangeDto
	NoFinalNewline bool
}

// ChangedSectionDto is one run of changed lines with its context.
type ChangedSectionDto struct {
	OldStart int
	OldCount int
	NewStart int
	NewCount int
	Lines    []DiffLineDto
}

// LineRunVo is a stretch of neighbouring lines that are all unchanged, or all changed: then the removed and the added
// ones, each in their order.
type LineRunVo struct {
	Unchanged []DiffLineDto
	Removed   []DiffLineDto
	Added     []DiffLineDto
}

// IsChange is true for a run of changed lines.
func (r LineRunVo) IsChange() bool { return len(r.Removed)+len(r.Added) > 0 }

// Runs are the section's lines as the longest possible runs, in order.
func (s ChangedSectionDto) Runs() []LineRunVo {
	var runs []LineRunVo
	for _, line := range s.Lines {
		if len(runs) == 0 || runs[len(runs)-1].IsChange() != (line.Kind != LineUnchanged) {
			runs = append(runs, LineRunVo{})
		}
		run := &runs[len(runs)-1]
		switch line.Kind {
		case LineUnchanged:
			run.Unchanged = append(run.Unchanged, line)
		case LineRemoved:
			run.Removed = append(run.Removed, line)
		default:
			run.Added = append(run.Added, line)
		}
	}
	return runs
}

// NewNumbers are the first and the last new number among the section's lines, 0 when none has one.
func (s ChangedSectionDto) NewNumbers() (first, last int) {
	for _, line := range s.Lines {
		if line.NewNumber > 0 {
			last = line.NewNumber
			if first == 0 {
				first = last
			}
		}
	}
	return first, last
}

// FileChangeDto is one file's Changed Sections.
type FileChangeDto struct {
	File          ChangedFileDto
	Sections      []ChangedSectionDto
	LinesWithheld bool
}

// HasLines is true when there are lines to show: not for a binary file, a file held back for its size, or one whose
// content did not change.
func (c FileChangeDto) HasLines() bool {
	return !c.File.Binary && !c.LinesWithheld && len(c.Sections) > 0
}

// VersionTexts rebuilds both full versions: the new one from the new version's lines, the old one from the unchanged
// lines of the new version plus the removed lines of the sections, each at its own number.
func (c FileChangeDto) VersionTexts(newVersion []DiffLineDto) (oldTexts, newTexts []string) {
	lines := slices.Clone(newVersion)
	for _, section := range c.Sections {
		lines = append(lines, section.Lines...)
	}
	oldCount := 0
	for _, line := range lines {
		oldCount = max(oldCount, line.OldNumber)
	}
	oldTexts, newTexts = make([]string, oldCount), make([]string, len(newVersion))
	for index, line := range newVersion {
		newTexts[index] = line.Text
	}
	for _, line := range lines {
		if line.OldNumber > 0 {
			oldTexts[line.OldNumber-1] = line.Text
		}
	}
	return oldTexts, newTexts
}

// DisplayPath is the file's path; a renamed one shows "old → new".
func (f ChangedFileDto) DisplayPath() string {
	if f.Kind == ChangeKindRenamed && f.OldPath != "" {
		return f.OldPath + " → " + f.Path
	}
	return f.Path
}

// Label is the base name of a file; a renamed one shows "old → new", with the old folder when it moved.
func (f ChangedFileDto) Label() string {
	if f.Kind != ChangeKindRenamed || f.OldPath == "" {
		return path.Base(f.Path)
	}
	if path.Dir(f.OldPath) == path.Dir(f.Path) {
		return path.Base(f.OldPath) + " → " + path.Base(f.Path)
	}
	return f.OldPath + " → " + path.Base(f.Path)
}

// StatusLetter is M, A, D or R; a binary file is B whatever happened to it.
func (f ChangedFileDto) StatusLetter() string {
	if f.Binary {
		return "B"
	}
	return map[ChangeKindVo]string{ChangeKindModified: "M", ChangeKindAdded: "A", ChangeKindDeleted: "D", ChangeKindRenamed: "R"}[f.Kind]
}

// BinaryText says how a binary file changed, with its sizes as "12.4 KB" (bytes below 1 KB, MB from 1024 KB).
func (f ChangedFileDto) BinaryText() string {
	sizeText := func(size int64) string {
		switch {
		case size < 1024:
			return fmt.Sprintf("%d B", size)
		case size < 1024*1024:
			return fmt.Sprintf("%.1f KB", float64(size)/1024)
		}
		return fmt.Sprintf("%.1f MB", float64(size)/(1024*1024))
	}
	switch {
	case f.OldSize == nil && f.NewSize != nil:
		return fmt.Sprintf("binary file added (%s), no line view", sizeText(*f.NewSize))
	case f.NewSize == nil && f.OldSize != nil:
		return fmt.Sprintf("binary file deleted (%s), no line view", sizeText(*f.OldSize))
	case f.OldSize == nil:
		return "binary file changed, no line view"
	}
	return fmt.Sprintf("binary file changed (%s → %s), no line view", sizeText(*f.OldSize), sizeText(*f.NewSize))
}

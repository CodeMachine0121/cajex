package change

import "github.com/CodeMachine0121/cajex/internal/worktree"

// ChangeQueryDto names the Worktree and the view of its Changes a caller wants.
type ChangeQueryDto struct {
	Project    string
	WorktreeID string
	// CallerAgentID is the agent asking, empty for the Developer; an agent may leave Project empty.
	CallerAgentID    string
	Range            ChangeRange
	IgnoreWhitespace bool
}

// ToGit is what the proxy needs to read the Changes of the Worktree found for this query.
func (q ChangeQueryDto) ToGit(found worktree.WorktreeDto) GitChangeQueryDto {
	return GitChangeQueryDto{CheckoutPath: found.CheckoutPath, BaseBranch: found.BaseBranch, Range: q.Range, IgnoreWhitespace: q.IgnoreWhitespace}
}

// FileChangeQueryDto asks for one file's Changed Sections; IncludeLarge also asks for a large file's lines.
type FileChangeQueryDto struct {
	ChangeQueryDto
	Path         string
	IncludeLarge bool
}

// UnchangedLinesQueryDto asks for the new version's lines FromLine to ToLine (inclusive) of one file.
type UnchangedLinesQueryDto struct {
	ChangeQueryDto
	Path     string
	FromLine int
	ToLine   int
}

// ViewedMarkQueryDto names the file whose Viewed Mark is set or withdrawn.
type ViewedMarkQueryDto struct {
	Project    string
	WorktreeID string
	Path       string
	// CallerAgentID is the agent asking, empty for the Developer; an agent may leave Project empty.
	CallerAgentID string
}

// GitChangeQueryDto is what the proxy needs to read a Worktree folder's Changes.
type GitChangeQueryDto struct {
	CheckoutPath     string
	BaseBranch       string
	Range            ChangeRange
	IgnoreWhitespace bool
}

// GitFileQueryDto is GitChangeQueryDto narrowed to one listed path; WithNewContent also asks for the new version's bytes.
type GitFileQueryDto struct {
	GitChangeQueryDto
	Path           string
	WithNewContent bool
}

// ChangedFileDto is one changed file as git reports it. OldSize and NewSize are set for binary files only.
type ChangedFileDto struct {
	Kind                           ChangeKind
	Path                           string
	OldPath                        string
	Binary                         bool
	OldSize                        *int64
	NewSize                        *int64
	AddedLines                     int
	RemovedLines                   int
	AddedLinesIgnoringWhitespace   int
	RemovedLinesIgnoringWhitespace int
}

// DiffHunkLineDto is one raw line of a git hunk, without its line break.
type DiffHunkLineDto struct {
	Kind           LineKind
	Text           string
	NoFinalNewline bool
}

// DiffHunkDto is one git hunk with its header numbers and raw lines.
type DiffHunkDto struct {
	OldStart int
	OldCount int
	NewStart int
	NewCount int
	Lines    []DiffHunkLineDto
}

// NumberedLines is the hunk's lines with their numbers: unchanged ones on both sides, removed ones on the old side,
// added ones on the new side.
func (h DiffHunkDto) NumberedLines() []DiffLineDto {
	oldNumber, newNumber := h.OldStart, h.NewStart
	lines := make([]DiffLineDto, 0, len(h.Lines))
	for _, raw := range h.Lines {
		line := DiffLineDto{Kind: raw.Kind, Text: raw.Text, NoFinalNewline: raw.NoFinalNewline}
		if raw.Kind != LineKindAdded {
			line.OldNumber = oldNumber
			oldNumber++
		}
		if raw.Kind != LineKindRemoved {
			line.NewNumber = newNumber
			newNumber++
		}
		lines = append(lines, line)
	}
	return lines
}

// EndsBefore tells whether the hunk's last line of the new version comes before the line number; a hunk that only
// removes lines ends at the line it follows.
func (h DiffHunkDto) EndsBefore(newNumber int) bool {
	return h.NewStart+max(h.NewCount-1, 0) < newNumber
}

// Growth is how many lines the hunk makes the new version longer than the old one.
func (h DiffHunkDto) Growth() int {
	return h.NewCount - h.OldCount
}

// FileDiffDto is one listed file with its hunks and, when asked, the new version's content.
type FileDiffDto struct {
	File       ChangedFileDto
	Hunks      []DiffHunkDto
	NewContent []byte
}

// ChangedFileViewDto is a listed file as callers see it, in the requested whitespace mode.
type ChangedFileViewDto struct {
	Kind               ChangeKind
	Path               string
	OldPath            string
	Binary             bool
	OldSize            *int64
	NewSize            *int64
	AddedLines         int
	RemovedLines       int
	WhitespaceOnly     bool
	Large              bool
	Viewed             bool
	ChangedSinceViewed bool
	// ViewedByAgent is the name of the agent whose mark holds; empty for none and for the Developer's.
	ViewedByAgent string
}

// ChangeListDto is the answer to "what did this Worktree change", with its totals.
type ChangeListDto struct {
	Files        []ChangedFileViewDto
	FileCount    int
	AddedLines   int
	RemovedLines int
	ViewedCount  int
	LinesLeft    int
}

// WordRangeDto is a stretch of a line's text, in UTF-8 byte offsets, end exclusive.
type WordRangeDto struct {
	Start int
	End   int
}

// DiffLineDto is one numbered line of a Changed Section. A number of 0 means the line has none on that side.
type DiffLineDto struct {
	Kind           LineKind
	OldNumber      int
	NewNumber      int
	Text           string
	ChangedWords   []WordRangeDto
	NoFinalNewline bool
}

// ChangedSectionDto is a run of changes with its unchanged lines around it.
type ChangedSectionDto struct {
	OldStart int
	OldCount int
	NewStart int
	NewCount int
	Lines    []DiffLineDto
}

// FileChangeDto is one file with its Changed Sections; LinesWithheld is set when a large file's lines were not asked for.
type FileChangeDto struct {
	File          ChangedFileViewDto
	Sections      []ChangedSectionDto
	LinesWithheld bool
}

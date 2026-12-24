package review

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/CodeMachine0121/cajex/tui/canvas"
)

const noteDeletedWhileReading = "deleted while you were reading · ] next file"

// fileStateVo says what the changes pane shows of the open file.
type fileStateVo int

const (
	fileStateNone fileStateVo = iota
	fileStateLoading
	fileStateLines
	fileStateWithheld
	fileStateBinary
	fileStateRenamed
	fileStateWhitespaceHidden
	fileStateError
)

// fileJumpVo says where the cursor goes when the file that is being opened arrives.
type fileJumpVo int

const (
	jumpNone fileJumpVo = iota
	jumpFirstChange
	jumpLastChange
)

// OpenFileDomain is the file being read: what the Daemon said about it, its document, and what the Developer asked for
// while it was on its way.
type OpenFileDomain struct {
	files *FileListDomain
	path  string
	// file is what the last answer said about the file; the list knows it better while it has it.
	file       ChangedFileDto
	openedKind ChangeKindVo
	state      fileStateVo
	// failure is why the file, or the first list, could not be read.
	failure string
	// hasLeft is true once the file is no longer among the Changes.
	hasLeft bool
	// jump and steps are where the cursor goes when the file arrives, and how many changes further.
	jump   fileJumpVo
	steps  int
	answer *FileAnswerVo
	// document is nil while there are no lines to show.
	document *FileDocumentDomain
}

// NewOpenFileDomain starts with no file; files is the list the file is opened from.
func NewOpenFileDomain(files *FileListDomain) *OpenFileDomain { return &OpenFileDomain{files: files} }

// Path is the open file's path, empty for none.
func (f *OpenFileDomain) Path() string { return f.path }

// Document is the open file's lines; nil while there are none to show.
func (f *OpenFileDomain) Document() *FileDocumentDomain { return f.document }

// Open starts reading a file, whose lines are on their way.
func (f *OpenFileDomain) Open(path string, jump fileJumpVo) {
	f.path, f.document, f.answer = path, nil, nil
	f.state, f.hasLeft = fileStateLoading, false
	f.jump, f.steps = jump, 0
}

// Close leaves no file open: the list has none.
func (f *OpenFileDomain) Close() { f.path, f.document, f.state = "", nil, fileStateNone }

// Reset forgets the file: another Worktree is reviewed.
func (f *OpenFileDomain) Reset() {
	f.Close()
	f.hasLeft, f.answer = false, nil
}

// Known is what is on screen of the file, to compare the next answer with.
func (f *OpenFileDomain) Known() KnownFileVo {
	return KnownFileVo{HasDocument: f.document != nil, OpenedKind: f.openedKind, Answer: f.answer}
}

// IsLoading is true from Open until the file arrives.
func (f *OpenFileDomain) IsLoading() bool { return f.state == fileStateLoading }

// IsWithheld is true for a large file the Developer has not agreed to open.
func (f *OpenFileDomain) IsWithheld() bool { return f.state == fileStateWithheld }

// ReadAnyway waits for the lines of a withheld file.
func (f *OpenFileDomain) ReadAnyway() { f.state = fileStateLoading }

// HasLeft is true once the file is no longer among the Changes; its lines stay on screen.
func (f *OpenFileDomain) HasLeft() bool { return f.hasLeft }

// Leave says the file is no longer among the Changes: its lines are dimmed under a note.
func (f *OpenFileDomain) Leave() {
	f.hasLeft, f.answer = true, nil // the dimmed document is no longer what the answers are compared with
	if f.document != nil {
		f.document.Dim()
		f.document.AddNote(noteDeletedWhileReading)
	}
}

// Return says the file is among the Changes.
func (f *OpenFileDomain) Return() { f.hasLeft = false }

// RememberStep keeps a step to the next (1) or previous (-1) change until the file arrives.
func (f *OpenFileDomain) RememberStep(step int) {
	switch {
	case step > 0 && f.jump == jumpNone:
		f.jump = jumpFirstChange
	case step > 0 && f.jump == jumpFirstChange:
		f.steps++
	case step < 0 && f.jump == jumpNone:
		f.jump = jumpLastChange
	}
}

// TakeJump is where the cursor goes in the file that arrived, and how many changes further; it is handed out once.
func (f *OpenFileDomain) TakeJump() (fileJumpVo, int) {
	jump, steps := f.jump, f.steps
	f.jump, f.steps = jumpNone, 0
	return jump, steps
}

// Keeps is true for an answer that must not replace the document on screen: the list already said the file left the
// Changes, or reading it again failed (it may just have left).
func (f *OpenFileDomain) Keeps(err error) bool { return f.document != nil && (f.hasLeft || err != nil) }

// Fail shows why the file could not be read.
func (f *OpenFileDomain) Fail(err error) { f.state, f.failure = fileStateError, err.Error() }

// Refresh takes over what an answer says about the file besides its lines, which are the ones on screen.
func (f *OpenFileDomain) Refresh(file ChangedFileDto) { f.file = file }

// Show shows an answer: its lines, with the folds open that were open before, or why there are none.
func (f *OpenFileDomain) Show(answer FileAnswerVo, document *FileDocumentDomain) {
	previous, hasSections := f.document, len(answer.Change.Sections) > 0
	f.file, f.document, f.answer = answer.Change.File, nil, nil
	if previous == nil {
		f.openedKind = f.file.Kind
	}
	switch {
	case f.file.Binary:
		f.state = fileStateBinary
	case answer.Change.LinesWithheld:
		f.state = fileStateWithheld
	case hasSections:
		f.state, f.document, f.answer = fileStateLines, document, &answer
		if previous != nil {
			f.document.RestoreFolds(previous.ExpandedFolds())
		}
	case f.file.WhitespaceOnly && answer.IgnoreWhitespace:
		f.state = fileStateWhitespaceHidden
	case f.file.Kind == ChangeKindRenamed:
		f.state = fileStateRenamed
	default:
		f.state = fileStateNone
	}
}

// View is the file bar: the file's name and counts on the left, its language and Viewed Mark on the right.
func (f *OpenFileDomain) View(width int) string {
	file := f.file
	if listed, found := f.files.Lookup(f.path); found {
		file = listed
	}
	space := canvas.OnBar(canvas.StyleText, " ")
	left := space + paintStatus(file.StatusLetter(), canvas.ColourBar) + space + paintBold(sanitizer.SanitizeLine(file.DisplayPath()), canvas.ColourText, canvas.ColourBar)
	language := plainLanguage
	if !file.Binary {
		left += space + paintCounts(file.AddedLines, file.RemovedLines, canvas.ColourEmerald, canvas.ColourRose, canvas.ColourBar)
		language = SyntaxColourer{}.Language(file.Path)
	}
	viewed := paint("□ viewed (v)", canvas.ColourTextSecondary, canvas.ColourBar)
	if file.Viewed {
		viewed = paint("✓", canvas.ColourEmerald, canvas.ColourBar) + paint(" viewed (v)", canvas.ColourTextSecondary, canvas.ColourBar)
	}
	if file.ViewedByAgent != "" {
		viewed = paint(noteViewedBy+sanitizer.SanitizeLine(file.ViewedByAgent)+" · ", canvas.ColourTextMuted, canvas.ColourBar) + viewed
	}
	right := paint(language+" · ", canvas.ColourTextSecondary, canvas.ColourBar) + viewed + space
	gap := max(width-ansi.StringWidth(left)-ansi.StringWidth(right), 1)
	return padOn(left+canvas.OnBar(canvas.StyleText, strings.Repeat(" ", gap))+right, width, canvas.ColourBar)
}

// Notice is what the pane says while there are no lines to show.
func (f *OpenFileDomain) Notice() []string {
	switch f.state {
	case fileStateLoading:
		return []string{paint("loading…", canvas.ColourTextMuted, nil)}
	case fileStateError:
		return []string{paint(sanitizer.SanitizeLine(f.failure), canvas.ColourRose, nil)}
	case fileStateWithheld:
		return []string{
			paintBold(fmt.Sprintf("This file changed %d lines.", f.file.AddedLines+f.file.RemovedLines), canvas.ColourText, nil),
			paint("Opening it may take a moment.", canvas.ColourTextSecondary, nil),
			"",
			paintBold(" enter  open anyway ", canvas.ColourOnAmber, canvas.ColourAmber) + "   " + paint(" ]  next file ", canvas.ColourTextSecondary, canvas.ColourBar),
		}
	case fileStateBinary:
		return []string{paint(f.file.BinaryText(), canvas.ColourTextSecondary, nil)}
	case fileStateRenamed:
		return []string{paint("renamed, content unchanged", canvas.ColourTextSecondary, nil)}
	case fileStateWhitespaceHidden:
		return []string{paint("only whitespace changed · press i to show it", canvas.ColourTextSecondary, nil)}
	}
	return []string{paint("No changes", canvas.ColourTextMuted, nil)}
}

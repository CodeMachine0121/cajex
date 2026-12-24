package review

import (
	"context"
	"reflect"

	tea "charm.land/bubbletea/v2"

	"github.com/CodeMachine0121/cajex/tui/window"
)

// Messages the Review page sends itself with the Daemon's answers. Each carries the generation of the question, so an
// answer to a question that is no longer the latest is dropped.
type (
	reviewListMsg struct {
		generation int
		list       ChangeListDto
		err        error
	}
	reviewFileMsg struct {
		generation int
		path       string
		answer     FileAnswerVo
		// document is built where the answer was read, off the update loop; nil when there are no lines to show.
		document *FileDocumentDomain
		// unchanged says the answer equals the one on screen, so nothing is swapped.
		unchanged bool
		err       error
	}
	reviewPickerMsg struct {
		generation int
		counts     map[string]ChangeListDto
	}
	reviewViewedMsg struct{ err error }
)

// FileAnswerVo is what the Daemon said about a file, and the whitespace setting it was asked with.
type FileAnswerVo struct {
	IgnoreWhitespace bool
	Change           FileChangeDto
	NewVersion       []DiffLineDto
}

// KnownFileVo is what the page already shows of the file it asks for.
type KnownFileVo struct {
	// HasDocument is false for a file that is opened now.
	HasDocument bool
	// OpenedKind is what had happened to the file when it was opened.
	OpenedKind ChangeKindVo
	// Answer is what the document on screen was built from; nil when no answer equals it.
	Answer *FileAnswerVo
}

// ChangeReaderDomain asks the Daemon about Changes, off the update loop. Of each kind of question only the latest
// answer counts.
type ChangeReaderDomain struct {
	changes IChangeProxy
	List    LoadDomain
	File    LoadDomain
	Counts  LoadDomain
}

// NewChangeReaderDomain reads from the Daemon's Changes.
func NewChangeReaderDomain(changes IChangeProxy) *ChangeReaderDomain {
	return &ChangeReaderDomain{changes: changes}
}

// ReadList reads the list of changed files.
func (r *ChangeReaderDomain) ReadList(query ChangeQueryDto) tea.Cmd {
	generation, changes := r.List.Begin(), r.changes
	return func() tea.Msg {
		list, err := changes.ListChanges(context.Background(), query)
		return reviewListMsg{generation: generation, list: list, err: err}
	}
}

// ReadFile reads one file's Changes and, when there are lines to show, its new version, and builds the document
// (syntax colours included) there. An answer equal to the one on screen brings no document.
func (r *ChangeReaderDomain) ReadFile(query FileChangeQueryDto, known KnownFileVo) tea.Cmd {
	generation, changes := r.File.Begin(), r.changes
	return func() tea.Msg {
		msg := reviewFileMsg{generation: generation, path: query.Path, answer: FileAnswerVo{IgnoreWhitespace: query.IgnoreWhitespace}}
		change, err := changes.GetFileChange(context.Background(), query)
		if err != nil {
			msg.err = err
			return msg
		}
		msg.answer.Change = change
		if change.HasLines() && change.File.Kind != ChangeKindDeleted {
			if msg.answer.NewVersion, msg.err = changes.GetNewVersion(context.Background(), query); msg.err != nil {
				return msg
			}
		}
		switch {
		case !change.HasLines():
		case known.HasDocument && known.Answer != nil && reflect.DeepEqual(*known.Answer, msg.answer):
			msg.unchanged = true
		default:
			msg.document = NewFileDocumentDomain(change, msg.answer.NewVersion, SyntaxColourer{})
			if change.File.WhitespaceOnly && !query.IgnoreWhitespace {
				msg.document.WithWhitespaceNote()
			}
			if known.HasDocument && change.File.Kind == ChangeKindDeleted && known.OpenedKind != ChangeKindDeleted {
				msg.document.WithNote(noteDeletedWhileReading)
			}
		}
		return msg
	}
}

// ReadCounts reads what each Worktree changed; one that cannot be read is left out.
func (r *ChangeReaderDomain) ReadCounts(projectID string, worktrees []window.WorktreeDto) tea.Cmd {
	generation, changes := r.Counts.Begin(), r.changes
	return func() tea.Msg {
		counts := make(map[string]ChangeListDto, len(worktrees))
		for _, worktree := range worktrees {
			list, err := changes.ListChanges(context.Background(), ChangeQueryDto{ProjectID: projectID, WorktreeID: worktree.WorktreeID})
			if err == nil {
				counts[worktree.WorktreeID] = list
			}
		}
		return reviewPickerMsg{generation: generation, counts: counts}
	}
}

// ToggleViewed ticks the file off, or takes the tick back.
func (r *ChangeReaderDomain) ToggleViewed(file ChangedFileDto, query ViewedQueryDto) tea.Cmd {
	changes := r.changes
	return func() tea.Msg {
		if file.Viewed {
			return reviewViewedMsg{err: changes.UnmarkViewed(context.Background(), query)}
		}
		return reviewViewedMsg{err: changes.MarkViewed(context.Background(), query)}
	}
}

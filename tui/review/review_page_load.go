package review

import (
	"context"
	"reflect"
	"slices"

	tea "charm.land/bubbletea/v2"
)

// reload reads the list again and, when it can, the open file.
func (p *ReviewPage) reload() tea.Cmd {
	cmds := []tea.Cmd{p.loadList()}
	if p.files.Has(p.openPath) && p.fileState != fileStateLoading {
		cmds = append(cmds, p.loadFile(p.openPath))
	}
	return tea.Batch(cmds...)
}

func (p *ReviewPage) query() ChangeQueryDto {
	return ChangeQueryDto{ProjectID: p.projectID, WorktreeID: p.worktree.WorktreeID, Range: p.settings.Range(), IgnoreWhitespace: p.settings.IgnoreWhitespace()}
}

func (p *ReviewPage) loadList() tea.Cmd {
	p.listGeneration++
	p.loadingList = true
	generation, query, changes := p.listGeneration, p.query(), p.changes
	return func() tea.Msg {
		list, err := changes.ListChanges(context.Background(), query)
		return reviewListMsg{generation: generation, list: list, err: err}
	}
}

// listLoaded applies a list: the first one opens the first file, a file that is no longer listed stays on screen with
// a note.
func (p *ReviewPage) listLoaded(msg reviewListMsg) tea.Cmd {
	if msg.generation != p.listGeneration {
		return nil
	}
	p.loadingList = false
	if msg.err != nil {
		if p.openPath == "" {
			p.fileState, p.fileMessage = fileStateError, msg.err.Error()
		}
		return nil
	}
	before := p.files.Paths()
	p.files.Apply(msg.list)
	settingsChanged := p.settingsChanged
	p.settingsChanged = false
	switch {
	case p.openPath != "" && p.files.Has(p.openPath):
		p.deletedNote = false
		p.files.Select(p.openPath)
		if settingsChanged {
			return p.loadFile(p.openPath)
		}
		return nil
	case p.openPath != "" && !settingsChanged:
		// The open file left the Changes: it stays on screen, dimmed, with a note.
		if !p.deletedNote {
			// ] and [ go to the files that were next to it, and the list highlights nothing: the open file is not in it.
			p.vanishedOrder, p.lastAnswer = before, nil // the dimmed document is no longer what the answers are compared with
			p.files.Deselect()
			if p.document != nil {
				p.document.Dim()
				p.document.WithNote(noteDeletedWhileReading)
				p.search.Refresh(p.rows())
			}
		}
		p.deletedNote = true
		return nil
	}
	return p.openSelected(jumpNone)
}

// openSelected opens the selected file from its start.
func (p *ReviewPage) openSelected(jump reviewJumpVo) tea.Cmd {
	file, selected := p.files.Selected()
	if !selected {
		p.openPath, p.document = "", nil
		p.fileState = fileStateNone
		p.fileGeneration++
		p.loadingFile = false
		return nil
	}
	p.openPath, p.document, p.deletedNote, p.pendingJump, p.pendingNext = file.Path, nil, false, jump, 0
	p.vanishedOrder = nil
	p.fileState = fileStateLoading
	p.lastAnswer = nil
	p.cursor.Reset()
	return p.loadFile(file.Path)
}

// loadFile reads one file's Changes and, when there are lines to show, its new version, and builds the document
// (syntax colours included) there, off the update loop. An answer equal to the one on screen swaps nothing; one that
// replaces a document of the same file keeps the reader's place and the folds that are open.
func (p *ReviewPage) loadFile(filePath string) tea.Cmd {
	p.fileGeneration++
	p.loadingFile = true
	generation, changes, colourer := p.fileGeneration, p.changes, p.colourer
	query := FileChangeQueryDto{ChangeQueryDto: p.query(), Path: filePath, IncludeLarge: p.files.Confirmed(filePath)}
	ignoreWhitespace, openedKind, onScreen := p.settings.IgnoreWhitespace(), p.openedKind, p.lastAnswer
	if p.document == nil {
		onScreen, openedKind = nil, ChangeKindModified
	}
	fresh := p.document == nil
	return func() tea.Msg {
		change, err := changes.GetFileChange(context.Background(), query)
		if err != nil {
			return reviewFileMsg{generation: generation, path: filePath, err: err}
		}
		hasLines := !change.File.Binary && !change.LinesWithheld && len(change.Sections) > 0
		var newVersion []DiffLineDto
		if hasLines && change.File.Kind != ChangeKindDeleted {
			if newVersion, err = changes.GetNewVersion(context.Background(), query); err != nil {
				return reviewFileMsg{generation: generation, path: filePath, err: err}
			}
		}
		answer := reviewFileMsg{generation: generation, path: filePath, change: change, newVersion: newVersion}
		if !hasLines {
			return answer
		}
		if onScreen != nil && onScreen.ignoreWhitespace == ignoreWhitespace && reflect.DeepEqual(onScreen.change, change) && reflect.DeepEqual(onScreen.newVersion, newVersion) {
			answer.unchanged = true
			return answer
		}
		answer.document = NewFileDocumentDomain(change, newVersion, colourer)
		if change.File.WhitespaceOnly && !ignoreWhitespace {
			answer.document.WithWhitespaceNote()
		}
		if fresh {
			openedKind = change.File.Kind
		}
		if change.File.Kind == ChangeKindDeleted && openedKind != ChangeKindDeleted {
			answer.document.WithNote(noteDeletedWhileReading)
		}
		return answer
	}
}

// fileLoaded shows a file: its lines as a document, or the screen that explains why there are none.
func (p *ReviewPage) fileLoaded(msg reviewFileMsg) {
	if msg.generation != p.fileGeneration || msg.path != p.openPath {
		return
	}
	p.loadingFile = false
	if p.deletedNote && p.document != nil {
		// The list already said the file left the Changes; an answer to a question asked before that must not undo it.
		return
	}
	if msg.err != nil && p.document != nil {
		// A reload that fails (the file just left the Changes) leaves the reader's document where it is.
		return
	}
	if msg.err != nil {
		p.fileState, p.fileMessage = fileStateError, msg.err.Error()
		return
	}
	if msg.unchanged && p.document != nil {
		p.openFile = msg.change.File
		return
	}
	previous, jump, steps := p.document, p.pendingJump, p.pendingNext
	anchor, _ := p.anchor() // the reader's line now, not when the question was asked
	p.pendingJump, p.pendingNext = jumpNone, 0
	p.openFile = msg.change.File
	if previous == nil {
		p.openedKind = msg.change.File.Kind
	}
	file := msg.change.File
	p.lastAnswer = nil
	p.mouse.Reset()
	switch {
	case file.Binary:
		p.fileState, p.document = fileStateBinary, nil
	case msg.change.LinesWithheld:
		p.fileState, p.document = fileStateWithheld, nil
	case len(msg.change.Sections) == 0 && file.WhitespaceOnly && p.settings.IgnoreWhitespace():
		p.fileState, p.document = fileStateWhitespaceHidden, nil
	case len(msg.change.Sections) == 0 && file.Kind == ChangeKindRenamed:
		p.fileState, p.document = fileStateRenamed, nil
	case len(msg.change.Sections) == 0:
		p.fileState, p.document = fileStateNone, nil
	default:
		p.fileState, p.document = fileStateLines, msg.document
		p.lastAnswer = &fileAnswerVo{ignoreWhitespace: p.settings.IgnoreWhitespace(), change: msg.change, newVersion: msg.newVersion}
		if previous != nil {
			p.document.Restore(previous.Expanded())
		}
		p.place(previous, anchor, jump, steps)
	}
	p.search.Refresh(p.rows())
}

// place puts the Current Line: back on the reader's line after a reload, on the asked change after n / N, else on the
// first line of the file.
func (p *ReviewPage) place(previous *FileDocumentDomain, anchor LineAnchorVo, jump reviewJumpVo, steps int) {
	rows := p.rows()
	switch {
	case previous != nil:
		p.cursor.Restore(rows, anchor, p.viewHeight())
	case jump == jumpLastChange:
		p.cursor.LastChange(rows, p.viewHeight())
	case jump == jumpFirstChange:
		p.cursor.FirstChange(rows, p.viewHeight())
		for range steps {
			p.cursor.NextChange(rows, p.viewHeight())
		}
	default:
		p.cursor.Reset()
		p.cursor.Goto(rows, max(slices.IndexFunc(rows, func(row ReviewRowVo) bool { return row.Kind != RowNote }), 0), p.viewHeight()) // below the notes
	}
}

// openPicker shows the picker and reads what each Worktree changed.
func (p *ReviewPage) openPicker() tea.Cmd {
	p.pickerOpen = true
	p.pickerGeneration++
	p.searchTyping = false
	worktrees := p.workspace.Worktrees()
	p.picker.Apply(worktrees, nil)
	p.picker.Select(p.worktree.WorktreeID)
	generation, changes, projectID := p.pickerGeneration, p.changes, p.projectID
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

// neighbour is the file next to the open one (delta 1) or before it (delta -1). When the open file left the Changes it
// is the file that was next to it in the list as it was before.
func (p *ReviewPage) neighbour(delta int) (string, bool) {
	files := p.files.Files()
	if index := slices.IndexFunc(files, func(file ChangedFileDto) bool { return file.Path == p.openPath }); index >= 0 {
		target := index + delta
		if target < 0 || target >= len(files) {
			return "", false
		}
		return files[target].Path, true
	}
	index := slices.Index(p.vanishedOrder, p.openPath)
	for target := index + delta; index >= 0 && target >= 0 && target < len(p.vanishedOrder); target += delta {
		if p.files.Has(p.vanishedOrder[target]) {
			return p.vanishedOrder[target], true
		}
	}
	return "", false
}

// openNeighbour opens the file next to the open one; false when there is none.
func (p *ReviewPage) openNeighbour(delta int, jump reviewJumpVo) (tea.Cmd, bool) {
	neighbour, found := p.neighbour(delta)
	if !found {
		return nil, false
	}
	p.files.Select(neighbour)
	return p.openSelected(jump), true
}

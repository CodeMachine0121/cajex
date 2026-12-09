package tui

import (
	"context"
	"reflect"
	"slices"

	tea "charm.land/bubbletea/v2"
)

// The notes and screens of the Review page that several places need.
const (
	noteDeletedWhileReading = "deleted while you were reading · ] next file"
	pageTitleReview         = "Review"
)

// reviewFileStateVo says what the changes area shows besides a document.
type reviewFileStateVo int

const (
	fileStateNone reviewFileStateVo = iota
	fileStateLoading
	fileStateLines
	fileStateWithheld
	fileStateBinary
	fileStateRenamed
	fileStateWhitespaceHidden
	fileStateError
)

// reviewJumpVo says where the cursor goes when the file that is being opened arrives.
type reviewJumpVo int

const (
	jumpNone reviewJumpVo = iota
	jumpFirstChange
	jumpLastChange
)

// Messages the Review page sends itself with the answers of its loads. Each carries the generation of the load that
// asked, so an answer to a question that is no longer the latest is dropped.
type (
	reviewListMsg struct {
		generation int
		list       ChangeListDto
		err        error
	}
	reviewFileMsg struct {
		generation int
		path       string
		change     FileChangeDto
		newVersion []DiffLineDto
		// document is built where the answer was read, off the update loop; nil when there are no lines to show.
		document *FileDocumentDomain
		mouse    MouseSelectionDomain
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

// fileAnswerVo is what the document on screen was built from.
type fileAnswerVo struct {
	ignoreWhitespace bool
	change           FileChangeDto
	newVersion       []DiffLineDto
}

// ReviewPage reads one Worktree's Changes and shows them: the picker, the toolbar, the file list and the changes. It
// never changes a Worktree; the rules live in the domain structs it holds.
type ReviewPage struct {
	workspace *WorkspaceDomain
	changes   IChangeProxy
	colourer  SyntaxColourer

	settings *ReviewSettingsDomain
	files    *FileListDomain
	picker   *WorktreePickerDomain
	cursor   *ReviewCursorDomain
	search   *ReviewSearchDomain
	document *FileDocumentDomain
	mouse    MouseSelectionDomain

	projectID       string
	worktree        WorktreeDto
	chosen          bool
	wantedWorktree  string
	openPath        string
	openFile        ChangedFileDto
	openedKind      ChangeKindVo
	fileState       reviewFileStateVo
	fileMessage     string
	deletedNote     bool
	settingsChanged bool
	pendingJump     reviewJumpVo
	pendingNext     int
	lastAnswer      *fileAnswerVo
	vanishedOrder   []string

	searchOpen   bool
	searchTyping bool
	focusList    bool
	pickerOpen   bool
	pickerCounts map[string]ChangeListDto

	listGeneration   int
	fileGeneration   int
	pickerGeneration int
	loadingList      bool
	loadingFile      bool
	visible          bool
	width, height    int
}

// NewReviewPage builds the Review page over the workspace and the Daemon's Changes.
func NewReviewPage(changes IChangeProxy, workspace *WorkspaceDomain) *ReviewPage {
	return &ReviewPage{
		workspace: workspace, changes: changes, settings: NewReviewSettingsDomain(), files: NewFileListDomain(),
		picker: NewWorktreePickerDomain(), cursor: NewReviewCursorDomain(), search: NewReviewSearchDomain(),
		width: defaultWidth, height: defaultHeight - chromeHeight,
	}
}

func (p *ReviewPage) Title() string { return pageTitleReview }

// CapturesInput is true while the search line is being typed.
func (p *ReviewPage) CapturesInput() bool { return p.searchTyping }

func (p *ReviewPage) Typing() (string, bool) { return "", false }
func (p *ReviewPage) StopTyping() tea.Cmd    { return nil }

// RunAction refuses every palette entry: merge, stop and review stay on the Agents page.
func (p *ReviewPage) RunAction(string) (tea.Cmd, bool) { return nil, false }

// Show makes the page visible: on the target's Worktree, else on the chosen one, else with the picker.
func (p *ReviewPage) Show(target PageTargetVo) tea.Cmd {
	p.visible = true
	if target.WorktreeID != "" {
		worktree, known := p.workspace.WorktreeByID(target.WorktreeID)
		if !known {
			p.wantedWorktree = target.WorktreeID
			return nil
		}
		return p.choose(worktree)
	}
	if !p.chosen {
		return p.openPicker()
	}
	return p.reload()
}

// Hide makes the page stop being visible; what it shows stays.
func (p *ReviewPage) Hide() tea.Cmd {
	p.visible = false
	p.searchTyping = false
	p.mouse.Reset()
	return nil
}

func (p *ReviewPage) HandlePaste(text string) tea.Cmd {
	if p.searchTyping {
		p.typeSearch(p.search.Query() + text)
	}
	return nil
}

func (p *ReviewPage) Update(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		p.resize(msg.Width, msg.Height)
	case workspaceChangedMsg:
		return p.workspaceChanged()
	case reviewListMsg:
		return p.listLoaded(msg)
	case reviewFileMsg:
		p.fileLoaded(msg)
	case reviewPickerMsg:
		if p.pickerOpen && msg.generation == p.pickerGeneration {
			p.pickerCounts = msg.counts
			p.picker.Apply(p.workspace.Worktrees(), msg.counts)
		}
	case selectionScrollMsg:
		return p.mouse.AutoScroll()
	case reviewViewedMsg:
		if msg.err != nil {
			return tea.Batch(statusCmd(msg.err.Error(), levelError), p.loadList())
		}
		return p.loadList()
	}
	return nil
}

// resize keeps the reader's place while the view may switch between split and unified.
func (p *ReviewPage) resize(width, height int) {
	anchor, hadDocument := p.anchor()
	p.width, p.height = width, height
	if hadDocument {
		p.cursor.Restore(p.rows(), anchor, p.viewHeight())
		p.search.Refresh(p.rows())
	}
}

// anchor names the Current Line in the rows as they are now.
func (p *ReviewPage) anchor() (LineAnchorVo, bool) {
	if p.document == nil {
		return LineAnchorVo{}, false
	}
	return p.cursor.Anchor(p.rows()), true
}

// rows are the document's rows in the view the width allows.
func (p *ReviewPage) rows() []ReviewRowVo {
	if p.document == nil {
		return nil
	}
	return p.document.Rows(p.settings.IsSplit(p.width))
}

// viewHeight is how many document rows fit under the file bar.
func (p *ReviewPage) viewHeight() int {
	panes := p.height - 1
	if p.searchOpen {
		panes--
	}
	return max(panes-2-1, 1)
}

// workspaceChanged follows the workspace: another project clears the page, a vanished Worktree too, and while the page
// is visible the list and the open file are read again.
func (p *ReviewPage) workspaceChanged() tea.Cmd {
	project, _ := p.workspace.CurrentProject()
	if p.projectID != "" && project.ProjectID != p.projectID {
		p.clear()
		p.projectID = project.ProjectID
		if p.visible {
			return p.openPicker()
		}
		return nil
	}
	p.projectID = project.ProjectID
	if p.wantedWorktree != "" {
		if worktree, known := p.workspace.WorktreeByID(p.wantedWorktree); known {
			p.wantedWorktree = ""
			return p.choose(worktree)
		}
	}
	if p.chosen {
		if _, known := p.workspace.WorktreeByID(p.worktree.WorktreeID); !known {
			p.clear()
			if p.visible {
				return p.openPicker()
			}
			return nil
		}
	}
	if !p.visible {
		return nil
	}
	if worktrees, rows := p.workspace.Worktrees(), p.picker.Rows(); p.pickerOpen && (len(rows) != len(worktrees) || slices.ContainsFunc(worktrees, func(worktree WorktreeDto) bool {
		return !slices.ContainsFunc(rows, func(row PickerRowVo) bool { return row.WorktreeID == worktree.WorktreeID })
	})) {
		return p.openPicker()
	}
	if !p.chosen || p.loadingList {
		return nil
	}
	cmds := []tea.Cmd{p.loadList()}
	if p.files.Has(p.openPath) && !p.loadingFile && p.fileState != fileStateLoading {
		cmds = append(cmds, p.loadFile(p.openPath))
	}
	return tea.Batch(cmds...)
}

// clear forgets everything about the chosen Worktree.
func (p *ReviewPage) clear() {
	p.chosen, p.worktree, p.openPath, p.document = false, WorktreeDto{}, "", nil
	p.fileState, p.deletedNote, p.pickerOpen = fileStateNone, false, false
	p.searchOpen, p.searchTyping, p.focusList = false, false, false
	p.files.Reset()
	p.lastAnswer, p.vanishedOrder = nil, nil
	p.search.Clear()
	p.cursor.Reset()
	p.listGeneration++
	p.fileGeneration++
	p.loadingList, p.loadingFile = false, false
}

// choose starts reviewing a Worktree; choosing the one already reviewed only reads it again.
func (p *ReviewPage) choose(worktree WorktreeDto) tea.Cmd {
	p.pickerOpen = false
	if p.chosen && p.worktree.WorktreeID == worktree.WorktreeID {
		return p.reload()
	}
	p.clear()
	project, _ := p.workspace.CurrentProject()
	p.projectID = project.ProjectID
	p.worktree, p.chosen = worktree, true
	return p.loadList()
}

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

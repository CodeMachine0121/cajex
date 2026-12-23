package review

import (
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/CodeMachine0121/cajex/tui/page"
	"github.com/CodeMachine0121/cajex/tui/screen"
	"github.com/CodeMachine0121/cajex/tui/window"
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
	window   *window.WindowDomain
	changes  IChangeProxy
	colourer SyntaxColourer

	settings *ReviewSettingsDomain
	files    *FileListDomain
	picker   *WorktreePickerDomain
	cursor   *ReviewCursorDomain
	search   *ReviewSearchDomain
	document *FileDocumentDomain
	mouse    screen.MouseSelectionDomain

	projectID       string
	worktree        window.WorktreeDto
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

// NewReviewPage builds the Review page over the window and the Daemon's Changes.
func NewReviewPage(changes IChangeProxy, window *window.WindowDomain) *ReviewPage {
	return &ReviewPage{
		window: window, changes: changes, settings: NewReviewSettingsDomain(), files: NewFileListDomain(),
		picker: NewWorktreePickerDomain(), cursor: NewReviewCursorDomain(), search: NewReviewSearchDomain(),
		width: page.DefaultWidth, height: page.DefaultHeight,
	}
}

func (p *ReviewPage) Title() string { return pageTitleReview }

// CapturesInput is true while the search line is being typed.
func (p *ReviewPage) CapturesInput() bool { return p.searchTyping }

// PopUpOpen is true while the page asks which worktree to review.
func (p *ReviewPage) PopUpOpen() bool { return p.pickerOpen }

func (p *ReviewPage) Typing() (string, bool) { return "", false }
func (p *ReviewPage) StopTyping() tea.Cmd    { return nil }

// RunAction refuses every palette entry: merge, stop and review stay on the Agents page.
func (p *ReviewPage) RunAction(string) (tea.Cmd, bool) { return nil, false }

// Show makes the page visible: on the target's Worktree, else on the chosen one, else with the picker.
func (p *ReviewPage) Show(target page.TargetVo) tea.Cmd {
	p.visible = true
	if target.WorktreeID != "" {
		worktree, known := p.window.WorktreeByID(target.WorktreeID)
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
	case page.SnapshotChangedMsg:
		return p.snapshotChanged()
	case reviewListMsg:
		return p.listLoaded(msg)
	case reviewFileMsg:
		p.fileLoaded(msg)
	case reviewPickerMsg:
		if p.pickerOpen && msg.generation == p.pickerGeneration {
			p.pickerCounts = msg.counts
			p.picker.Apply(p.window.Worktrees(), msg.counts)
		}
	case screen.SelectionScrollMsg:
		return p.mouse.AutoScroll()
	case reviewViewedMsg:
		if msg.err != nil {
			return tea.Batch(page.StatusCmd(msg.err.Error(), page.LevelError), p.loadList())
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

// snapshotChanged follows the window: another project clears the page, a vanished Worktree too, and while the page
// is visible the list and the open file are read again.
func (p *ReviewPage) snapshotChanged() tea.Cmd {
	project, _ := p.window.CurrentProject()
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
		if worktree, known := p.window.WorktreeByID(p.wantedWorktree); known {
			p.wantedWorktree = ""
			return p.choose(worktree)
		}
	}
	if p.chosen {
		if _, known := p.window.WorktreeByID(p.worktree.WorktreeID); !known {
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
	if worktrees, rows := p.window.Worktrees(), p.picker.Rows(); p.pickerOpen && (len(rows) != len(worktrees) || slices.ContainsFunc(worktrees, func(worktree window.WorktreeDto) bool {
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
	p.chosen, p.worktree, p.openPath, p.document = false, window.WorktreeDto{}, "", nil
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
func (p *ReviewPage) choose(worktree window.WorktreeDto) tea.Cmd {
	p.pickerOpen = false
	if p.chosen && p.worktree.WorktreeID == worktree.WorktreeID {
		return p.reload()
	}
	p.clear()
	project, _ := p.window.CurrentProject()
	p.projectID = project.ProjectID
	p.worktree, p.chosen = worktree, true
	return p.loadList()
}

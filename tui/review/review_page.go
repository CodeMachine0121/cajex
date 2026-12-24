package review

import (
	tea "charm.land/bubbletea/v2"

	"github.com/CodeMachine0121/cajex/tui/page"
	"github.com/CodeMachine0121/cajex/tui/screen"
	"github.com/CodeMachine0121/cajex/tui/window"
)

// ReviewPage reads one Worktree's Changes and shows them: the picker, the toolbar, the file list and the changes. It
// never changes a Worktree; the rules live in the domain structs it holds.
type ReviewPage struct {
	window   *window.WindowDomain
	settings *ReviewSettingsDomain
	target   *ReviewTargetDomain
	picker   *WorktreePickerDomain
	files    *FileListDomain
	changes  *ChangesPaneDomain
	reader   *ChangeReaderDomain

	visible   bool
	focusList bool
	// settingsChanged is true while the list that is on its way was asked for with other settings than the open file.
	settingsChanged bool
}

// NewReviewPage builds the Review page over the window and the Daemon's Changes.
func NewReviewPage(changes IChangeProxy, window *window.WindowDomain) *ReviewPage {
	settings, picker, files := NewReviewSettingsDomain(), NewWorktreePickerDomain(), NewFileListDomain()
	return &ReviewPage{
		window: window, settings: settings, target: NewReviewTargetDomain(settings), picker: picker, files: files,
		changes: NewChangesPaneDomain(settings, picker, NewOpenFileDomain(files)), reader: NewChangeReaderDomain(changes),
	}
}

func (p *ReviewPage) Title() string { return "Review" }

// CapturesInput is true while the search line is being typed.
func (p *ReviewPage) CapturesInput() bool { return p.changes.Search().IsTyping() }

// PopUpOpen is true while the page asks which worktree to review.
func (p *ReviewPage) PopUpOpen() bool { return p.picker.IsOpen() }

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
			p.target.Want(target.WorktreeID)
			return nil
		}
		return p.choose(worktree)
	}
	if !p.target.IsChosen() {
		return p.openPicker()
	}
	return p.reload()
}

// Hide makes the page stop being visible; what it shows stays.
func (p *ReviewPage) Hide() tea.Cmd {
	p.visible = false
	p.changes.Search().StopTyping()
	p.changes.Selection().Reset()
	return nil
}

func (p *ReviewPage) HandlePaste(text string) tea.Cmd {
	if p.changes.Search().IsTyping() {
		p.changes.TypeIntoSearch(text)
	}
	return nil
}

func (p *ReviewPage) Update(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		p.changes.Resize(msg.Width, msg.Height)
	case page.SnapshotChangedMsg:
		project, _ := p.window.CurrentProject()
		switched := p.target.Follow(project.ProjectID)
		if !switched {
			if worktree, arrived := p.target.TakeWanted(p.window); arrived {
				return p.choose(worktree)
			}
		}
		isGone := switched || p.target.IsGoneFrom(p.window)
		if isGone {
			p.clear()
		}
		switch {
		case !p.visible:
			return nil
		case isGone || p.picker.IsOpen() && !p.picker.Lists(p.window.Worktrees()):
			return p.openPicker()
		case !p.target.IsChosen() || p.reader.List.IsRunning():
			return nil
		case p.reader.File.IsRunning():
			return p.reader.ReadList(p.target.Query())
		}
		return p.reload()
	case reviewListMsg:
		file := p.changes.File()
		if !p.reader.List.End(msg.generation) {
			return nil
		}
		if msg.err != nil {
			if file.Path() == "" {
				file.Fail(msg.err)
			}
			return nil
		}
		p.files.Apply(msg.list)
		settingsChanged, isListed := p.settingsChanged, p.files.Has(file.Path())
		p.settingsChanged = false
		switch {
		case isListed:
			file.Return()
			p.files.Select(file.Path())
			if settingsChanged {
				return p.readOpenFile()
			}
		case file.Path() == "" || settingsChanged:
			return p.openSelected(jumpNone)
		case !file.HasLeft():
			// The open file stays on screen, dimmed, with a note; ] and [ go to the files that were next to it.
			p.files.Leave()
			p.changes.Leave()
		}
	case reviewFileMsg:
		file := p.changes.File()
		if msg.path != file.Path() || !p.reader.File.End(msg.generation) || file.Keeps(msg.err) {
			return nil
		}
		switch {
		case msg.err != nil:
			p.changes.Fail(msg.err)
		case msg.unchanged && file.Document() != nil:
			file.Refresh(msg.answer.Change.File)
		default:
			p.changes.Show(msg.answer, msg.document)
		}
	case reviewPickerMsg:
		if p.picker.IsOpen() && p.reader.Counts.End(msg.generation) {
			p.picker.Apply(p.window.Worktrees(), msg.counts)
		}
	case reviewViewedMsg:
		readList := p.reader.ReadList(p.target.Query())
		if msg.err != nil {
			return tea.Batch(page.StatusCmd(msg.err.Error(), page.LevelError), readList)
		}
		return readList
	case screen.SelectionScrollMsg:
		return p.changes.Selection().AutoScroll()
	}
	return nil
}

// clear forgets everything about the chosen Worktree.
func (p *ReviewPage) clear() {
	p.target.Clear()
	p.picker.Close()
	p.files.Reset()
	p.changes.Reset()
	p.reader.List.Cancel()
	p.reader.File.Cancel()
	p.focusList = false
}

// choose starts reviewing a Worktree; choosing the one already reviewed only reads it again.
func (p *ReviewPage) choose(worktree window.WorktreeDto) tea.Cmd {
	p.picker.Close()
	if p.target.IsChosen() && p.target.WorktreeID() == worktree.WorktreeID {
		return p.reload()
	}
	p.clear()
	project, _ := p.window.CurrentProject()
	p.target.Follow(project.ProjectID)
	p.target.Choose(worktree)
	return p.reader.ReadList(p.target.Query())
}

// openPicker shows the picker and reads what each Worktree changed.
func (p *ReviewPage) openPicker() tea.Cmd {
	worktrees := p.window.Worktrees()
	p.changes.Search().StopTyping()
	p.picker.Open(worktrees, p.target.WorktreeID())
	return p.reader.ReadCounts(p.target.ProjectID(), worktrees)
}

// reload reads the list again and, unless it is on its way for the first time, the open file.
func (p *ReviewPage) reload() tea.Cmd {
	readList := p.reader.ReadList(p.target.Query())
	if file := p.changes.File(); file.IsLoading() || !p.files.Has(file.Path()) {
		return readList
	}
	return tea.Batch(readList, p.readOpenFile())
}

// readOpenFile reads the open file.
func (p *ReviewPage) readOpenFile() tea.Cmd {
	path := p.changes.File().Path()
	return p.reader.ReadFile(p.target.FileQuery(path, p.files.Confirmed(path)), p.changes.File().Known())
}

// rereadWithSettings reads the list, then the open file, again after the Range or the whitespace setting changed.
func (p *ReviewPage) rereadWithSettings() tea.Cmd {
	p.settingsChanged = true
	return p.reader.ReadList(p.target.Query())
}

// openSelected opens the selected file from its start.
func (p *ReviewPage) openSelected(jump fileJumpVo) tea.Cmd {
	file, selected := p.files.Selected()
	if !selected {
		p.changes.File().Close()
		p.reader.File.Cancel()
		return nil
	}
	p.changes.Open(file.Path, jump)
	return p.readOpenFile()
}

// openNeighbour opens the file after (1) or before (-1) the open one; false when there is none.
func (p *ReviewPage) openNeighbour(step int, jump fileJumpVo) (tea.Cmd, bool) {
	neighbour, found := p.files.Neighbour(p.changes.File().Path(), step)
	if !found {
		return nil, false
	}
	p.files.Select(neighbour)
	return p.openSelected(jump), true
}

// stepFile selects the next (1) or previous (-1) file of the list and opens it.
func (p *ReviewPage) stepFile(step int) tea.Cmd {
	if step > 0 && p.files.Next() || step < 0 && p.files.Prev() {
		return p.openSelected(jumpNone)
	}
	return nil
}

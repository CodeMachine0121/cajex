package review

import (
	"errors"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"

	"github.com/CodeMachine0121/cajex/tui/page"
	"github.com/CodeMachine0121/cajex/tui/tuitest"
	"github.com/CodeMachine0121/cajex/tui/workspace"
)

const (
	rigWidth  = 160
	rigHeight = 44
)

// fileFixture is what the Daemon answers for one file.
type fileFixture struct {
	change     FileChangeDto
	newVersion []DiffLineDto
	err        error
}

// reviewRig is a Review page over a mock Daemon: the test says what the Daemon answers and reads what the page shows.
type reviewRig struct {
	t         *testing.T
	page      *ReviewPage
	changes   *MockChangeProxy
	workspace *workspace.WorkspaceDomain
	lists     map[string]ChangeListDto
	files     map[string]fileFixture
}

func projectSnapshot(projectID, name string, worktrees ...workspace.WorktreeDto) workspace.WorkspaceSnapshotDto {
	return workspace.WorkspaceSnapshotDto{
		RepositoryPath: "/" + name, Projects: []workspace.ProjectDto{{ProjectID: projectID, Name: name, RootPath: "/" + name, Open: true}}, Worktrees: worktrees,
	}
}

var authWorktree = workspace.WorktreeDto{WorktreeID: "wt-auth", OwnerName: "auth-worker", Branch: "cajex/auth-worker", BaseBranch: "main"}

func newReviewRig(t *testing.T, worktrees ...workspace.WorktreeDto) *reviewRig {
	t.Helper()
	workspace := workspace.NewWorkspaceDomain()
	workspace.Apply(projectSnapshot("p1", "weather-portal", worktrees...))
	rig := &reviewRig{t: t, changes: new(MockChangeProxy), workspace: workspace, lists: map[string]ChangeListDto{}, files: map[string]fileFixture{}}
	rig.page = NewReviewPage(rig.changes, workspace)
	rig.page.Update(tea.WindowSizeMsg{Width: rigWidth, Height: rigHeight})
	return rig
}

// answer makes the mock answer what the rig holds now; it replaces earlier answers.
func (r *reviewRig) answer() {
	r.changes.ExpectedCalls = nil
	for worktreeID, list := range r.lists {
		r.changes.On("ListChanges", anyContext, mock.MatchedBy(func(query ChangeQueryDto) bool {
			return query.WorktreeID == worktreeID && query.Range == ChangeRangeAll && !query.IgnoreWhitespace
		})).Return(list, nil).Maybe()
	}
	r.changes.On("ListChanges", anyContext, mock.Anything).Return(ChangeListDto{}, nil).Maybe()
	for path, fixture := range r.files {
		r.changes.On("GetFileChange", anyContext, mock.MatchedBy(func(query FileChangeQueryDto) bool { return query.Path == path })).Return(fixture.change, fixture.err).Maybe()
		r.changes.On("GetNewVersion", anyContext, mock.MatchedBy(func(query FileChangeQueryDto) bool { return query.Path == path })).Return(fixture.newVersion, nil).Maybe()
	}
}

func (r *reviewRig) settle(cmd tea.Cmd) { settlePage(r.page, cmd) }

func (r *reviewRig) press(names ...string) {
	for _, name := range names {
		r.settle(r.page.HandleKey(tuitest.Key(name)))
	}
}

func (r *reviewRig) typeText(text string) {
	for _, character := range text {
		r.settle(r.page.HandleKey(tea.KeyPressMsg{Code: character, Text: string(character)}))
	}
}

func (r *reviewRig) refresh() { r.settle(r.page.Update(page.WorkspaceChangedMsg{})) }

func (r *reviewRig) screen() string { return screenOf(r.page, rigWidth, rigHeight) }

func (r *reviewRig) lines() []string { return strings.Split(r.screen(), "\n") }

// prefer makes the mock try a call before the answers the rig already holds.
func (r *reviewRig) prefer(call *mock.Call) {
	last := len(r.changes.ExpectedCalls) - 1
	r.changes.ExpectedCalls = append([]*mock.Call{r.changes.ExpectedCalls[last]}, r.changes.ExpectedCalls[:last]...)
}

// cursorLine is the Current Line as the changes pane shows it ("" when none is on screen).
func (r *reviewRig) cursorLine() string {
	left := r.page.settings.FileListWidth(rigWidth) + 1
	for _, line := range r.lines() {
		if runes := []rune(line); len(runes) > left && strings.Contains(string(runes[left:]), "▌") {
			return string(runes[left:])
		}
	}
	return ""
}

// cursorRow is the screen row of the Current Line, -1 when none is on screen.
func (r *reviewRig) cursorRow() int {
	left := r.page.settings.FileListWidth(rigWidth) + 1
	for index, line := range r.lines() {
		if runes := []rune(line); len(runes) > left && strings.Contains(string(runes[left:]), "▌") {
			return index
		}
	}
	return -1
}

func (r *reviewRig) resize(width int) {
	r.page.Update(tea.WindowSizeMsg{Width: width, Height: rigHeight})
}

func (r *reviewRig) hints() string {
	parts := make([]string, 0)
	for _, hint := range r.page.KeyHints() {
		parts = append(parts, hint.Key+" "+hint.Label)
	}
	return strings.Join(parts, " · ")
}

// reviewSample sets up auth-worker with login.go (the design's sample), a.go and b.go.
func (r *reviewRig) reviewSample() {
	login, _ := sampleLogin()
	r.lists["wt-auth"] = ChangeListDto{Files: []ChangedFileDto{login.File, file("util/a.go"), file("util/b.go")}, FileCount: 3, AddedLines: 6, RemovedLines: 5, LinesLeft: 11}
	r.files[login.File.Path] = fileFixture{change: login, newVersion: loginNewVersion(login)}
	for _, name := range []string{"util/a.go", "util/b.go"} {
		change, all := gapFile(5, 0, 10)
		change.File.Path = name
		r.files[name] = fileFixture{change: change, newVersion: all}
	}
	r.answer()
}

// loginNewVersion is the new version of the sample: 11 unchanged lines, then the lines of its section.
func loginNewVersion(login FileChangeDto) []DiffLineDto {
	newVersion := fillerLines(1, 11)
	for _, line := range login.Sections[0].Lines {
		if line.NewNumber > 0 {
			newVersion = append(newVersion, line)
		}
	}
	return newVersion
}

func (r *reviewRig) open() {
	r.reviewSample()
	r.settle(r.page.Show(page.TargetVo{WorktreeID: "wt-auth"}))
}

func TestReviewPage_Picker(t *testing.T) {
	t.Run("The picker shows by itself when nothing is chosen, with what each Worktree changed", func(t *testing.T) {
		rig := newReviewRig(t, authWorktree, workspace.WorktreeDto{WorktreeID: "wt-docs", OwnerName: "docs-writer", Branch: "cajex/docs-writer", BaseBranch: "main"})
		rig.lists["wt-auth"] = ChangeListDto{FileCount: 3, AddedLines: 71, RemovedLines: 2}
		rig.answer()

		rig.settle(rig.page.Show(page.TargetVo{}))

		screen := rig.screen()
		assert.Contains(t, screen, "Pick a worktree to review")
		assert.Contains(t, screen, "▌ auth-worker   cajex/auth-worker   3 files  +71 −2")
		assert.Contains(t, screen, "  docs-writer   cajex/docs-writer   no changes")
		assert.Contains(t, screen, "Only worktrees of weather-portal are listed.")
		assert.Contains(t, rig.lines()[0], "Reviewing nothing yet")
		assert.Equal(t, "↑↓ choose · enter review · esc back", rig.hints())
	})
	t.Run("The picker is drawn in the middle with its title in the top border", func(t *testing.T) {
		rig := newReviewRig(t, authWorktree)
		rig.answer()

		rig.settle(rig.page.Show(page.TargetVo{}))

		lines := rig.lines()
		top := -1
		for index, line := range lines {
			if strings.Contains(line, "┌─ Pick a worktree to review ") {
				top = index
			}
		}
		assert.Equal(t, 12, top, "a third of the free height: (44 - 7) / 3")
		assert.Equal(t, 58, len([]rune(strings.TrimSpace(lines[top]))))
		assert.Equal(t, (rigWidth-58)/2, strings.Index(lines[top], "┌"))
	})
	t.Run("Choosing a Worktree shows its toolbar and opens its first file", func(t *testing.T) {
		rig := newReviewRig(t, authWorktree)
		rig.reviewSample()
		rig.settle(rig.page.Show(page.TargetVo{}))

		rig.press("enter")

		screen := rig.screen()
		assert.Contains(t, rig.lines()[0], "auth-worker ▾")
		assert.Contains(t, rig.lines()[0], "cajex/auth-worker → main")
		assert.Contains(t, screen, "M internal/auth/login.go")
		assert.NotContains(t, screen, "Pick a worktree")
		rig.changes.AssertCalled(t, "ListChanges", anyContext, ChangeQueryDto{ProjectID: "p1", WorktreeID: "wt-auth"})
	})
	t.Run("w opens the picker with the current Worktree selected and esc leaves the review alone", func(t *testing.T) {
		rig := newReviewRig(t, authWorktree, workspace.WorktreeDto{WorktreeID: "wt-ui", OwnerName: "ui-worker", Branch: "cajex/ui-worker", BaseBranch: "main"})
		rig.open()
		before := rig.screen()

		rig.press("w")
		assert.Contains(t, rig.screen(), "▌ auth-worker")
		rig.press("down", "esc")

		assert.Equal(t, before, rig.screen())
	})
	t.Run("Choosing another Worktree replaces the review and choosing the same one keeps it", func(t *testing.T) {
		rig := newReviewRig(t, authWorktree, workspace.WorktreeDto{WorktreeID: "wt-ui", OwnerName: "ui-worker", Branch: "cajex/ui-worker", BaseBranch: "main"})
		rig.open()
		rig.press("tab")

		rig.press("w", "enter")
		assert.Contains(t, rig.screen(), "┌─ Files", "the same Worktree: nothing is cleared")
		rig.press("w", "k", "enter")
		assert.Contains(t, rig.lines()[0], "auth-worker")
		rig.press("w", "j", "enter")

		assert.Contains(t, rig.lines()[0], "ui-worker ▾")
	})
	t.Run("A project without Worktrees says so", func(t *testing.T) {
		rig := newReviewRig(t)

		rig.settle(rig.page.Show(page.TargetVo{}))

		assert.Contains(t, rig.screen(), "No worktrees in weather-portal yet.")
		rig.press("enter")
		assert.NotContains(t, rig.screen(), "Pick a worktree")
	})
	t.Run("Closing the picker with nothing chosen says what to do, and w brings it back", func(t *testing.T) {
		rig := newReviewRig(t, authWorktree)
		rig.answer()
		rig.settle(rig.page.Show(page.TargetVo{}))

		rig.press("esc")
		assert.Contains(t, rig.screen(), "Reviewing nothing yet · w pick a worktree")
		assert.Equal(t, "w pick a worktree", rig.hints())
		rig.press("x", "j")
		assert.NotContains(t, rig.screen(), "Pick a worktree")
		rig.press("w")

		assert.Contains(t, rig.screen(), "Pick a worktree to review")
	})
	t.Run("A Worktree whose changes cannot be read shows an ellipsis", func(t *testing.T) {
		rig := newReviewRig(t, authWorktree)
		rig.changes.On("ListChanges", anyContext, mock.Anything).Return(ChangeListDto{}, errors.New("boom"))

		rig.settle(rig.page.Show(page.TargetVo{}))

		assert.Contains(t, rig.screen(), "auth-worker   cajex/auth-worker   …")
	})
	t.Run("An answer from an earlier picker is ignored", func(t *testing.T) {
		rig := newReviewRig(t, authWorktree)
		rig.answer()
		rig.settle(rig.page.Show(page.TargetVo{}))

		rig.page.Update(reviewPickerMsg{generation: 0, counts: map[string]ChangeListDto{"wt-auth": {FileCount: 9}}})

		assert.NotContains(t, rig.screen(), "9 files")
	})
}

func TestReviewPage_ChoosingFromTheAgentsPage(t *testing.T) {
	t.Run("d on a tile opens that Worktree without a picker", func(t *testing.T) {
		rig := newReviewRig(t, authWorktree)
		rig.reviewSample()

		rig.settle(rig.page.Show(page.TargetVo{WorktreeID: "wt-auth", AgentID: "a1"}))

		assert.Contains(t, rig.lines()[0], "auth-worker ▾")
		assert.NotContains(t, rig.screen(), "Pick a worktree")
	})
	t.Run("A Worktree the snapshot does not know yet is chosen when it arrives", func(t *testing.T) {
		rig := newReviewRig(t)
		rig.reviewSample()
		rig.settle(rig.page.Show(page.TargetVo{WorktreeID: "wt-auth"}))
		assert.Contains(t, rig.lines()[0], "Reviewing nothing yet")

		rig.workspace.Apply(projectSnapshot("p1", "weather-portal", authWorktree))
		rig.refresh()

		assert.Contains(t, rig.lines()[0], "auth-worker ▾")
	})
	t.Run("Showing the page again reads the chosen Worktree again", func(t *testing.T) {
		rig := newReviewRig(t, authWorktree)
		rig.open()
		rig.page.Hide()
		before := len(rig.changes.Calls)

		rig.settle(rig.page.Show(page.TargetVo{}))

		assert.Greater(t, len(rig.changes.Calls), before)
		assert.Contains(t, rig.screen(), "login.go")
	})
}

func TestReviewPage_ProjectAndWorktreeLifecycle(t *testing.T) {
	t.Run("Switching the project clears the page and the picker lists only the new project", func(t *testing.T) {
		rig := newReviewRig(t, authWorktree)
		rig.open()

		beta := projectSnapshot("p2", "beta", workspace.WorktreeDto{WorktreeID: "wt-beta", OwnerName: "beta-worker", Branch: "cajex/beta-worker", BaseBranch: "main"})
		beta.Projects = append(beta.Projects, workspace.ProjectDto{ProjectID: "p1", Name: "weather-portal", RootPath: "/weather-portal", Open: true})
		rig.workspace.Apply(beta)
		rig.workspace.SetCurrentProject("p2")
		rig.workspace.Apply(beta)
		rig.refresh()

		screen := rig.screen()
		assert.NotContains(t, screen, "login.go")
		assert.NotContains(t, screen, "auth-worker")
		assert.Contains(t, screen, "beta-worker")
		assert.Contains(t, screen, "Only worktrees of beta are listed.")
	})
	t.Run("A project switch while the page is hidden clears it quietly", func(t *testing.T) {
		rig := newReviewRig(t, authWorktree)
		rig.open()
		rig.page.Hide()

		rig.workspace.Apply(workspace.WorkspaceSnapshotDto{Projects: []workspace.ProjectDto{{ProjectID: "p2", Name: "beta", RootPath: "/beta", Open: true}}})
		rig.workspace.SetCurrentProject("p2")
		cmd := rig.page.Update(page.WorkspaceChangedMsg{})

		assert.Nil(t, cmd)
		rig.settle(rig.page.Show(page.TargetVo{}))
		assert.Contains(t, rig.screen(), "No worktrees in beta yet.")
	})
	t.Run("A Worktree that is gone from the project clears the page and shows the picker", func(t *testing.T) {
		rig := newReviewRig(t, authWorktree)
		rig.open()

		rig.workspace.Apply(projectSnapshot("p1", "weather-portal"))
		rig.refresh()

		assert.NotContains(t, rig.screen(), "login.go")
		assert.Contains(t, rig.screen(), "No worktrees in weather-portal yet.")
	})
	t.Run("A Worktree that is gone while the page is hidden clears it without a picker", func(t *testing.T) {
		rig := newReviewRig(t, authWorktree)
		rig.open()
		rig.page.Hide()

		rig.workspace.Apply(projectSnapshot("p1", "weather-portal"))
		rig.refresh()

		assert.Contains(t, rig.lines()[0], "Reviewing nothing yet")
		assert.NotContains(t, rig.screen(), "Pick a worktree")
	})
	t.Run("The picker follows the Worktrees while it is open", func(t *testing.T) {
		rig := newReviewRig(t)
		rig.answer()
		rig.settle(rig.page.Show(page.TargetVo{}))

		rig.workspace.Apply(projectSnapshot("p1", "weather-portal", authWorktree))
		rig.refresh()

		assert.Contains(t, rig.screen(), "auth-worker")
	})
	t.Run("A hidden page does not read anything", func(t *testing.T) {
		rig := newReviewRig(t, authWorktree)
		rig.open()
		rig.page.Hide()
		before := len(rig.changes.Calls)

		rig.refresh()

		assert.Equal(t, before, len(rig.changes.Calls))
	})
}

func TestReviewPage_NoChanges(t *testing.T) {
	rig := newReviewRig(t, authWorktree)
	rig.lists["wt-auth"] = ChangeListDto{}
	rig.answer()

	rig.settle(rig.page.Show(page.TargetVo{WorktreeID: "wt-auth"}))

	assert.Contains(t, rig.screen(), "No changes")
	assert.Contains(t, rig.screen(), "Files · 0/0 viewed · 0 lines left")
}

func TestReviewPage_ListError(t *testing.T) {
	rig := newReviewRig(t, authWorktree)
	rig.changes.On("ListChanges", anyContext, mock.Anything).Return(ChangeListDto{}, errors.New("worktree not found"))

	rig.settle(rig.page.Show(page.TargetVo{WorktreeID: "wt-auth"}))

	assert.Contains(t, rig.screen(), "worktree not found")
}

package review

import (
	"image/color"
	"strings"

	"github.com/CodeMachine0121/cajex/tui/canvas"
)

const (
	// splitMinimumWidth is the narrowest window that shows old and new side by side.
	splitMinimumWidth = 120
	// sidewaysStep is how many columns ← and → move the view of long lines.
	sidewaysStep = 8
	// noteSplitNeedsWidth says why the split view cannot be chosen in a window narrower than splitMinimumWidth.
	noteSplitNeedsWidth = "split needs 120 columns"
)

// ButtonVo is one choice of a setting on the toolbar.
type ButtonVo struct {
	Label    string
	IsChosen bool
	// Fill is the background of the chosen one.
	Fill color.Color
}

// View draws the button.
func (b ButtonVo) View() string {
	if b.IsChosen {
		return paintBold(" "+b.Label+" ", canvas.ColourOnAmber, b.Fill)
	}
	return paint(" "+b.Label+" ", canvas.ColourButtonGrey, canvas.ColourBar)
}

// ButtonGroupVo is one setting on the toolbar: its name, its choices, and a note behind them ("" for none).
type ButtonGroupVo struct {
	Name    string
	Buttons []ButtonVo
	Note    string
}

// View draws the choices and the note, without the name.
func (g ButtonGroupVo) View() string {
	buttons := make([]string, 0, len(g.Buttons))
	for _, button := range g.Buttons {
		buttons = append(buttons, button.View())
	}
	drawn := strings.Join(buttons, " ")
	if g.Note != "" {
		drawn += paint(g.Note, canvas.ColourTextMuted, nil)
	}
	return drawn
}

// ReviewSettingsDomain is what the Developer chose to see: the Range, the view and the whitespace setting. They stay
// while the window runs.
type ReviewSettingsDomain struct {
	chosenRange      ChangeRangeVo
	splitChosen      bool
	ignoreWhitespace bool
}

// NewReviewSettingsDomain starts with all Changes, the split view and whitespace shown.
func NewReviewSettingsDomain() *ReviewSettingsDomain {
	return &ReviewSettingsDomain{splitChosen: true}
}

// Range is the chosen Range.
func (s *ReviewSettingsDomain) Range() ChangeRangeVo { return s.chosenRange }

// ChooseRange chooses a Range.
func (s *ReviewSettingsDomain) ChooseRange(chosenRange ChangeRangeVo) { s.chosenRange = chosenRange }

// IgnoreWhitespace says whether whitespace is hidden.
func (s *ReviewSettingsDomain) IgnoreWhitespace() bool { return s.ignoreWhitespace }

// ToggleWhitespace flips between showing and hiding whitespace.
func (s *ReviewSettingsDomain) ToggleWhitespace() { s.ignoreWhitespace = !s.ignoreWhitespace }

// HasRoomForSplit is true in a window wide enough for old and new side by side.
func (s *ReviewSettingsDomain) HasRoomForSplit(width int) bool { return width >= splitMinimumWidth }

// IsSplit is the view in a window of this width: the chosen one, but always unified below splitMinimumWidth.
func (s *ReviewSettingsDomain) IsSplit(width int) bool {
	return s.splitChosen && s.HasRoomForSplit(width)
}

// View is IsSplit as the view a document's rows are asked for in.
func (s *ReviewSettingsDomain) View(width int) RowViewVo {
	if s.IsSplit(width) {
		return ViewSplit
	}
	return ViewUnified
}

// ToggleView flips the chosen view; false (and nothing changes) while the window is too narrow for the split view.
func (s *ReviewSettingsDomain) ToggleView(width int) bool {
	if !s.HasRoomForSplit(width) {
		return false
	}
	s.splitChosen = !s.splitChosen
	return true
}

// ButtonGroups are the settings as the toolbar of a window of this width shows them.
func (s *ReviewSettingsDomain) ButtonGroups(width int) []ButtonGroupVo {
	isSplit := s.IsSplit(width)
	view := ButtonGroupVo{Name: "view", Buttons: []ButtonVo{{"Split", isSplit, canvas.ColourCyan}, {"Unified", !isSplit, canvas.ColourCyan}}}
	if !s.HasRoomForSplit(width) {
		view.Buttons, view.Note = view.Buttons[1:], " "+noteSplitNeedsWidth
	}
	return []ButtonGroupVo{
		{Name: "range", Buttons: []ButtonVo{
			{"All", s.chosenRange == ChangeRangeAll, canvas.ColourAmber}, {"Committed", s.chosenRange == ChangeRangeCommitted, canvas.ColourAmber},
			{"Uncommitted", s.chosenRange == ChangeRangeUncommitted, canvas.ColourAmber},
		}},
		view,
		{Name: "whitespace", Buttons: []ButtonVo{{"Show", !s.ignoreWhitespace, canvas.ColourButtonGrey}, {"Hide", s.ignoreWhitespace, canvas.ColourButtonGrey}}},
	}
}

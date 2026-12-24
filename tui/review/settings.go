package review

const (
	// splitMinimumWidth is the narrowest window that shows old and new side by side.
	splitMinimumWidth = 120
	// sidewaysStep is how many columns ← and → move the view of long lines.
	sidewaysStep = 8
	// fileListWideWidth is the file list's width in a window of at least fileListWideThreshold columns.
	fileListWideWidth     = 40
	fileListWideThreshold = 110
	fileListNarrowMinimum = 26
)

// ReviewSettingsDomain is what the Developer chose to see: the Range, the view and the whitespace setting. They stay
// while the window runs.
type ReviewSettingsDomain struct {
	rangeChosen      ChangeRangeVo
	splitChosen      bool
	ignoreWhitespace bool
}

// NewReviewSettingsDomain starts with all Changes, the split view and whitespace shown.
func NewReviewSettingsDomain() *ReviewSettingsDomain {
	return &ReviewSettingsDomain{splitChosen: true}
}

// Range is the chosen Range.
func (s *ReviewSettingsDomain) Range() ChangeRangeVo { return s.rangeChosen }

// SetRange chooses a Range.
func (s *ReviewSettingsDomain) SetRange(rangeChosen ChangeRangeVo) { s.rangeChosen = rangeChosen }

// IgnoreWhitespace says whether whitespace is hidden.
func (s *ReviewSettingsDomain) IgnoreWhitespace() bool { return s.ignoreWhitespace }

// ToggleWhitespace flips between showing and hiding whitespace.
func (s *ReviewSettingsDomain) ToggleWhitespace() { s.ignoreWhitespace = !s.ignoreWhitespace }

// IsSplit is the view in a window of this width: the chosen one, but always unified below splitMinimumWidth.
func (s *ReviewSettingsDomain) IsSplit(width int) bool {
	return s.splitChosen && width >= splitMinimumWidth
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
	if width < splitMinimumWidth {
		return false
	}
	s.splitChosen = !s.splitChosen
	return true
}

// FileListWidth is the width of the file list in a window of this width.
func (s *ReviewSettingsDomain) FileListWidth(width int) int {
	if width >= fileListWideThreshold {
		return fileListWideWidth
	}
	return max(fileListNarrowMinimum, width/3)
}

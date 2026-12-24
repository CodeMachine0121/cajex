package review

import (
	"fmt"
	"strings"

	"github.com/CodeMachine0121/cajex/tui/canvas"
)

// SearchMatchVo is one place a search matched: the row, the side of a split row, the line (its kind and number: old
// numbers for removed lines, new ones otherwise) and the bytes of the line. A match in a folded line is on the fold's
// row until the fold is opened.
type SearchMatchVo struct {
	Row    int
	Side   int
	Kind   LineKindVo
	Number int
	Range  CellMarkVo
	InFold bool
}

// The sides of a row.
const (
	sideLeft  = 0
	sideRight = 1
)

// searchedLineVo is one line a search looks through, and where a row shows it.
type searchedLineVo struct {
	Side   int
	Kind   LineKindVo
	Number int
	Text   string
	InFold bool
}

// MatchesOf are the places a query matches in the line, left to right, without their row.
func (l searchedLineVo) MatchesOf(query string) []SearchMatchVo {
	var matches []SearchMatchVo
	for from := 0; from <= len(l.Text); {
		found := strings.Index(l.Text[from:], query)
		if found < 0 {
			break
		}
		start, end := from+found, from+found+len(query)
		matches = append(matches, SearchMatchVo{Side: l.Side, Kind: l.Kind, Number: l.Number, Range: CellMarkVo{Start: start, End: end}, InFold: l.InFold})
		from = end
	}
	return matches
}

// ReviewSearchDomain searches the lines of the open file, folded ones included, case-sensitively.
type ReviewSearchDomain struct {
	// isOpen is true while the search line is shown, isTyping while keys go to it.
	isOpen   bool
	isTyping bool
	query    string
	matches  []SearchMatchVo
	current  int
}

// NewReviewSearchDomain starts with no search.
func NewReviewSearchDomain() *ReviewSearchDomain { return &ReviewSearchDomain{} }

// Open shows an empty search line and types into it.
func (s *ReviewSearchDomain) Open() { *s = ReviewSearchDomain{isOpen: true, isTyping: true} }

// StopTyping keeps the search and its line, and gives the keys back.
func (s *ReviewSearchDomain) StopTyping() { s.isTyping = false }

// IsOpen is true while the search line is shown.
func (s *ReviewSearchDomain) IsOpen() bool { return s.isOpen }

// IsTyping is true while keys go to the search line.
func (s *ReviewSearchDomain) IsTyping() bool { return s.isTyping }

// Query is what is searched for.
func (s *ReviewSearchDomain) Query() string { return s.query }

// Set starts searching for a query over the rows.
func (s *ReviewSearchDomain) Set(query string, rows ReviewRowsVo) {
	s.query, s.current = query, 0
	s.matches = s.find(rows)
}

// Clear ends the search and closes its line.
func (s *ReviewSearchDomain) Clear() { *s = ReviewSearchDomain{} }

// Refresh searches again after the rows changed; the current match stays where it still exists.
func (s *ReviewSearchDomain) Refresh(rows ReviewRowsVo) {
	kept, hadCurrent := SearchMatchVo{}, len(s.matches) > 0
	if hadCurrent {
		kept = s.matches[s.current]
	}
	s.matches = s.find(rows)
	s.current = 0
	for index, match := range s.matches {
		// A folded line shows on the new side in split view and on the one side in unified view once its fold opens.
		if hadCurrent && match.Kind == kept.Kind && match.Number == kept.Number && match.Range == kept.Range && (match.Side == kept.Side || kept.InFold) {
			s.current = index
			break
		}
	}
}

// find lists every match in the lines the rows show and the lines their folds hide.
func (s *ReviewSearchDomain) find(rows ReviewRowsVo) []SearchMatchVo {
	var matches []SearchMatchVo
	if s.query == "" {
		return matches
	}
	for index, row := range rows {
		for _, line := range row.SearchedLines() {
			for _, match := range line.MatchesOf(s.query) {
				match.Row = index
				matches = append(matches, match)
			}
		}
	}
	return matches
}

// Matches lists every match.
func (s *ReviewSearchDomain) Matches() []SearchMatchVo { return s.matches }

// Current is the match the Current Line sits on.
func (s *ReviewSearchDomain) Current() (SearchMatchVo, bool) {
	if len(s.matches) == 0 {
		return SearchMatchVo{}, false
	}
	return s.matches[s.current], true
}

// Next moves to the next match, wrapping round after the last.
func (s *ReviewSearchDomain) Next() {
	if len(s.matches) > 0 {
		s.current = (s.current + 1) % len(s.matches)
	}
}

// Prev moves to the previous match, wrapping round before the first.
func (s *ReviewSearchDomain) Prev() {
	if len(s.matches) > 0 {
		s.current = (s.current + len(s.matches) - 1) % len(s.matches)
	}
}

// Status is "match i of N", or "no matches".
func (s *ReviewSearchDomain) Status() string {
	if len(s.matches) == 0 {
		return "no matches"
	}
	return fmt.Sprintf("match %d of %d", s.current+1, len(s.matches))
}

// View is the search line: what is typed, which match is the current one and the keys that go on from there.
func (s *ReviewSearchDomain) View(width int) string {
	line := canvas.OnBar(canvas.StyleAmber, " /"+sanitizer.SanitizeLine(s.query))
	if s.isTyping {
		line += canvas.OnBar(canvas.StyleAmber, "▏")
	}
	if s.query != "" {
		status := s.Status()
		if len(s.matches) > 0 {
			status += " · n next · N previous · esc close"
		}
		line += canvas.OnBar(canvas.StyleText, "  ") + canvas.OnBar(canvas.StyleSecondary, status)
	}
	return padOn(line, width, canvas.ColourBar)
}

// MarksOf are the matches on one side of one row, and the current match when it is on that side.
func (s *ReviewSearchDomain) MarksOf(row, side int) ([]CellMarkVo, *CellMarkVo) {
	var marks []CellMarkVo
	var current *CellMarkVo
	for index, match := range s.matches {
		if match.Row != row || match.Side != side {
			continue
		}
		marks = append(marks, match.Range)
		if index == s.current {
			currentRange := match.Range
			current = &currentRange
		}
	}
	return marks, current
}

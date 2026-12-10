package review

import (
	"fmt"
	"strings"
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

// ReviewSearchDomain searches the lines of the open file, folded ones included, case-sensitively.
type ReviewSearchDomain struct {
	query   string
	matches []SearchMatchVo
	current int
}

// NewReviewSearchDomain starts with no search.
func NewReviewSearchDomain() *ReviewSearchDomain { return &ReviewSearchDomain{} }

// Query is what is searched for.
func (s *ReviewSearchDomain) Query() string { return s.query }

// Set starts searching for a query over the rows.
func (s *ReviewSearchDomain) Set(query string, rows []ReviewRowVo) {
	s.query, s.current = query, 0
	s.matches = s.find(rows)
}

// Clear ends the search.
func (s *ReviewSearchDomain) Clear() { *s = ReviewSearchDomain{} }

// Refresh searches again after the rows changed; the current match stays where it still exists.
func (s *ReviewSearchDomain) Refresh(rows []ReviewRowVo) {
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

// find lists every match in the lines the rows show and the lines their folds hide. An unchanged line shows on both
// sides of a split row but is one line: only its new side counts.
func (s *ReviewSearchDomain) find(rows []ReviewRowVo) []SearchMatchVo {
	var matches []SearchMatchVo
	if s.query == "" {
		return matches
	}
	for index, row := range rows {
		if row.Kind == RowFold {
			for _, line := range row.Hidden {
				for _, found := range s.rangesIn(line.Text) {
					matches = append(matches, SearchMatchVo{Row: index, Side: sideRight, Kind: LineUnchanged, Number: line.NewNumber, Range: found, InFold: true})
				}
			}
			continue
		}
		if row.Kind != RowLine {
			continue
		}
		sides := []*ReviewLineDomain{row.Left, row.Right}
		if row.Right != nil && row.Left != nil && row.Left.Kind == LineUnchanged {
			sides[sideLeft] = nil
		}
		for side, line := range sides {
			if line == nil {
				continue
			}
			for _, found := range s.rangesIn(line.Text) {
				matches = append(matches, SearchMatchVo{Row: index, Side: side, Kind: line.Kind, Number: line.Number, Range: found})
			}
		}
	}
	return matches
}

// rangesIn are the bytes of every match of the query in one line's text.
func (s *ReviewSearchDomain) rangesIn(text string) []CellMarkVo {
	var ranges []CellMarkVo
	for from := 0; from <= len(text); {
		found := strings.Index(text[from:], s.query)
		if found < 0 {
			break
		}
		start := from + found
		ranges = append(ranges, CellMarkVo{Start: start, End: start + len(s.query)})
		from = start + len(s.query)
	}
	return ranges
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

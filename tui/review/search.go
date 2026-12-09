package review

import (
	"fmt"
	"strings"
)

// SearchMatchVo is one place a search matched: the row, the side of a split row, and the bytes of the line.
type SearchMatchVo struct {
	Row    int
	Side   int
	Number int
	Range  CellMarkVo
}

// The sides of a row.
const (
	sideLeft  = 0
	sideRight = 1
)

// ReviewSearchDomain searches the shown lines of the open file, case-sensitively.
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
		if hadCurrent && match.Side == kept.Side && match.Number == kept.Number && match.Range == kept.Range {
			s.current = index
		}
	}
}

// find lists every match in the lines the rows show. An unchanged line shows on both sides of a split row but is one
// line: only its new side counts.
func (s *ReviewSearchDomain) find(rows []ReviewRowVo) []SearchMatchVo {
	var matches []SearchMatchVo
	if s.query == "" {
		return matches
	}
	for index, row := range rows {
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
			for from := 0; from <= len(line.Text); {
				found := strings.Index(line.Text[from:], s.query)
				if found < 0 {
					break
				}
				start := from + found
				matches = append(matches, SearchMatchVo{Row: index, Side: side, Number: line.Number, Range: CellMarkVo{Start: start, End: start + len(s.query)}})
				from = start + len(s.query)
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

package change

import "strings"

// FileDiffDomain is the hunks git found for one file and the rules that number and annotate their lines.
type FileDiffDomain struct {
	hunks            []DiffHunkDto
	ignoreWhitespace bool
}

// NewFileDiffDomain wraps the raw hunks; ignoreWhitespace is the mode they were produced in.
func NewFileDiffDomain(hunks []DiffHunkDto, ignoreWhitespace bool) FileDiffDomain {
	return FileDiffDomain{hunks: hunks, ignoreWhitespace: ignoreWhitespace}
}

// Sections numbers every line of every hunk (unchanged: both sides, removed: old, added: new) and attaches Changed
// Words to the lines of each run of removed lines followed by added lines that are two versions of the same line.
func (f FileDiffDomain) Sections() []ChangedSectionDto {
	sections := make([]ChangedSectionDto, 0, len(f.hunks))
	budget := NewComparisonBudgetDomain(pairingComparisonBudget)
	for _, hunk := range f.hunks {
		lines := hunk.NumberedLines()
		for index := 0; index < len(lines); {
			if lines[index].Kind != LineKindRemoved {
				index++
				continue
			}
			removedEnd := index
			for removedEnd < len(lines) && lines[removedEnd].Kind == LineKindRemoved {
				removedEnd++
			}
			addedEnd := removedEnd
			for addedEnd < len(lines) && lines[addedEnd].Kind == LineKindAdded {
				addedEnd++
			}
			NewChangedRunDomain(lines[index:removedEnd], lines[removedEnd:addedEnd], f.ignoreWhitespace, budget).MarkChangedWords()
			index = addedEnd
		}
		section := ChangedSectionDto{OldStart: hunk.OldStart, OldCount: hunk.OldCount, NewStart: hunk.NewStart, NewCount: hunk.NewCount, Lines: lines}
		if hunk.OldCount == 0 {
			section.OldStart = 0
		}
		if hunk.NewCount == 0 {
			section.NewStart = 0
		}
		sections = append(sections, section)
	}
	return sections
}

// ComparisonBudgetDomain is the token comparisons one file may spend on aligning lines; once it is spent, lines are only
// compared by their common start and end, which costs next to nothing. It is shared by every run of the file.
type ComparisonBudgetDomain struct {
	remaining int
}

// NewComparisonBudgetDomain starts a budget of the given comparisons.
func NewComparisonBudgetDomain(comparisons int) *ComparisonBudgetDomain {
	return &ComparisonBudgetDomain{remaining: comparisons}
}

// Spend takes the comparisons from the budget and tells whether they were affordable; one that is not takes nothing.
func (b *ComparisonBudgetDomain) Spend(comparisons int) bool {
	if comparisons > b.remaining {
		return false
	}
	b.remaining -= comparisons
	return true
}

// ChangedRunDomain is one run of removed lines followed by added lines inside a hunk, and the rules that tell which of
// them are two versions of the same line.
type ChangedRunDomain struct {
	removed          []DiffLineDto
	added            []DiffLineDto
	ignoreWhitespace bool
	budget           *ComparisonBudgetDomain
}

// NewChangedRunDomain wraps the run; the lines are marked in place, so they must be the section's own lines. The budget
// is the file's, shared with its other runs.
func NewChangedRunDomain(removed, added []DiffLineDto, ignoreWhitespace bool, budget *ComparisonBudgetDomain) ChangedRunDomain {
	return ChangedRunDomain{removed: removed, added: added, ignoreWhitespace: ignoreWhitespace, budget: budget}
}

type linePair struct {
	removed int
	added   int
}

// MarkChangedWords attaches Changed Words to every pair of lines that are two versions of the same line. Pairs match
// removed lines with added lines in order, so the sum of their similarities is the highest and every pair is at least
// pairingSimilarityThreshold similar. Runs too big for that, or too costly to compare, pair line i with line i.
func (r ChangedRunDomain) MarkChangedWords() {
	if len(r.removed) == 0 || len(r.added) == 0 {
		return
	}
	removedLines, removedVisible := make([]LineVo, len(r.removed)), 0
	for index, line := range r.removed {
		removedLines[index] = NewLineVo(line.Text)
		removedVisible += len(removedLines[index].visible)
	}
	addedLines, addedVisible := make([]LineVo, len(r.added)), 0
	for index, line := range r.added {
		addedLines[index] = NewLineVo(line.Text)
		addedVisible += len(addedLines[index].visible)
	}
	var pairs []linePair
	if len(r.removed)*len(r.added) > exactPairingCellLimit || !r.budget.Spend(removedVisible*addedVisible) {
		for index := 0; index < min(len(r.removed), len(r.added)); index++ {
			if NewChangedWordsDomainOfLines(removedLines[index], addedLines[index], r.ignoreWhitespace, r.budget).Similarity() >= pairingSimilarityThreshold {
				pairs = append(pairs, linePair{removed: index, added: index})
			}
		}
	} else {
		pairs = NewLinePairingDomain(removedLines, addedLines, r.ignoreWhitespace).BestPairs()
	}
	for _, pair := range pairs {
		oldRanges, newRanges := NewChangedWordsDomainOfLines(removedLines[pair.removed], addedLines[pair.added], r.ignoreWhitespace, r.budget).Ranges()
		r.removed[pair.removed].ChangedWords = oldRanges
		r.added[pair.added].ChangedWords = newRanges
	}
}

// LinePairingDomain is the removed and added lines of one run, cut into tokens, and the rule that pairs them.
type LinePairingDomain struct {
	removed          []LineVo
	added            []LineVo
	ignoreWhitespace bool
}

// NewLinePairingDomain wraps the run's lines.
func NewLinePairingDomain(removed, added []LineVo, ignoreWhitespace bool) LinePairingDomain {
	return LinePairingDomain{removed: removed, added: added, ignoreWhitespace: ignoreWhitespace}
}

// BestPairs aligns the removed and added lines in order so the sum of the similarities of the pairs, each at least
// pairingSimilarityThreshold, is the highest.
func (p LinePairingDomain) BestPairs() []linePair {
	similarity := func(removedIndex, addedIndex int) float64 {
		return NewChangedWordsDomainOfLines(p.removed[removedIndex], p.added[addedIndex], p.ignoreWhitespace, nil).Similarity()
	}
	rows, columns := len(p.removed), len(p.added)
	scores := make([][]float64, rows)
	for row := range scores {
		scores[row] = make([]float64, columns)
		for column := range scores[row] {
			scores[row][column] = similarity(row, column)
		}
	}
	// best[i][j] is the highest sum for removed[i:] and added[j:].
	best := make([][]float64, rows+1)
	for row := range best {
		best[row] = make([]float64, columns+1)
	}
	for row := rows - 1; row >= 0; row-- {
		for column := columns - 1; column >= 0; column-- {
			best[row][column] = max(best[row+1][column], best[row][column+1])
			if scores[row][column] >= pairingSimilarityThreshold {
				best[row][column] = max(best[row][column], best[row+1][column+1]+scores[row][column])
			}
		}
	}
	pairs := []linePair{}
	for row, column := 0, 0; row < rows && column < columns; {
		switch {
		case scores[row][column] >= pairingSimilarityThreshold && best[row][column] == best[row+1][column+1]+scores[row][column]:
			pairs = append(pairs, linePair{removed: row, added: column})
			row++
			column++
		case best[row][column] == best[row+1][column]:
			row++
		default:
			column++
		}
	}
	return pairs
}

// UnchangedLines returns lines from to to (new-version numbers, inclusive, clipped to the file's length) with their
// text from newContent and their old numbers; an added line inside the range has no old number.
func (f FileDiffDomain) UnchangedLines(newContent []byte, from, to int) ([]DiffLineDto, error) {
	if from < 1 || to < from {
		return nil, ErrLineRangeNotValid
	}
	texts := strings.Split(string(newContent), "\n")
	lastLineHasBreak := len(texts) > 0 && texts[len(texts)-1] == ""
	if lastLineHasBreak {
		texts = texts[:len(texts)-1]
	}

	inHunks := map[int]DiffLineDto{}
	for _, hunk := range f.hunks {
		for _, line := range hunk.NumberedLines() {
			if line.Kind != LineKindRemoved {
				inHunks[line.NewNumber] = line
			}
		}
	}

	lines := []DiffLineDto{}
	for number := from; number <= min(to, len(texts)); number++ {
		line, inHunk := inHunks[number]
		if !inHunk {
			line = DiffLineDto{Kind: LineKindUnchanged, OldNumber: number, NewNumber: number}
		}
		for _, hunk := range f.hunks {
			// The new version has more lines than the old one by the growth of the hunks that end before this line.
			if !inHunk && hunk.EndsBefore(number) {
				line.OldNumber -= hunk.Growth()
			}
		}
		line.Text = strings.ToValidUTF8(texts[number-1], replacementText)
		line.NoFinalNewline = number == len(texts) && !lastLineHasBreak
		lines = append(lines, line)
	}
	return lines, nil
}

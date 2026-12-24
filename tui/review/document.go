package review

import "slices"

const (
	// foldThreshold is the longest unchanged stretch that is shown instead of folded.
	foldThreshold = 8
	// noteWhitespaceShown is the note over a file whose only Changes are whitespace while whitespace is shown.
	noteWhitespaceShown = "only whitespace changed · press i to hide it"
)

// FileDocumentDomain is the shape of one file's Changes: its rows in split and unified view, its folds and its
// syntax colours. It never reads the Daemon; everything comes from the Changed Sections and the new version.
type FileDocumentDomain struct {
	runs []documentRunVo
	// oldSpans and newSpans are the syntax colours of both versions, line by line.
	oldSpans  [][]SyntaxSpanVo
	newSpans  [][]SyntaxSpanVo
	notes     []string
	expanded  []int
	dimmed    bool
	rowsCache map[RowViewVo][]ReviewRowVo
}

// documentRunVo is a stretch of the file whose lines are all unchanged or all changed.
type documentRunVo struct {
	LineRunVo
	// changeIndex numbers the changes of the file; -1 for unchanged lines.
	changeIndex int
	// isGap is true for the lines between two Changed Sections: a long gap is folded, a section's own context never.
	isGap bool
}

// NewFileDocumentDomain splits the file into stretches of unchanged lines and of changed ones. newVersion holds every
// line of the new version (empty for a deleted file).
func NewFileDocumentDomain(change FileChangeDto, newVersion []DiffLineDto, colourer SyntaxColourer) *FileDocumentDomain {
	oldTexts, newTexts := change.VersionTexts(newVersion)
	document := &FileDocumentDomain{
		oldSpans: colourer.Colour(change.File.Path, oldTexts), newSpans: colourer.Colour(change.File.Path, newTexts),
		rowsCache: map[RowViewVo][]ReviewRowVo{},
	}
	shown, changes := 0, 0
	for _, section := range change.Sections {
		first, last := section.NewNumbers()
		document.runs = append(document.runs, gapBetween(newVersion, shown+1, first-1))
		for _, run := range section.Runs() {
			numbered := documentRunVo{LineRunVo: run, changeIndex: -1}
			if run.IsChange() {
				numbered.changeIndex = changes
				changes++
			}
			document.runs = append(document.runs, numbered)
		}
		shown = max(shown, last)
	}
	document.runs = append(document.runs, gapBetween(newVersion, shown+1, len(newVersion)))
	return document
}

// gapBetween is the lines of the new version from one new number to another, which lie in no Changed Section.
func gapBetween(newVersion []DiffLineDto, from, to int) documentRunVo {
	gap := documentRunVo{changeIndex: -1, isGap: true}
	for _, line := range newVersion {
		if line.NewNumber >= from && line.NewNumber <= to {
			gap.Unchanged = append(gap.Unchanged, line)
		}
	}
	return gap
}

// WithNote puts a note row above the lines.
func (d *FileDocumentDomain) WithNote(text string) *FileDocumentDomain {
	d.notes = append(d.notes, text)
	d.rowsCache = map[RowViewVo][]ReviewRowVo{}
	return d
}

// WithWhitespaceNote adds the note a whitespace-only file gets while whitespace is shown.
func (d *FileDocumentDomain) WithWhitespaceNote() *FileDocumentDomain {
	return d.WithNote(noteWhitespaceShown)
}

// Dim makes every line show muted and without bands: the file is gone from the Changes.
func (d *FileDocumentDomain) Dim() {
	d.dimmed = true
	d.rowsCache = map[RowViewVo][]ReviewRowVo{}
}

// Expand shows the hidden lines of a fold.
func (d *FileDocumentDomain) Expand(fold FoldVo) {
	if !slices.Contains(d.expanded, fold.FromNew) {
		d.expanded = append(d.expanded, fold.FromNew)
		d.rowsCache = map[RowViewVo][]ReviewRowVo{}
	}
}

// Expanded lists the folds that are open, by the first new number they hid.
func (d *FileDocumentDomain) Expanded() []int { return slices.Clone(d.expanded) }

// Restore opens the folds a former reading of this file had open.
func (d *FileDocumentDomain) Restore(expanded []int) {
	d.expanded = slices.Clone(expanded)
	d.rowsCache = map[RowViewVo][]ReviewRowVo{}
}

// MaxNumber is the widest line number the document shows; it sets the number column.
func (d *FileDocumentDomain) MaxNumber() int { return max(len(d.oldSpans), len(d.newSpans)) }

// Rows is the document as rows of split or unified view. In split view a row holds the old line and the new one beside
// each other; in unified view the removed lines of a change come before its added ones.
func (d *FileDocumentDomain) Rows(view RowViewVo) []ReviewRowVo {
	if rows, cached := d.rowsCache[view]; cached {
		return rows
	}
	var rows []ReviewRowVo
	for _, note := range d.notes {
		rows = append(rows, ReviewRowVo{Kind: RowNote, Note: note, ChangeIndex: -1})
	}
	for _, run := range d.runs {
		switch {
		case run.isGap && len(run.Unchanged) > foldThreshold && !slices.Contains(d.expanded, run.Unchanged[0].NewNumber):
			fold := FoldVo{FromNew: run.Unchanged[0].NewNumber, ToNew: run.Unchanged[len(run.Unchanged)-1].NewNumber, Count: len(run.Unchanged)}
			rows = append(rows, ReviewRowVo{Kind: RowFold, Fold: fold, Hidden: run.Unchanged, ChangeIndex: -1})
		case view == ViewUnified:
			for _, line := range run.Removed {
				rows = append(rows, ReviewRowVo{Kind: RowLine, Left: d.line(line, line.OldNumber, d.oldSpans), ChangeIndex: run.changeIndex})
			}
			for _, line := range slices.Concat(run.Unchanged, run.Added) {
				rows = append(rows, ReviewRowVo{Kind: RowLine, Left: d.line(line, line.NewNumber, d.newSpans), ChangeIndex: run.changeIndex})
			}
		default:
			oldSide, newSide := slices.Concat(run.Unchanged, run.Removed), slices.Concat(run.Unchanged, run.Added)
			for index := range max(len(oldSide), len(newSide)) {
				row := ReviewRowVo{Kind: RowLine, ChangeIndex: run.changeIndex}
				if index < len(oldSide) {
					row.Left = d.line(oldSide[index], oldSide[index].OldNumber, d.oldSpans)
				}
				if index < len(newSide) {
					row.Right = d.line(newSide[index], newSide[index].NewNumber, d.newSpans)
				}
				rows = append(rows, row)
			}
		}
	}
	d.rowsCache[view] = rows
	return rows
}

// line is a line as one side of a row shows it, in the colours its version gives that number.
func (d *FileDocumentDomain) line(line DiffLineDto, number int, spans [][]SyntaxSpanVo) *ReviewLineDomain {
	shown := &ReviewLineDomain{Kind: line.Kind, Number: number, Text: line.Text, ChangedWords: line.ChangedWords, Dimmed: d.dimmed}
	if number >= 1 && number <= len(spans) {
		shown.Spans = spans[number-1]
	}
	return shown
}

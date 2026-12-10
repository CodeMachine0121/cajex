package review

import (
	"slices"
)

const (
	// foldThreshold is the longest unchanged stretch that is shown instead of folded.
	foldThreshold = 8
	// noteWhitespaceShown is the note over a file whose only Changes are whitespace while whitespace is shown.
	noteWhitespaceShown = "only whitespace changed · press i to hide it"
)

// RowKindVo says what a row of the changes area is.
type RowKindVo int

// The kinds of row.
const (
	RowLine RowKindVo = iota
	RowFold
	RowNote
)

// FoldVo is a hidden stretch of unchanged lines, by the new numbers of the lines.
type FoldVo struct {
	FromNew int
	ToNew   int
	Count   int
}

// ReviewRowVo is one row of the changes area.
type ReviewRowVo struct {
	Kind RowKindVo
	// Left is the old side in split view (nil: blank) and the one line in unified view.
	Left *ReviewLineDomain
	// Right is the new side in split view; nil in unified view.
	Right *ReviewLineDomain
	// Fold is the hidden stretch of a RowFold.
	Fold FoldVo
	// Hidden are the unchanged lines a RowFold hides, so a search finds them.
	Hidden []DiffLineDto
	// Note is the text of a RowNote.
	Note string
	// ChangeIndex numbers the change a row belongs to; -1 for unchanged, fold and note rows.
	ChangeIndex int
}

// FileDocumentDomain is the shape of one file's Changes: its rows in split and unified view, its folds and its
// syntax colours. It never reads the Daemon; everything comes from the Changed Sections and the new version.
type FileDocumentDomain struct {
	segments  []documentSegment
	maxNumber int
	changes   int
	notes     []string
	expanded  []int
	dimmed    bool
	rowsCache map[bool][]ReviewRowVo
}

// documentSegment is either a stretch of unchanged lines or a Changed Section.
type documentSegment struct {
	isGap   bool
	gap     []DiffLineDto
	section []DiffLineDto
	// firstChange is the index of the section's first change.
	firstChange int
	oldSpans    func(number int) []SyntaxSpanVo
	newSpans    func(number int) []SyntaxSpanVo
}

// NewFileDocumentDomain splits the file into stretches of unchanged lines and Changed Sections. newVersion holds every
// line of the new version (empty for a deleted file).
func NewFileDocumentDomain(change FileChangeDto, newVersion []DiffLineDto, colourer SyntaxColourer) *FileDocumentDomain {
	oldTexts, newTexts := versionTexts(change, newVersion)
	oldSpans := colourer.Colour(change.File.Path, oldTexts)
	newSpans := colourer.Colour(change.File.Path, newTexts)
	spansOf := func(all [][]SyntaxSpanVo) func(number int) []SyntaxSpanVo {
		return func(number int) []SyntaxSpanVo {
			if number < 1 || number > len(all) {
				return nil
			}
			return all[number-1]
		}
	}
	document := &FileDocumentDomain{
		rowsCache: map[bool][]ReviewRowVo{},
		maxNumber: max(len(oldTexts), len(newTexts)),
	}
	shown := 0
	for _, section := range change.Sections {
		first, last := 0, 0
		for _, line := range section.Lines {
			if line.NewNumber > 0 {
				if first == 0 {
					first = line.NewNumber
				}
				last = line.NewNumber
			}
		}
		if first == 0 {
			first = shown + 1
		}
		if shown+1 < first {
			document.segments = append(document.segments, documentSegment{isGap: true, gap: linesBetween(newVersion, shown+1, first-1), oldSpans: spansOf(oldSpans), newSpans: spansOf(newSpans)})
		}
		document.segments = append(document.segments, documentSegment{section: section.Lines, firstChange: document.changes, oldSpans: spansOf(oldSpans), newSpans: spansOf(newSpans)})
		document.changes += countChanges(section.Lines)
		shown = max(shown, last)
	}
	if shown < len(newVersion) {
		document.segments = append(document.segments, documentSegment{isGap: true, gap: linesBetween(newVersion, shown+1, len(newVersion)), oldSpans: spansOf(oldSpans), newSpans: spansOf(newSpans)})
	}
	return document
}

// versionTexts rebuilds both full versions: the new one from the new version's lines, the old one from the unchanged
// lines of the new version plus the removed lines of the sections, each at its own number.
func versionTexts(change FileChangeDto, newVersion []DiffLineDto) (oldTexts, newTexts []string) {
	newTexts = make([]string, len(newVersion))
	oldCount := 0
	remember := func(line DiffLineDto) { oldCount = max(oldCount, line.OldNumber) }
	for index, line := range newVersion {
		newTexts[index] = line.Text
		remember(line)
	}
	for _, section := range change.Sections {
		for _, line := range section.Lines {
			remember(line)
		}
	}
	oldTexts = make([]string, oldCount)
	place := func(line DiffLineDto) {
		if line.OldNumber > 0 {
			oldTexts[line.OldNumber-1] = line.Text
		}
	}
	for _, line := range newVersion {
		place(line)
	}
	for _, section := range change.Sections {
		for _, line := range section.Lines {
			place(line)
		}
	}
	return oldTexts, newTexts
}

func linesBetween(newVersion []DiffLineDto, from, to int) []DiffLineDto {
	var lines []DiffLineDto
	for _, line := range newVersion {
		if line.NewNumber >= from && line.NewNumber <= to {
			lines = append(lines, line)
		}
	}
	return lines
}

// countChanges counts the maximal runs of changed lines of a section.
func countChanges(lines []DiffLineDto) int {
	count, inChange := 0, false
	for _, line := range lines {
		changed := line.Kind != LineUnchanged
		if changed && !inChange {
			count++
		}
		inChange = changed
	}
	return count
}

// WithNote puts a note row above the lines.
func (d *FileDocumentDomain) WithNote(text string) *FileDocumentDomain {
	d.notes = append(d.notes, text)
	d.rowsCache = map[bool][]ReviewRowVo{}
	return d
}

// WithWhitespaceNote adds the note a whitespace-only file gets while whitespace is shown.
func (d *FileDocumentDomain) WithWhitespaceNote() *FileDocumentDomain {
	return d.WithNote(noteWhitespaceShown)
}

// Dim makes every line show muted and without bands: the file is gone from the Changes.
func (d *FileDocumentDomain) Dim() {
	d.dimmed = true
	d.rowsCache = map[bool][]ReviewRowVo{}
}

// Expand shows the hidden lines of a fold.
func (d *FileDocumentDomain) Expand(fold FoldVo) {
	if !slices.Contains(d.expanded, fold.FromNew) {
		d.expanded = append(d.expanded, fold.FromNew)
		d.rowsCache = map[bool][]ReviewRowVo{}
	}
}

// Expanded lists the folds that are open, by the first new number they hid.
func (d *FileDocumentDomain) Expanded() []int { return slices.Clone(d.expanded) }

// Restore opens the folds a former reading of this file had open.
func (d *FileDocumentDomain) Restore(expanded []int) {
	d.expanded = slices.Clone(expanded)
	d.rowsCache = map[bool][]ReviewRowVo{}
}

// MaxNumber is the widest line number the document shows; it sets the number column.
func (d *FileDocumentDomain) MaxNumber() int { return d.maxNumber }

// Rows is the document as rows of split or unified view.
func (d *FileDocumentDomain) Rows(split bool) []ReviewRowVo {
	if rows, cached := d.rowsCache[split]; cached {
		return rows
	}
	var rows []ReviewRowVo
	for _, note := range d.notes {
		rows = append(rows, ReviewRowVo{Kind: RowNote, Note: note, ChangeIndex: -1})
	}
	for _, segment := range d.segments {
		if segment.isGap {
			rows = append(rows, d.gapRows(segment, split)...)
		} else {
			rows = append(rows, d.sectionRows(segment, split)...)
		}
	}
	d.rowsCache[split] = rows
	return rows
}

func (d *FileDocumentDomain) gapRows(segment documentSegment, split bool) []ReviewRowVo {
	if len(segment.gap) > foldThreshold && !slices.Contains(d.expanded, segment.gap[0].NewNumber) {
		fold := FoldVo{FromNew: segment.gap[0].NewNumber, ToNew: segment.gap[len(segment.gap)-1].NewNumber, Count: len(segment.gap)}
		return []ReviewRowVo{{Kind: RowFold, Fold: fold, Hidden: segment.gap, ChangeIndex: -1}}
	}
	rows := make([]ReviewRowVo, 0, len(segment.gap))
	for _, line := range segment.gap {
		rows = append(rows, d.unchangedRow(line, segment, split))
	}
	return rows
}

func (d *FileDocumentDomain) sectionRows(segment documentSegment, split bool) []ReviewRowVo {
	var rows []ReviewRowVo
	change := segment.firstChange - 1
	for index := 0; index < len(segment.section); {
		line := segment.section[index]
		if line.Kind == LineUnchanged {
			rows = append(rows, d.unchangedRow(line, segment, split))
			index++
			continue
		}
		var removed, added []DiffLineDto
		for ; index < len(segment.section) && segment.section[index].Kind != LineUnchanged; index++ {
			if segment.section[index].Kind == LineRemoved {
				removed = append(removed, segment.section[index])
			} else {
				added = append(added, segment.section[index])
			}
		}
		change++
		rows = append(rows, d.changeRows(removed, added, change, segment, split)...)
	}
	return rows
}

func (d *FileDocumentDomain) changeRows(removed, added []DiffLineDto, change int, segment documentSegment, split bool) []ReviewRowVo {
	oldLine := func(line DiffLineDto) *ReviewLineDomain {
		return d.line(line, line.OldNumber, segment.oldSpans(line.OldNumber))
	}
	newLine := func(line DiffLineDto) *ReviewLineDomain {
		return d.line(line, line.NewNumber, segment.newSpans(line.NewNumber))
	}
	var rows []ReviewRowVo
	if !split {
		for _, line := range removed {
			rows = append(rows, ReviewRowVo{Kind: RowLine, Left: oldLine(line), ChangeIndex: change})
		}
		for _, line := range added {
			rows = append(rows, ReviewRowVo{Kind: RowLine, Left: newLine(line), ChangeIndex: change})
		}
		return rows
	}
	for index := range max(len(removed), len(added)) {
		row := ReviewRowVo{Kind: RowLine, ChangeIndex: change}
		if index < len(removed) {
			row.Left = oldLine(removed[index])
		}
		if index < len(added) {
			row.Right = newLine(added[index])
		}
		rows = append(rows, row)
	}
	return rows
}

func (d *FileDocumentDomain) unchangedRow(line DiffLineDto, segment documentSegment, split bool) ReviewRowVo {
	newSide := d.line(line, line.NewNumber, segment.newSpans(line.NewNumber))
	if !split {
		return ReviewRowVo{Kind: RowLine, Left: newSide, ChangeIndex: -1}
	}
	return ReviewRowVo{Kind: RowLine, Left: d.line(line, line.OldNumber, segment.oldSpans(line.OldNumber)), Right: newSide, ChangeIndex: -1}
}

func (d *FileDocumentDomain) line(line DiffLineDto, number int, spans []SyntaxSpanVo) *ReviewLineDomain {
	return &ReviewLineDomain{Kind: line.Kind, Number: number, Text: line.Text, ChangedWords: line.ChangedWords, Spans: spans, Dimmed: d.dimmed}
}

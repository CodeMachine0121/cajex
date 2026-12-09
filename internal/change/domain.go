package change

import (
	"path"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/CodeMachine0121/cajex/internal/domainerror"
)

// Refusals a Changes request can end with.
var (
	ErrFileNotChanged      = domainerror.New(domainerror.NotFound, "file not changed")
	ErrLineRangeNotValid   = domainerror.New(domainerror.InvalidArgument, "line range is not valid")
	ErrPathOutsideWorktree = domainerror.New(domainerror.InvalidArgument, "path is not inside the worktree")
)

const (
	// largeFileThreshold is the most changed lines a file may have before its lines must be asked for.
	largeFileThreshold = 5000
	// pairingSimilarityThreshold is the share of visible characters two lines must have in common to be two versions
	// of the same line.
	pairingSimilarityThreshold = 0.5
	// exactPairingCellLimit is the biggest removed × added run that is paired by the best alignment; bigger runs pair
	// line i with line i.
	exactPairingCellLimit = 10_000
	// pairingComparisonBudget is the most token comparisons a whole file may spend on aligning lines: the pairing matrix
	// of a run (visible tokens of every removed line times those of every added line), similarities of in-order pairs and
	// Changed Word ranges all count against it.
	pairingComparisonBudget = 20_000_000
	// exactTokenLimit is the most tokens a line may have on either side to be matched by LCS; longer lines only trim
	// their common start and end.
	exactTokenLimit = 1_000
	// absentFingerprint is the fingerprint of a file that does not exist in the folder.
	absentFingerprint = "absent"
	replacementText   = "�"
)

// ChangeRange is the part of a Worktree's work the Changes cover. The zero value is All.
type ChangeRange int

const (
	// ChangeRangeAll is the Split-off Point to the Worktree folder: saved and uncommitted work together.
	ChangeRangeAll ChangeRange = iota
	// ChangeRangeCommitted is the Split-off Point to the branch's latest commit.
	ChangeRangeCommitted
	// ChangeRangeUncommitted is the branch's latest commit to the Worktree folder.
	ChangeRangeUncommitted
)

// ChangeKind is how a file changed.
type ChangeKind int

const (
	// ChangeKindAdded is a file that did not exist before.
	ChangeKindAdded ChangeKind = iota + 1
	// ChangeKindModified is a file whose content (or mode) changed.
	ChangeKindModified
	// ChangeKindDeleted is a file that no longer exists.
	ChangeKindDeleted
	// ChangeKindRenamed is a file that moved, possibly with changed content.
	ChangeKindRenamed
)

// LineKind tells whether a line of a Changed Section is unchanged, removed or added.
type LineKind int

const (
	// LineKindUnchanged is a line both versions share.
	LineKindUnchanged LineKind = iota + 1
	// LineKindRemoved is a line only the old version has.
	LineKindRemoved
	// LineKindAdded is a line only the new version has.
	LineKindAdded
)

// FilePathVo is a path inside a Worktree folder: relative, slash-separated, already clean.
type FilePathVo struct {
	value string
}

// NewFilePathVo refuses empty, absolute, unclean and escaping paths.
func NewFilePathVo(raw string) (FilePathVo, error) {
	if raw == "" || strings.HasPrefix(raw, "/") || strings.ContainsRune(raw, 0) || path.Clean(raw) != raw ||
		raw == "." || raw == ".." || strings.HasPrefix(raw, "../") {
		return FilePathVo{}, ErrPathOutsideWorktree
	}
	return FilePathVo{value: raw}, nil
}

// String is the path as given.
func (f FilePathVo) String() string {
	return f.value
}

// ViewedMarkDomain is the Developer's tick on one file, and the rule that tells when the tick no longer holds.
type ViewedMarkDomain struct {
	worktreeID  string
	path        string
	fingerprint string
	markedAt    time.Time
}

// NewViewedMarkDomain remembers the file's fingerprint at the moment of ticking.
func NewViewedMarkDomain(worktreeID string, filePath FilePathVo, fingerprint string, markedAt time.Time) ViewedMarkDomain {
	return ViewedMarkDomain{worktreeID: worktreeID, path: filePath.String(), fingerprint: fingerprint, markedAt: markedAt}
}

// State compares the remembered fingerprint with the file's current one: viewed while they match, else changed since viewed.
func (m ViewedMarkDomain) State(currentFingerprint string) (viewed, changedSinceViewed bool) {
	viewed = m.fingerprint == currentFingerprint
	return viewed, !viewed
}

// ToEntity turns the mark into its persisted record.
func (m ViewedMarkDomain) ToEntity() ViewedMark {
	return ViewedMark{WorktreeID: m.worktreeID, Path: m.path, Fingerprint: m.fingerprint, MarkedAt: m.markedAt}
}

// ChangedFileDomain is one listed file seen in one whitespace mode, with its Viewed Mark state.
type ChangedFileDomain struct {
	file               ChangedFileDto
	ignoreWhitespace   bool
	viewed             bool
	changedSinceViewed bool
}

// NewChangedFileDomain combines the git facts of a file with its mark (nil when it has none) and the file's current
// fingerprint.
func NewChangedFileDomain(file ChangedFileDto, ignoreWhitespace bool, mark *ViewedMarkDomain, currentFingerprint string) ChangedFileDomain {
	domain := ChangedFileDomain{file: file, ignoreWhitespace: ignoreWhitespace}
	if mark != nil {
		domain.viewed, domain.changedSinceViewed = mark.State(currentFingerprint)
	}
	return domain
}

// AddedLines is the added line count of the chosen whitespace mode; binary files count 0.
func (c ChangedFileDomain) AddedLines() int {
	switch {
	case c.file.Binary:
		return 0
	case c.ignoreWhitespace:
		return c.file.AddedLinesIgnoringWhitespace
	}
	return c.file.AddedLines
}

// RemovedLines is the removed line count of the chosen whitespace mode; binary files count 0.
func (c ChangedFileDomain) RemovedLines() int {
	switch {
	case c.file.Binary:
		return 0
	case c.ignoreWhitespace:
		return c.file.RemovedLinesIgnoringWhitespace
	}
	return c.file.RemovedLines
}

// ChangedLines is added plus removed lines of the chosen whitespace mode.
func (c ChangedFileDomain) ChangedLines() int {
	return c.AddedLines() + c.RemovedLines()
}

// IsWhitespaceOnly tells a text file that has line changes with whitespace shown and none with it ignored.
func (c ChangedFileDomain) IsWhitespaceOnly() bool {
	return !c.file.Binary &&
		c.file.AddedLines+c.file.RemovedLines > 0 &&
		c.file.AddedLinesIgnoringWhitespace+c.file.RemovedLinesIgnoringWhitespace == 0
}

// IsLarge tells a text file with more changed lines than a reader is shown unasked.
func (c ChangedFileDomain) IsLarge() bool {
	return !c.file.Binary && c.ChangedLines() > largeFileThreshold
}

// IsViewed tells whether the file's Viewed Mark still holds.
func (c ChangedFileDomain) IsViewed() bool {
	return c.viewed
}

// ToDto shows the file as callers see it.
func (c ChangedFileDomain) ToDto() ChangedFileViewDto {
	return ChangedFileViewDto{
		Kind:               c.file.Kind,
		Path:               c.file.Path,
		OldPath:            c.file.OldPath,
		Binary:             c.file.Binary,
		OldSize:            c.file.OldSize,
		NewSize:            c.file.NewSize,
		AddedLines:         c.AddedLines(),
		RemovedLines:       c.RemovedLines(),
		WhitespaceOnly:     c.IsWhitespaceOnly(),
		Large:              c.IsLarge(),
		Viewed:             c.viewed,
		ChangedSinceViewed: c.changedSinceViewed,
	}
}

// ChangeListDomain is every listed file, in path order, and the totals over them.
type ChangeListDomain struct {
	files []ChangedFileDomain
}

// NewChangeListDomain orders the files by path (byte order).
func NewChangeListDomain(files []ChangedFileDomain) ChangeListDomain {
	ordered := slices.Clone(files)
	slices.SortStableFunc(ordered, func(a, b ChangedFileDomain) int { return strings.Compare(a.file.Path, b.file.Path) })
	return ChangeListDomain{files: ordered}
}

// ToDto shows the files with their totals; lines left counts the changed lines of the files not viewed.
func (l ChangeListDomain) ToDto() ChangeListDto {
	list := ChangeListDto{Files: make([]ChangedFileViewDto, 0, len(l.files)), FileCount: len(l.files)}
	for _, file := range l.files {
		list.Files = append(list.Files, file.ToDto())
		list.AddedLines += file.AddedLines()
		list.RemovedLines += file.RemovedLines()
		if file.IsViewed() {
			list.ViewedCount++
		} else {
			list.LinesLeft += file.ChangedLines()
		}
	}
	return list
}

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
		oldNumber, newNumber := hunk.OldStart, hunk.NewStart
		lines := make([]DiffLineDto, 0, len(hunk.Lines))
		for _, raw := range hunk.Lines {
			line := DiffLineDto{Kind: raw.Kind, Text: raw.Text, NoFinalNewline: raw.NoFinalNewline}
			if raw.Kind != LineKindAdded {
				line.OldNumber = oldNumber
				oldNumber++
			}
			if raw.Kind != LineKindRemoved {
				line.NewNumber = newNumber
				newNumber++
			}
			lines = append(lines, line)
		}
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
		pairs = bestPairs(removedLines, addedLines, r.ignoreWhitespace)
	}
	for _, pair := range pairs {
		oldRanges, newRanges := NewChangedWordsDomainOfLines(removedLines[pair.removed], addedLines[pair.added], r.ignoreWhitespace, r.budget).Ranges()
		r.removed[pair.removed].ChangedWords = oldRanges
		r.added[pair.added].ChangedWords = newRanges
	}
}

// bestPairs aligns the removed and added lines in order so the sum of the similarities of the pairs, each at least
// pairingSimilarityThreshold, is the highest.
func bestPairs(removedLines, addedLines []LineVo, ignoreWhitespace bool) []linePair {
	similarity := func(removedIndex, addedIndex int) float64 {
		return NewChangedWordsDomainOfLines(removedLines[removedIndex], addedLines[addedIndex], ignoreWhitespace, nil).Similarity()
	}
	rows, columns := len(removedLines), len(addedLines)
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

// numberedLine says how a line of the new version is numbered in the old one.
type numberedLine struct {
	kind      LineKind
	oldNumber int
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

	inHunks := map[int]numberedLine{}
	for _, hunk := range f.hunks {
		oldNumber, newNumber := hunk.OldStart, hunk.NewStart
		for _, raw := range hunk.Lines {
			switch raw.Kind {
			case LineKindUnchanged:
				inHunks[newNumber] = numberedLine{kind: LineKindUnchanged, oldNumber: oldNumber}
				oldNumber++
				newNumber++
			case LineKindRemoved:
				oldNumber++
			case LineKindAdded:
				inHunks[newNumber] = numberedLine{kind: LineKindAdded}
				newNumber++
			}
		}
	}

	lines := []DiffLineDto{}
	for number := from; number <= min(to, len(texts)); number++ {
		numbered, inHunk := inHunks[number]
		if !inHunk {
			// The new version has more lines than the old one by the net growth of the hunks that end before this line.
			shift := 0
			for _, hunk := range f.hunks {
				newEnd := hunk.NewStart + hunk.NewCount - 1
				if hunk.NewCount == 0 {
					newEnd = hunk.NewStart
				}
				if newEnd < number {
					shift += hunk.NewCount - hunk.OldCount
				}
			}
			numbered = numberedLine{kind: LineKindUnchanged, oldNumber: number - shift}
		}
		line := DiffLineDto{
			Kind:           numbered.kind,
			OldNumber:      numbered.oldNumber,
			NewNumber:      number,
			Text:           strings.ToValidUTF8(texts[number-1], replacementText),
			NoFinalNewline: number == len(texts) && !lastLineHasBreak,
		}
		lines = append(lines, line)
	}
	return lines, nil
}

// token is one word, whitespace run or single character of a line, with its byte offsets. Its weight is the number of
// runes it counts when lines are compared: whitespace counts nothing.
type token struct {
	text       string
	start      int
	end        int
	weight     int
	whitespace bool
}

// LineVo is one line's text cut into tokens: words (letters, digits, underscores), runs of whitespace, and every other
// character on its own.
type LineVo struct {
	tokens  []token
	visible []token
}

// NewLineVo cuts the text into tokens.
func NewLineVo(text string) LineVo {
	line := LineVo{}
	for offset := 0; offset < len(text); {
		first, size := utf8.DecodeRuneInString(text[offset:])
		end := offset + size
		switch {
		case isWordRune(first):
			for end < len(text) {
				next, nextSize := utf8.DecodeRuneInString(text[end:])
				if !isWordRune(next) {
					break
				}
				end += nextSize
			}
		case isSpaceRune(first):
			for end < len(text) {
				next, nextSize := utf8.DecodeRuneInString(text[end:])
				if !isSpaceRune(next) {
					break
				}
				end += nextSize
			}
		}
		current := token{text: text[offset:end], start: offset, end: end, whitespace: isSpaceRune(first)}
		if !current.whitespace {
			current.weight = utf8.RuneCountInString(current.text)
			line.visible = append(line.visible, current)
		}
		line.tokens = append(line.tokens, current)
		offset = end
	}
	return line
}

func isWordRune(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_'
}

func isSpaceRune(r rune) bool {
	return r == ' ' || r == '\t' || r == '\r'
}

// ChangedWordsDomain is the words that differ between two versions of one line.
type ChangedWordsDomain struct {
	old              LineVo
	new              LineVo
	ignoreWhitespace bool
	budget           *ComparisonBudgetDomain
}

// NewChangedWordsDomain compares two lines' texts; with ignoreWhitespace a difference in whitespace is never a Changed Word.
func NewChangedWordsDomain(oldText, newText string, ignoreWhitespace bool) ChangedWordsDomain {
	return NewChangedWordsDomainOfLines(NewLineVo(oldText), NewLineVo(newText), ignoreWhitespace, nil)
}

// NewChangedWordsDomainOfLines compares two lines that are already cut into tokens. Without a budget (nil) the lines are
// always aligned exactly; with one, they are aligned exactly only while the file can still afford it, else by their
// common start and end.
func NewChangedWordsDomainOfLines(old, new LineVo, ignoreWhitespace bool, budget *ComparisonBudgetDomain) ChangedWordsDomain {
	return ChangedWordsDomain{old: old, new: new, ignoreWhitespace: ignoreWhitespace, budget: budget}
}

// affords tells whether aligning the two token lists exactly is within the budget.
func (c ChangedWordsDomain) affords(oldTokens, newTokens []token) bool {
	return c.budget == nil || c.budget.Spend(len(oldTokens)*len(newTokens))
}

// Similarity is twice the visible characters the lines share (by the alignment that shares the most) divided by all
// their visible characters; two lines without visible characters are alike, one without is not. It never depends on the
// whitespace setting.
func (c ChangedWordsDomain) Similarity() float64 {
	oldMatched, _ := matchTokens(c.old.visible, c.new.visible, c.affords(c.old.visible, c.new.visible))
	oldRunes, newRunes, matchedRunes := weightOf(c.old.visible), weightOf(c.new.visible), 0
	for index, matched := range oldMatched {
		if matched {
			matchedRunes += c.old.visible[index].weight
		}
	}
	switch {
	case oldRunes+newRunes == 0:
		return 1
	case oldRunes == 0 || newRunes == 0:
		return 0
	}
	return 2 * float64(matchedRunes) / float64(oldRunes+newRunes)
}

// Ranges is the changed stretches of the old line and of the new line, in UTF-8 byte offsets. Tokens outside the
// alignment are changed; whitespace between two changed tokens is marked with them in both whitespace settings, while
// whitespace that differs alone is a Changed Word only when whitespace is shown.
func (c ChangedWordsDomain) Ranges() (oldRanges, newRanges []WordRangeDto) {
	if c.ignoreWhitespace {
		oldMatched, newMatched := matchTokens(c.old.visible, c.new.visible, c.affords(c.old.visible, c.new.visible))
		return rangesOf(c.old.tokens, markChanged(c.old.tokens, spreadMatches(c.old.tokens, oldMatched), true)),
			rangesOf(c.new.tokens, markChanged(c.new.tokens, spreadMatches(c.new.tokens, newMatched), true))
	}
	oldMatched, newMatched := matchTokens(c.old.tokens, c.new.tokens, c.affords(c.old.tokens, c.new.tokens))
	return rangesOf(c.old.tokens, markChanged(c.old.tokens, oldMatched, false)),
		rangesOf(c.new.tokens, markChanged(c.new.tokens, newMatched, false))
}

// spreadMatches maps matches found among the visible tokens back onto all tokens; whitespace tokens stay unmatched.
func spreadMatches(tokens []token, visibleMatched []bool) []bool {
	matched, visibleIndex := make([]bool, len(tokens)), 0
	for index, t := range tokens {
		if !t.whitespace {
			matched[index] = visibleMatched[visibleIndex]
			visibleIndex++
		}
	}
	return matched
}

func weightOf(tokens []token) int {
	total := 0
	for _, t := range tokens {
		total += t.weight
	}
	return total
}

// matchTokens returns which tokens of each side belong to the alignment that shares the most runes (whitespace tokens
// weigh nothing but still align). Unless exact is set, or when a line has too many tokens, only the common start and
// end are matched.
func matchTokens(oldTokens, newTokens []token, exact bool) (oldMatched, newMatched []bool) {
	oldMatched, newMatched = make([]bool, len(oldTokens)), make([]bool, len(newTokens))
	prefix := 0
	for prefix < min(len(oldTokens), len(newTokens)) && oldTokens[prefix].text == newTokens[prefix].text {
		oldMatched[prefix], newMatched[prefix] = true, true
		prefix++
	}
	suffix := 0
	for suffix < min(len(oldTokens), len(newTokens))-prefix &&
		oldTokens[len(oldTokens)-1-suffix].text == newTokens[len(newTokens)-1-suffix].text {
		oldMatched[len(oldTokens)-1-suffix], newMatched[len(newTokens)-1-suffix] = true, true
		suffix++
	}
	if !exact || len(oldTokens) > exactTokenLimit || len(newTokens) > exactTokenLimit {
		return oldMatched, newMatched
	}

	oldMiddle, newMiddle := oldTokens[prefix:len(oldTokens)-suffix], newTokens[prefix:len(newTokens)-suffix]
	// shared[row*width+column] is the most runes oldMiddle[row:] and newMiddle[column:] can share.
	width := len(newMiddle) + 1
	shared := make([]int32, (len(oldMiddle)+1)*width)
	for row := len(oldMiddle) - 1; row >= 0; row-- {
		for column := len(newMiddle) - 1; column >= 0; column-- {
			if oldMiddle[row].text == newMiddle[column].text {
				shared[row*width+column] = shared[(row+1)*width+column+1] + int32(oldMiddle[row].weight)
			} else {
				shared[row*width+column] = max(shared[(row+1)*width+column], shared[row*width+column+1])
			}
		}
	}
	for row, column := 0, 0; row < len(oldMiddle) && column < len(newMiddle); {
		switch {
		case oldMiddle[row].text == newMiddle[column].text:
			oldMatched[prefix+row], newMatched[prefix+column] = true, true
			row++
			column++
		case shared[(row+1)*width+column] > shared[row*width+column+1]:
			row++
		case shared[(row+1)*width+column] < shared[row*width+column+1]:
			column++
		case oldMiddle[row].whitespace && !newMiddle[column].whitespace:
			// Equal alignments: keep the whitespace aligned and let the word be the changed one.
			column++
		default:
			row++
		}
	}
	return oldMatched, newMatched
}

// markChanged marks every token outside the alignment (whitespace only when whitespace is shown), then the whitespace
// token that lies between two marked tokens.
func markChanged(tokens []token, matched []bool, ignoreWhitespace bool) []bool {
	marked := make([]bool, len(tokens))
	for index, t := range tokens {
		marked[index] = !matched[index] && (!ignoreWhitespace || !t.whitespace)
	}
	for index := 1; index < len(tokens)-1; index++ {
		if tokens[index].whitespace && !marked[index] && marked[index-1] && marked[index+1] {
			marked[index] = true
		}
	}
	return marked
}

// rangesOf merges neighbouring marked tokens into byte ranges.
func rangesOf(tokens []token, marked []bool) []WordRangeDto {
	ranges := []WordRangeDto{}
	for index, t := range tokens {
		if !marked[index] {
			continue
		}
		if last := len(ranges) - 1; last >= 0 && ranges[last].End == t.start {
			ranges[last].End = t.end
			continue
		}
		ranges = append(ranges, WordRangeDto{Start: t.start, End: t.end})
	}
	return ranges
}

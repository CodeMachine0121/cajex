package change

import (
	"path"
	"slices"
	"strings"
	"time"

	"github.com/CodeMachine0121/cajex/internal/domainerror"
)

// Refusals a Changes request can end with.
var (
	ErrFileNotChanged      = domainerror.New(domainerror.NotFound, "file not changed")
	ErrLineRangeNotValid   = domainerror.New(domainerror.InvalidArgument, "line range is not valid")
	ErrMarkedByDeveloper   = domainerror.New(domainerror.PermissionDenied, "marked by the Developer")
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

// MarkerVo is who sets or withdraws a Viewed Mark: an agent, or the Developer when AgentID is empty.
type MarkerVo struct {
	AgentID   string
	AgentName string
}

// IsDeveloper tells the Developer from an agent.
func (m MarkerVo) IsDeveloper() bool {
	return m.AgentID == ""
}

// ViewedMarkDomain is the tick of the Developer or of an agent on one file, and the rule that tells when the tick no longer holds.
type ViewedMarkDomain struct {
	worktreeID  string
	path        string
	fingerprint string
	markedAt    time.Time
	marker      MarkerVo
}

// NewViewedMarkDomain remembers the file's fingerprint at the moment of ticking.
func NewViewedMarkDomain(worktreeID string, filePath FilePathVo, fingerprint string, markedAt time.Time, marker MarkerVo) ViewedMarkDomain {
	return ViewedMarkDomain{worktreeID: worktreeID, path: filePath.String(), fingerprint: fingerprint, markedAt: markedAt, marker: marker}
}

// State compares the remembered fingerprint with the file's current one: viewed while they match, else changed since viewed.
func (m ViewedMarkDomain) State(currentFingerprint string) (viewed, changedSinceViewed bool) {
	viewed = m.fingerprint == currentFingerprint
	return viewed, !viewed
}

// CanBeReplacedBy tells whether the marker may set its own mark instead: the Developer always, an agent only where the
// Developer has none.
func (m ViewedMarkDomain) CanBeReplacedBy(marker MarkerVo) bool {
	return marker.IsDeveloper() || !m.marker.IsDeveloper()
}

// CanBeWithdrawnBy refuses an agent that would withdraw the Developer's mark.
func (m ViewedMarkDomain) CanBeWithdrawnBy(marker MarkerVo) error {
	if !m.CanBeReplacedBy(marker) {
		return ErrMarkedByDeveloper.Reworded(m.path + " was " + ErrMarkedByDeveloper.Error())
	}
	return nil
}

// ToEntity turns the mark into its persisted record.
func (m ViewedMarkDomain) ToEntity() ViewedMark {
	return ViewedMark{WorktreeID: m.worktreeID, Path: m.path, Fingerprint: m.fingerprint, MarkedAt: m.markedAt, AgentID: m.marker.AgentID, AgentName: m.marker.AgentName}
}

// ViewedMarksDomain is a Worktree's Viewed Marks by path, with the current fingerprint of the marked files.
type ViewedMarksDomain struct {
	marks        map[string]ViewedMarkDomain
	fingerprints map[string]string
}

// NewViewedMarksDomain wraps the marks by path and the marked files' current fingerprints by path.
func NewViewedMarksDomain(marks map[string]ViewedMarkDomain, fingerprints map[string]string) ViewedMarksDomain {
	return ViewedMarksDomain{marks: marks, fingerprints: fingerprints}
}

// ChangedFile is the listed file seen in the whitespace mode, with the state of its Viewed Mark, if it has one.
func (v ViewedMarksDomain) ChangedFile(file ChangedFileDto, ignoreWhitespace bool) ChangedFileDomain {
	var mark *ViewedMarkDomain
	if found, marked := v.marks[file.Path]; marked {
		mark = &found
	}
	return NewChangedFileDomain(file, ignoreWhitespace, mark, v.fingerprints[file.Path])
}

// ChangedFileDomain is one listed file seen in one whitespace mode, with its Viewed Mark state.
type ChangedFileDomain struct {
	file               ChangedFileDto
	ignoreWhitespace   bool
	viewed             bool
	changedSinceViewed bool
	viewedByAgent      string
}

// NewChangedFileDomain combines the git facts of a file with its mark (nil when it has none) and the file's current
// fingerprint.
func NewChangedFileDomain(file ChangedFileDto, ignoreWhitespace bool, mark *ViewedMarkDomain, currentFingerprint string) ChangedFileDomain {
	domain := ChangedFileDomain{file: file, ignoreWhitespace: ignoreWhitespace}
	if mark == nil {
		return domain
	}
	holds, changed := mark.State(currentFingerprint)
	switch {
	case mark.marker.IsDeveloper():
		domain.viewed, domain.changedSinceViewed = holds, changed
	case holds:
		domain.viewedByAgent = mark.marker.AgentName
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

// IsViewed tells whether the Developer's Viewed Mark on the file still holds; an agent's mark is not their progress.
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
		ViewedByAgent:      c.viewedByAgent,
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

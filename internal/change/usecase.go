package change

import (
	"context"
	"time"

	"github.com/CodeMachine0121/cajex/internal/worktree"
)

// ChangeUseCase answers a Worktree's Changes and keeps its Viewed Marks.
type ChangeUseCase struct {
	projects  IProjectReader
	worktrees IWorktreeReader
	proxy     IWorktreeProxy
	marks     IViewedMarkRepository
	now       func() time.Time
}

// NewChangeUseCase creates the use case around its outside dependencies; now is the clock Viewed Marks are stamped with.
func NewChangeUseCase(projects IProjectReader, worktrees IWorktreeReader, proxy IWorktreeProxy, marks IViewedMarkRepository, now func() time.Time) *ChangeUseCase {
	return &ChangeUseCase{projects: projects, worktrees: worktrees, proxy: proxy, marks: marks, now: now}
}

// resolve finds the Worktree of the named Project; one of another Project, or whose folder is gone, is unknown.
func (u *ChangeUseCase) resolve(ctx context.Context, projectReference, worktreeID string) (worktree.WorktreeDto, error) {
	owner, err := u.projects.Get(ctx, projectReference)
	if err != nil {
		return worktree.WorktreeDto{}, err
	}
	found, err := u.worktrees.Get(ctx, worktreeID)
	if err != nil {
		return worktree.WorktreeDto{}, err
	}
	if found.RepositoryPath != owner.RootPath || !u.proxy.PathExists(ctx, found.CheckoutPath) {
		return worktree.WorktreeDto{}, worktree.ErrWorktreeNotFound
	}
	return found, nil
}

func (q ChangeQueryDto) toGit(found worktree.WorktreeDto) GitChangeQueryDto {
	return GitChangeQueryDto{CheckoutPath: found.CheckoutPath, BaseBranch: found.BaseBranch, Range: q.Range, IgnoreWhitespace: q.IgnoreWhitespace}
}

// markedFiles returns the Viewed Marks of the Worktree by path, and the current fingerprint of each marked path among paths.
func (u *ChangeUseCase) markedFiles(ctx context.Context, found worktree.WorktreeDto, paths []string) (map[string]ViewedMarkDomain, map[string]string, error) {
	records, err := u.marks.ListByWorktree(ctx, found.WorktreeID)
	if err != nil {
		return nil, nil, err
	}
	byPath := make(map[string]ViewedMarkDomain, len(records))
	for _, record := range records {
		byPath[record.Path] = record.ToDomain()
	}
	markedPaths := []string{}
	for _, path := range paths {
		if _, marked := byPath[path]; marked {
			markedPaths = append(markedPaths, path)
		}
	}
	if len(markedPaths) == 0 {
		return byPath, map[string]string{}, nil
	}
	fingerprints, err := u.proxy.Fingerprints(ctx, found.CheckoutPath, markedPaths)
	return byPath, fingerprints, err
}

func fileDomain(file ChangedFileDto, ignoreWhitespace bool, marks map[string]ViewedMarkDomain, fingerprints map[string]string) ChangedFileDomain {
	var mark *ViewedMarkDomain
	if found, marked := marks[file.Path]; marked {
		mark = &found
	}
	return NewChangedFileDomain(file, ignoreWhitespace, mark, fingerprints[file.Path])
}

// ListChanges lists the files the Worktree changed in the Range, with totals.
func (u *ChangeUseCase) ListChanges(ctx context.Context, query ChangeQueryDto) (ChangeListDto, error) {
	found, err := u.resolve(ctx, query.Project, query.WorktreeID)
	if err != nil {
		return ChangeListDto{}, err
	}
	files, err := u.proxy.ListChangedFiles(ctx, query.toGit(found))
	if err != nil {
		return ChangeListDto{}, err
	}
	paths := make([]string, 0, len(files))
	for _, file := range files {
		paths = append(paths, file.Path)
	}
	marks, fingerprints, err := u.markedFiles(ctx, found, paths)
	if err != nil {
		return ChangeListDto{}, err
	}
	domains := make([]ChangedFileDomain, 0, len(files))
	for _, file := range files {
		domains = append(domains, fileDomain(file, query.IgnoreWhitespace, marks, fingerprints))
	}
	return NewChangeListDomain(domains).ToDto(), nil
}

// GetFileChange returns one changed file with its Changed Sections. Binary files, large files nobody asked the lines
// of, and files with no line change in the whitespace mode come without sections.
func (u *ChangeUseCase) GetFileChange(ctx context.Context, query FileChangeQueryDto) (FileChangeDto, error) {
	found, err := u.resolve(ctx, query.Project, query.WorktreeID)
	if err != nil {
		return FileChangeDto{}, err
	}
	path, err := NewFilePathVo(query.Path)
	if err != nil {
		return FileChangeDto{}, err
	}
	diff, err := u.proxy.ReadFileDiff(ctx, GitFileQueryDto{GitChangeQueryDto: query.toGit(found), Path: path.String()})
	if err != nil {
		return FileChangeDto{}, err
	}
	marks, fingerprints, err := u.markedFiles(ctx, found, []string{diff.File.Path})
	if err != nil {
		return FileChangeDto{}, err
	}
	file := fileDomain(diff.File, query.IgnoreWhitespace, marks, fingerprints)
	answer := FileChangeDto{File: file.ToDto(), Sections: []ChangedSectionDto{}}
	switch {
	case diff.File.Binary:
	case file.IsLarge() && !query.IncludeLarge:
		answer.LinesWithheld = true
	default:
		answer.Sections = NewFileDiffDomain(diff.Hunks, query.IgnoreWhitespace).Sections()
	}
	return answer, nil
}

// GetUnchangedLines returns lines FromLine to ToLine of the file's new version, each with its old number; a binary
// file has no lines.
func (u *ChangeUseCase) GetUnchangedLines(ctx context.Context, query UnchangedLinesQueryDto) ([]DiffLineDto, error) {
	found, err := u.resolve(ctx, query.Project, query.WorktreeID)
	if err != nil {
		return nil, err
	}
	path, err := NewFilePathVo(query.Path)
	if err != nil {
		return nil, err
	}
	diff, err := u.proxy.ReadFileDiff(ctx, GitFileQueryDto{GitChangeQueryDto: query.toGit(found), Path: path.String(), WithNewContent: true})
	if err != nil {
		return nil, err
	}
	if diff.File.Binary {
		diff.Hunks, diff.NewContent = nil, nil
	}
	return NewFileDiffDomain(diff.Hunks, query.IgnoreWhitespace).UnchangedLines(diff.NewContent, query.FromLine, query.ToLine)
}

// MarkViewed ticks the file off, remembering its content as it is in the Worktree folder now.
func (u *ChangeUseCase) MarkViewed(ctx context.Context, query ViewedMarkQueryDto) error {
	found, err := u.resolve(ctx, query.Project, query.WorktreeID)
	if err != nil {
		return err
	}
	path, err := NewFilePathVo(query.Path)
	if err != nil {
		return err
	}
	fingerprints, err := u.proxy.Fingerprints(ctx, found.CheckoutPath, []string{path.String()})
	if err != nil {
		return err
	}
	entity := NewViewedMarkDomain(found.WorktreeID, path, fingerprints[path.String()], u.now()).ToEntity()
	return u.marks.Save(ctx, &entity)
}

// UnmarkViewed withdraws the file's tick; a file without one stays as it is.
func (u *ChangeUseCase) UnmarkViewed(ctx context.Context, query ViewedMarkQueryDto) error {
	found, err := u.resolve(ctx, query.Project, query.WorktreeID)
	if err != nil {
		return err
	}
	path, err := NewFilePathVo(query.Path)
	if err != nil {
		return err
	}
	return u.marks.Delete(ctx, found.WorktreeID, path.String())
}

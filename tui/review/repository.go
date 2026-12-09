package review

import "context"

// IChangeProxy reads a Worktree's Changes and stores Viewed Marks.
type IChangeProxy interface {
	ListChanges(ctx context.Context, query ChangeQueryDto) (ChangeListDto, error)
	// GetFileChange returns the file's Changed Sections; Lines are withheld for a Large File unless IncludeLarge.
	GetFileChange(ctx context.Context, query FileChangeQueryDto) (FileChangeDto, error)
	// GetNewVersion returns every line of the file's new version, each with its new number and, for unchanged lines,
	// its old number.
	GetNewVersion(ctx context.Context, query FileChangeQueryDto) ([]DiffLineDto, error)
	MarkViewed(ctx context.Context, query ViewedQueryDto) error
	UnmarkViewed(ctx context.Context, query ViewedQueryDto) error
}

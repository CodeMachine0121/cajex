package client

import (
	"context"
	"errors"
	"math"
	"sync"
	"time"

	"connectrpc.com/connect"

	changev1 "github.com/CodeMachine0121/cajex/gen/cajex/change/v1"
	"github.com/CodeMachine0121/cajex/internal/utilities/rpcerror"
	"github.com/CodeMachine0121/cajex/tui/review"
	"github.com/CodeMachine0121/cajex/tui/window"
)

const (
	changeListTimeout = 5 * time.Second
	changeFileTimeout = 10 * time.Second
	// changeCountsTimeout is the one deadline the worktree lists of a ChangeCounts call share.
	changeCountsTimeout = 2 * time.Second
	// changeCountsInFlight is how many worktree lists one ChangeCounts call keeps asking for at the same time.
	changeCountsInFlight = 4
)

var (
	changeRanges = map[review.ChangeRangeVo]changev1.ChangeRange{
		review.ChangeRangeAll:         changev1.ChangeRange_CHANGE_RANGE_ALL,
		review.ChangeRangeCommitted:   changev1.ChangeRange_CHANGE_RANGE_COMMITTED,
		review.ChangeRangeUncommitted: changev1.ChangeRange_CHANGE_RANGE_UNCOMMITTED,
	}
	changeKinds = map[changev1.ChangeKind]review.ChangeKindVo{
		changev1.ChangeKind_CHANGE_KIND_ADDED:    review.ChangeKindAdded,
		changev1.ChangeKind_CHANGE_KIND_MODIFIED: review.ChangeKindModified,
		changev1.ChangeKind_CHANGE_KIND_DELETED:  review.ChangeKindDeleted,
		changev1.ChangeKind_CHANGE_KIND_RENAMED:  review.ChangeKindRenamed,
	}
	lineKinds = map[changev1.LineKind]review.LineKindVo{
		changev1.LineKind_LINE_KIND_UNCHANGED: review.LineUnchanged,
		changev1.LineKind_LINE_KIND_REMOVED:   review.LineRemoved,
		changev1.LineKind_LINE_KIND_ADDED:     review.LineAdded,
	}
)

func (p *DaemonProxy) ListChanges(ctx context.Context, query review.ChangeQueryDto) (review.ChangeListDto, error) {
	ctx, cancel := context.WithTimeout(ctx, changeListTimeout)
	defer cancel()
	listed, err := p.changes.ListChanges(ctx, connect.NewRequest(&changev1.ListChangesRequest{
		Project: query.ProjectID, WorktreeId: query.WorktreeID, Range: changeRanges[query.Range], IgnoreWhitespace: query.IgnoreWhitespace,
	}))
	if err != nil {
		return review.ChangeListDto{}, rpcerror.FromClient(err)
	}
	list := review.ChangeListDto{
		FileCount: int(listed.Msg.GetFileCount()), AddedLines: int(listed.Msg.GetAddedLines()), RemovedLines: int(listed.Msg.GetRemovedLines()),
		ViewedCount: int(listed.Msg.GetViewedCount()), LinesLeft: int(listed.Msg.GetLinesLeft()),
	}
	for _, file := range listed.Msg.GetFiles() {
		list.Files = append(list.Files, toChangedFileDto(file))
	}
	return list, nil
}

// ChangeCounts asks for every worktree's Changes (range All: committed, uncommitted and new files, whitespace counted)
// at the same time (at most changeCountsInFlight at once) under one deadline, so a slow worktree never keeps the others
// from being counted, and keeps their line totals: the same numbers the Review page shows. A worktree that cannot be
// listed in time is left out; only a lost Daemon fails the call.
func (p *DaemonProxy) ChangeCounts(ctx context.Context, projectID string, worktreeIDs []string) (map[string]window.ChangeCountsVo, error) {
	ctx, cancel := context.WithTimeout(ctx, changeCountsTimeout)
	defer cancel()
	var (
		mutex       sync.Mutex
		waiting     sync.WaitGroup
		unreachable error
		slots       = make(chan struct{}, changeCountsInFlight)
	)
	counts := make(map[string]window.ChangeCountsVo, len(worktreeIDs))
	for _, worktreeID := range worktreeIDs {
		waiting.Go(func() {
			slots <- struct{}{}
			defer func() { <-slots }()
			listed, err := p.changes.ListChanges(ctx, connect.NewRequest(&changev1.ListChangesRequest{
				Project: projectID, WorktreeId: worktreeID, Range: changev1.ChangeRange_CHANGE_RANGE_ALL,
			}))
			mutex.Lock()
			defer mutex.Unlock()
			if err != nil {
				if translated := rpcerror.FromClient(err); errors.Is(translated, rpcerror.ErrUnreachable) {
					unreachable = translated
				}
				return
			}
			counts[worktreeID] = window.ChangeCountsVo{Added: int(listed.Msg.GetAddedLines()), Removed: int(listed.Msg.GetRemovedLines())}
		})
	}
	waiting.Wait()
	if unreachable != nil {
		return nil, unreachable
	}
	return counts, nil
}

func (p *DaemonProxy) GetFileChange(ctx context.Context, query review.FileChangeQueryDto) (review.FileChangeDto, error) {
	ctx, cancel := context.WithTimeout(ctx, changeFileTimeout)
	defer cancel()
	fetched, err := p.changes.GetFileChange(ctx, connect.NewRequest(&changev1.GetFileChangeRequest{
		Project: query.ProjectID, WorktreeId: query.WorktreeID, Path: query.Path, Range: changeRanges[query.Range],
		IgnoreWhitespace: query.IgnoreWhitespace, IncludeLarge: query.IncludeLarge,
	}))
	if err != nil {
		return review.FileChangeDto{}, rpcerror.FromClient(err)
	}
	change := review.FileChangeDto{File: toChangedFileDto(fetched.Msg.GetFile()), LinesWithheld: fetched.Msg.GetLinesWithheld()}
	for _, section := range fetched.Msg.GetSections() {
		change.Sections = append(change.Sections, review.ChangedSectionDto{
			OldStart: int(section.GetOldStart()), OldCount: int(section.GetOldCount()),
			NewStart: int(section.GetNewStart()), NewCount: int(section.GetNewCount()),
			Lines: toDiffLineDtos(section.GetLines()),
		})
	}
	return change, nil
}

func (p *DaemonProxy) GetNewVersion(ctx context.Context, query review.FileChangeQueryDto) ([]review.DiffLineDto, error) {
	ctx, cancel := context.WithTimeout(ctx, changeFileTimeout)
	defer cancel()
	fetched, err := p.changes.GetUnchangedLines(ctx, connect.NewRequest(&changev1.GetUnchangedLinesRequest{
		Project: query.ProjectID, WorktreeId: query.WorktreeID, Path: query.Path, Range: changeRanges[query.Range],
		IgnoreWhitespace: query.IgnoreWhitespace, FromLine: 1, ToLine: math.MaxInt32,
	}))
	if err != nil {
		return nil, rpcerror.FromClient(err)
	}
	return toDiffLineDtos(fetched.Msg.GetLines()), nil
}

func (p *DaemonProxy) MarkViewed(ctx context.Context, query review.ViewedQueryDto) error {
	ctx, cancel := context.WithTimeout(ctx, changeListTimeout)
	defer cancel()
	_, err := p.changes.MarkViewed(ctx, connect.NewRequest(&changev1.MarkViewedRequest{
		Project: query.ProjectID, WorktreeId: query.WorktreeID, Path: query.Path,
	}))
	return rpcerror.FromClient(err)
}

func (p *DaemonProxy) UnmarkViewed(ctx context.Context, query review.ViewedQueryDto) error {
	ctx, cancel := context.WithTimeout(ctx, changeListTimeout)
	defer cancel()
	_, err := p.changes.UnmarkViewed(ctx, connect.NewRequest(&changev1.UnmarkViewedRequest{
		Project: query.ProjectID, WorktreeId: query.WorktreeID, Path: query.Path,
	}))
	return rpcerror.FromClient(err)
}

func toChangedFileDto(file *changev1.ChangedFile) review.ChangedFileDto {
	dto := review.ChangedFileDto{
		Path: file.GetPath(), OldPath: file.GetOldPath(), Kind: changeKinds[file.GetKind()], Binary: file.GetBinary(),
		AddedLines: int(file.GetAddedLines()), RemovedLines: int(file.GetRemovedLines()), WhitespaceOnly: file.GetWhitespaceOnly(),
		Large: file.GetLarge(), Viewed: file.GetViewed(), ChangedSinceViewed: file.GetChangedSinceViewed(),
		ViewedByAgent: file.GetViewedByAgent(),
	}
	if file.OldSize != nil {
		size := file.GetOldSize()
		dto.OldSize = &size
	}
	if file.NewSize != nil {
		size := file.GetNewSize()
		dto.NewSize = &size
	}
	return dto
}

func toDiffLineDtos(lines []*changev1.DiffLine) []review.DiffLineDto {
	dtos := make([]review.DiffLineDto, 0, len(lines))
	for _, line := range lines {
		dto := review.DiffLineDto{
			Kind: lineKinds[line.GetKind()], OldNumber: int(line.GetOldNumber()), NewNumber: int(line.GetNewNumber()),
			Text: line.GetText(), NoFinalNewline: line.GetNoFinalNewline(),
		}
		for _, word := range line.GetChangedWords() {
			dto.ChangedWords = append(dto.ChangedWords, review.WordRangeDto{Start: int(word.GetStart()), End: int(word.GetEnd())})
		}
		dtos = append(dtos, dto)
	}
	return dtos
}

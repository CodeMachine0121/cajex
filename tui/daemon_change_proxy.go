package tui

import (
	"context"
	"math"
	"time"

	"connectrpc.com/connect"

	changev1 "github.com/CodeMachine0121/cajex/gen/cajex/change/v1"
)

const (
	changeListTimeout = 5 * time.Second
	changeFileTimeout = 10 * time.Second
)

var (
	changeRanges = map[ChangeRangeVo]changev1.ChangeRange{
		ChangeRangeAll:         changev1.ChangeRange_CHANGE_RANGE_ALL,
		ChangeRangeCommitted:   changev1.ChangeRange_CHANGE_RANGE_COMMITTED,
		ChangeRangeUncommitted: changev1.ChangeRange_CHANGE_RANGE_UNCOMMITTED,
	}
	changeKinds = map[changev1.ChangeKind]ChangeKindVo{
		changev1.ChangeKind_CHANGE_KIND_ADDED:    ChangeKindAdded,
		changev1.ChangeKind_CHANGE_KIND_MODIFIED: ChangeKindModified,
		changev1.ChangeKind_CHANGE_KIND_DELETED:  ChangeKindDeleted,
		changev1.ChangeKind_CHANGE_KIND_RENAMED:  ChangeKindRenamed,
	}
	lineKinds = map[changev1.LineKind]LineKindVo{
		changev1.LineKind_LINE_KIND_UNCHANGED: LineUnchanged,
		changev1.LineKind_LINE_KIND_REMOVED:   LineRemoved,
		changev1.LineKind_LINE_KIND_ADDED:     LineAdded,
	}
)

func (p *DaemonProxy) ListChanges(ctx context.Context, query ChangeQueryDto) (ChangeListDto, error) {
	ctx, cancel := context.WithTimeout(ctx, changeListTimeout)
	defer cancel()
	listed, err := p.changes.ListChanges(ctx, connect.NewRequest(&changev1.ListChangesRequest{
		Project: query.ProjectID, WorktreeId: query.WorktreeID, Range: changeRanges[query.Range], IgnoreWhitespace: query.IgnoreWhitespace,
	}))
	if err != nil {
		return ChangeListDto{}, p.translate(err)
	}
	list := ChangeListDto{
		FileCount: int(listed.Msg.GetFileCount()), AddedLines: int(listed.Msg.GetAddedLines()), RemovedLines: int(listed.Msg.GetRemovedLines()),
		ViewedCount: int(listed.Msg.GetViewedCount()), LinesLeft: int(listed.Msg.GetLinesLeft()),
	}
	for _, file := range listed.Msg.GetFiles() {
		list.Files = append(list.Files, toChangedFileDto(file))
	}
	return list, nil
}

func (p *DaemonProxy) GetFileChange(ctx context.Context, query FileChangeQueryDto) (FileChangeDto, error) {
	ctx, cancel := context.WithTimeout(ctx, changeFileTimeout)
	defer cancel()
	fetched, err := p.changes.GetFileChange(ctx, connect.NewRequest(&changev1.GetFileChangeRequest{
		Project: query.ProjectID, WorktreeId: query.WorktreeID, Path: query.Path, Range: changeRanges[query.Range],
		IgnoreWhitespace: query.IgnoreWhitespace, IncludeLarge: query.IncludeLarge,
	}))
	if err != nil {
		return FileChangeDto{}, p.translate(err)
	}
	change := FileChangeDto{File: toChangedFileDto(fetched.Msg.GetFile()), LinesWithheld: fetched.Msg.GetLinesWithheld()}
	for _, section := range fetched.Msg.GetSections() {
		change.Sections = append(change.Sections, ChangedSectionDto{
			OldStart: int(section.GetOldStart()), OldCount: int(section.GetOldCount()),
			NewStart: int(section.GetNewStart()), NewCount: int(section.GetNewCount()),
			Lines: toDiffLineDtos(section.GetLines()),
		})
	}
	return change, nil
}

func (p *DaemonProxy) GetNewVersion(ctx context.Context, query FileChangeQueryDto) ([]DiffLineDto, error) {
	ctx, cancel := context.WithTimeout(ctx, changeFileTimeout)
	defer cancel()
	fetched, err := p.changes.GetUnchangedLines(ctx, connect.NewRequest(&changev1.GetUnchangedLinesRequest{
		Project: query.ProjectID, WorktreeId: query.WorktreeID, Path: query.Path, Range: changeRanges[query.Range],
		IgnoreWhitespace: query.IgnoreWhitespace, FromLine: 1, ToLine: math.MaxInt32,
	}))
	if err != nil {
		return nil, p.translate(err)
	}
	return toDiffLineDtos(fetched.Msg.GetLines()), nil
}

func (p *DaemonProxy) MarkViewed(ctx context.Context, query ViewedQueryDto) error {
	ctx, cancel := context.WithTimeout(ctx, changeListTimeout)
	defer cancel()
	_, err := p.changes.MarkViewed(ctx, connect.NewRequest(&changev1.MarkViewedRequest{
		Project: query.ProjectID, WorktreeId: query.WorktreeID, Path: query.Path,
	}))
	return p.translate(err)
}

func (p *DaemonProxy) UnmarkViewed(ctx context.Context, query ViewedQueryDto) error {
	ctx, cancel := context.WithTimeout(ctx, changeListTimeout)
	defer cancel()
	_, err := p.changes.UnmarkViewed(ctx, connect.NewRequest(&changev1.UnmarkViewedRequest{
		Project: query.ProjectID, WorktreeId: query.WorktreeID, Path: query.Path,
	}))
	return p.translate(err)
}

func toChangedFileDto(file *changev1.ChangedFile) ChangedFileDto {
	dto := ChangedFileDto{
		Path: file.GetPath(), OldPath: file.GetOldPath(), Kind: changeKinds[file.GetKind()], Binary: file.GetBinary(),
		AddedLines: int(file.GetAddedLines()), RemovedLines: int(file.GetRemovedLines()), WhitespaceOnly: file.GetWhitespaceOnly(),
		Large: file.GetLarge(), Viewed: file.GetViewed(), ChangedSinceViewed: file.GetChangedSinceViewed(),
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

func toDiffLineDtos(lines []*changev1.DiffLine) []DiffLineDto {
	dtos := make([]DiffLineDto, 0, len(lines))
	for _, line := range lines {
		dto := DiffLineDto{
			Kind: lineKinds[line.GetKind()], OldNumber: int(line.GetOldNumber()), NewNumber: int(line.GetNewNumber()),
			Text: line.GetText(), NoFinalNewline: line.GetNoFinalNewline(),
		}
		for _, word := range line.GetChangedWords() {
			dto.ChangedWords = append(dto.ChangedWords, WordRangeDto{Start: int(word.GetStart()), End: int(word.GetEnd())})
		}
		dtos = append(dtos, dto)
	}
	return dtos
}

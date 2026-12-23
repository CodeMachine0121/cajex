package change

import (
	"context"
	"net/http"
	"time"

	"connectrpc.com/connect"

	changev1 "github.com/CodeMachine0121/cajex/gen/cajex/change/v1"
	"github.com/CodeMachine0121/cajex/gen/cajex/change/v1/changev1connect"
	"github.com/CodeMachine0121/cajex/internal/authorization"
	"github.com/CodeMachine0121/cajex/internal/utilities/rpcerror"
)

var wireRanges = map[changev1.ChangeRange]ChangeRange{
	changev1.ChangeRange_CHANGE_RANGE_UNSPECIFIED: ChangeRangeAll,
	changev1.ChangeRange_CHANGE_RANGE_ALL:         ChangeRangeAll,
	changev1.ChangeRange_CHANGE_RANGE_COMMITTED:   ChangeRangeCommitted,
	changev1.ChangeRange_CHANGE_RANGE_UNCOMMITTED: ChangeRangeUncommitted,
}

var wireKinds = map[ChangeKind]changev1.ChangeKind{
	ChangeKindAdded:    changev1.ChangeKind_CHANGE_KIND_ADDED,
	ChangeKindModified: changev1.ChangeKind_CHANGE_KIND_MODIFIED,
	ChangeKindDeleted:  changev1.ChangeKind_CHANGE_KIND_DELETED,
	ChangeKindRenamed:  changev1.ChangeKind_CHANGE_KIND_RENAMED,
}

var wireLineKinds = map[LineKind]changev1.LineKind{
	LineKindUnchanged: changev1.LineKind_LINE_KIND_UNCHANGED,
	LineKindRemoved:   changev1.LineKind_LINE_KIND_REMOVED,
	LineKindAdded:     changev1.LineKind_LINE_KIND_ADDED,
}

// ToProto is the wire shape of the listed file.
func (d ChangedFileViewDto) ToProto() *changev1.ChangedFile {
	return &changev1.ChangedFile{
		Path:               d.Path,
		OldPath:            d.OldPath,
		Kind:               wireKinds[d.Kind],
		Binary:             d.Binary,
		OldSize:            d.OldSize,
		NewSize:            d.NewSize,
		AddedLines:         int32(d.AddedLines),
		RemovedLines:       int32(d.RemovedLines),
		WhitespaceOnly:     d.WhitespaceOnly,
		Large:              d.Large,
		Viewed:             d.Viewed,
		ChangedSinceViewed: d.ChangedSinceViewed,
		ViewedByAgent:      d.ViewedByAgent,
	}
}

// ToProto is the wire shape of the list with its totals.
func (d ChangeListDto) ToProto() *changev1.ListChangesResponse {
	files := make([]*changev1.ChangedFile, 0, len(d.Files))
	for _, file := range d.Files {
		files = append(files, file.ToProto())
	}
	return &changev1.ListChangesResponse{
		Files:        files,
		FileCount:    int32(d.FileCount),
		AddedLines:   int32(d.AddedLines),
		RemovedLines: int32(d.RemovedLines),
		ViewedCount:  int32(d.ViewedCount),
		LinesLeft:    int32(d.LinesLeft),
	}
}

// ToProto is the wire shape of the line.
func (d DiffLineDto) ToProto() *changev1.DiffLine {
	words := make([]*changev1.WordRange, 0, len(d.ChangedWords))
	for _, word := range d.ChangedWords {
		words = append(words, &changev1.WordRange{Start: int32(word.Start), End: int32(word.End)})
	}
	return &changev1.DiffLine{
		Kind:           wireLineKinds[d.Kind],
		OldNumber:      int32(d.OldNumber),
		NewNumber:      int32(d.NewNumber),
		Text:           d.Text,
		ChangedWords:   words,
		NoFinalNewline: d.NoFinalNewline,
	}
}

// ToProto is the wire shape of the section with its lines.
func (d ChangedSectionDto) ToProto() *changev1.ChangedSection {
	lines := make([]*changev1.DiffLine, 0, len(d.Lines))
	for _, line := range d.Lines {
		lines = append(lines, line.ToProto())
	}
	return &changev1.ChangedSection{
		OldStart: int32(d.OldStart),
		OldCount: int32(d.OldCount),
		NewStart: int32(d.NewStart),
		NewCount: int32(d.NewCount),
		Lines:    lines,
	}
}

// ToProto is the wire shape of the file with its sections.
func (d FileChangeDto) ToProto() *changev1.GetFileChangeResponse {
	sections := make([]*changev1.ChangedSection, 0, len(d.Sections))
	for _, section := range d.Sections {
		sections = append(sections, section.ToProto())
	}
	return &changev1.GetFileChangeResponse{File: d.File.ToProto(), Sections: sections, LinesWithheld: d.LinesWithheld}
}

// Deps is everything Register needs from the composition root.
type Deps struct {
	ProjectReader        IProjectReader
	WorktreeReader       IWorktreeReader
	AgentReader          IAgentReader
	WorktreeProxy        IWorktreeProxy
	ViewedMarkRepository IViewedMarkRepository
}

// Handler serves the Connect-RPC change service.
type Handler struct {
	useCase *ChangeUseCase
}

// NewHandler creates the handler around its use case.
func NewHandler(useCase *ChangeUseCase) *Handler {
	return &Handler{useCase: useCase}
}

// ListChanges lists the files a Worktree changed.
func (h *Handler) ListChanges(ctx context.Context, request *connect.Request[changev1.ListChangesRequest]) (*connect.Response[changev1.ListChangesResponse], error) {
	if err := authorization.RequireWorktreeInReach(ctx, request.Msg.GetWorktreeId()); err != nil {
		return nil, err
	}
	list, err := h.useCase.ListChanges(ctx, ChangeQueryDto{
		Project:          request.Msg.GetProject(),
		WorktreeID:       request.Msg.GetWorktreeId(),
		CallerAgentID:    authorization.CallerFromContext(ctx).AgentID,
		Range:            wireRanges[request.Msg.GetRange()],
		IgnoreWhitespace: request.Msg.GetIgnoreWhitespace(),
	})
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(list.ToProto()), nil
}

// GetFileChange returns one changed file with its Changed Sections.
func (h *Handler) GetFileChange(ctx context.Context, request *connect.Request[changev1.GetFileChangeRequest]) (*connect.Response[changev1.GetFileChangeResponse], error) {
	if err := authorization.RequireWorktreeInReach(ctx, request.Msg.GetWorktreeId()); err != nil {
		return nil, err
	}
	file, err := h.useCase.GetFileChange(ctx, FileChangeQueryDto{
		ChangeQueryDto: ChangeQueryDto{
			Project:          request.Msg.GetProject(),
			WorktreeID:       request.Msg.GetWorktreeId(),
			CallerAgentID:    authorization.CallerFromContext(ctx).AgentID,
			Range:            wireRanges[request.Msg.GetRange()],
			IgnoreWhitespace: request.Msg.GetIgnoreWhitespace(),
		},
		Path:         request.Msg.GetPath(),
		IncludeLarge: request.Msg.GetIncludeLarge(),
	})
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(file.ToProto()), nil
}

// GetUnchangedLines returns a range of lines of a changed file's new version.
func (h *Handler) GetUnchangedLines(ctx context.Context, request *connect.Request[changev1.GetUnchangedLinesRequest]) (*connect.Response[changev1.GetUnchangedLinesResponse], error) {
	if err := authorization.RequireWorktreeInReach(ctx, request.Msg.GetWorktreeId()); err != nil {
		return nil, err
	}
	lines, err := h.useCase.GetUnchangedLines(ctx, UnchangedLinesQueryDto{
		ChangeQueryDto: ChangeQueryDto{
			Project:          request.Msg.GetProject(),
			WorktreeID:       request.Msg.GetWorktreeId(),
			CallerAgentID:    authorization.CallerFromContext(ctx).AgentID,
			Range:            wireRanges[request.Msg.GetRange()],
			IgnoreWhitespace: request.Msg.GetIgnoreWhitespace(),
		},
		Path:     request.Msg.GetPath(),
		FromLine: int(request.Msg.GetFromLine()),
		ToLine:   int(request.Msg.GetToLine()),
	})
	if err != nil {
		return nil, err
	}
	wire := make([]*changev1.DiffLine, 0, len(lines))
	for _, line := range lines {
		wire = append(wire, line.ToProto())
	}
	return connect.NewResponse(&changev1.GetUnchangedLinesResponse{Lines: wire}), nil
}

// MarkViewed ticks a file off.
func (h *Handler) MarkViewed(ctx context.Context, request *connect.Request[changev1.MarkViewedRequest]) (*connect.Response[changev1.MarkViewedResponse], error) {
	if err := authorization.RequireWorktreeInReach(ctx, request.Msg.GetWorktreeId()); err != nil {
		return nil, err
	}
	err := h.useCase.MarkViewed(ctx, ViewedMarkQueryDto{
		Project: request.Msg.GetProject(), WorktreeID: request.Msg.GetWorktreeId(), Path: request.Msg.GetPath(),
		CallerAgentID: authorization.CallerFromContext(ctx).AgentID,
	})
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&changev1.MarkViewedResponse{}), nil
}

// UnmarkViewed withdraws a file's tick.
func (h *Handler) UnmarkViewed(ctx context.Context, request *connect.Request[changev1.UnmarkViewedRequest]) (*connect.Response[changev1.UnmarkViewedResponse], error) {
	if err := authorization.RequireWorktreeInReach(ctx, request.Msg.GetWorktreeId()); err != nil {
		return nil, err
	}
	err := h.useCase.UnmarkViewed(ctx, ViewedMarkQueryDto{
		Project: request.Msg.GetProject(), WorktreeID: request.Msg.GetWorktreeId(), Path: request.Msg.GetPath(),
		CallerAgentID: authorization.CallerFromContext(ctx).AgentID,
	})
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&changev1.UnmarkViewedResponse{}), nil
}

// Register mounts the change service on the mux.
func Register(mux *http.ServeMux, deps Deps) {
	useCase := NewChangeUseCase(deps.ProjectReader, deps.WorktreeReader, deps.AgentReader, deps.WorktreeProxy, deps.ViewedMarkRepository, time.Now)
	path, handler := changev1connect.NewChangeServiceHandler(NewHandler(useCase),
		connect.WithInterceptors(rpcerror.NewErrorMappingInterceptor()))
	mux.Handle(path, handler)
}

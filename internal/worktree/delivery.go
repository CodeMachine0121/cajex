package worktree

import (
	"context"
	"net/http"

	"connectrpc.com/connect"

	worktreev1 "github.com/CodeMachine0121/cajex/gen/cajex/worktree/v1"
	"github.com/CodeMachine0121/cajex/gen/cajex/worktree/v1/worktreev1connect"
	"github.com/CodeMachine0121/cajex/internal/authorization"
	"github.com/CodeMachine0121/cajex/internal/utilities/rpcerror"
)

// ToProto is the wire shape of the worktree.
func (d WorktreeDto) ToProto() *worktreev1.Worktree {
	return &worktreev1.Worktree{
		WorktreeId:      d.WorktreeID,
		RepositoryPath:  d.RepositoryPath,
		OwnerName:       d.OwnerName,
		Branch:          d.Branch,
		BaseBranch:      d.BaseBranch,
		CheckoutPath:    d.CheckoutPath,
		ProjectId:       d.ProjectID,
		RepositoryPlace: d.RepositoryPlace,
		BranchOrigin:    d.BranchOrigin,
	}
}

var mergeOutcomes = map[MergeOutcome]worktreev1.MergeOutcome{
	MergeOutcomeMerged:   worktreev1.MergeOutcome_MERGE_OUTCOME_MERGED,
	MergeOutcomeConflict: worktreev1.MergeOutcome_MERGE_OUTCOME_CONFLICT,
}

// ToProto is the wire shape of the merge answer.
func (d MergeResultDto) ToProto() *worktreev1.MergeWorktreeResponse {
	return &worktreev1.MergeWorktreeResponse{
		Outcome:          mergeOutcomes[d.Outcome],
		BaseBranch:       d.BaseBranch,
		MergedCommit:     d.MergedCommitID,
		ConflictingPaths: d.ConflictingPaths,
		Removed:          d.Removed,
	}
}

// ToProto is the wire shape of the file change.
func (d FileChangeDto) ToProto() *worktreev1.FileChange {
	return &worktreev1.FileChange{
		Path:         d.Path,
		AddedLines:   int32(d.AddedLines),
		RemovedLines: int32(d.RemovedLines),
		Binary:       d.Binary,
	}
}

// ToProto is the wire shape of the removal request.
func (d RemovalRequestDto) ToProto() *worktreev1.RemovalRequest {
	return &worktreev1.RemovalRequest{
		RequestId: d.RequestID, Worktree: d.Worktree.ToProto(), AgentId: d.AgentID, AgentName: d.AgentName,
		LostFiles: d.Loss.Files(), LosesUnmergedCommits: d.Loss.HasUnmergedCommits(), RequestedAtUnixMilli: d.RequestedAt.UnixMilli(),
	}
}

// Deps is everything Register needs from the composition root.
type Deps struct {
	WorktreeRepository  IWorktreeRepository
	WorktreeProxy       IWorktreeProxy
	AgentPresenceReader IAgentPresenceReader
	// AgentReader names the agents that ask for a removal.
	AgentReader   IAgentReader
	ProjectLister IProjectLister
	ProjectReader IProjectReader
	// WorktreeHome is the folder new worktrees are kept in, links resolved.
	WorktreeHome string
}

// Handler serves the Connect-RPC worktree service.
type Handler struct {
	useCase  *WorktreeUseCase
	removals *RemovalRequestUseCase
}

// NewHandler creates the handler around its use cases.
func NewHandler(useCase *WorktreeUseCase, removals *RemovalRequestUseCase) *Handler {
	return &Handler{useCase: useCase, removals: removals}
}

// CreateWorktree cuts a new worktree of the Project Repository that holds the folder asked for.
func (h *Handler) CreateWorktree(ctx context.Context, request *connect.Request[worktreev1.CreateWorktreeRequest]) (*connect.Response[worktreev1.CreateWorktreeResponse], error) {
	dto, err := h.useCase.CreateAtPlace(ctx, CreateAtPlaceDto{
		Folder: request.Msg.GetRepositoryPath(), OwnerName: request.Msg.GetOwnerName(),
		Branch: request.Msg.GetBranch(), BaseBranch: request.Msg.GetBaseBranch(),
	})
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&worktreev1.CreateWorktreeResponse{Worktree: dto.ToProto()}), nil
}

// ListWorktrees lists the worktrees of one Project (preferred) or of one repository.
func (h *Handler) ListWorktrees(ctx context.Context, request *connect.Request[worktreev1.ListWorktreesRequest]) (*connect.Response[worktreev1.ListWorktreesResponse], error) {
	list := func() ([]WorktreeDto, error) { return h.useCase.List(ctx, request.Msg.GetRepositoryPath()) }
	if reference := request.Msg.GetProject(); reference != "" {
		list = func() ([]WorktreeDto, error) { return h.useCase.ListOfProject(ctx, reference) }
	}
	dtos, err := list()
	if err != nil {
		return nil, err
	}
	worktrees := make([]*worktreev1.Worktree, 0, len(dtos))
	for _, dto := range dtos {
		worktrees = append(worktrees, dto.ToProto())
	}
	return connect.NewResponse(&worktreev1.ListWorktreesResponse{Worktrees: worktrees}), nil
}

// RemoveWorktree removes one worktree: at once for the Developer; for an agent, one of its Project once the Developer
// approves.
func (h *Handler) RemoveWorktree(ctx context.Context, request *connect.Request[worktreev1.RemoveWorktreeRequest]) (*connect.Response[worktreev1.RemoveWorktreeResponse], error) {
	worktreeID, force := request.Msg.GetWorktreeId(), request.Msg.GetForce()
	if caller := authorization.CallerFromContext(ctx); caller.Kind != authorization.CallerKindDeveloper {
		projectID, err := h.useCase.ProjectIDOf(ctx, worktreeID)
		if err != nil {
			return nil, err
		}
		if err := authorization.RequireWorktreeInProject(ctx, projectID); err != nil {
			return nil, err
		}
		if err := h.removals.Remove(ctx, AskRemovalDto{WorktreeID: worktreeID, Force: force, AgentID: caller.AgentID}); err != nil {
			return nil, err
		}
		return connect.NewResponse(&worktreev1.RemoveWorktreeResponse{}), nil
	}
	if err := h.useCase.Remove(ctx, RemoveWorktreeDto{WorktreeID: worktreeID, Force: force}); err != nil {
		return nil, err
	}
	return connect.NewResponse(&worktreev1.RemoveWorktreeResponse{}), nil
}

// ListRemovalRequests lists the removals that wait for the Developer.
func (h *Handler) ListRemovalRequests(ctx context.Context, _ *connect.Request[worktreev1.ListRemovalRequestsRequest]) (*connect.Response[worktreev1.ListRemovalRequestsResponse], error) {
	if err := authorization.RequireDeveloper(ctx); err != nil {
		return nil, err
	}
	response := &worktreev1.ListRemovalRequestsResponse{}
	for _, waiting := range h.removals.Waiting() {
		response.Requests = append(response.Requests, waiting.ToProto())
	}
	return connect.NewResponse(response), nil
}

// AnswerRemovalRequest approves or refuses a waiting removal.
func (h *Handler) AnswerRemovalRequest(ctx context.Context, request *connect.Request[worktreev1.AnswerRemovalRequestRequest]) (*connect.Response[worktreev1.AnswerRemovalRequestResponse], error) {
	if err := authorization.RequireDeveloper(ctx); err != nil {
		return nil, err
	}
	if err := h.removals.Answer(AnswerRemovalDto{RequestID: request.Msg.GetRequestId(), Approved: request.Msg.GetApproved()}); err != nil {
		return nil, err
	}
	return connect.NewResponse(&worktreev1.AnswerRemovalRequestResponse{}), nil
}

// MergeWorktree merges one worktree into its base branch. An agent's removal afterwards waits for the Developer.
func (h *Handler) MergeWorktree(ctx context.Context, request *connect.Request[worktreev1.MergeWorktreeRequest]) (*connect.Response[worktreev1.MergeWorktreeResponse], error) {
	approvedBaseBranch, err := authorization.RequireMergeInReach(ctx, request.Msg.GetWorktreeId())
	if err != nil {
		return nil, err
	}
	dto := MergeWorktreeDto{
		WorktreeID:         request.Msg.GetWorktreeId(),
		Message:            request.Msg.GetMessage(),
		ApprovedBaseBranch: approvedBaseBranch,
	}
	caller, merge := authorization.CallerFromContext(ctx), h.useCase.Merge
	switch {
	case !request.Msg.GetRemove():
	case caller.Kind == authorization.CallerKindDeveloper:
		merge = h.useCase.MergeAndRemove
	default:
		merge = func(ctx context.Context, dto MergeWorktreeDto) (MergeResultDto, error) {
			return h.removals.MergeAndRemove(ctx, caller.AgentID, dto)
		}
	}
	result, err := merge(ctx, dto)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(result.ToProto()), nil
}

// DiffWorktree summarises what one worktree changed.
func (h *Handler) DiffWorktree(ctx context.Context, request *connect.Request[worktreev1.DiffWorktreeRequest]) (*connect.Response[worktreev1.DiffWorktreeResponse], error) {
	if err := authorization.RequireWorktreeInReach(ctx, request.Msg.GetWorktreeId()); err != nil {
		return nil, err
	}
	changes, err := h.useCase.Diff(ctx, request.Msg.GetWorktreeId())
	if err != nil {
		return nil, err
	}
	files := make([]*worktreev1.FileChange, 0, len(changes))
	for _, change := range changes {
		files = append(files, change.ToProto())
	}
	return connect.NewResponse(&worktreev1.DiffWorktreeResponse{Files: files}), nil
}

// Register mounts the worktree service on the mux and returns the use cases, so the composition root can hand the first to
// the clean-up job and stop the second.
func Register(mux *http.ServeMux, deps Deps) (*WorktreeUseCase, *RemovalRequestUseCase) {
	useCase := NewWorktreeUseCase(deps.WorktreeRepository, deps.WorktreeProxy, deps.AgentPresenceReader, deps.ProjectLister,
		deps.ProjectReader, NewWorktreeHomeDomain(deps.WorktreeHome))
	removals := NewRemovalRequestUseCase(useCase, deps.AgentReader, RemovalPatience)
	path, handler := worktreev1connect.NewWorktreeServiceHandler(NewHandler(useCase, removals),
		connect.WithInterceptors(rpcerror.NewErrorMappingInterceptor()))
	mux.Handle(path, handler)
	return useCase, removals
}

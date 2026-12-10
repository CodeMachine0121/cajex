package worktree

import (
	"context"
	"errors"
	"net/http"
	"path/filepath"

	"connectrpc.com/connect"

	worktreev1 "github.com/CodeMachine0121/cajex/gen/cajex/worktree/v1"
	"github.com/CodeMachine0121/cajex/gen/cajex/worktree/v1/worktreev1connect"
	"github.com/CodeMachine0121/cajex/internal/authorization"
	"github.com/CodeMachine0121/cajex/internal/project"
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

// Deps is everything Register needs from the composition root.
type Deps struct {
	WorktreeRepository  IWorktreeRepository
	WorktreeProxy       IWorktreeProxy
	AgentPresenceReader IAgentPresenceReader
	ProjectLister       IProjectLister
	ProjectReader       IProjectReader
	// WorktreeHome is the folder new worktrees are kept in, links resolved.
	WorktreeHome string
}

// Handler serves the Connect-RPC worktree service.
type Handler struct {
	useCase  *WorktreeUseCase
	projects IProjectReader
}

// NewHandler creates the handler around its use case and the Projects it finds places in.
func NewHandler(useCase *WorktreeUseCase, projects IProjectReader) *Handler {
	return &Handler{useCase: useCase, projects: projects}
}

// CreateWorktree cuts a new worktree of the Project Repository that holds the folder asked for.
func (h *Handler) CreateWorktree(ctx context.Context, request *connect.Request[worktreev1.CreateWorktreeRequest]) (*connect.Response[worktreev1.CreateWorktreeResponse], error) {
	folder := request.Msg.GetRepositoryPath()
	if !filepath.IsAbs(folder) {
		return nil, ErrRepositoryPathNotAbsolute
	}
	owner, err := h.projects.ContainingProject(ctx, folder)
	if errors.Is(err, project.ErrProjectNotFound) {
		return nil, ErrNotInProject
	}
	if err != nil {
		return nil, err
	}
	place, err := h.projects.Locate(ctx, project.LocatePlaceDto{ProjectID: owner.ProjectID, Place: folder})
	if err != nil {
		return nil, err
	}
	dto, err := h.useCase.Create(ctx, CreateWorktreeDto{
		ProjectID:       place.ProjectID,
		ProjectName:     place.ProjectName,
		RepositoryPath:  place.RepositoryFolder,
		RepositoryPlace: place.RepositoryPlace,
		OwnerName:       request.Msg.GetOwnerName(),
		Branch:          request.Msg.GetBranch(),
		BaseBranch:      request.Msg.GetBaseBranch(),
	})
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&worktreev1.CreateWorktreeResponse{Worktree: dto.ToProto()}), nil
}

// ListWorktrees lists the worktrees of one Project (preferred) or of one repository.
func (h *Handler) ListWorktrees(ctx context.Context, request *connect.Request[worktreev1.ListWorktreesRequest]) (*connect.Response[worktreev1.ListWorktreesResponse], error) {
	dtos, err := []WorktreeDto(nil), error(nil)
	if reference := request.Msg.GetProject(); reference != "" {
		owner, getErr := h.projects.Get(ctx, reference)
		if getErr != nil {
			return nil, getErr
		}
		dtos, err = h.useCase.ListByProject(ctx, owner.ProjectID)
	} else {
		dtos, err = h.useCase.List(ctx, request.Msg.GetRepositoryPath())
	}
	if err != nil {
		return nil, err
	}
	worktrees := make([]*worktreev1.Worktree, 0, len(dtos))
	for _, dto := range dtos {
		worktrees = append(worktrees, dto.ToProto())
	}
	return connect.NewResponse(&worktreev1.ListWorktreesResponse{Worktrees: worktrees}), nil
}

// RemoveWorktree removes one worktree.
func (h *Handler) RemoveWorktree(ctx context.Context, request *connect.Request[worktreev1.RemoveWorktreeRequest]) (*connect.Response[worktreev1.RemoveWorktreeResponse], error) {
	if err := authorization.RequireWorktreeInReach(ctx, request.Msg.GetWorktreeId()); err != nil {
		return nil, err
	}
	err := h.useCase.Remove(ctx, RemoveWorktreeDto{
		WorktreeID: request.Msg.GetWorktreeId(),
		Force:      request.Msg.GetForce(),
	})
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&worktreev1.RemoveWorktreeResponse{}), nil
}

// MergeWorktree merges one worktree into its base branch.
func (h *Handler) MergeWorktree(ctx context.Context, request *connect.Request[worktreev1.MergeWorktreeRequest]) (*connect.Response[worktreev1.MergeWorktreeResponse], error) {
	approvedBaseBranch, err := authorization.RequireMergeInReach(ctx, request.Msg.GetWorktreeId())
	if err != nil {
		return nil, err
	}
	result, err := h.useCase.Merge(ctx, MergeWorktreeDto{
		WorktreeID:         request.Msg.GetWorktreeId(),
		Message:            request.Msg.GetMessage(),
		Remove:             request.Msg.GetRemove(),
		ApprovedBaseBranch: approvedBaseBranch,
	})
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

// Register mounts the worktree service on the mux and returns the use case, so the composition root can hand it to the
// clean-up job.
func Register(mux *http.ServeMux, deps Deps) *WorktreeUseCase {
	useCase := NewWorktreeUseCase(deps.WorktreeRepository, deps.WorktreeProxy, deps.AgentPresenceReader, deps.ProjectLister,
		NewWorktreeHomeDomain(deps.WorktreeHome))
	path, handler := worktreev1connect.NewWorktreeServiceHandler(NewHandler(useCase, deps.ProjectReader),
		connect.WithInterceptors(rpcerror.NewErrorMappingInterceptor()))
	mux.Handle(path, handler)
	return useCase
}

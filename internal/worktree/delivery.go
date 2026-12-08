package worktree

import (
	"context"
	"net/http"

	"connectrpc.com/connect"

	worktreev1 "github.com/CodeMachine0121/cajex/gen/cajex/worktree/v1"
	"github.com/CodeMachine0121/cajex/gen/cajex/worktree/v1/worktreev1connect"
	"github.com/CodeMachine0121/cajex/internal/utilities/rpcerror"
)

// ToProto is the wire shape of the worktree.
func (d WorktreeDto) ToProto() *worktreev1.Worktree {
	return &worktreev1.Worktree{
		WorktreeId:     d.WorktreeID,
		RepositoryPath: d.RepositoryPath,
		OwnerName:      d.OwnerName,
		Branch:         d.Branch,
		BaseBranch:     d.BaseBranch,
		CheckoutPath:   d.CheckoutPath,
	}
}

// Deps is everything Register needs from the composition root.
type Deps struct {
	WorktreeRepository IWorktreeRepository
	WorktreeProxy      IWorktreeProxy
}

// Handler serves the Connect-RPC worktree service.
type Handler struct {
	useCase *WorktreeUseCase
}

// NewHandler creates the handler around its use case.
func NewHandler(useCase *WorktreeUseCase) *Handler {
	return &Handler{useCase: useCase}
}

// CreateWorktree cuts a new worktree.
func (h *Handler) CreateWorktree(ctx context.Context, request *connect.Request[worktreev1.CreateWorktreeRequest]) (*connect.Response[worktreev1.CreateWorktreeResponse], error) {
	dto, err := h.useCase.Create(ctx, CreateWorktreeDto{
		RepositoryPath: request.Msg.GetRepositoryPath(),
		OwnerName:      request.Msg.GetOwnerName(),
		BaseBranch:     request.Msg.GetBaseBranch(),
	})
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&worktreev1.CreateWorktreeResponse{Worktree: dto.ToProto()}), nil
}

// ListWorktrees lists the worktrees of one repository.
func (h *Handler) ListWorktrees(ctx context.Context, request *connect.Request[worktreev1.ListWorktreesRequest]) (*connect.Response[worktreev1.ListWorktreesResponse], error) {
	dtos, err := h.useCase.List(ctx, request.Msg.GetRepositoryPath())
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
	err := h.useCase.Remove(ctx, RemoveWorktreeDto{
		WorktreeID: request.Msg.GetWorktreeId(),
		Force:      request.Msg.GetForce(),
	})
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&worktreev1.RemoveWorktreeResponse{}), nil
}

// Register mounts the worktree service on the mux and returns the use case, so the composition root can hand it to the
// clean-up job.
func Register(mux *http.ServeMux, deps Deps) *WorktreeUseCase {
	useCase := NewWorktreeUseCase(deps.WorktreeRepository, deps.WorktreeProxy)
	path, handler := worktreev1connect.NewWorktreeServiceHandler(NewHandler(useCase),
		connect.WithInterceptors(rpcerror.NewErrorMappingInterceptor()))
	mux.Handle(path, handler)
	return useCase
}

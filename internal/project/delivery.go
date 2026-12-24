package project

import (
	"context"
	"net/http"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/types/known/timestamppb"

	projectv1 "github.com/CodeMachine0121/cajex/gen/cajex/project/v1"
	"github.com/CodeMachine0121/cajex/gen/cajex/project/v1/projectv1connect"
	"github.com/CodeMachine0121/cajex/internal/utilities/rpcerror"
)

// Deps is everything Register needs from the composition root.
type Deps struct {
	ProjectRepository IProjectRepository
	RepositoryProxy   IRepositoryProxy
	// WorktreeHome is the folder worktrees are kept in, links resolved.
	WorktreeHome string
}

// Handler serves the Connect-RPC project service.
type Handler struct {
	useCase *ProjectUseCase
}

// NewHandler creates the handler around its use case.
func NewHandler(useCase *ProjectUseCase) *Handler {
	return &Handler{useCase: useCase}
}

// ToProto converts the Project as shown to clients into its wire form.
func (d ProjectDto) ToProto() *projectv1.Project {
	wire := &projectv1.Project{ProjectId: d.ProjectID, Name: d.Name, RootPath: d.RootPath, Open: d.IsOpen, CurrentBranch: d.CurrentBranch}
	if d.IsOpen {
		wire.OpenedAt = timestamppb.New(d.OpenedAt)
	}
	return wire
}

// RegisterProject registers a folder as a Project.
func (h *Handler) RegisterProject(ctx context.Context, request *connect.Request[projectv1.RegisterProjectRequest]) (*connect.Response[projectv1.RegisterProjectResponse], error) {
	dto, err := h.useCase.Register(ctx, RegisterProjectDto{Path: request.Msg.GetPath(), Name: request.Msg.Name})
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&projectv1.RegisterProjectResponse{Project: dto.ToProto()}), nil
}

// ListProjects lists Projects ordered by name.
func (h *Handler) ListProjects(ctx context.Context, _ *connect.Request[projectv1.ListProjectsRequest]) (*connect.Response[projectv1.ListProjectsResponse], error) {
	dtos, err := h.useCase.List(ctx)
	if err != nil {
		return nil, err
	}
	wire := make([]*projectv1.Project, 0, len(dtos))
	for _, dto := range dtos {
		wire = append(wire, dto.ToProto())
	}
	return connect.NewResponse(&projectv1.ListProjectsResponse{Projects: wire}), nil
}

// GetProject looks a Project up by identifier or name.
func (h *Handler) GetProject(ctx context.Context, request *connect.Request[projectv1.GetProjectRequest]) (*connect.Response[projectv1.GetProjectResponse], error) {
	dto, err := h.useCase.Get(ctx, request.Msg.GetProject())
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&projectv1.GetProjectResponse{Project: dto.ToProto()}), nil
}

// OpenProject opens a Project.
func (h *Handler) OpenProject(ctx context.Context, request *connect.Request[projectv1.OpenProjectRequest]) (*connect.Response[projectv1.OpenProjectResponse], error) {
	dto, err := h.useCase.Open(ctx, request.Msg.GetProject())
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&projectv1.OpenProjectResponse{Project: dto.ToProto()}), nil
}

// CloseProject closes a Project.
func (h *Handler) CloseProject(ctx context.Context, request *connect.Request[projectv1.CloseProjectRequest]) (*connect.Response[projectv1.CloseProjectResponse], error) {
	dto, err := h.useCase.Close(ctx, request.Msg.GetProject())
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&projectv1.CloseProjectResponse{Project: dto.ToProto()}), nil
}

// UnregisterProject forgets a Project, closing it first when it is open.
func (h *Handler) UnregisterProject(ctx context.Context, request *connect.Request[projectv1.UnregisterProjectRequest]) (*connect.Response[projectv1.UnregisterProjectResponse], error) {
	if err := h.useCase.Unregister(ctx, request.Msg.GetProject()); err != nil {
		return nil, err
	}
	return connect.NewResponse(&projectv1.UnregisterProjectResponse{}), nil
}

// ListProjectRepositories finds the repositories of one Project.
func (h *Handler) ListProjectRepositories(ctx context.Context, request *connect.Request[projectv1.ListProjectRepositoriesRequest]) (*connect.Response[projectv1.ListProjectRepositoriesResponse], error) {
	dtos, err := h.useCase.Repositories(ctx, request.Msg.GetProject())
	if err != nil {
		return nil, err
	}
	wire := make([]*projectv1.ProjectRepository, 0, len(dtos))
	for _, dto := range dtos {
		wire = append(wire, &projectv1.ProjectRepository{Place: dto.Place, Folder: dto.Folder})
	}
	return connect.NewResponse(&projectv1.ListProjectRepositoriesResponse{Repositories: wire}), nil
}

// Register mounts the project service on the mux and returns the use case it builds.
func Register(mux *http.ServeMux, deps Deps) *ProjectUseCase {
	useCase := NewProjectUseCase(deps.ProjectRepository, deps.RepositoryProxy, NewProjectContextRegistry(), deps.WorktreeHome)
	path, handler := projectv1connect.NewProjectServiceHandler(NewHandler(useCase),
		connect.WithInterceptors(rpcerror.NewErrorMappingInterceptor()))
	mux.Handle(path, handler)
	return useCase
}

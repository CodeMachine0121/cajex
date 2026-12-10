package shell

import (
	"context"
	"net/http"
	"time"

	"connectrpc.com/connect"

	shellv1 "github.com/CodeMachine0121/cajex/gen/cajex/shell/v1"
	"github.com/CodeMachine0121/cajex/gen/cajex/shell/v1/shellv1connect"
	"github.com/CodeMachine0121/cajex/internal/agent"
	"github.com/CodeMachine0121/cajex/internal/utilities/rpcerror"
)

const (
	replayChunkBytes = 32 * 1024
	// CloseGracePeriod is how long a hung-up shell may take to end before it is ended by force.
	CloseGracePeriod = 2 * time.Second
)

// Deps is everything Register needs from the composition root.
type Deps struct {
	ProcessProxy    IShellProcessProxy
	ShellRepository IShellRepository
	ProjectReader   IProjectReader
	WorktreeLister  IWorktreeLister
	// Program is the shell every terminal runs.
	Program string
}

// Handler serves the Connect-RPC shell service.
type Handler struct {
	useCase *ShellUseCase
}

// NewHandler creates the handler around its use case.
func NewHandler(useCase *ShellUseCase) *Handler {
	return &Handler{useCase: useCase}
}

// ToProto turns the client-facing shape into the wire message.
func (d ShellDto) ToProto() *shellv1.Shell {
	message := &shellv1.Shell{
		ShellId: d.ShellID, ProjectId: d.ProjectID, Name: d.Name, WorktreeId: d.WorktreeID, RepositoryPlace: d.RepositoryPlace,
		WorkingDirectory: d.WorkingDirectory,
		Status:           shellv1.ShellStatus_SHELL_STATUS_RUNNING, CreatedAtUnixMilli: d.CreatedAt.UnixMilli(),
	}
	if d.Status == ShellStatusExited {
		message.Status = shellv1.ShellStatus_SHELL_STATUS_EXITED
	}
	if d.ExitCode != nil {
		code := int32(*d.ExitCode)
		message.ExitCode = &code
	}
	return message
}

// OpenShell opens a shell in the project folder, a Project Repository's folder or a worktree.
func (h *Handler) OpenShell(ctx context.Context, request *connect.Request[shellv1.OpenShellRequest]) (*connect.Response[shellv1.OpenShellResponse], error) {
	message := request.Msg
	dto := OpenShellDto{ProjectID: message.GetProjectId(), WorktreeID: message.GetWorktreeId(), RepositoryPlace: message.GetRepositoryPlace()}
	if message.GetSize() != nil {
		size, err := agent.NewTerminalSizeVo(message.GetSize().GetColumns(), message.GetSize().GetRows())
		if err != nil {
			return nil, err
		}
		dto.Size = &size
	}
	opened, err := h.useCase.Open(ctx, dto)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&shellv1.OpenShellResponse{Shell: opened.ToProto()}), nil
}

// ListShells lists a Project's shells oldest first.
func (h *Handler) ListShells(_ context.Context, request *connect.Request[shellv1.ListShellsRequest]) (*connect.Response[shellv1.ListShellsResponse], error) {
	dtos := h.useCase.List(request.Msg.GetProjectId())
	shells := make([]*shellv1.Shell, 0, len(dtos))
	for _, dto := range dtos {
		shells = append(shells, dto.ToProto())
	}
	return connect.NewResponse(&shellv1.ListShellsResponse{Shells: shells}), nil
}

// CloseShell ends a shell and removes it.
func (h *Handler) CloseShell(ctx context.Context, request *connect.Request[shellv1.CloseShellRequest]) (*connect.Response[shellv1.CloseShellResponse], error) {
	if err := h.useCase.Close(ctx, request.Msg.GetShellId()); err != nil {
		return nil, err
	}
	return connect.NewResponse(&shellv1.CloseShellResponse{}), nil
}

// SendShellInput types into a shell.
func (h *Handler) SendShellInput(ctx context.Context, request *connect.Request[shellv1.SendShellInputRequest]) (*connect.Response[shellv1.SendShellInputResponse], error) {
	if err := h.useCase.SendInput(ctx, request.Msg.GetShellId(), request.Msg.GetData()); err != nil {
		return nil, err
	}
	return connect.NewResponse(&shellv1.SendShellInputResponse{}), nil
}

// ResizeShell changes a shell's terminal size.
func (h *Handler) ResizeShell(ctx context.Context, request *connect.Request[shellv1.ResizeShellRequest]) (*connect.Response[shellv1.ResizeShellResponse], error) {
	size, err := agent.NewTerminalSizeVo(request.Msg.GetSize().GetColumns(), request.Msg.GetSize().GetRows())
	if err != nil {
		return nil, err
	}
	if err := h.useCase.Resize(ctx, request.Msg.GetShellId(), size); err != nil {
		return nil, err
	}
	return connect.NewResponse(&shellv1.ResizeShellResponse{}), nil
}

// StreamShellOutput sends the kept output, then live output until the shell exits or the client leaves.
func (h *Handler) StreamShellOutput(ctx context.Context, request *connect.Request[shellv1.StreamShellOutputRequest], stream *connect.ServerStream[shellv1.StreamShellOutputResponse]) error {
	replay, watcher, err := h.useCase.Watch(ctx, request.Msg.GetShellId())
	if err != nil {
		return err
	}
	defer watcher.Stop()

	for len(replay) > 0 {
		chunk := replay[:min(replayChunkBytes, len(replay))]
		replay = replay[len(chunk):]
		if err := stream.Send(&shellv1.StreamShellOutputResponse{Data: chunk}); err != nil {
			return err
		}
	}
	for {
		select {
		case chunk, open := <-watcher.Output():
			if !open {
				return watcher.Err()
			}
			if err := stream.Send(&shellv1.StreamShellOutputResponse{Data: chunk}); err != nil {
				return err
			}
		case <-ctx.Done():
			return nil
		}
	}
}

// Register mounts the shell service and returns the use case it builds (its StopAll is the Daemon's stop hook and
// the use case is the project close listener).
func Register(mux *http.ServeMux, deps Deps) *ShellUseCase {
	useCase := NewShellUseCase(deps.ProcessProxy, deps.ShellRepository, deps.ProjectReader, deps.WorktreeLister, deps.Program,
		agent.ScrollbackCapacity, CloseGracePeriod, time.Now)
	path, handler := shellv1connect.NewShellServiceHandler(NewHandler(useCase),
		connect.WithInterceptors(rpcerror.NewErrorMappingInterceptor()))
	mux.Handle(path, handler)
	return useCase
}

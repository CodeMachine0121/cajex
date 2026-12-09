package tui

import (
	"context"

	"connectrpc.com/connect"

	shellv1 "github.com/CodeMachine0121/cajex/gen/cajex/shell/v1"
	"github.com/CodeMachine0121/cajex/gen/cajex/shell/v1/shellv1connect"
)

// ShellProxy is the Connect implementation of IShellProxy.
type ShellProxy struct {
	shells shellv1connect.ShellServiceClient
}

// NewShellProxy builds the proxy over one HTTP client (h2c over the Daemon's socket).
func NewShellProxy(httpClient connect.HTTPClient, baseURL string) *ShellProxy {
	return &ShellProxy{shells: shellv1connect.NewShellServiceClient(httpClient, baseURL)}
}

func toShellDto(listed *shellv1.Shell) ShellDto {
	return ShellDto{
		ShellID: listed.GetShellId(), ProjectID: listed.GetProjectId(), Name: listed.GetName(), WorktreeID: listed.GetWorktreeId(),
		WorkingDirectory: listed.GetWorkingDirectory(), Exited: listed.GetStatus() == shellv1.ShellStatus_SHELL_STATUS_EXITED,
	}
}

func (p *ShellProxy) ListShells(ctx context.Context, projectID string) ([]ShellDto, error) {
	response, err := p.shells.ListShells(ctx, connect.NewRequest(&shellv1.ListShellsRequest{ProjectId: projectID}))
	if err != nil {
		return nil, translateTransportError(err)
	}
	shells := make([]ShellDto, 0, len(response.Msg.GetShells()))
	for _, listed := range response.Msg.GetShells() {
		shells = append(shells, toShellDto(listed))
	}
	return shells, nil
}

func (p *ShellProxy) OpenShell(ctx context.Context, request OpenShellDto) (ShellDto, error) {
	response, err := p.shells.OpenShell(ctx, connect.NewRequest(&shellv1.OpenShellRequest{
		ProjectId: request.ProjectID, WorktreeId: request.WorktreeID,
		Size: &shellv1.ShellSize{Columns: uint32(request.Columns), Rows: uint32(request.Rows)},
	}))
	if err != nil {
		return ShellDto{}, translateTransportError(err)
	}
	return toShellDto(response.Msg.GetShell()), nil
}

func (p *ShellProxy) CloseShell(ctx context.Context, shellID string) error {
	_, err := p.shells.CloseShell(ctx, connect.NewRequest(&shellv1.CloseShellRequest{ShellId: shellID}))
	return translateTransportError(err)
}

func (p *ShellProxy) SendShellInput(ctx context.Context, shellID string, data []byte) error {
	_, err := p.shells.SendShellInput(ctx, connect.NewRequest(&shellv1.SendShellInputRequest{ShellId: shellID, Data: data}))
	return translateTransportError(err)
}

func (p *ShellProxy) ResizeShell(ctx context.Context, shellID string, columns, rows int) error {
	_, err := p.shells.ResizeShell(ctx, connect.NewRequest(&shellv1.ResizeShellRequest{
		ShellId: shellID, Size: &shellv1.ShellSize{Columns: uint32(columns), Rows: uint32(rows)},
	}))
	return translateTransportError(err)
}

func (p *ShellProxy) StreamShellOutput(ctx context.Context, shellID string, onOutput func([]byte)) error {
	stream, err := p.shells.StreamShellOutput(ctx, connect.NewRequest(&shellv1.StreamShellOutputRequest{ShellId: shellID}))
	if err == nil {
		defer func() { _ = stream.Close() }()
		for stream.Receive() {
			onOutput(stream.Msg().GetData())
		}
		err = stream.Err()
	}
	if ctx.Err() != nil {
		return nil
	}
	return translateTransportError(err)
}

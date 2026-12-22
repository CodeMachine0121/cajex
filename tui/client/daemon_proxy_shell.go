package client

import (
	"context"

	"connectrpc.com/connect"

	shellv1 "github.com/CodeMachine0121/cajex/gen/cajex/shell/v1"
	"github.com/CodeMachine0121/cajex/internal/utilities/rpcerror"
	"github.com/CodeMachine0121/cajex/tui/terminals"
)

// toShellDto maps a listed shell to the DTO the Terminals page reads.
func toShellDto(listed *shellv1.Shell) terminals.ShellDto {
	return terminals.ShellDto{
		ShellID: listed.GetShellId(), ProjectID: listed.GetProjectId(), Name: listed.GetName(), WorktreeID: listed.GetWorktreeId(),
		WorkingDirectory: listed.GetWorkingDirectory(), Exited: listed.GetStatus() == shellv1.ShellStatus_SHELL_STATUS_EXITED,
		TabID: listed.GetTabId(),
	}
}

// toSplitLayoutVo maps a tab's tree to the one the Terminals page draws; a node missing a half is read as the half it has.
func toSplitLayoutVo(layout *shellv1.ShellLayout) terminals.SplitLayoutVo {
	switch {
	case layout.GetFirst() == nil && layout.GetSecond() == nil:
		return terminals.SplitLayoutVo{ShellID: layout.GetShellId()}
	case layout.GetFirst() == nil:
		return toSplitLayoutVo(layout.GetSecond())
	case layout.GetSecond() == nil:
		return toSplitLayoutVo(layout.GetFirst())
	}
	first, second := toSplitLayoutVo(layout.GetFirst()), toSplitLayoutVo(layout.GetSecond())
	direction := terminals.SplitSideBySide
	if layout.GetDirection() == shellv1.SplitDirection_SPLIT_DIRECTION_STACKED {
		direction = terminals.SplitStacked
	}
	return terminals.SplitLayoutVo{Direction: direction, First: &first, Second: &second}
}

// splitDirections maps the Terminals page's directions to the wire.
var splitDirections = map[terminals.SplitDirectionVo]shellv1.SplitDirection{
	terminals.SplitSideBySide: shellv1.SplitDirection_SPLIT_DIRECTION_SIDE_BY_SIDE,
	terminals.SplitStacked:    shellv1.SplitDirection_SPLIT_DIRECTION_STACKED,
}

func (p *DaemonProxy) ListShells(ctx context.Context, projectID string) ([]terminals.ShellDto, []terminals.TerminalTabVo, error) {
	response, err := p.shells.ListShells(ctx, connect.NewRequest(&shellv1.ListShellsRequest{ProjectId: projectID}))
	if err != nil {
		return nil, nil, rpcerror.FromClient(err)
	}
	shells := make([]terminals.ShellDto, 0, len(response.Msg.GetShells()))
	for _, listed := range response.Msg.GetShells() {
		shells = append(shells, toShellDto(listed))
	}
	tabs := make([]terminals.TerminalTabVo, 0, len(response.Msg.GetTabs()))
	for _, tab := range response.Msg.GetTabs() {
		tabs = append(tabs, terminals.TerminalTabVo{TabID: tab.GetTabId(), Layout: toSplitLayoutVo(tab.GetLayout())})
	}
	return shells, tabs, nil
}

func (p *DaemonProxy) RenameShell(ctx context.Context, shellID, name string) (terminals.ShellDto, error) {
	response, err := p.shells.RenameShell(ctx, connect.NewRequest(&shellv1.RenameShellRequest{ShellId: shellID, Name: name}))
	if err != nil {
		return terminals.ShellDto{}, rpcerror.FromClient(err)
	}
	return toShellDto(response.Msg.GetShell()), nil
}

func (p *DaemonProxy) OpenShell(ctx context.Context, request terminals.OpenShellDto) (terminals.ShellDto, error) {
	message := &shellv1.OpenShellRequest{
		ProjectId: request.ProjectID, WorktreeId: request.WorktreeID, RepositoryPlace: request.RepositoryPlace,
		Size: &shellv1.ShellSize{Columns: uint32(request.Columns), Rows: uint32(request.Rows)},
	}
	if request.SplitOf != nil {
		message.SplitOf = &shellv1.ShellSplit{ShellId: request.SplitOf.ShellID, Direction: splitDirections[request.SplitOf.Direction]}
	}
	response, err := p.shells.OpenShell(ctx, connect.NewRequest(message))
	if err != nil {
		return terminals.ShellDto{}, rpcerror.FromClient(err)
	}
	return toShellDto(response.Msg.GetShell()), nil
}

func (p *DaemonProxy) CloseShell(ctx context.Context, shellID string) error {
	_, err := p.shells.CloseShell(ctx, connect.NewRequest(&shellv1.CloseShellRequest{ShellId: shellID}))
	return rpcerror.FromClient(err)
}

func (p *DaemonProxy) SendShellInput(ctx context.Context, shellID string, data []byte) error {
	_, err := p.shells.SendShellInput(ctx, connect.NewRequest(&shellv1.SendShellInputRequest{ShellId: shellID, Data: data}))
	return rpcerror.FromClient(err)
}

func (p *DaemonProxy) ResizeShell(ctx context.Context, shellID string, columns, rows int) error {
	_, err := p.shells.ResizeShell(ctx, connect.NewRequest(&shellv1.ResizeShellRequest{
		ShellId: shellID, Size: &shellv1.ShellSize{Columns: uint32(columns), Rows: uint32(rows)},
	}))
	return rpcerror.FromClient(err)
}

func (p *DaemonProxy) StreamShellOutput(ctx context.Context, shellID string, onOutput func([]byte)) error {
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
	return rpcerror.FromClient(err)
}

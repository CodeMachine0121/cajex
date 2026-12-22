package shell

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"connectrpc.com/connect"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	shellv1 "github.com/CodeMachine0121/cajex/gen/cajex/shell/v1"
	"github.com/CodeMachine0121/cajex/gen/cajex/shell/v1/shellv1connect"
	"github.com/CodeMachine0121/cajex/internal/agent"
)

func newDeliveryClient(t *testing.T, f shellFixture) shellv1connect.ShellServiceClient {
	t.Helper()
	mux := http.NewServeMux()
	useCase := Register(mux, Deps{ProcessProxy: f.processProxy, ShellRepository: f.repository, TabRepository: f.tabRepository, ProjectReader: f.projectReader, WorktreeLister: f.worktreeLister, Program: "/bin/zsh"})
	t.Cleanup(func() { useCase.StopAll(context.Background()) })
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	return shellv1connect.NewShellServiceClient(server.Client(), server.URL)
}

func TestHandler_OpenListCloseAndStream(t *testing.T) {
	ctx := context.Background()
	f := newShellFixture()
	shellProcess := newScriptedShell(true, "hello")
	f.processProxy.On("Start", mock.MatchedBy(func(spec agent.ProcessSpecDto) bool {
		return spec.Size == agent.TerminalSizeVo{Columns: 158, Rows: 41}
	})).Return(shellProcess, nil).Once()
	client := newDeliveryClient(t, f)

	opened, err := client.OpenShell(ctx, connect.NewRequest(&shellv1.OpenShellRequest{ProjectId: "alpha", Size: &shellv1.ShellSize{Columns: 158, Rows: 41}}))
	require.NoError(t, err)
	assert.Equal(t, "main", opened.Msg.GetShell().GetName())
	assert.Equal(t, shellv1.ShellStatus_SHELL_STATUS_RUNNING, opened.Msg.GetShell().GetStatus())
	shellID := opened.Msg.GetShell().GetShellId()

	listed, err := client.ListShells(ctx, connect.NewRequest(&shellv1.ListShellsRequest{ProjectId: "alpha"}))
	require.NoError(t, err)
	require.Len(t, listed.Msg.GetShells(), 1)
	assert.Equal(t, shellID, listed.Msg.GetShells()[0].GetShellId())

	stream, err := client.StreamShellOutput(ctx, connect.NewRequest(&shellv1.StreamShellOutputRequest{ShellId: shellID}))
	require.NoError(t, err)
	require.Eventually(t, func() bool { return stream.Receive() }, 5*time.Second, 5*time.Millisecond)
	assert.Equal(t, "hello", string(stream.Msg().GetData()))

	shellProcess.On("Write", []byte("ls")).Return(2, nil).Once()
	shellProcess.On("Resize", agent.TerminalSizeVo{Columns: 118, Rows: 35}).Return(nil).Once()
	_, err = client.SendShellInput(ctx, connect.NewRequest(&shellv1.SendShellInputRequest{ShellId: shellID, Data: []byte("ls")}))
	assert.NoError(t, err)
	_, err = client.ResizeShell(ctx, connect.NewRequest(&shellv1.ResizeShellRequest{ShellId: shellID, Size: &shellv1.ShellSize{Columns: 118, Rows: 35}}))
	assert.NoError(t, err)

	_, err = client.CloseShell(ctx, connect.NewRequest(&shellv1.CloseShellRequest{ShellId: shellID}))
	assert.NoError(t, err)
	assert.False(t, stream.Receive(), "the stream ends when the shell is closed")
	assert.NoError(t, stream.Err())
	listed, _ = client.ListShells(ctx, connect.NewRequest(&shellv1.ListShellsRequest{ProjectId: "alpha"}))
	assert.Empty(t, listed.Msg.GetShells())
}

func TestHandler_ExitedShellShowsItsExitCode(t *testing.T) {
	ctx := context.Background()
	f := newShellFixture()
	shellProcess := newScriptedShell(true)
	f.startsShell("/w/alpha", shellProcess)
	client := newDeliveryClient(t, f)
	_, err := client.OpenShell(ctx, connect.NewRequest(&shellv1.OpenShellRequest{ProjectId: "alpha"}))
	require.NoError(t, err)

	shellProcess.exit()

	require.Eventually(t, func() bool {
		listed, _ := client.ListShells(ctx, connect.NewRequest(&shellv1.ListShellsRequest{ProjectId: "alpha"}))
		return len(listed.Msg.GetShells()) == 1 && listed.Msg.GetShells()[0].GetStatus() == shellv1.ShellStatus_SHELL_STATUS_EXITED
	}, 5*time.Second, 5*time.Millisecond)
	listed, _ := client.ListShells(ctx, connect.NewRequest(&shellv1.ListShellsRequest{ProjectId: "alpha"}))
	assert.Equal(t, int32(0), listed.Msg.GetShells()[0].GetExitCode())
}

func TestHandler_ErrorsKeepTheirMeaning(t *testing.T) {
	tests := []struct {
		name         string
		call         func(client shellv1connect.ShellServiceClient) error
		expectedCode connect.Code
		expectedText string
	}{
		{
			name: "closed project", expectedCode: connect.CodeFailedPrecondition, expectedText: "project is not open",
			call: func(client shellv1connect.ShellServiceClient) error {
				_, err := client.OpenShell(context.Background(), connect.NewRequest(&shellv1.OpenShellRequest{ProjectId: "gamma"}))
				return err
			},
		},
		{
			name: "invalid size", expectedCode: connect.CodeInvalidArgument, expectedText: "invalid terminal size",
			call: func(client shellv1connect.ShellServiceClient) error {
				_, err := client.OpenShell(context.Background(), connect.NewRequest(&shellv1.OpenShellRequest{ProjectId: "alpha", Size: &shellv1.ShellSize{}}))
				return err
			},
		},
		{
			name: "resize with no size", expectedCode: connect.CodeInvalidArgument, expectedText: "invalid terminal size",
			call: func(client shellv1connect.ShellServiceClient) error {
				_, err := client.ResizeShell(context.Background(), connect.NewRequest(&shellv1.ResizeShellRequest{ShellId: "sh-none"}))
				return err
			},
		},
		{
			name: "resize unknown", expectedCode: connect.CodeNotFound, expectedText: "shell not found",
			call: func(client shellv1connect.ShellServiceClient) error {
				_, err := client.ResizeShell(context.Background(), connect.NewRequest(&shellv1.ResizeShellRequest{ShellId: "sh-none", Size: &shellv1.ShellSize{Columns: 80, Rows: 24}}))
				return err
			},
		},
		{
			name: "close unknown", expectedCode: connect.CodeNotFound, expectedText: "shell not found",
			call: func(client shellv1connect.ShellServiceClient) error {
				_, err := client.CloseShell(context.Background(), connect.NewRequest(&shellv1.CloseShellRequest{ShellId: "sh-none"}))
				return err
			},
		},
		{
			name: "input to unknown", expectedCode: connect.CodeNotFound, expectedText: "shell not found",
			call: func(client shellv1connect.ShellServiceClient) error {
				_, err := client.SendShellInput(context.Background(), connect.NewRequest(&shellv1.SendShellInputRequest{ShellId: "sh-none"}))
				return err
			},
		},
		{
			name: "split with no direction", expectedCode: connect.CodeInvalidArgument, expectedText: "split side by side or stacked",
			call: func(client shellv1connect.ShellServiceClient) error {
				_, err := client.OpenShell(context.Background(), connect.NewRequest(&shellv1.OpenShellRequest{
					ProjectId: "alpha", SplitOf: &shellv1.ShellSplit{ShellId: "sh-none"},
				}))
				return err
			},
		},
		{
			name: "split together with a worktree", expectedCode: connect.CodeInvalidArgument, expectedText: "choose no other place",
			call: func(client shellv1connect.ShellServiceClient) error {
				_, err := client.OpenShell(context.Background(), connect.NewRequest(&shellv1.OpenShellRequest{
					ProjectId: "alpha", WorktreeId: "w1", SplitOf: &shellv1.ShellSplit{ShellId: "sh-none", Direction: shellv1.SplitDirection_SPLIT_DIRECTION_STACKED},
				}))
				return err
			},
		},
		{
			name: "split too small", expectedCode: connect.CodeInvalidArgument, expectedText: "no room to split this terminal",
			call: func(client shellv1connect.ShellServiceClient) error {
				_, err := client.OpenShell(context.Background(), connect.NewRequest(&shellv1.OpenShellRequest{
					ProjectId: "alpha", Size: &shellv1.ShellSize{Columns: 10, Rows: 24},
					SplitOf: &shellv1.ShellSplit{ShellId: "sh-none", Direction: shellv1.SplitDirection_SPLIT_DIRECTION_SIDE_BY_SIDE},
				}))
				return err
			},
		},
		{
			name: "rename unknown", expectedCode: connect.CodeNotFound, expectedText: "shell not found",
			call: func(client shellv1connect.ShellServiceClient) error {
				_, err := client.RenameShell(context.Background(), connect.NewRequest(&shellv1.RenameShellRequest{ShellId: "sh-none", Name: "tests"}))
				return err
			},
		},
		{
			name: "stream unknown", expectedCode: connect.CodeNotFound, expectedText: "shell not found",
			call: func(client shellv1connect.ShellServiceClient) error {
				stream, err := client.StreamShellOutput(context.Background(), connect.NewRequest(&shellv1.StreamShellOutputRequest{ShellId: "sh-none"}))
				require.NoError(t, err)
				stream.Receive()
				return stream.Err()
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client := newDeliveryClient(t, newShellFixture())

			err := tt.call(client)

			require.Error(t, err)
			assert.Equal(t, tt.expectedCode, connect.CodeOf(err))
			assert.Contains(t, err.Error(), tt.expectedText)
		})
	}
}

func TestHandler_StreamEndsWhenTheClientLeaves(t *testing.T) {
	f := newShellFixture()
	shellProcess := newScriptedShell(true, "prompt")
	f.startsShell("/w/alpha", shellProcess)
	client := newDeliveryClient(t, f)
	opened, err := client.OpenShell(context.Background(), connect.NewRequest(&shellv1.OpenShellRequest{ProjectId: "alpha"}))
	require.NoError(t, err)
	ctx, leave := context.WithCancel(context.Background())
	stream, err := client.StreamShellOutput(ctx, connect.NewRequest(&shellv1.StreamShellOutputRequest{ShellId: opened.Msg.GetShell().GetShellId()}))
	require.NoError(t, err)
	require.Eventually(t, stream.Receive, 5*time.Second, 5*time.Millisecond)

	leave()

	assert.False(t, stream.Receive())
	listed, _ := client.ListShells(context.Background(), connect.NewRequest(&shellv1.ListShellsRequest{ProjectId: "alpha"}))
	require.Len(t, listed.Msg.GetShells(), 1)
	assert.Equal(t, shellv1.ShellStatus_SHELL_STATUS_RUNNING, listed.Msg.GetShells()[0].GetStatus(), "leaving a stream never affects the shell")
}

func TestHandler_SplitRenameAndTabs(t *testing.T) {
	ctx := context.Background()
	f := newShellFixture()
	f.startsShell("/w/alpha", newScriptedShell(true))
	f.startsShell("/w/alpha", newScriptedShell(true))
	f.startsShell("/w/alpha", newScriptedShell(true))
	client := newDeliveryClient(t, f)
	main, err := client.OpenShell(ctx, connect.NewRequest(&shellv1.OpenShellRequest{ProjectId: "alpha"}))
	require.NoError(t, err)
	mainID := main.Msg.GetShell().GetShellId()

	right, err := client.OpenShell(ctx, connect.NewRequest(&shellv1.OpenShellRequest{
		ProjectId: "alpha", SplitOf: &shellv1.ShellSplit{ShellId: mainID, Direction: shellv1.SplitDirection_SPLIT_DIRECTION_SIDE_BY_SIDE},
	}))
	require.NoError(t, err)
	rightID := right.Msg.GetShell().GetShellId()
	below, err := client.OpenShell(ctx, connect.NewRequest(&shellv1.OpenShellRequest{
		ProjectId: "alpha", SplitOf: &shellv1.ShellSplit{ShellId: rightID, Direction: shellv1.SplitDirection_SPLIT_DIRECTION_STACKED},
	}))
	require.NoError(t, err)
	belowID := below.Msg.GetShell().GetShellId()
	renamed, err := client.RenameShell(ctx, connect.NewRequest(&shellv1.RenameShellRequest{ShellId: rightID, Name: "tests"}))
	require.NoError(t, err)

	assert.Equal(t, "main (2)", right.Msg.GetShell().GetName())
	assert.Equal(t, "tests", renamed.Msg.GetShell().GetName())
	assert.Equal(t, main.Msg.GetShell().GetTabId(), right.Msg.GetShell().GetTabId())
	listed, err := client.ListShells(ctx, connect.NewRequest(&shellv1.ListShellsRequest{ProjectId: "alpha"}))
	require.NoError(t, err)
	require.Len(t, listed.Msg.GetTabs(), 1)
	tab := listed.Msg.GetTabs()[0]
	assert.Equal(t, main.Msg.GetShell().GetTabId(), tab.GetTabId())
	layout := tab.GetLayout()
	assert.Equal(t, shellv1.SplitDirection_SPLIT_DIRECTION_SIDE_BY_SIDE, layout.GetDirection())
	assert.Equal(t, SplitRatio, layout.GetRatio())
	assert.Equal(t, mainID, layout.GetFirst().GetShellId())
	assert.Equal(t, shellv1.SplitDirection_SPLIT_DIRECTION_STACKED, layout.GetSecond().GetDirection())
	assert.Equal(t, rightID, layout.GetSecond().GetFirst().GetShellId())
	assert.Equal(t, belowID, layout.GetSecond().GetSecond().GetShellId())
	for _, listedShell := range listed.Msg.GetShells() {
		assert.Equal(t, tab.GetTabId(), listedShell.GetTabId())
	}

	_, err = client.RenameShell(ctx, connect.NewRequest(&shellv1.RenameShellRequest{ShellId: mainID, Name: " "}))
	assert.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err))
	assert.Contains(t, err.Error(), "a terminal name may not be blank")
	_, err = client.RenameShell(ctx, connect.NewRequest(&shellv1.RenameShellRequest{ShellId: mainID, Name: strings.Repeat("x", 65)}))
	assert.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err))
	assert.Contains(t, err.Error(), "a terminal name may be at most 64 characters")
}

package client

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"connectrpc.com/connect"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	shellv1 "github.com/CodeMachine0121/cajex/gen/cajex/shell/v1"
	"github.com/CodeMachine0121/cajex/gen/cajex/shell/v1/shellv1connect"
	"github.com/CodeMachine0121/cajex/internal/agent"
	"github.com/CodeMachine0121/cajex/internal/project"
	"github.com/CodeMachine0121/cajex/internal/shell"
	"github.com/CodeMachine0121/cajex/internal/utilities/rpcerror"
	"github.com/CodeMachine0121/cajex/tui/terminals"
)

// mockShellClient implements only the calls the proxy makes.
type mockShellClient struct {
	mock.Mock
	shellv1connect.ShellServiceClient
}

func (m *mockShellClient) ListShells(ctx context.Context, request *connect.Request[shellv1.ListShellsRequest]) (*connect.Response[shellv1.ListShellsResponse], error) {
	args := m.Called(request.Msg.GetProjectId())
	response, _ := args.Get(0).(*connect.Response[shellv1.ListShellsResponse])
	return response, args.Error(1)
}

func (m *mockShellClient) OpenShell(ctx context.Context, request *connect.Request[shellv1.OpenShellRequest]) (*connect.Response[shellv1.OpenShellResponse], error) {
	place := request.Msg.GetWorktreeId() + request.Msg.GetRepositoryPlace()
	if split := request.Msg.GetSplitOf(); split != nil {
		place = split.GetShellId() + split.GetDirection().String()
	}
	args := m.Called(request.Msg.GetProjectId(), place, request.Msg.GetSize().GetColumns(), request.Msg.GetSize().GetRows())
	response, _ := args.Get(0).(*connect.Response[shellv1.OpenShellResponse])
	return response, args.Error(1)
}

func (m *mockShellClient) RenameShell(ctx context.Context, request *connect.Request[shellv1.RenameShellRequest]) (*connect.Response[shellv1.RenameShellResponse], error) {
	args := m.Called(request.Msg.GetShellId(), request.Msg.GetName())
	response, _ := args.Get(0).(*connect.Response[shellv1.RenameShellResponse])
	return response, args.Error(1)
}

func (m *mockShellClient) CloseShell(ctx context.Context, request *connect.Request[shellv1.CloseShellRequest]) (*connect.Response[shellv1.CloseShellResponse], error) {
	return nil, m.Called(request.Msg.GetShellId()).Error(0)
}

func (m *mockShellClient) SendShellInput(ctx context.Context, request *connect.Request[shellv1.SendShellInputRequest]) (*connect.Response[shellv1.SendShellInputResponse], error) {
	return nil, m.Called(request.Msg.GetShellId(), request.Msg.GetData()).Error(0)
}

func (m *mockShellClient) ResizeShell(ctx context.Context, request *connect.Request[shellv1.ResizeShellRequest]) (*connect.Response[shellv1.ResizeShellResponse], error) {
	return nil, m.Called(request.Msg.GetShellId(), request.Msg.GetSize().GetColumns(), request.Msg.GetSize().GetRows()).Error(0)
}

func TestShellProxy_ListShells(t *testing.T) {
	ctx := context.Background()
	exitCode := int32(0)
	listed := connect.NewResponse(&shellv1.ListShellsResponse{Shells: []*shellv1.Shell{
		{ShellId: "sh-1", ProjectId: "p1", Name: "main", WorkingDirectory: "/alpha", Status: shellv1.ShellStatus_SHELL_STATUS_RUNNING},
		{ShellId: "sh-2", ProjectId: "p1", Name: "auth-worker", WorktreeId: "w1", WorkingDirectory: "/wt", Status: shellv1.ShellStatus_SHELL_STATUS_EXITED, ExitCode: &exitCode, TabId: "tab-1"},
	}, Tabs: []*shellv1.ShellTab{
		{TabId: "tab-1", Layout: &shellv1.ShellLayout{
			Direction: shellv1.SplitDirection_SPLIT_DIRECTION_SIDE_BY_SIDE, First: &shellv1.ShellLayout{ShellId: "sh-1"},
			Second: &shellv1.ShellLayout{
				Direction: shellv1.SplitDirection_SPLIT_DIRECTION_STACKED, First: &shellv1.ShellLayout{ShellId: "sh-2"}, Second: &shellv1.ShellLayout{ShellId: "sh-3"},
			},
		}},
		{TabId: "tab-2", Layout: &shellv1.ShellLayout{Direction: shellv1.SplitDirection_SPLIT_DIRECTION_STACKED, Second: &shellv1.ShellLayout{ShellId: "sh-4"}}},
		{TabId: "tab-3", Layout: &shellv1.ShellLayout{Direction: shellv1.SplitDirection_SPLIT_DIRECTION_STACKED, First: &shellv1.ShellLayout{ShellId: "sh-5"}}},
	}})
	tests := []struct {
		name          string
		response      *connect.Response[shellv1.ListShellsResponse]
		err           error
		expected      []terminals.ShellDto
		expectedTabs  []terminals.TerminalTabVo
		expectedError error
		expectedText  string
	}{
		{
			name: "Success: shells are mapped in order", response: listed,
			expected: []terminals.ShellDto{
				{ShellID: "sh-1", ProjectID: "p1", Name: "main", WorkingDirectory: "/alpha"},
				{ShellID: "sh-2", ProjectID: "p1", Name: "auth-worker", WorktreeID: "w1", WorkingDirectory: "/wt", Exited: true, TabID: "tab-1"},
			},
			expectedTabs: []terminals.TerminalTabVo{
				{TabID: "tab-1", Layout: terminals.SplitLayoutVo{
					Direction: terminals.SplitSideBySide, First: &terminals.SplitLayoutVo{ShellID: "sh-1"},
					Second: &terminals.SplitLayoutVo{
						Direction: terminals.SplitStacked, First: &terminals.SplitLayoutVo{ShellID: "sh-2"}, Second: &terminals.SplitLayoutVo{ShellID: "sh-3"},
					},
				}},
				{TabID: "tab-2", Layout: terminals.SplitLayoutVo{ShellID: "sh-4"}},
				{TabID: "tab-3", Layout: terminals.SplitLayoutVo{ShellID: "sh-5"}},
			},
		},
		{
			name: "Success: no shells", response: connect.NewResponse(&shellv1.ListShellsResponse{}), expected: []terminals.ShellDto{},
			expectedTabs: []terminals.TerminalTabVo{},
		},
		{name: "Fail: a lost Daemon", err: connect.NewError(connect.CodeUnavailable, errors.New("down")), expectedError: rpcerror.ErrUnreachable},
		{name: "Fail: a refusal keeps the Daemon's reason", err: connect.NewError(connect.CodeInternal, errors.New("boom")), expectedText: "boom"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client := new(mockShellClient)
			client.On("ListShells", "p1").Return(tt.response, tt.err)

			shells, tabs, err := (&DaemonProxy{shells: client}).ListShells(ctx, "p1")

			switch {
			case tt.expectedError != nil:
				assert.ErrorIs(t, err, tt.expectedError)
			case tt.expectedText != "":
				assert.EqualError(t, err, tt.expectedText)
			default:
				require.NoError(t, err)
				assert.Equal(t, tt.expected, shells)
				assert.Equal(t, tt.expectedTabs, tabs)
			}
		})
	}
}

func TestShellProxy_Commands(t *testing.T) {
	ctx := context.Background()
	t.Run("Success: opening sends the place and the size and maps the shell", func(t *testing.T) {
		client := new(mockShellClient)
		client.On("OpenShell", "p1", "w1", uint32(158), uint32(41)).Return(connect.NewResponse(&shellv1.OpenShellResponse{
			Shell: &shellv1.Shell{ShellId: "sh-2", Name: "auth-worker", WorktreeId: "w1"},
		}), nil)

		shell, err := (&DaemonProxy{shells: client}).OpenShell(ctx, terminals.OpenShellDto{ProjectID: "p1", WorktreeID: "w1", Columns: 158, Rows: 41})

		require.NoError(t, err)
		assert.Equal(t, terminals.ShellDto{ShellID: "sh-2", Name: "auth-worker", WorktreeID: "w1"}, shell)
	})
	t.Run("Success: opening in a repository's folder sends its place", func(t *testing.T) {
		client := new(mockShellClient)
		client.On("OpenShell", "p1", "backend", uint32(80), uint32(24)).Return(connect.NewResponse(&shellv1.OpenShellResponse{
			Shell: &shellv1.Shell{ShellId: "sh-3", Name: "backend", WorkingDirectory: "/w/backend"},
		}), nil)

		shell, err := (&DaemonProxy{shells: client}).OpenShell(ctx, terminals.OpenShellDto{ProjectID: "p1", RepositoryPlace: "backend", Columns: 80, Rows: 24})

		require.NoError(t, err)
		assert.Equal(t, "backend", shell.Name)
	})
	t.Run("Fail: opening is refused with the Daemon's reason", func(t *testing.T) {
		client := new(mockShellClient)
		client.On("OpenShell", "p1", "", uint32(80), uint32(24)).Return(nil, connect.NewError(connect.CodeFailedPrecondition, errors.New("project is not open")))

		_, err := (&DaemonProxy{shells: client}).OpenShell(ctx, terminals.OpenShellDto{ProjectID: "p1", Columns: 80, Rows: 24})

		assert.EqualError(t, err, "project is not open")
	})
	t.Run("Success: a split sends the terminal it splits and the way", func(t *testing.T) {
		client := new(mockShellClient)
		client.On("OpenShell", "p1", "sh-1SPLIT_DIRECTION_STACKED", uint32(158), uint32(19)).Return(connect.NewResponse(&shellv1.OpenShellResponse{
			Shell: &shellv1.Shell{ShellId: "sh-2", Name: "main (2)", TabId: "tab-1"},
		}), nil).Once()
		client.On("OpenShell", "p1", "sh-1SPLIT_DIRECTION_SIDE_BY_SIDE", uint32(78), uint32(40)).Return(connect.NewResponse(&shellv1.OpenShellResponse{
			Shell: &shellv1.Shell{ShellId: "sh-3", Name: "main (3)", TabId: "tab-1"},
		}), nil).Once()
		proxy := &DaemonProxy{shells: client}

		stacked, err := proxy.OpenShell(ctx, terminals.OpenShellDto{
			ProjectID: "p1", Columns: 158, Rows: 19, SplitOf: &terminals.ShellSplitDto{ShellID: "sh-1", Direction: terminals.SplitStacked},
		})
		require.NoError(t, err)
		sideBySide, err := proxy.OpenShell(ctx, terminals.OpenShellDto{
			ProjectID: "p1", Columns: 78, Rows: 40, SplitOf: &terminals.ShellSplitDto{ShellID: "sh-1", Direction: terminals.SplitSideBySide},
		})
		require.NoError(t, err)

		assert.Equal(t, terminals.ShellDto{ShellID: "sh-2", Name: "main (2)", TabID: "tab-1"}, stacked)
		assert.Equal(t, "sh-3", sideBySide.ShellID)
	})
	t.Run("Success: a rename sends the name and maps the renamed shell", func(t *testing.T) {
		client := new(mockShellClient)
		client.On("RenameShell", "sh-1", "tests").Return(connect.NewResponse(&shellv1.RenameShellResponse{
			Shell: &shellv1.Shell{ShellId: "sh-1", Name: "tests"},
		}), nil)

		renamed, err := (&DaemonProxy{shells: client}).RenameShell(ctx, "sh-1", "tests")

		require.NoError(t, err)
		assert.Equal(t, terminals.ShellDto{ShellID: "sh-1", Name: "tests"}, renamed)
	})
	t.Run("Fail: a rename refused keeps the Daemon's reason", func(t *testing.T) {
		client := new(mockShellClient)
		client.On("RenameShell", "sh-1", "x").Return(nil, connect.NewError(connect.CodeInvalidArgument, errors.New("a terminal name may not be blank")))

		_, err := (&DaemonProxy{shells: client}).RenameShell(ctx, "sh-1", "x")

		assert.EqualError(t, err, "a terminal name may not be blank")
	})
	t.Run("Success: close, input and resize reach the Daemon", func(t *testing.T) {
		client := new(mockShellClient)
		client.On("CloseShell", "sh-1").Return(nil)
		client.On("SendShellInput", "sh-1", []byte("ls\r")).Return(nil)
		client.On("ResizeShell", "sh-1", uint32(118), uint32(35)).Return(nil)
		proxy := &DaemonProxy{shells: client}

		assert.NoError(t, proxy.CloseShell(ctx, "sh-1"))
		assert.NoError(t, proxy.SendShellInput(ctx, "sh-1", []byte("ls\r")))
		assert.NoError(t, proxy.ResizeShell(ctx, "sh-1", 118, 35))
		client.AssertExpectations(t)
	})
	t.Run("Fail: a lost Daemon is recognised on every command", func(t *testing.T) {
		client := new(mockShellClient)
		down := connect.NewError(connect.CodeUnavailable, errors.New("down"))
		client.On("CloseShell", mock.Anything).Return(down)
		client.On("SendShellInput", mock.Anything, mock.Anything).Return(down)
		client.On("ResizeShell", mock.Anything, mock.Anything, mock.Anything).Return(down)
		proxy := &DaemonProxy{shells: client}

		assert.ErrorIs(t, proxy.CloseShell(ctx, "sh-1"), rpcerror.ErrUnreachable)
		assert.ErrorIs(t, proxy.SendShellInput(ctx, "sh-1", nil), rpcerror.ErrUnreachable)
		assert.ErrorIs(t, proxy.ResizeShell(ctx, "sh-1", 1, 1), rpcerror.ErrUnreachable)
	})
}

// TestShellProxy_StreamShellOutput runs the proxy against the real shell handler, so the stream is a real Connect stream.
func TestShellProxy_StreamShellOutput(t *testing.T) {
	process := new(agent.MockRunningProcess)
	finished := make(chan struct{})
	var finish sync.Once
	process.On("Read", mock.Anything).Run(func(args mock.Arguments) { copy(args.Get(0).([]byte), "hi there") }).Return(8, nil).Once()
	process.On("Read", mock.Anything).Run(func(mock.Arguments) { <-finished }).Return(0, io.EOF).Maybe()
	process.On("Wait").Run(func(mock.Arguments) { <-finished }).Return(0).Maybe()
	process.On("Close").Return(nil).Maybe()
	process.On("HangUpSession").Maybe()
	process.On("Signal", agent.ProcessSignalHangUp).Run(func(mock.Arguments) { finish.Do(func() { close(finished) }) }).Return(nil).Maybe()
	processProxy, projects, worktrees := new(shell.MockShellProcessProxy), new(shell.MockProjectReader), new(shell.MockWorktreeLister)
	processProxy.On("Start", mock.Anything).Return(process, nil)
	projects.On("Get", mock.Anything, "p1").Return(project.ProjectDto{ProjectID: "p1", RootPath: "/alpha", IsOpen: true}, nil)
	shellRepository := new(shell.MockShellRepository)
	shellRepository.On("Save", mock.Anything, mock.Anything).Return(nil).Maybe()
	shellRepository.On("Delete", mock.Anything, mock.Anything).Return(nil).Maybe()
	shellRepository.On("DeleteByProject", mock.Anything, mock.Anything).Return(nil).Maybe()
	tabRepository := new(shell.MockShellTabRepository)
	tabRepository.On("Save", mock.Anything, mock.Anything).Return(nil).Maybe()
	tabRepository.On("Delete", mock.Anything, mock.Anything).Return(nil).Maybe()
	tabRepository.On("ListByProject", mock.Anything, mock.Anything).Return([]shell.ShellTab(nil), nil).Maybe()
	mux := http.NewServeMux()
	useCase := shell.Register(mux, shell.Deps{
		ProcessProxy: processProxy, ShellRepository: shellRepository, TabRepository: tabRepository, ProjectReader: projects, WorktreeLister: worktrees, Program: "/bin/sh",
	})
	t.Cleanup(func() { useCase.StopAll(context.Background()) })
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	proxy := NewDaemonProxy(server.Client(), server.URL)
	opened, err := proxy.OpenShell(context.Background(), terminals.OpenShellDto{ProjectID: "p1", Columns: 80, Rows: 24})
	require.NoError(t, err)

	t.Run("Success: output reaches the callback and the stream ends when the shell is closed", func(t *testing.T) {
		received := make(chan string, 4)
		ended := make(chan error, 1)
		go func() {
			ended <- proxy.StreamShellOutput(context.Background(), opened.ShellID, func(data []byte) { received <- string(data) })
		}()

		assert.Equal(t, "hi there", <-received)
		require.NoError(t, proxy.CloseShell(context.Background(), opened.ShellID))
		assert.NoError(t, <-ended)
	})
	t.Run("Success: cancelling the context ends the stream quietly", func(t *testing.T) {
		second, err := proxy.OpenShell(context.Background(), terminals.OpenShellDto{ProjectID: "p1", Columns: 80, Rows: 24})
		require.NoError(t, err)
		ctx, cancel := context.WithCancel(context.Background())
		ended := make(chan error, 1)
		go func() { ended <- proxy.StreamShellOutput(ctx, second.ShellID, func([]byte) {}) }()

		cancel()

		assert.NoError(t, <-ended)
	})
	t.Run("Fail: streaming an unknown shell reports the Daemon's reason", func(t *testing.T) {
		err := proxy.StreamShellOutput(context.Background(), "sh-none", func([]byte) {})

		assert.EqualError(t, err, "shell not found")
	})
}

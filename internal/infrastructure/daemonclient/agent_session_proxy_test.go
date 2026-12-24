package daemonclient

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"connectrpc.com/connect"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	agentv1 "github.com/CodeMachine0121/cajex/gen/cajex/agent/v1"
	"github.com/CodeMachine0121/cajex/gen/cajex/agent/v1/agentv1connect"
	"github.com/CodeMachine0121/cajex/internal/attach"
)

// agentServer answers the agent service from the functions a test sets; unset calls are unimplemented.
type agentServer struct {
	agentv1connect.UnimplementedAgentServiceHandler
	getAgent     func(agentID string) (*agentv1.Agent, error)
	sendInput    func(data []byte) error
	resizeAgent  func(size *agentv1.TerminalSize) error
	streamOutput func(stream *connect.ServerStream[agentv1.StreamOutputResponse]) error
}

func (s *agentServer) GetAgent(_ context.Context, request *connect.Request[agentv1.GetAgentRequest]) (*connect.Response[agentv1.GetAgentResponse], error) {
	agent, err := s.getAgent(request.Msg.GetAgentId())
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&agentv1.GetAgentResponse{Agent: agent}), nil
}

func (s *agentServer) SendInput(_ context.Context, request *connect.Request[agentv1.SendInputRequest]) (*connect.Response[agentv1.SendInputResponse], error) {
	return connect.NewResponse(&agentv1.SendInputResponse{}), s.sendInput(request.Msg.GetData())
}

func (s *agentServer) ResizeAgent(_ context.Context, request *connect.Request[agentv1.ResizeAgentRequest]) (*connect.Response[agentv1.ResizeAgentResponse], error) {
	return connect.NewResponse(&agentv1.ResizeAgentResponse{}), s.resizeAgent(request.Msg.GetSize())
}

func (s *agentServer) StreamOutput(_ context.Context, _ *connect.Request[agentv1.StreamOutputRequest], stream *connect.ServerStream[agentv1.StreamOutputResponse]) error {
	return s.streamOutput(stream)
}

func newProxy(t *testing.T, server *agentServer) *AgentSessionProxy {
	t.Helper()
	mux := http.NewServeMux()
	mux.Handle(agentv1connect.NewAgentServiceHandler(server))
	httpServer := httptest.NewServer(mux)
	t.Cleanup(httpServer.Close)
	return NewAgentSessionProxy(httpServer.Client(), httpServer.URL)
}

func TestAgentSessionProxy_Describe(t *testing.T) {
	exitCode := int32(3)
	tests := []struct {
		name          string
		agent         *agentv1.Agent
		err           error
		expected      attach.AgentStateDto
		expectedError error
	}{
		{name: "a running agent", agent: &agentv1.Agent{Status: agentv1.AgentStatus_AGENT_STATUS_RUNNING}, expected: attach.AgentStateDto{}},
		{name: "an exited agent with its code", agent: &agentv1.Agent{Status: agentv1.AgentStatus_AGENT_STATUS_EXITED, ExitCode: &exitCode}, expected: attach.AgentStateDto{Exited: true, ExitCode: new(3)}},
		{name: "an exited agent whose code is unknown", agent: &agentv1.Agent{Status: agentv1.AgentStatus_AGENT_STATUS_EXITED}, expected: attach.AgentStateDto{Exited: true}},
		{name: "an unknown agent", err: connect.NewError(connect.CodeNotFound, errors.New("agent not found")), expectedError: attach.ErrAgentNotFound},
		{name: "any other refusal keeps only the daemon's reason", err: connect.NewError(connect.CodeInternal, errors.New("boom")), expectedError: nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			proxy := newProxy(t, &agentServer{getAgent: func(string) (*agentv1.Agent, error) { return tt.agent, tt.err }})

			state, err := proxy.Describe(context.Background(), "agent-1")

			switch {
			case tt.expectedError != nil:
				assert.ErrorIs(t, err, tt.expectedError)
			case tt.err != nil:
				assert.EqualError(t, err, "boom")
			default:
				require.NoError(t, err)
				assert.Equal(t, tt.expected, state)
			}
		})
	}
	t.Run("a daemon that cannot be reached", func(t *testing.T) {
		mux := http.NewServeMux()
		httpServer := httptest.NewServer(mux)
		proxy := NewAgentSessionProxy(httpServer.Client(), httpServer.URL)
		httpServer.Close()

		_, err := proxy.Describe(context.Background(), "agent-1")

		assert.ErrorIs(t, err, attach.ErrDaemonUnreachable)
	})
}

func TestAgentSessionProxy_Watch(t *testing.T) {
	t.Run("output arrives in order and the end of the stream is io.EOF", func(t *testing.T) {
		proxy := newProxy(t, &agentServer{streamOutput: func(stream *connect.ServerStream[agentv1.StreamOutputResponse]) error {
			require.NoError(t, stream.Send(&agentv1.StreamOutputResponse{Data: []byte("one")}))
			return stream.Send(&agentv1.StreamOutputResponse{Data: []byte("two")})
		}})

		stream, err := proxy.Watch(context.Background(), "agent-1")
		require.NoError(t, err)
		defer func() { _ = stream.Close() }()

		first, err := stream.Receive()
		require.NoError(t, err)
		second, err := stream.Receive()
		require.NoError(t, err)
		_, end := stream.Receive()
		assert.Equal(t, "one", string(first))
		assert.Equal(t, "two", string(second))
		assert.ErrorIs(t, end, io.EOF)
	})
	t.Run("an unknown agent is reported when the stream is read", func(t *testing.T) {
		proxy := newProxy(t, &agentServer{streamOutput: func(*connect.ServerStream[agentv1.StreamOutputResponse]) error {
			return connect.NewError(connect.CodeNotFound, errors.New("agent not found"))
		}})

		stream, err := proxy.Watch(context.Background(), "agent-1")
		require.NoError(t, err)
		_, err = stream.Receive()

		assert.ErrorIs(t, err, attach.ErrAgentNotFound)
	})
	t.Run("a stream that fails is not mistaken for a normal end", func(t *testing.T) {
		proxy := newProxy(t, &agentServer{streamOutput: func(*connect.ServerStream[agentv1.StreamOutputResponse]) error {
			return connect.NewError(connect.CodeInternal, errors.New("boom"))
		}})

		stream, err := proxy.Watch(context.Background(), "agent-1")
		require.NoError(t, err)
		_, err = stream.Receive()

		assert.Error(t, err)
		assert.NotErrorIs(t, err, io.EOF)
	})
}

func TestAgentSessionProxy_InputAndResize(t *testing.T) {
	notRunning := connect.NewError(connect.CodeFailedPrecondition, errors.New("agent is not running"))
	t.Run("keystrokes and sizes reach the agent", func(t *testing.T) {
		var typed []byte
		var resized *agentv1.TerminalSize
		proxy := newProxy(t, &agentServer{
			sendInput:   func(data []byte) error { typed = data; return nil },
			resizeAgent: func(size *agentv1.TerminalSize) error { resized = size; return nil },
		})

		require.NoError(t, proxy.SendInput(context.Background(), "agent-1", []byte("hi")))
		require.NoError(t, proxy.Resize(context.Background(), "agent-1", attach.TerminalSizeVo{Columns: 120, Rows: 40}))

		assert.Equal(t, "hi", string(typed))
		assert.Equal(t, uint32(120), resized.GetColumns())
		assert.Equal(t, uint32(40), resized.GetRows())
	})
	t.Run("an agent that is not running is told apart", func(t *testing.T) {
		proxy := newProxy(t, &agentServer{
			sendInput:   func([]byte) error { return notRunning },
			resizeAgent: func(*agentv1.TerminalSize) error { return notRunning },
		})

		assert.ErrorIs(t, proxy.SendInput(context.Background(), "agent-1", []byte("x")), attach.ErrAgentNotRunning)
		assert.ErrorIs(t, proxy.Resize(context.Background(), "agent-1", attach.TerminalSizeVo{}), attach.ErrAgentNotRunning)
	})
	t.Run("a daemon that cannot be reached is not an agent that is not running", func(t *testing.T) {
		httpServer := httptest.NewServer(http.NewServeMux())
		proxy := NewAgentSessionProxy(httpServer.Client(), httpServer.URL)
		httpServer.Close()

		assert.ErrorIs(t, proxy.SendInput(context.Background(), "agent-1", []byte("x")), attach.ErrDaemonUnreachable)
		assert.ErrorIs(t, proxy.Resize(context.Background(), "agent-1", attach.TerminalSizeVo{}), attach.ErrDaemonUnreachable)
	})
}

// Package daemonclient reaches the running Cajex daemon as one of its clients.
package daemonclient

import (
	"context"
	"errors"
	"io"
	"net"

	"connectrpc.com/connect"

	agentv1 "github.com/CodeMachine0121/cajex/gen/cajex/agent/v1"
	"github.com/CodeMachine0121/cajex/gen/cajex/agent/v1/agentv1connect"
	"github.com/CodeMachine0121/cajex/internal/attach"
)

// AgentSessionProxy implements attach.IAgentSessionProxy over the daemon's agent service.
type AgentSessionProxy struct {
	client agentv1connect.AgentServiceClient
}

// NewAgentSessionProxy creates the proxy around an HTTP client that reaches the daemon.
func NewAgentSessionProxy(httpClient connect.HTTPClient, baseURL string) *AgentSessionProxy {
	return &AgentSessionProxy{client: agentv1connect.NewAgentServiceClient(httpClient, baseURL)}
}

// mapError turns a transport or Connect failure into the error attach understands; others pass through.
// When inputGoesToRunningAgent is set, a failed precondition means the agent is no longer running.
func mapError(err error, inputGoesToRunningAgent bool) error {
	switch {
	case err == nil:
		return nil
	case connect.CodeOf(err) == connect.CodeNotFound:
		return attach.ErrAgentNotFound
	case connect.CodeOf(err) == connect.CodeUnavailable || errors.As(err, new(*net.OpError)):
		return attach.ErrDaemonUnreachable
	case inputGoesToRunningAgent && connect.CodeOf(err) == connect.CodeFailedPrecondition:
		return attach.ErrAgentNotRunning
	}
	return err
}

// Describe reports whether the agent has exited and with which code.
func (p *AgentSessionProxy) Describe(ctx context.Context, agentID string) (attach.AgentStateDto, error) {
	response, err := p.client.GetAgent(ctx, connect.NewRequest(&agentv1.GetAgentRequest{AgentId: agentID}))
	if err != nil {
		return attach.AgentStateDto{}, mapError(err, false)
	}
	agent := response.Msg.GetAgent()
	state := attach.AgentStateDto{Exited: agent.GetStatus() == agentv1.AgentStatus_AGENT_STATUS_EXITED}
	if agent.ExitCode != nil {
		exitCode := int(agent.GetExitCode())
		state.ExitCode = &exitCode
	}
	return state, nil
}

// Watch follows the agent's output, recent output first. The daemon answers a stream only once the agent has output to
// show, so the call is made in the background: Watch returns at once and Receive waits for the first output.
func (p *AgentSessionProxy) Watch(ctx context.Context, agentID string) (attach.IOutputStream, error) {
	streamContext, cancel := context.WithCancel(ctx)
	stream := &outputStream{cancel: cancel, opened: make(chan struct{})}
	go func() {
		defer close(stream.opened)
		stream.source, stream.openErr = p.client.StreamOutput(streamContext, connect.NewRequest(&agentv1.StreamOutputRequest{AgentId: agentID}))
	}()
	return stream, nil
}

// SendInput types the data into the agent's terminal.
func (p *AgentSessionProxy) SendInput(ctx context.Context, agentID string, data []byte) error {
	_, err := p.client.SendInput(ctx, connect.NewRequest(&agentv1.SendInputRequest{AgentId: agentID, Data: data}))
	return mapError(err, true)
}

// Resize gives the agent's terminal the size.
func (p *AgentSessionProxy) Resize(ctx context.Context, agentID string, size attach.TerminalSizeVo) error {
	_, err := p.client.ResizeAgent(ctx, connect.NewRequest(&agentv1.ResizeAgentRequest{
		AgentId: agentID,
		Size:    &agentv1.TerminalSize{Columns: uint32(size.Columns), Rows: uint32(size.Rows)},
	}))
	return mapError(err, true)
}

// outputStream adapts the Connect stream to attach.IOutputStream.
type outputStream struct {
	cancel  context.CancelFunc
	opened  chan struct{}
	source  *connect.ServerStreamForClient[agentv1.StreamOutputResponse]
	openErr error
}

// Receive returns the next output, io.EOF when the stream ended without an error.
func (s *outputStream) Receive() ([]byte, error) {
	<-s.opened
	if s.openErr != nil {
		return nil, mapError(s.openErr, false)
	}
	if s.source.Receive() {
		return s.source.Msg().GetData(), nil
	}
	if err := s.source.Err(); err != nil {
		return nil, mapError(err, false)
	}
	return nil, io.EOF
}

// Close ends the stream, including a call that is still waiting for the daemon.
func (s *outputStream) Close() error {
	s.cancel()
	<-s.opened
	if s.openErr != nil {
		return nil
	}
	return s.source.Close()
}

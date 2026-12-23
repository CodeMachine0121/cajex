package orchestrator

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"connectrpc.com/connect"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/CodeMachine0121/cajex/gen/cajex/agent/v1/agentv1connect"
	"github.com/CodeMachine0121/cajex/gen/cajex/change/v1/changev1connect"
	"github.com/CodeMachine0121/cajex/gen/cajex/orchestrator/v1/orchestratorv1connect"
	"github.com/CodeMachine0121/cajex/gen/cajex/worktree/v1/worktreev1connect"
)

var errDaemonUnreachable = errors.New("cannot reach the cajex daemon")

// ToolServices are the Daemon's services the tools call.
type ToolServices struct {
	Orchestrator orchestratorv1connect.OrchestratorServiceClient
	Agents       agentv1connect.AgentServiceClient
	Worktrees    worktreev1connect.WorktreeServiceClient
	Changes      changev1connect.ChangeServiceClient
}

// toolErrorOf turns a failed call into the error the model reads: the daemon's own message, or a hint that the
// daemon is not there.
func toolErrorOf(err error) error {
	if connect.CodeOf(err) == connect.CodeUnavailable {
		return errDaemonUnreachable
	}
	var connectError *connect.Error
	if errors.As(err, &connectError) {
		return errors.New(connectError.Message())
	}
	return err
}

// callDaemon sends one request to the daemon as the agent holding the token; a failure comes back as the error the
// model reads.
func callDaemon[Request, Response any](ctx context.Context, token string, message *Request,
	invoke func(context.Context, *connect.Request[Request]) (*connect.Response[Response], error)) (*Response, error) {
	request := connect.NewRequest(message)
	request.Header().Set("Authorization", bearerPrefix+token)
	response, err := invoke(ctx, request)
	if err != nil {
		return nil, toolErrorOf(err)
	}
	return response.Msg, nil
}

// wireName is the name a tool shows for a value of a wire enum, whose own name starts with the prefix.
func wireName(value fmt.Stringer, prefix string) string {
	return strings.ToLower(strings.TrimPrefix(value.String(), prefix))
}

// toolTime is a time on the wire as the tools show it, in RFC 3339; empty for none.
func toolTime(unixMilli int64) string {
	if unixMilli == 0 {
		return ""
	}
	return time.UnixMilli(unixMilli).UTC().Format(time.RFC3339)
}

// NewToolServer is the MCP tool server an agent loads: tools that call the daemon with the agent's token, or no tool
// at all without a token.
func NewToolServer(services ToolServices, token, version string) *mcp.Server {
	server := mcp.NewServer(&mcp.Implementation{Name: BridgeName, Version: version}, nil)
	if token == "" {
		// A program the Developer runs on their own may load the bridge from a global file: it gets no tool.
		return server
	}
	addTeamTools(server, services, token)
	addProgramTools(server, services, token)
	addAgentTools(server, services, token)
	addWorktreeTools(server, services, token)
	addBoardTools(server, services, token)
	return server
}

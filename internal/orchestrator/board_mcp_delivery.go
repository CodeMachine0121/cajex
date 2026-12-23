package orchestrator

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	agentv1 "github.com/CodeMachine0121/cajex/gen/cajex/agent/v1"
)

// ListedBoard is one Board in the boards tool's answer.
type ListedBoard struct {
	Name     string `json:"name"`
	OpenedAt string `json:"opened_at" jsonschema:"RFC 3339 time"`
}

// ListBoardsOutput is what the boards tool answers.
type ListBoardsOutput struct {
	Boards []ListedBoard `json:"boards"`
}

// CloseBoardInput is what the close tool takes.
type CloseBoardInput struct {
	Name string `json:"name" jsonschema:"name of the board, from cajex_list_boards"`
}

// CloseBoardOutput is what the close tool answers.
type CloseBoardOutput struct {
	Name            string   `json:"name"`
	StoppedAgentIDs []string `json:"stopped_agent_ids"`
}

// addBoardTools gives the agent the tools it sees and closes Boards with.
func addBoardTools(server *mcp.Server, services ToolServices, token string) {
	mcp.AddTool(server, &mcp.Tool{
		Name:        "cajex_list_boards",
		Description: "List the open boards of your project, the named groups its agents work in.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, _ NoInput) (*mcp.CallToolResult, ListBoardsOutput, error) {
		response, err := callDaemon(ctx, token, &agentv1.ListBoardsRequest{}, services.Agents.ListBoards)
		if err != nil {
			return nil, ListBoardsOutput{}, err
		}
		output := ListBoardsOutput{Boards: make([]ListedBoard, 0, len(response.GetBoards()))}
		for _, board := range response.GetBoards() {
			output.Boards = append(output.Boards, ListedBoard{Name: board.GetName(), OpenedAt: toolTime(board.GetCreatedAtUnixMilli())})
		}
		return nil, output, nil
	})

	mcp.AddTool(server, &mcp.Tool{
		Name:        "cajex_close_board",
		Description: "Close a board and stop every agent on it. It is refused when an agent on it is neither you nor below you.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, input CloseBoardInput) (*mcp.CallToolResult, CloseBoardOutput, error) {
		response, err := callDaemon(ctx, token, &agentv1.CloseBoardRequest{Name: input.Name}, services.Agents.CloseBoard)
		if err != nil {
			return nil, CloseBoardOutput{}, err
		}
		return nil, CloseBoardOutput{Name: input.Name, StoppedAgentIDs: append([]string{}, response.GetStoppedAgentIds()...)}, nil
	})
}

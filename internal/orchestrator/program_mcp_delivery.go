package orchestrator

import (
	"context"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	orchestratorv1 "github.com/CodeMachine0121/cajex/gen/cajex/orchestrator/v1"
)

// ListProgramsInput is what the programs tool takes.
type ListProgramsInput struct {
	Fresh bool `json:"fresh,omitempty" jsonschema:"ask every installed program again instead of using answers of the last minutes"`
}

// ListedModels is what a program tells about its models.
type ListedModels struct {
	State  string   `json:"state" jsonschema:"listed; not_listed: the program cannot list them; failed: it did not tell, see reason; limited: the Developer allows only these"`
	Reason string   `json:"reason"`
	Names  []string `json:"names" jsonschema:"model ids to pass to cajex_spawn_agent"`
}

// ListedLimit is one usage limit of a program.
type ListedLimit struct {
	Name        string  `json:"name"`
	PercentLeft float64 `json:"percent_left"`
	ResetsAt    string  `json:"resets_at" jsonschema:"RFC 3339 time the limit is full again; empty when the program does not say"`
}

// ListedAllowance is how much of its usage limits a program has left.
type ListedAllowance struct {
	State             string        `json:"state" jsonschema:"known, unknown, or failed: the program did not tell, see reason"`
	Reason            string        `json:"reason"`
	Limits            []ListedLimit `json:"limits"`
	LearnedSecondsAgo *int64        `json:"learned_seconds_ago,omitempty" jsonschema:"how old the figures are; only when known"`
}

// ListedProgram is one agent program in the programs tool's answer.
type ListedProgram struct {
	ID               string          `json:"id"`
	Name             string          `json:"name"`
	Installed        bool            `json:"installed"`
	IsDefault        bool            `json:"is_default" jsonschema:"true for the program an agent runs when none is named"`
	Default          bool            `json:"default" jsonschema:"old name of is_default"`
	PermissionLevels []string        `json:"permission_levels"`
	Wake             string          `json:"wake" jsonschema:"woken: messages wake its agents when they are idle; not_woken: they see them only when they read their inbox"`
	WasWakeTried     bool            `json:"was_wake_tried" jsonschema:"false when waking its agents was built from its documentation and not yet tried"`
	WakeTried        bool            `json:"wake_tried" jsonschema:"old name of was_wake_tried"`
	Models           ListedModels    `json:"models"`
	Allowance        ListedAllowance `json:"allowance"`
}

// ListProgramsOutput is what the programs tool answers.
type ListProgramsOutput struct {
	Programs               []ListedProgram `json:"programs"`
	HighestPermissionLevel string          `json:"highest_permission_level" jsonschema:"the highest permission level the Developer lets you give"`
}

// addProgramTools gives the agent the tool it chooses an agent program and a model with.
func addProgramTools(server *mcp.Server, services ToolServices, token string) {
	mcp.AddTool(server, &mcp.Tool{
		Name: "cajex_list_programs",
		Description: "List the agent programs an agent can run: whether each is installed, its permission levels, whether its idle agents are woken by messages, the models it reports and " +
			"how much of its allowance (usage limits) is left. Look before you spawn an agent, and when one stands still. Asking " +
			"the programs may take some seconds; recent answers are reused unless fresh is true.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, input ListProgramsInput) (*mcp.CallToolResult, ListProgramsOutput, error) {
		response, err := callDaemon(ctx, token, &orchestratorv1.LookAtProgramsRequest{Fresh: input.Fresh}, services.Orchestrator.LookAtPrograms)
		if err != nil {
			return nil, ListProgramsOutput{}, err
		}
		output := ListProgramsOutput{Programs: make([]ListedProgram, 0, len(response.GetPrograms())), HighestPermissionLevel: response.GetHighestPermissionLevel()}
		for _, program := range response.GetPrograms() {
			models, allowance := program.GetModels(), program.GetAllowance()
			isDefault := program.GetIsDefault() || program.GetDefault()
			wasWakeTried := program.GetWasWakeTried() || program.GetWakeTried()
			listed := ListedProgram{
				ID: program.GetId(), Name: program.GetName(), Installed: program.GetInstalled(),
				IsDefault: isDefault, Default: isDefault,
				PermissionLevels: append([]string{}, program.GetPermissionLevels()...),
				Wake:             program.GetWake(), WasWakeTried: wasWakeTried, WakeTried: wasWakeTried,
				Models:    ListedModels{State: models.GetState(), Reason: models.GetReason(), Names: append([]string{}, models.GetNames()...)},
				Allowance: ListedAllowance{State: allowance.GetState(), Reason: allowance.GetReason(), Limits: make([]ListedLimit, 0, len(allowance.GetLimits()))},
			}
			for _, limit := range allowance.GetLimits() {
				listed.Allowance.Limits = append(listed.Allowance.Limits, ListedLimit{
					Name: limit.GetName(), PercentLeft: limit.GetPercentLeft(), ResetsAt: toolTime(limit.GetResetsAtUnixMilli()),
				})
			}
			if allowance.GetState() == "known" {
				listed.Allowance.LearnedSecondsAgo = new(allowance.GetLearnedAgoMilli() / time.Second.Milliseconds())
			}
			output.Programs = append(output.Programs, listed)
		}
		return nil, output, nil
	})
}

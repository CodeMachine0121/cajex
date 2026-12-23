package orchestrator

import (
	"context"

	"github.com/CodeMachine0121/cajex/internal/agent"
	"github.com/CodeMachine0121/cajex/internal/authorization"
)

// TypeUseCase lets an agent type to the agents below it.
type TypeUseCase struct {
	agents IAgentRunner
	reach  *authorization.ReachUseCase
}

// NewTypeUseCase creates the use case; reach tells whom the one that types may type to.
func NewTypeUseCase(agents IAgentRunner, reach *authorization.ReachUseCase) *TypeUseCase {
	return &TypeUseCase{agents: agents, reach: reach}
}

// Type types the text to an agent below the caller as if at its screen. The caller itself and every agent outside its
// Agent Subtree are refused.
func (u *TypeUseCase) Type(ctx context.Context, claims AgentTokenClaimsVo, dto TypeToAgentDto) error {
	if dto.AgentID == claims.AgentID {
		return agent.ErrTypingToItself
	}
	if err := u.reach.RequireAgent(ctx, claims.ToCaller(), dto.AgentID); err != nil {
		return err
	}
	return u.agents.Type(ctx, agent.TypeDto{AgentID: dto.AgentID, Text: dto.Text, Submit: dto.Submit, TypistID: claims.AgentID})
}

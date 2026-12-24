package agent

import "context"

// RecordProgramSession takes a Session Report for a live agent: validates the conversation id, verifies the report
// came from the agent's own Agent Program process, ignores reports whose sequence is not newer than the last taken
// one, and persists the agent record only when the conversation id changes. Returns recorded=true when the sequence
// was taken.
func (u *AgentUseCase) RecordProgramSession(ctx context.Context, dto ProgramSessionReportDto) (bool, error) {
	sessionID, err := NewProgramSessionIDVo(dto.ProgramSessionID)
	if err != nil {
		return false, err
	}
	return u.live.TakeSession(ctx, dto, sessionID)
}

// VerifyHookOrigin checks that a hook call (such as a Turn Reminder reading the inbox) came from the agent's own
// Agent Program process.
func (u *AgentUseCase) VerifyHookOrigin(agentID string, origin HookOriginVo) error {
	return u.live.VerifyHookOrigin(agentID, origin)
}

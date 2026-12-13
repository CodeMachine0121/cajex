package agent

import (
	"context"
	"fmt"
)

// RecordProgramSession takes a Session Report for a live agent: validates the conversation id, verifies the report
// came from the agent's own Agent Program process, ignores reports whose sequence is not newer than the last taken
// one, and persists the agent record only when the conversation id changes. Returns recorded=true when the sequence
// was taken.
func (u *AgentUseCase) RecordProgramSession(ctx context.Context, dto ProgramSessionReportDto) (bool, error) {
	sessionID, err := NewProgramSessionIDVo(dto.ProgramSessionID)
	if err != nil {
		return false, err
	}
	u.mutex.Lock()
	live, found := u.running[dto.AgentID]
	if !found || !live.isProgramRunning() {
		u.mutex.Unlock()
		return false, ErrAgentNotRunning.Reworded(fmt.Sprintf("agent %s is not running", dto.AgentID))
	}
	if err := live.domain.VerifyHookOrigin(dto.Origin, live.process.ProcessID()); err != nil {
		u.mutex.Unlock()
		return false, err
	}
	if dto.Seq <= live.lastReportSeq {
		u.mutex.Unlock()
		return false, nil
	}
	changed := live.domain.ReportProgramSession(sessionID, dto.Seq, live.lastReportSeq)
	live.lastReportSeq = dto.Seq
	var staged []stagedRecord
	if changed {
		staged = append(staged, u.records.stage(live.domain, false))
	}
	u.mutex.Unlock()
	u.records.writeAll(ctx, staged, "record agent session")
	return true, nil
}

// VerifyHookOrigin checks that a hook call (such as a Turn Reminder reading the inbox) came from the agent's own
// Agent Program process.
func (u *AgentUseCase) VerifyHookOrigin(agentID string, origin HookOriginVo) error {
	u.mutex.Lock()
	live, found := u.running[agentID]
	if !found || !live.isProgramRunning() {
		u.mutex.Unlock()
		return ErrAgentNotRunning.Reworded(fmt.Sprintf("agent %s is not running", agentID))
	}
	err := live.domain.VerifyHookOrigin(origin, live.process.ProcessID())
	u.mutex.Unlock()
	return err
}

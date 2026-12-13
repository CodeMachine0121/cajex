package agent

import (
	"context"
	"fmt"
)

// RecordProgramSession takes a Session Report for a live agent: validates the conversation id, ignores reports whose
// sequence is not newer than the last taken one, and persists the agent record only when the conversation id changes.
// Returns recorded=true when the sequence was taken.
func (u *AgentUseCase) RecordProgramSession(ctx context.Context, dto ProgramSessionReportDto) (bool, error) {
	sessionID, err := NewProgramSessionIDVo(dto.ProgramSessionID)
	if err != nil {
		return false, err
	}
	u.mutex.Lock()
	live, found := u.running[dto.AgentID]
	if !found || !live.isProgramRunning() || live.domain.IsExited() {
		u.mutex.Unlock()
		return false, ErrAgentNotRunning.Reworded(fmt.Sprintf("agent %s is not running", dto.AgentID))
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

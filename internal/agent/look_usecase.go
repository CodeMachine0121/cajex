package agent

import (
	"context"
	"time"
)

// Look shows one agent as it is now: its record, how long it has been quiet and its newest output, which for an ended
// agent is there only while its output is kept. Who may see the output is the caller's to decide.
func (u *AgentUseCase) Look(ctx context.Context, id string) (AgentLookDto, error) {
	found, err := u.Get(ctx, id)
	if err != nil {
		return AgentLookDto{}, err
	}
	look := AgentLookDto{Agent: found}
	live, kept, isKept := u.live.FindOutput(id)
	switch {
	case live != nil:
		if quietFor, _, known := live.screen.Quiet(time.Time{}); known && live.isProgramRunning() {
			look.QuietFor = &quietFor
		}
		look.Output, look.OutputKept = live.screen.RecentOutput()
	case isKept:
		look.Output, look.OutputKept = kept.Screen.RecentOutput()
	case found.Status == AgentStatusQueued:
		// It has printed nothing yet, which is all there is to show.
		look.OutputKept = true
	}
	return look, nil
}

// RememberWorkGiven remembers that the Parent Agent just gave the agent work: a new quiet spell begins with it.
func (u *AgentUseCase) RememberWorkGiven(id string) {
	u.live.RememberWorkGiven(id)
}

// QuietSubAgents lists, by identifier, the running Sub-agents that have been quiet for at least the time given in a
// spell that is not settled yet. Frozen agents and those being stopped are not among them.
func (u *AgentUseCase) QuietSubAgents(atLeast time.Duration) []QuietAgentDto {
	return u.live.QuietSubAgents(atLeast)
}

// SettleQuietSpell remembers that nobody has to be told about the agent's quiet spell that began at the moment given.
func (u *AgentUseCase) SettleQuietSpell(id string, since time.Time) {
	u.live.SettleQuietSpell(id, since)
}

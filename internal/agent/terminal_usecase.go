package agent

import "context"

// SendInput types into a running agent.
func (u *AgentUseCase) SendInput(ctx context.Context, id string, data []byte) error {
	live, found := u.liveAgent(id)
	if !found {
		return u.requireExisting(ctx, id)
	}
	if !live.isProgramRunning() {
		return ErrAgentNotRunning
	}
	_, err := live.process.Write(data)
	return err
}

// Resize changes the terminal size of a running agent.
func (u *AgentUseCase) Resize(ctx context.Context, id string, size TerminalSizeVo) error {
	live, found := u.liveAgent(id)
	if !found {
		return u.requireExisting(ctx, id)
	}
	if !live.isProgramRunning() {
		return ErrAgentNotRunning
	}
	return live.process.Resize(size)
}

// requireExisting turns "not live" into the right refusal: known agents are not running, unknown ones are not found.
func (u *AgentUseCase) requireExisting(ctx context.Context, id string) error {
	if _, err := u.repository.FindByID(ctx, id); err != nil {
		return err
	}
	return ErrAgentNotRunning
}

package agent

import (
	"context"
	"time"
)

// submitDelay parts a typed text from the Enter that submits it: a program that reads both at once may take them for a
// paste, in which Enter is only a line break.
const submitDelay = 100 * time.Millisecond

var enterKey = []byte("\r")

// SendInput types into a running agent.
func (u *AgentUseCase) SendInput(ctx context.Context, id string, data []byte) error {
	live, found := u.liveAgent(id)
	if !found {
		return u.requireExisting(ctx, id)
	}
	if !live.isProgramRunning() {
		return ErrAgentNotRunning
	}
	if _, err := live.process.Write(data); err != nil {
		return err
	}
	if interruptKey.Match(data) {
		u.watchForRest(live, interruptRestPatience)
	}
	return nil
}

// Type types a text into a running agent as if at its screen, and submits it when asked. An agent that waits in the
// Spawn Queue, is frozen or has ended is refused. Typing by the Parent Agent is remembered as work given.
func (u *AgentUseCase) Type(ctx context.Context, dto TypeDto) error {
	if dto.Text == "" && !dto.Submit {
		return ErrNothingToType
	}
	live, found := u.liveAgent(dto.AgentID)
	if !found {
		record, err := u.repository.FindByID(ctx, dto.AgentID)
		if err != nil {
			return err
		}
		if record.ToDomain().IsQueued() {
			return ErrAgentWaiting
		}
		return ErrAgentNotRunning
	}
	u.mutex.Lock()
	frozen := live.domain.IsFrozen()
	u.mutex.Unlock()
	switch {
	case !live.isProgramRunning():
		return ErrAgentNotRunning
	case frozen:
		return ErrAgentFrozen
	}

	live.typing.Lock()
	defer live.typing.Unlock()
	if dto.Text != "" {
		if _, err := live.process.Write(live.screen.Encode(dto.Text)); err != nil {
			return err
		}
		if interruptKey.MatchString(dto.Text) {
			u.watchForRest(live, interruptRestPatience)
		}
	}
	if dto.Submit {
		if dto.Text != "" {
			time.Sleep(submitDelay)
		}
		if _, err := live.process.Write(enterKey); err != nil {
			return err
		}
	}
	if dto.TypistID != "" && dto.TypistID == live.domain.ParentAgentID() {
		u.WorkGiven(dto.AgentID)
	}
	return nil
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
	live.screen.Resize(size)
	return live.process.Resize(size)
}

// requireExisting turns "not live" into the right refusal: known agents are not running, unknown ones are not found.
func (u *AgentUseCase) requireExisting(ctx context.Context, id string) error {
	if _, err := u.repository.FindByID(ctx, id); err != nil {
		return err
	}
	return ErrAgentNotRunning
}

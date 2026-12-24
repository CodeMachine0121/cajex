package sqlite

import "gorm.io/gorm"

// Repositories are the repositories of every feature on one record store.
type Repositories struct {
	Projects       *ProjectRepository
	Agents         *AgentRepository
	Boards         *BoardRepository
	Worktrees      *WorktreeRepository
	ViewedMarks    *ViewedMarkRepository
	Messages       *MessageRepository
	AgentWorktrees *AgentWorktreeRepository
	Shells         *ShellRepository
	ShellTabs      *ShellTabRepository
	PairedDevices  *PairedDeviceRepository
}

// NewRepositories creates them and brings the tables of the store in line with their records; the first table that
// cannot be is the error.
func NewRepositories(db *gorm.DB) (Repositories, error) {
	projects, err := NewProjectRepository(db)
	if err != nil {
		return Repositories{}, err
	}
	agents, err := NewAgentRepository(db)
	if err != nil {
		return Repositories{}, err
	}
	boards, err := NewBoardRepository(db)
	if err != nil {
		return Repositories{}, err
	}
	worktrees, err := NewWorktreeRepository(db)
	if err != nil {
		return Repositories{}, err
	}
	viewedMarks, err := NewViewedMarkRepository(db)
	if err != nil {
		return Repositories{}, err
	}
	messages, err := NewMessageRepository(db)
	if err != nil {
		return Repositories{}, err
	}
	agentWorktrees, err := NewAgentWorktreeRepository(db)
	if err != nil {
		return Repositories{}, err
	}
	shells, err := NewShellRepository(db)
	if err != nil {
		return Repositories{}, err
	}
	shellTabs, err := NewShellTabRepository(db)
	if err != nil {
		return Repositories{}, err
	}
	pairedDevices, err := NewPairedDeviceRepository(db)
	if err != nil {
		return Repositories{}, err
	}
	return Repositories{
		Projects: projects, Agents: agents, Boards: boards, Worktrees: worktrees, ViewedMarks: viewedMarks, Messages: messages,
		AgentWorktrees: agentWorktrees, Shells: shells, ShellTabs: shellTabs, PairedDevices: pairedDevices,
	}, nil
}

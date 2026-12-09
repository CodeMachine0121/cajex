// Package orchestrator lets agents of one project work as a team: it signs Agent Tokens, prepares every agent launch,
// and serves spawning, listing, messaging and result reporting to agents that present their token.
package orchestrator

import (
	"time"

	"github.com/CodeMachine0121/cajex/internal/authorization"
	"github.com/CodeMachine0121/cajex/internal/worktree"
)

// Message is the stored record of one message between two agents of a project.
type Message struct {
	ID               string `gorm:"primaryKey"`
	ProjectID        string `gorm:"index"`
	SenderAgentID    string
	SenderName       string
	RecipientAgentID string `gorm:"index"`
	Kind             string
	Body             string
	CreatedAt        time.Time
	// ReadAt is nil while the recipient has not read the message.
	ReadAt *time.Time
}

// ToDto turns the record into the shape the recipient reads.
func (m Message) ToDto() InboxMessageDto {
	return InboxMessageDto{
		MessageID:     m.ID,
		SenderAgentID: m.SenderAgentID,
		SenderName:    m.SenderName,
		Kind:          MessageKind(m.Kind),
		Body:          m.Body,
		SentAt:        m.CreatedAt,
	}
}

// ToProjectMessageDto turns the record into the shape the Developer reads; the recipient's name is not stored.
func (m Message) ToProjectMessageDto(recipientName string) ProjectMessageDto {
	return ProjectMessageDto{
		MessageID:        m.ID,
		SenderAgentID:    m.SenderAgentID,
		SenderName:       m.SenderName,
		RecipientAgentID: m.RecipientAgentID,
		RecipientName:    recipientName,
		Kind:             MessageKind(m.Kind),
		Body:             m.Body,
		SentAt:           m.CreatedAt,
		Read:             m.ReadAt != nil,
	}
}

// AgentWorktree is the stored link between a spawned agent and the worktree it works in. Several agents may link to
// the same worktree when they share it; an agent spawned into the project folder has no link.
type AgentWorktree struct {
	AgentID      string `gorm:"primaryKey"`
	ProjectID    string `gorm:"index"`
	WorktreeID   string `gorm:"index"`
	Branch       string
	BaseBranch   string
	CheckoutPath string
	// Cut is true when the spawn made the worktree for this agent, false when it was given one to share. Links stored
	// before this was recorded read false.
	Cut       bool
	CreatedAt time.Time
}

// ToCutWorktree is the link as the authorization guard knows a worktree cut for an agent.
func (a AgentWorktree) ToCutWorktree() authorization.CutWorktreeVo {
	return authorization.CutWorktreeVo{AgentID: a.AgentID, CheckoutPath: a.CheckoutPath}
}

// ToWorktreeDto is the linked worktree as the worktree feature describes it.
func (a AgentWorktree) ToWorktreeDto() worktree.WorktreeDto {
	return worktree.WorktreeDto{WorktreeID: a.WorktreeID, Branch: a.Branch, BaseBranch: a.BaseBranch, CheckoutPath: a.CheckoutPath}
}

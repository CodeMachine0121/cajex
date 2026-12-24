// Package orchestrator lets agents of one project work as a team: it signs Agent Tokens, prepares every agent launch,
// and serves spawning, listing, messaging and result reporting to agents that present their token.
package orchestrator

import (
	"time"

	"github.com/CodeMachine0121/cajex/internal/authorization"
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
	// ReplyToMessageID is the message a Reply answers; empty for every other kind.
	ReplyToMessageID string
	// WakesRecipient tells whether the message wakes its recipient when it is idle, as decided when it was sent. It is false for
	// messages stored before agents were woken.
	WakesRecipient bool
}

// Excerpt is how the message begins, short enough to recognise it by.
func (m Message) Excerpt() string {
	characters := []rune(m.Body)
	return string(characters[:min(len(characters), excerptCharacters)])
}

// ToDto turns the record into the shape the recipient reads.
func (m Message) ToDto() InboxMessageDto {
	return InboxMessageDto{
		MessageID:        m.ID,
		SenderAgentID:    m.SenderAgentID,
		SenderName:       m.SenderName,
		Kind:             MessageKind(m.Kind),
		Body:             m.Body,
		SentAt:           m.CreatedAt,
		ReplyToMessageID: m.ReplyToMessageID,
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
		ReplyToMessageID: m.ReplyToMessageID,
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
	// CreatedForAgent is true when the spawn made the worktree for this agent, false when it was given one to share. Links stored
	// before this was recorded read false.
	CreatedForAgent bool `gorm:"column:cut"`
	CreatedAt       time.Time
}

// ToCutWorktree is the link as the authorization guard knows a worktree cut for an agent.
func (a AgentWorktree) ToCutWorktree() authorization.CutWorktreeVo {
	return authorization.CutWorktreeVo{AgentID: a.AgentID, CheckoutPath: a.CheckoutPath}
}

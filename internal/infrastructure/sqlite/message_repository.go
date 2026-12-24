package sqlite

import (
	"context"
	"fmt"
	"slices"
	"time"

	"gorm.io/gorm"

	"github.com/CodeMachine0121/cajex/internal/orchestrator"
)

// formerRequestKind is the kind a Request was stored with up to Cajex 1.6.0.
const formerRequestKind = "message"

// MessageRepository implements orchestrator.IMessageRepository on the record store.
type MessageRepository struct {
	db *gorm.DB
}

// NewMessageRepository creates the repository, syncs the message table from the entity and gives the Requests stored under
// their former kind the one they have now.
func NewMessageRepository(db *gorm.DB) (*MessageRepository, error) {
	if err := db.AutoMigrate(&orchestrator.Message{}); err != nil {
		return nil, fmt.Errorf("sync message records: %w", err)
	}
	formerRequests := db.Model(&orchestrator.Message{}).Where("kind = ?", formerRequestKind)
	if err := formerRequests.Update("kind", string(orchestrator.MessageKindRequest)).Error; err != nil {
		return nil, fmt.Errorf("rename the kind of stored requests: %w", err)
	}
	return &MessageRepository{db: db}, nil
}

// Create stores a new message.
func (r *MessageRepository) Create(ctx context.Context, record *orchestrator.Message) error {
	return r.db.WithContext(ctx).Create(record).Error
}

// TakeUnread returns the recipient's unread messages of the project oldest first and marks them read, in one
// transaction, so two readers never receive the same message.
func (r *MessageRepository) TakeUnread(ctx context.Context, projectID, recipientAgentID string, readAt time.Time) ([]orchestrator.Message, error) {
	if projectID == "" || recipientAgentID == "" {
		return nil, ErrEmptyIdentifier
	}
	var records []orchestrator.Message
	err := r.db.WithContext(ctx).Transaction(func(transaction *gorm.DB) error {
		if err := transaction.
			Where("project_id = ? AND recipient_agent_id = ? AND read_at IS NULL", projectID, recipientAgentID).
			Order("created_at ASC").Order("id ASC").
			Find(&records).Error; err != nil {
			return err
		}
		if len(records) == 0 {
			return nil
		}
		identifiers := make([]string, 0, len(records))
		for _, record := range records {
			identifiers = append(identifiers, record.ID)
		}
		return transaction.Model(&orchestrator.Message{}).Where("id IN ?", identifiers).Update("read_at", readAt).Error
	})
	if err != nil {
		return nil, err
	}
	return records, nil
}

// MarkUnread makes those of the messages unread again that are the recipient's in the project.
func (r *MessageRepository) MarkUnread(ctx context.Context, projectID, recipientAgentID string, ids []string) error {
	if projectID == "" || recipientAgentID == "" {
		return ErrEmptyIdentifier
	}
	return r.db.WithContext(ctx).Model(&orchestrator.Message{}).
		Where("project_id = ? AND recipient_agent_id = ? AND id IN ?", projectID, recipientAgentID, ids).
		Update("read_at", nil).Error
}

// FindByID returns the message or orchestrator.ErrMessageNotFound.
func (r *MessageRepository) FindByID(ctx context.Context, id string) (*orchestrator.Message, error) {
	if id == "" {
		return nil, ErrEmptyIdentifier
	}
	var records []orchestrator.Message
	if err := r.db.WithContext(ctx).Where("id = ?", id).Limit(1).Find(&records).Error; err != nil {
		return nil, err
	}
	if len(records) == 0 {
		return nil, orchestrator.ErrMessageNotFound
	}
	return &records[0], nil
}

// HasUnreadWakingMessage reports whether something that wakes is unread in the recipient's Inbox.
func (r *MessageRepository) HasUnreadWakingMessage(ctx context.Context, projectID, recipientAgentID string) (bool, error) {
	if projectID == "" || recipientAgentID == "" {
		return false, ErrEmptyIdentifier
	}
	var records []orchestrator.Message
	err := r.db.WithContext(ctx).
		Where("project_id = ? AND recipient_agent_id = ? AND read_at IS NULL AND wakes_recipient = ?", projectID, recipientAgentID, true).
		Limit(1).
		Find(&records).Error
	return len(records) > 0, err
}

// ListByProject returns the newest limit messages of the project, oldest first; nothing is marked read.
func (r *MessageRepository) ListByProject(ctx context.Context, projectID string, limit int) ([]orchestrator.Message, error) {
	if projectID == "" {
		return nil, ErrEmptyIdentifier
	}
	var records []orchestrator.Message
	err := r.db.WithContext(ctx).
		Where("project_id = ?", projectID).
		Order("created_at DESC").Order("id DESC").
		Limit(limit).
		Find(&records).Error
	if err != nil {
		return nil, err
	}
	slices.Reverse(records)
	return records, nil
}

// FindLastBetween returns the newest message of the kind the sender sent to the recipient.
func (r *MessageRepository) FindLastBetween(ctx context.Context, projectID, senderAgentID, recipientAgentID string, kind orchestrator.MessageKind) (*orchestrator.Message, error) {
	if projectID == "" || senderAgentID == "" || recipientAgentID == "" {
		return nil, ErrEmptyIdentifier
	}
	var records []orchestrator.Message
	err := r.db.WithContext(ctx).
		Where("project_id = ? AND sender_agent_id = ? AND recipient_agent_id = ? AND kind = ?", projectID, senderAgentID, recipientAgentID, string(kind)).
		Order("created_at DESC").Order("id DESC").
		Limit(1).
		Find(&records).Error
	if err != nil {
		return nil, err
	}
	if len(records) == 0 {
		return nil, orchestrator.ErrMessageNotFound
	}
	return &records[0], nil
}

// DeleteByProject deletes every message of the project; a project without messages is fine.
func (r *MessageRepository) DeleteByProject(ctx context.Context, projectID string) error {
	if projectID == "" {
		return ErrEmptyIdentifier
	}
	return r.db.WithContext(ctx).Where("project_id = ?", projectID).Delete(&orchestrator.Message{}).Error
}

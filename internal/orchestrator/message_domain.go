package orchestrator

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/CodeMachine0121/cajex/internal/agent"
	"github.com/CodeMachine0121/cajex/internal/worktree"
)

// MessageKind tells what a message is.
type MessageKind string

const (
	// MessageKindRequest asks its recipient to do something; it is stored as it was before there were other kinds.
	MessageKindRequest MessageKind = "message"
	// MessageKindReply answers a message its sender received.
	MessageKindReply MessageKind = "reply"
	// MessageKindNote tells something and asks for nothing.
	MessageKindNote         MessageKind = "note"
	MessageKindResultReport MessageKind = "result_report"
	// MessageKindQuietNotice is a message Cajex sends in the name of a Sub-agent that went quiet or ended.
	MessageKindQuietNotice MessageKind = "quiet_notice"
	// MessageKindWakeFailureNotice is a message Cajex sends in the name of a Sub-agent that could not be woken.
	MessageKindWakeFailureNotice MessageKind = "wake_failure_notice"
)

// Names a sender chooses a kind by.
const (
	sentAsRequest = "request"
	sentAsNote    = "note"
)

// MessageDomain is one message from an agent to another agent of the same project.
type MessageDomain struct {
	id          string
	projectID   string
	senderID    string
	senderName  string
	recipientID string
	kind        MessageKind
	body        string
	createdAt   time.Time
	// wakesRecipient tells whether the message wakes an idle recipient; it is decided once, here.
	wakesRecipient bool
	// replyToID is the message a Reply answers.
	replyToID string
}

// NewMessageDomain validates the body (not blank, at most 64 KiB) and gives the message a new identity. A Note wakes
// nobody; a Reply is made with Answering.
func NewMessageDomain(projectID string, sender agent.AgentDto, recipientID string, kind MessageKind, body string, now time.Time) (MessageDomain, error) {
	if strings.TrimSpace(body) == "" {
		return MessageDomain{}, ErrMessageBodyRequired
	}
	if len(body) > maximumMessageBodyBytes {
		return MessageDomain{}, ErrMessageBodyTooLong.WithDetail(fmt.Sprintf("%d bytes, at most %d", len(body), maximumMessageBodyBytes))
	}
	identity := make([]byte, messageIdentityBytes)
	if _, err := rand.Read(identity); err != nil {
		return MessageDomain{}, fmt.Errorf("generate message identity: %w", err)
	}
	return MessageDomain{
		id:             messageIDPrefix + hex.EncodeToString(identity),
		projectID:      projectID,
		senderID:       sender.ID,
		senderName:     sender.Name,
		recipientID:    recipientID,
		kind:           kind,
		body:           body,
		createdAt:      now,
		wakesRecipient: kind != MessageKindNote,
	}, nil
}

// Answering is the message as a Reply to another one, which its sender must have received and which must come from its
// recipient. It wakes the recipient only when it answers a Request, so an exchange of Replies ends by itself.
func (m MessageDomain) Answering(answered Message) (MessageDomain, error) {
	if answered.ProjectID != m.projectID || answered.RecipientAgentID != m.senderID {
		return MessageDomain{}, ErrMessageNotReceived.Reworded(m.senderName + " did not receive that message")
	}
	if answered.SenderAgentID != m.recipientID {
		return MessageDomain{}, ErrReplyAddress
	}
	m.kind, m.replyToID, m.wakesRecipient = MessageKindReply, answered.ID, MessageKind(answered.Kind) == MessageKindRequest
	return m, nil
}

// AsksForWork reports whether the recipient is to do something for the sender.
func (m MessageDomain) AsksForWork() bool { return m.kind == MessageKindRequest }

// ID is the identity of the message.
func (m MessageDomain) ID() string { return m.id }

// ToEntity is the record to store; it starts unread.
func (m MessageDomain) ToEntity() *Message {
	return &Message{
		ID:               m.id,
		ProjectID:        m.projectID,
		SenderAgentID:    m.senderID,
		SenderName:       m.senderName,
		RecipientAgentID: m.recipientID,
		Kind:             string(m.kind),
		Body:             m.body,
		CreatedAt:        m.createdAt,
		ReplyToMessageID: m.replyToID,
		WakesRecipient:   m.wakesRecipient,
	}
}

// ResultSummaryVo is what a Sub-agent says about its finished work, small enough to fit a Result Report.
type ResultSummaryVo struct {
	text string
}

// NewResultSummaryVo refuses a summary over 48 KiB, naming its size and the limit.
func NewResultSummaryVo(text string) (ResultSummaryVo, error) {
	if len(text) > maximumResultSummaryBytes {
		return ResultSummaryVo{}, ErrResultSummaryTooLong.WithDetail(fmt.Sprintf("%d bytes, at most %d", len(text), maximumResultSummaryBytes))
	}
	return ResultSummaryVo{text: text}, nil
}

// ResultReportDomain is a Sub-agent's report of finished work.
type ResultReportDomain struct {
	sender       agent.AgentDto
	link         *AgentWorktree
	stats        worktree.DiffStatsDto
	countFailure error
	summary      ResultSummaryVo
}

// NewResultReportDomain gathers what the report says; link is nil for an agent that was not spawned into a worktree.
// The counts are the worktree's, so they include the work of every agent sharing it. countFailure is why the changes
// could not be counted, nil when stats holds the counts.
func NewResultReportDomain(sender agent.AgentDto, link *AgentWorktree, stats worktree.DiffStatsDto, countFailure error, summary ResultSummaryVo) ResultReportDomain {
	return ResultReportDomain{sender: sender, link: link, stats: stats, countFailure: countFailure, summary: summary}
}

// Body is the text the parent agent reads. The base named is the one the changes were counted against when known,
// since the one recorded at spawn time may have been deleted since.
func (r ResultReportDomain) Body() string {
	heading := fmt.Sprintf("Result report from %s (%s)", r.sender.Name, r.sender.ID)
	if r.link != nil {
		baseBranch := r.link.BaseBranch
		if r.stats.BaseBranch != "" {
			baseBranch = r.stats.BaseBranch
		}
		heading += fmt.Sprintf(" on branch %s (base %s)", r.link.Branch, baseBranch)
	}
	counts := fmt.Sprintf("%d files changed, %d insertions(+), %d deletions(-)", r.stats.FilesChanged, r.stats.Insertions, r.stats.Deletions)
	if r.countFailure != nil {
		counts = fmt.Sprintf("change counts unavailable: %v", r.countFailure)
	}
	return fmt.Sprintf("%s\n%s\n\n%s", heading, counts, r.summary.text)
}

type projectMessageWindow struct {
	sentAt  []time.Time
	warning *RateLimitWarningDto
}

// MessageRateDomain counts the messages each project's agents sent in the last minute and remembers which projects
// hit the limit. It is safe for concurrent use.
type MessageRateDomain struct {
	mutex    sync.Mutex
	limit    int
	projects map[string]*projectMessageWindow
}

// NewMessageRateDomain creates the counter; limit is the most messages a project may send per minute, 0 for no limit.
func NewMessageRateDomain(limit int) *MessageRateDomain {
	return &MessageRateDomain{limit: limit, projects: map[string]*projectMessageWindow{}}
}

// Limit is the most messages a project may send per minute; 0 means no limit.
func (r *MessageRateDomain) Limit() int {
	return r.limit
}

// Allow counts one message of the project sent at now and reports whether it may be delivered. A refused message is
// not counted; it raises the project's warning instead.
func (r *MessageRateDomain) Allow(projectID string, now time.Time) bool {
	r.mutex.Lock()
	defer r.mutex.Unlock()
	if r.limit == 0 {
		return true
	}
	window, found := r.projects[projectID]
	if !found {
		window = &projectMessageWindow{}
		r.projects[projectID] = window
	}
	cutoff := now.Add(-messageRateWindow)
	window.sentAt = slices.DeleteFunc(window.sentAt, func(sentAt time.Time) bool { return !sentAt.After(cutoff) })
	if len(window.sentAt) < r.limit {
		window.sentAt = append(window.sentAt, now)
		return true
	}
	if window.warning == nil {
		window.warning = &RateLimitWarningDto{ProjectID: projectID, LimitPerMinute: r.limit}
	}
	window.warning.RefusedCount++
	window.warning.LastRefusedAt = now
	return false
}

// Withdraw takes back the slot Allow counted for a message sent at sentAt, for a message that was not delivered after all.
func (r *MessageRateDomain) Withdraw(projectID string, sentAt time.Time) {
	r.mutex.Lock()
	defer r.mutex.Unlock()
	if window, found := r.projects[projectID]; found {
		if index := slices.IndexFunc(window.sentAt, sentAt.Equal); index >= 0 {
			window.sentAt = slices.Delete(window.sentAt, index, index+1)
		}
	}
}

// Warning returns the project's warning, if it carries one.
func (r *MessageRateDomain) Warning(projectID string) (RateLimitWarningDto, bool) {
	r.mutex.Lock()
	defer r.mutex.Unlock()
	window, found := r.projects[projectID]
	if !found || window.warning == nil {
		return RateLimitWarningDto{}, false
	}
	return *window.warning, true
}

// Warnings lists every project's warning, sorted by project.
func (r *MessageRateDomain) Warnings() []RateLimitWarningDto {
	r.mutex.Lock()
	defer r.mutex.Unlock()
	warnings := []RateLimitWarningDto{}
	for _, window := range r.projects {
		if window.warning != nil {
			warnings = append(warnings, *window.warning)
		}
	}
	slices.SortFunc(warnings, func(left, right RateLimitWarningDto) int { return strings.Compare(left.ProjectID, right.ProjectID) })
	return warnings
}

// Clear removes the project's warning; the messages already counted stay counted.
func (r *MessageRateDomain) Clear(projectID string) {
	r.mutex.Lock()
	defer r.mutex.Unlock()
	if window, found := r.projects[projectID]; found {
		window.warning = nil
	}
}

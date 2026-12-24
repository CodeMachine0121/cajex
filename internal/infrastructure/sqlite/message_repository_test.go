package sqlite

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/CodeMachine0121/cajex/internal/orchestrator"
)

func newMessageRepository(t *testing.T) *MessageRepository {
	t.Helper()
	db, err := Open("file::memory:")
	require.NoError(t, err)
	repository, err := NewMessageRepository(db)
	require.NoError(t, err)
	return repository
}

func message(id, project, recipient, body string, createdAt time.Time) *orchestrator.Message {
	return &orchestrator.Message{ID: id, ProjectID: project, SenderAgentID: "r1", SenderName: "R1", RecipientAgentID: recipient, Kind: "request", Body: body, CreatedAt: createdAt}
}

func TestMessageRepository_TakeUnread(t *testing.T) {
	ctx := context.Background()
	start := time.Now()

	t.Run("messages come oldest first and carry what was sent", func(t *testing.T) {
		repository := newMessageRepository(t)
		require.NoError(t, repository.Create(ctx, message("m2", "p1", "h1", "b", start.Add(time.Second))))
		require.NoError(t, repository.Create(ctx, message("m1", "p1", "h1", "a", start)))

		taken, err := repository.TakeUnread(ctx, "p1", "h1", start.Add(time.Minute))

		require.NoError(t, err)
		require.Len(t, taken, 2)
		assert.Equal(t, []string{"a", "b"}, []string{taken[0].Body, taken[1].Body})
		assert.Equal(t, "R1", taken[0].SenderName)
	})
	t.Run("a message that was taken is not handed out again", func(t *testing.T) {
		repository := newMessageRepository(t)
		require.NoError(t, repository.Create(ctx, message("m1", "p1", "h1", "use JWT", start)))
		_, err := repository.TakeUnread(ctx, "p1", "h1", start)
		require.NoError(t, err)

		again, err := repository.TakeUnread(ctx, "p1", "h1", start)

		require.NoError(t, err)
		assert.Empty(t, again)
	})
	t.Run("only the recipient's messages of that project are taken", func(t *testing.T) {
		repository := newMessageRepository(t)
		require.NoError(t, repository.Create(ctx, message("m1", "p1", "h1", "mine", start)))
		require.NoError(t, repository.Create(ctx, message("m2", "p1", "other", "for someone else", start)))
		require.NoError(t, repository.Create(ctx, message("m3", "p2", "h1", "other project", start)))

		taken, err := repository.TakeUnread(ctx, "p1", "h1", start)

		require.NoError(t, err)
		require.Len(t, taken, 1)
		assert.Equal(t, "mine", taken[0].Body)
		untouched, err := repository.TakeUnread(ctx, "p1", "other", start)
		require.NoError(t, err)
		assert.Len(t, untouched, 1, "taking mine did not mark the others read")
	})
	t.Run("a reader with no messages gets none", func(t *testing.T) {
		taken, err := newMessageRepository(t).TakeUnread(ctx, "p1", "h1", start)

		require.NoError(t, err)
		assert.Empty(t, taken)
	})
	t.Run("a store that fails is reported", func(t *testing.T) {
		repository := newMessageRepository(t)
		sqlDB, err := repository.db.DB()
		require.NoError(t, err)
		require.NoError(t, sqlDB.Close())

		_, takeErr := repository.TakeUnread(ctx, "p1", "h1", start)

		assert.Error(t, takeErr)
	})
}

func TestMessageRepository_FindLastBetween(t *testing.T) {
	ctx := context.Background()
	start := time.Now()
	repository := newMessageRepository(t)
	for index, sent := range []orchestrator.Message{
		{ProjectID: "p1", SenderAgentID: "h1", RecipientAgentID: "r1", Kind: "result_report", Body: "first"},
		{ProjectID: "p1", SenderAgentID: "h1", RecipientAgentID: "r1", Kind: "result_report", Body: "second"},
		{ProjectID: "p1", SenderAgentID: "h1", RecipientAgentID: "r1", Kind: "request", Body: "a question"},
		{ProjectID: "p1", SenderAgentID: "h2", RecipientAgentID: "r1", Kind: "result_report", Body: "of another agent"},
		{ProjectID: "p1", SenderAgentID: "h1", RecipientAgentID: "r2", Kind: "result_report", Body: "to another agent"},
		{ProjectID: "p2", SenderAgentID: "h1", RecipientAgentID: "r1", Kind: "result_report", Body: "of another project"},
	} {
		sent.ID, sent.CreatedAt = sent.Body, start.Add(time.Duration(index)*time.Second)
		require.NoError(t, repository.Create(ctx, &sent))
	}

	t.Run("the newest of that kind, sender and recipient is found, read or not", func(t *testing.T) {
		_, err := repository.TakeUnread(ctx, "p1", "r1", start)
		require.NoError(t, err)

		found, err := repository.FindLastBetween(ctx, "p1", "h1", "r1", orchestrator.MessageKindResultReport)

		require.NoError(t, err)
		assert.Equal(t, "second", found.Body)
		assert.True(t, found.CreatedAt.Equal(start.Add(time.Second)))
	})
	t.Run("an agent that sent none has none", func(t *testing.T) {
		_, err := repository.FindLastBetween(ctx, "p1", "r1", "h1", orchestrator.MessageKindRequest)

		assert.ErrorIs(t, err, orchestrator.ErrMessageNotFound)
	})
	t.Run("a store that fails is reported", func(t *testing.T) {
		closed := newMessageRepository(t)
		sqlDB, err := closed.db.DB()
		require.NoError(t, err)
		require.NoError(t, sqlDB.Close())

		_, err = closed.FindLastBetween(ctx, "p1", "h1", "r1", orchestrator.MessageKindResultReport)

		assert.Error(t, err)
		assert.NotErrorIs(t, err, orchestrator.ErrMessageNotFound)
	})
}

func TestMessageRepository_ListByProject(t *testing.T) {
	ctx := context.Background()
	start := time.Now()
	repository := newMessageRepository(t)
	for index, body := range []string{"a", "b", "c"} {
		require.NoError(t, repository.Create(ctx, message("m"+body, "p1", "h1", body, start.Add(time.Duration(index)*time.Second))))
	}
	require.NoError(t, repository.Create(ctx, message("mx", "p2", "b1", "other project", start)))

	t.Run("the newest messages come back oldest first and stay unread", func(t *testing.T) {
		listed, err := repository.ListByProject(ctx, "p1", 2)

		require.NoError(t, err)
		require.Len(t, listed, 2)
		assert.Equal(t, []string{"b", "c"}, []string{listed[0].Body, listed[1].Body})
		assert.Nil(t, listed[0].ReadAt)
		taken, err := repository.TakeUnread(ctx, "p1", "h1", start.Add(time.Minute))
		require.NoError(t, err)
		assert.Len(t, taken, 3, "listing marked nothing read")
	})
	t.Run("only the project's own messages are listed", func(t *testing.T) {
		listed, err := repository.ListByProject(ctx, "p2", 10)

		require.NoError(t, err)
		require.Len(t, listed, 1)
		assert.Equal(t, "other project", listed[0].Body)
	})
	t.Run("a project without messages lists none", func(t *testing.T) {
		listed, err := repository.ListByProject(ctx, "p9", 10)

		require.NoError(t, err)
		assert.Empty(t, listed)
	})
}

func TestMessageRepository_ListByProject_StoreFailure(t *testing.T) {
	db, err := Open("file::memory:")
	require.NoError(t, err)
	repository, err := NewMessageRepository(db)
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	require.NoError(t, sqlDB.Close())

	_, err = repository.ListByProject(context.Background(), "p1", 10)

	assert.Error(t, err)
}

func TestMessageRepository_EmptyIdentifiersMatchNothing(t *testing.T) {
	ctx := context.Background()
	repository := newMessageRepository(t)
	require.NoError(t, repository.Create(ctx, message("m1", "p1", "c1", "hello", time.Now())))

	tests := []struct {
		name string
		call func() error
	}{
		{"taking with no project", func() error { _, err := repository.TakeUnread(ctx, "", "c1", time.Now()); return err }},
		{"taking for no recipient", func() error { _, err := repository.TakeUnread(ctx, "p1", "", time.Now()); return err }},
		{"listing no project", func() error { _, err := repository.ListByProject(ctx, "", 10); return err }},
		{"finding between nobody and an agent", func() error { _, err := repository.FindLastBetween(ctx, "p1", "", "c1", "request"); return err }},
		{"finding between an agent and nobody", func() error { _, err := repository.FindLastBetween(ctx, "p1", "r1", "", "request"); return err }},
		{"finding in no project", func() error { _, err := repository.FindLastBetween(ctx, "", "r1", "c1", "request"); return err }},
		{"finding no message", func() error { _, err := repository.FindByID(ctx, ""); return err }},
		{"asking in no project", func() error { _, err := repository.HasUnreadWakingMessage(ctx, "", "c1"); return err }},
		{"asking for no recipient", func() error { _, err := repository.HasUnreadWakingMessage(ctx, "p1", ""); return err }},
		{"making unread in no project", func() error { return repository.MarkUnread(ctx, "", "c1", []string{"m1"}) }},
		{"making unread for no recipient", func() error { return repository.MarkUnread(ctx, "p1", "", []string{"m1"}) }},
		{"deleting no project", func() error { return repository.DeleteByProject(ctx, "") }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.call()

			assert.ErrorIs(t, err, ErrEmptyIdentifier)
		})
	}
	t.Run("the message is still unread for its recipient", func(t *testing.T) {
		taken, err := repository.TakeUnread(ctx, "p1", "c1", time.Now())

		require.NoError(t, err)
		require.Len(t, taken, 1)
	})
}

func TestMessageRepository_DeleteByProject(t *testing.T) {
	ctx := context.Background()
	repository := newMessageRepository(t)
	start := time.Now()
	require.NoError(t, repository.Create(ctx, message("m1", "p1", "h1", "a", start)))
	require.NoError(t, repository.Create(ctx, message("m2", "p2", "b1", "b", start)))

	require.NoError(t, repository.DeleteByProject(ctx, "p1"))

	p1, err := repository.ListByProject(ctx, "p1", 10)
	require.NoError(t, err)
	assert.Empty(t, p1)
	p2, err := repository.ListByProject(ctx, "p2", 10)
	require.NoError(t, err)
	require.Len(t, p2, 1)
	assert.Equal(t, "m2", p2[0].ID)
}

func TestMessageRepository_FindByID(t *testing.T) {
	ctx := context.Background()
	repository := newMessageRepository(t)
	reply := message("m2", "p1", "h1", "8080", time.Now())
	reply.ReplyToMessageID = "m1"
	require.NoError(t, repository.Create(ctx, reply))

	found, err := repository.FindByID(ctx, "m2")
	_, missing := repository.FindByID(ctx, "m1")

	require.NoError(t, err)
	assert.Equal(t, []string{"8080", "m1"}, []string{found.Body, found.ReplyToMessageID})
	assert.ErrorIs(t, missing, orchestrator.ErrMessageNotFound)
}

func TestMessageRepository_MarkUnread(t *testing.T) {
	ctx := context.Background()
	repository := newMessageRepository(t)
	sent := time.Now()
	for index, record := range []*orchestrator.Message{
		message("m1", "p1", "h1", "first", sent), message("m2", "p1", "h1", "second", sent), message("m3", "p1", "h1", "third", sent),
		message("m4", "p1", "h2", "another agent's", sent), message("m5", "p2", "h1", "another project's", sent),
	} {
		record.CreatedAt = sent.Add(time.Duration(index) * time.Second)
		require.NoError(t, repository.Create(ctx, record))
	}
	take := func(projectID, agentID string) []string {
		t.Helper()
		records, err := repository.TakeUnread(ctx, projectID, agentID, time.Now())
		require.NoError(t, err)
		ids := []string{}
		for _, record := range records {
			ids = append(ids, record.ID)
		}
		return ids
	}
	take("p1", "h1")
	take("p1", "h2")
	take("p2", "h1")

	require.NoError(t, repository.MarkUnread(ctx, "p1", "h1", []string{"m3", "m1", "m4", "m5"}))

	assert.Equal(t, []string{"m1", "m3"}, take("p1", "h1"), "exactly those, oldest first")
	assert.Empty(t, take("p1", "h2"), "never another agent's")
	assert.Empty(t, take("p2", "h1"), "never another project's")
}

func TestMessageRepository_HasUnreadWaking(t *testing.T) {
	ctx := context.Background()
	repository := newMessageRepository(t)
	ask := func(projectID, agentID string) bool {
		t.Helper()
		found, err := repository.HasUnreadWakingMessage(ctx, projectID, agentID)
		require.NoError(t, err)
		return found
	}
	note, request := message("m1", "p1", "h1", "note", time.Now()), message("m2", "p1", "h1", "request", time.Now())
	request.WakesRecipient = true
	require.NoError(t, repository.Create(ctx, note))
	assert.False(t, ask("p1", "h1"), "nothing that wakes")
	require.NoError(t, repository.Create(ctx, request))

	assert.True(t, ask("p1", "h1"))
	assert.False(t, ask("p1", "h2"))
	assert.False(t, ask("p2", "h1"))
	_, err := repository.TakeUnread(ctx, "p1", "h1", time.Now())
	require.NoError(t, err)
	assert.False(t, ask("p1", "h1"), "it was read")
}

func TestMessageRepository_FindByIDAndHasUnreadWaking_StoreFailure(t *testing.T) {
	repository := newMessageRepository(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, findErr := repository.FindByID(ctx, "m1")
	_, askErr := repository.HasUnreadWakingMessage(ctx, "p1", "h1")

	assert.ErrorIs(t, findErr, context.Canceled)
	assert.ErrorIs(t, askErr, context.Canceled)
}

// messageOfV160 is a message as Cajex 1.6.0 stored it.
type messageOfV160 struct {
	ID               string `gorm:"primaryKey"`
	ProjectID        string `gorm:"index"`
	SenderAgentID    string
	SenderName       string
	RecipientAgentID string `gorm:"index"`
	Kind             string
	Body             string
	CreatedAt        time.Time
	ReadAt           *time.Time
	ReplyToMessageID string
	WakesRecipient   bool
}

// TableName is the table they were kept in.
func (messageOfV160) TableName() string { return "messages" }

func TestNewMessageRepository_AStoreOfV160(t *testing.T) {
	ctx := context.Background()
	sent := time.UnixMilli(1700000000000)
	db, err := Open("file::memory:")
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&messageOfV160{}))
	require.NoError(t, db.Create([]messageOfV160{
		{ID: "m1", ProjectID: "p1", SenderAgentID: "r1", RecipientAgentID: "h1", Kind: "message", Body: "read", CreatedAt: sent, ReadAt: &sent},
		{ID: "m2", ProjectID: "p1", SenderAgentID: "r1", RecipientAgentID: "h1", Kind: "message", Body: "unread", CreatedAt: sent.Add(time.Second), WakesRecipient: true},
		{ID: "m3", ProjectID: "p1", SenderAgentID: "r1", RecipientAgentID: "h1", Kind: "note", Body: "a note", CreatedAt: sent.Add(2 * time.Second)},
	}).Error)

	// Opening it a second time changes nothing more.
	_, err = NewMessageRepository(db)
	require.NoError(t, err)
	repository, err := NewMessageRepository(db)
	require.NoError(t, err)

	last, err := repository.FindLastBetween(ctx, "p1", "r1", "h1", "request")
	require.NoError(t, err)
	assert.Equal(t, "m2", last.ID, "a Request from before is found as one")
	waking, err := repository.HasUnreadWakingMessage(ctx, "p1", "h1")
	require.NoError(t, err)
	assert.True(t, waking, "what woke still wakes")
	unread, err := repository.TakeUnread(ctx, "p1", "h1", sent.Add(time.Minute))
	require.NoError(t, err)
	require.Len(t, unread, 2, "what was read stays read")
	assert.Equal(t, []string{"request", "note"}, []string{unread[0].Kind, unread[1].Kind})
	assert.Equal(t, "unread", unread[0].Body)
	assert.True(t, unread[0].CreatedAt.Equal(sent.Add(time.Second)))

	// A Request that v1.6.0 stores after going back to it becomes one at the next start.
	require.NoError(t, db.AutoMigrate(&messageOfV160{}))
	require.NoError(t, db.Create(&messageOfV160{ID: "m4", ProjectID: "p1", SenderAgentID: "r1", RecipientAgentID: "h1", Kind: "message", Body: "later", CreatedAt: sent.Add(time.Hour), WakesRecipient: true}).Error)
	repository, err = NewMessageRepository(db)
	require.NoError(t, err)
	last, err = repository.FindLastBetween(ctx, "p1", "r1", "h1", "request")
	require.NoError(t, err)
	assert.Equal(t, "m4", last.ID)
	unread, err = repository.TakeUnread(ctx, "p1", "h1", sent.Add(2*time.Hour))
	require.NoError(t, err)
	require.Len(t, unread, 1)
	assert.Equal(t, "request", unread[0].Kind)
}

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
	return &orchestrator.Message{ID: id, ProjectID: project, SenderAgentID: "r1", SenderName: "R1", RecipientAgentID: recipient, Kind: "message", Body: body, CreatedAt: createdAt}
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

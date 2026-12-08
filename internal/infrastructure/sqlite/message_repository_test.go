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

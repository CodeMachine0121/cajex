package sqlite

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/CodeMachine0121/cajex/internal/agent"
)

func newAgentRepository(t *testing.T) *AgentRepository {
	t.Helper()
	db, err := Open("file::memory:")
	require.NoError(t, err)
	repository, err := NewAgentRepository(db)
	require.NoError(t, err)
	return repository
}

func record(id, project string, createdAt time.Time, status string) *agent.Agent {
	return &agent.Agent{ID: id, ProjectID: project, Name: id, WorkingDirectory: "/work", Command: "sleep", Arguments: []string{"30"}, Status: status, CreatedAt: createdAt}
}

func TestAgentRepository_CreateAndFindByID(t *testing.T) {
	repository := newAgentRepository(t)
	queuedAt := time.Now().UTC().Truncate(time.Microsecond)
	created := record("a1", "p1", time.Now().Truncate(time.Millisecond), "queued")
	created.Model = "opus"
	created.ProgramSessionID = "sess-123"
	created.QueuedAt = &queuedAt
	require.NoError(t, repository.Create(context.Background(), created))

	found, err := repository.FindByID(context.Background(), "a1")
	require.NoError(t, err)
	assert.Equal(t, "p1", found.ProjectID)
	assert.Equal(t, "opus", found.Model)
	assert.Equal(t, "sess-123", found.ProgramSessionID)
	require.NotNil(t, found.QueuedAt)
	assert.True(t, queuedAt.Equal(*found.QueuedAt))
	assert.Equal(t, []string{"30"}, found.Arguments)
	assert.Equal(t, "queued", found.Status)

	_, err = repository.FindByID(context.Background(), "nope")
	assert.ErrorIs(t, err, agent.ErrAgentNotFound)
}

func TestAgentRepository_UpdateKeepsTheExit(t *testing.T) {
	repository := newAgentRepository(t)
	created := record("a1", "p1", time.Now(), "running")
	require.NoError(t, repository.Create(context.Background(), created))

	exitedAt := time.Now()
	created.Status, created.ExitCode, created.ExitReason, created.ExitedAt = "exited", new(0), "process_exited", &exitedAt
	require.NoError(t, repository.Update(context.Background(), created))

	found, err := repository.FindByID(context.Background(), "a1")
	require.NoError(t, err)
	assert.Equal(t, "exited", found.Status)
	require.NotNil(t, found.ExitCode)
	assert.Equal(t, 0, *found.ExitCode, "an exit code of zero is remembered, not mistaken for none")
	assert.Equal(t, "process_exited", found.ExitReason)
	require.NotNil(t, found.ExitedAt)
}

func TestAgentRepository_FindAll(t *testing.T) {
	now := time.Now()
	tests := []struct {
		name        string
		projectID   string
		expectedIDs []string
	}{
		{name: "Success: every project, oldest first", projectID: "", expectedIDs: []string{"first", "second", "third"}},
		{name: "Success: one project", projectID: "p1", expectedIDs: []string{"first", "third"}},
		{name: "Success: a project with no agents", projectID: "p9", expectedIDs: []string{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repository := newAgentRepository(t)
			for _, created := range []*agent.Agent{
				record("third", "p1", now.Add(2*time.Second), "exited"),
				record("first", "p1", now, "running"),
				record("second", "p2", now.Add(time.Second), "running"),
			} {
				require.NoError(t, repository.Create(context.Background(), created))
			}

			found, err := repository.FindAll(context.Background(), tt.projectID)

			require.NoError(t, err)
			ids := make([]string, 0, len(found))
			for _, each := range found {
				ids = append(ids, each.ID)
			}
			assert.Equal(t, tt.expectedIDs, ids)
		})
	}
}

func TestAgentRepository_FindActive(t *testing.T) {
	repository := newAgentRepository(t)
	now := time.Now()
	for _, created := range []*agent.Agent{
		record("starting", "p1", now.Add(3*time.Second), "starting"),
		record("running", "p1", now.Add(time.Second), "running"),
		record("exited", "p1", now, "exited"),
		record("queued", "p1", now, "queued"),
		record("frozen", "p1", now.Add(2*time.Second), "frozen"),
	} {
		require.NoError(t, repository.Create(context.Background(), created))
	}

	found, err := repository.FindActive(context.Background())

	require.NoError(t, err)
	ids := []string{}
	for _, each := range found {
		ids = append(ids, each.ID)
	}
	assert.Equal(t, []string{"queued", "running", "frozen", "starting"}, ids, "oldest first")
}

func TestAgentRepository_DeleteByProject(t *testing.T) {
	ctx := context.Background()
	repository := newAgentRepository(t)
	now := time.Now()
	require.NoError(t, repository.Create(ctx, record("a1", "p1", now, "exited")))
	require.NoError(t, repository.Create(ctx, record("a2", "p1", now.Add(time.Second), "exited")))
	require.NoError(t, repository.Create(ctx, record("b1", "p2", now, "running")))

	assert.ErrorIs(t, repository.DeleteByProject(ctx, ""), ErrEmptyIdentifier)
	require.NoError(t, repository.DeleteByProject(ctx, "p1"))
	require.NoError(t, repository.DeleteByProject(ctx, "p-empty"))

	p1, err := repository.FindAll(ctx, "p1")
	require.NoError(t, err)
	assert.Empty(t, p1)
	p2, err := repository.FindAll(ctx, "p2")
	require.NoError(t, err)
	require.Len(t, p2, 1)
	assert.Equal(t, "b1", p2[0].ID)
}

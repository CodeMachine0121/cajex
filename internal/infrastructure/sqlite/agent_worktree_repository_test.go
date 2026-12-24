package sqlite

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/CodeMachine0121/cajex/internal/orchestrator"
)

func TestAgentWorktreeRepository(t *testing.T) {
	ctx := context.Background()
	db, err := Open("file::memory:")
	require.NoError(t, err)
	repository, err := NewAgentWorktreeRepository(db)
	require.NoError(t, err)
	start := time.Now()
	require.NoError(t, repository.Create(ctx, &orchestrator.AgentWorktree{AgentID: "h2", ProjectID: "p1", WorktreeID: "wt-2", Branch: "cajex/b", BaseBranch: "cajex/a", CheckoutPath: "/c/2", CreatedAt: start.Add(time.Second)}))
	require.NoError(t, repository.Create(ctx, &orchestrator.AgentWorktree{AgentID: "h1", ProjectID: "p1", WorktreeID: "wt-1", Branch: "cajex/a", BaseBranch: "main", CheckoutPath: "/c/1", CreatedForAgent: true, CreatedAt: start}))
	require.NoError(t, repository.Create(ctx, &orchestrator.AgentWorktree{AgentID: "s1", ProjectID: "p1", WorktreeID: "wt-1", Branch: "cajex/a", BaseBranch: "main", CheckoutPath: "/c/1", CreatedAt: start.Add(2 * time.Second)}))
	require.NoError(t, repository.Create(ctx, &orchestrator.AgentWorktree{AgentID: "x1", ProjectID: "p2", WorktreeID: "wt-3", CreatedAt: start}))

	t.Run("a spawned agent's link is found", func(t *testing.T) {
		found, err := repository.FindByAgentID(ctx, "h1")

		require.NoError(t, err)
		assert.Equal(t, "wt-1", found.WorktreeID)
		assert.Equal(t, "cajex/a", found.Branch)
		assert.Equal(t, "main", found.BaseBranch)
	})
	t.Run("an agent that was not spawned has no link", func(t *testing.T) {
		_, err := repository.FindByAgentID(ctx, "root")

		assert.ErrorIs(t, err, orchestrator.ErrAgentWorktreeNotFound)
	})
	t.Run("a project's links are listed oldest first and never another project's", func(t *testing.T) {
		listed, err := repository.ListByProject(ctx, "p1")

		require.NoError(t, err)
		require.Len(t, listed, 3)
		assert.Equal(t, []string{"h1", "h2", "s1"}, []string{listed[0].AgentID, listed[1].AgentID, listed[2].AgentID})
	})
	t.Run("the link of the agent a worktree was cut for is found, not a sharer's", func(t *testing.T) {
		found, err := repository.FindCutByWorktreeID(ctx, "wt-1")

		require.NoError(t, err)
		assert.Equal(t, "h1", found.AgentID)
		assert.True(t, found.CreatedForAgent)
	})
	t.Run("a worktree no spawn cut has no cut link", func(t *testing.T) {
		_, err := repository.FindCutByWorktreeID(ctx, "wt-2")

		assert.ErrorIs(t, err, orchestrator.ErrAgentWorktreeNotFound)
	})
	t.Run("a store that fails is reported", func(t *testing.T) {
		broken, err := Open("file::memory:")
		require.NoError(t, err)
		brokenRepository, err := NewAgentWorktreeRepository(broken)
		require.NoError(t, err)
		sqlDB, err := broken.DB()
		require.NoError(t, err)
		require.NoError(t, sqlDB.Close())

		_, findErr := brokenRepository.FindByAgentID(ctx, "h1")
		_, cutErr := brokenRepository.FindCutByWorktreeID(ctx, "wt-1")

		assert.Error(t, findErr)
		assert.NotErrorIs(t, findErr, orchestrator.ErrAgentWorktreeNotFound)
		assert.Error(t, cutErr)
		assert.NotErrorIs(t, cutErr, orchestrator.ErrAgentWorktreeNotFound)
	})
}

func TestAgentWorktreeRepository_EmptyIdentifiersMatchNothing(t *testing.T) {
	ctx := context.Background()
	db, err := Open("file::memory:")
	require.NoError(t, err)
	repository, err := NewAgentWorktreeRepository(db)
	require.NoError(t, err)
	require.NoError(t, repository.Create(ctx, &orchestrator.AgentWorktree{AgentID: "h1", ProjectID: "p1", WorktreeID: "wt-1", CreatedForAgent: true, CreatedAt: time.Now()}))

	tests := []struct {
		name string
		call func() error
	}{
		{"finding the link of no agent", func() error { _, err := repository.FindByAgentID(ctx, ""); return err }},
		{"finding the cut link of no worktree", func() error { _, err := repository.FindCutByWorktreeID(ctx, ""); return err }},
		{"listing the links of no project", func() error { _, err := repository.ListByProject(ctx, ""); return err }},
		{"deleting the links of no worktree", func() error { return repository.DeleteByWorktreeID(ctx, "") }},
		{"deleting the links of no project", func() error { return repository.DeleteByProject(ctx, "") }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.call()

			assert.ErrorIs(t, err, ErrEmptyIdentifier)
			kept, findErr := repository.FindByAgentID(ctx, "h1")
			require.NoError(t, findErr)
			assert.Equal(t, "wt-1", kept.WorktreeID)
		})
	}
}

func TestAgentWorktreeRepository_DeleteByWorktreeID(t *testing.T) {
	ctx := context.Background()
	db, err := Open("file::memory:")
	require.NoError(t, err)
	repository, err := NewAgentWorktreeRepository(db)
	require.NoError(t, err)
	start := time.Now()
	require.NoError(t, repository.Create(ctx, &orchestrator.AgentWorktree{AgentID: "h1", ProjectID: "p1", WorktreeID: "wt-1", CreatedForAgent: true, CreatedAt: start}))
	require.NoError(t, repository.Create(ctx, &orchestrator.AgentWorktree{AgentID: "s1", ProjectID: "p1", WorktreeID: "wt-1", CreatedAt: start.Add(time.Second)}))
	require.NoError(t, repository.Create(ctx, &orchestrator.AgentWorktree{AgentID: "h2", ProjectID: "p1", WorktreeID: "wt-2", CreatedForAgent: true, CreatedAt: start}))

	t.Run("every link of the worktree goes and the others stay", func(t *testing.T) {
		require.NoError(t, repository.DeleteByWorktreeID(ctx, "wt-1"))

		listed, err := repository.ListByProject(ctx, "p1")
		require.NoError(t, err)
		require.Len(t, listed, 1)
		assert.Equal(t, "h2", listed[0].AgentID)
	})
	t.Run("a worktree without links is fine", func(t *testing.T) {
		assert.NoError(t, repository.DeleteByWorktreeID(ctx, "wt-unknown"))
	})
	t.Run("deleting by project forgets every link of that project and leaves other projects alone", func(t *testing.T) {
		require.NoError(t, repository.Create(ctx, &orchestrator.AgentWorktree{AgentID: "x1", ProjectID: "p2", WorktreeID: "wt-3", CreatedAt: start}))
		require.NoError(t, repository.DeleteByProject(ctx, "p1"))

		p1, err := repository.ListByProject(ctx, "p1")
		require.NoError(t, err)
		assert.Empty(t, p1)
		p2, err := repository.ListByProject(ctx, "p2")
		require.NoError(t, err)
		require.Len(t, p2, 1)
		assert.Equal(t, "x1", p2[0].AgentID)
	})
}

// agentWorktreeOfV160 is the link between an agent and its worktree as Cajex 1.6.0 stored it.
type agentWorktreeOfV160 struct {
	AgentID      string `gorm:"primaryKey"`
	ProjectID    string `gorm:"index"`
	WorktreeID   string `gorm:"index"`
	Branch       string
	BaseBranch   string
	CheckoutPath string
	Cut          bool
	CreatedAt    time.Time
}

// TableName is the table they were kept in.
func (agentWorktreeOfV160) TableName() string { return "agent_worktrees" }

func TestNewAgentWorktreeRepository_AStoreOfV160(t *testing.T) {
	ctx := context.Background()
	created := time.UnixMilli(1700000000000)
	db, err := Open("file::memory:")
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&agentWorktreeOfV160{}))
	require.NoError(t, db.Create([]agentWorktreeOfV160{
		{AgentID: "s1", ProjectID: "p1", WorktreeID: "wt-1", Branch: "cajex/a", BaseBranch: "main", CheckoutPath: "/c/1", CreatedAt: created},
		{AgentID: "h1", ProjectID: "p1", WorktreeID: "wt-1", Branch: "cajex/a", BaseBranch: "main", CheckoutPath: "/c/1", Cut: true, CreatedAt: created.Add(time.Second)},
	}).Error)

	// Opening it a second time changes nothing more.
	_, err = NewAgentWorktreeRepository(db)
	require.NoError(t, err)
	repository, err := NewAgentWorktreeRepository(db)
	require.NoError(t, err)

	owner, err := repository.FindCutByWorktreeID(ctx, "wt-1")
	require.NoError(t, err)
	assert.Equal(t, "h1", owner.AgentID, "an agent keeps the worktree that was made for it")
	assert.True(t, owner.CreatedForAgent)
	assert.Equal(t, "/c/1", owner.CheckoutPath)
	sharer, err := repository.FindByAgentID(ctx, "s1")
	require.NoError(t, err)
	assert.False(t, sharer.CreatedForAgent)
	assert.False(t, db.Migrator().HasColumn(&orchestrator.AgentWorktree{}, "cut"))
}

func TestNewAgentWorktreeRepository_AfterGoingBackToV160(t *testing.T) {
	ctx := context.Background()
	created := time.UnixMilli(1700000000000)
	fresh, err := Open("file::memory:")
	require.NoError(t, err)
	_, err = NewAgentWorktreeRepository(fresh)
	require.NoError(t, err)
	db, err := Open("file::memory:")
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&agentWorktreeOfV160{}))
	require.NoError(t, db.Create(&agentWorktreeOfV160{AgentID: "h1", ProjectID: "p1", WorktreeID: "wt-1", Cut: true, CreatedAt: created}).Error)
	repository, err := NewAgentWorktreeRepository(db)
	require.NoError(t, err)
	require.NoError(t, repository.Create(ctx, &orchestrator.AgentWorktree{AgentID: "h2", ProjectID: "p1", WorktreeID: "wt-2", CreatedForAgent: true, CreatedAt: created}))
	require.NoError(t, repository.Create(ctx, &orchestrator.AgentWorktree{AgentID: "s2", ProjectID: "p1", WorktreeID: "wt-2", CreatedAt: created}))
	// v1.6.0 puts its own column beside the new one, empty in the links that are there.
	require.NoError(t, db.AutoMigrate(&agentWorktreeOfV160{}))
	require.NoError(t, db.Create([]agentWorktreeOfV160{
		{AgentID: "h3", ProjectID: "p1", WorktreeID: "wt-3", Cut: true, CreatedAt: created},
		{AgentID: "s3", ProjectID: "p1", WorktreeID: "wt-3", CreatedAt: created},
	}).Error)
	// A value under the new name counts, whatever the old one says.
	require.NoError(t, db.Model(&agentWorktreeOfV160{}).Where("agent_id = ?", "h2").Update("cut", false).Error)
	require.NoError(t, db.Model(&agentWorktreeOfV160{}).Where("agent_id = ?", "s2").Update("cut", true).Error)

	// A start that cannot finish the move, here because the name of the table made anew is taken, changes nothing.
	require.NoError(t, db.Table("agent_worktrees__temp").Migrator().CreateTable(&messageOfV160{}))
	_, err = NewAgentWorktreeRepository(db)
	require.Error(t, err)
	var moved int64
	require.NoError(t, db.Model(&orchestrator.AgentWorktree{}).Where("agent_id = ? AND created_for_agent IS NOT NULL", "h3").Count(&moved).Error)
	assert.Zero(t, moved)
	assert.True(t, db.Migrator().HasColumn(&agentWorktreeOfV160{}, "cut"))
	require.NoError(t, db.Migrator().DropTable("agent_worktrees__temp"))

	for _, opening := range []string{"first", "second"} {
		repository, err = NewAgentWorktreeRepository(db)
		require.NoError(t, err, opening)

		listed, err := repository.ListByProject(ctx, "p1")
		require.NoError(t, err, opening)
		createdForAgent := map[string]bool{}
		for _, link := range listed {
			createdForAgent[link.AgentID] = link.CreatedForAgent
		}
		assert.Equal(t, map[string]bool{"h1": true, "h2": true, "s2": false, "h3": true, "s3": false}, createdForAgent, opening)
		assert.Equal(t, tableShape(t, fresh, &orchestrator.AgentWorktree{}), tableShape(t, db, &orchestrator.AgentWorktree{}), opening)
	}
}

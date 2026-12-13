package agent

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSpawnQueueDomain(t *testing.T) {
	waiting := func(id string) *AgentDomain { return &AgentDomain{id: id, projectID: "shop"} }
	t.Run("A project below its cap starts agents, a full one queues those that may wait", func(t *testing.T) {
		queue := NewSpawnQueueDomain(2)

		first, err := queue.Admit("shop", true)
		require.NoError(t, err)
		second, _ := queue.Admit("shop", true)
		third, _ := queue.Admit("shop", true)
		own, _ := queue.Admit("shop", false)

		assert.Equal(t, []Admission{AdmissionStart, AdmissionStart, AdmissionQueue, AdmissionStart}, []Admission{first, second, third, own})
	})
	t.Run("Another project is not held back by a full one", func(t *testing.T) {
		queue := NewSpawnQueueDomain(1)
		_, _ = queue.Admit("shop", true)

		admission, err := queue.Admit("blog", true)

		require.NoError(t, err)
		assert.Equal(t, AdmissionStart, admission)
	})
	t.Run("A cap of 0 means no limit", func(t *testing.T) {
		queue := NewSpawnQueueDomain(0)
		for range 5 {
			admission, _ := queue.Admit("shop", true)
			assert.Equal(t, AdmissionStart, admission)
		}
	})
	t.Run("The line is first in first out and positions are 1-based", func(t *testing.T) {
		queue := NewSpawnQueueDomain(1)
		_, _ = queue.Admit("shop", true)

		assert.Equal(t, 1, queue.Enqueue("shop", waiting("h2")))
		assert.Equal(t, 2, queue.Enqueue("shop", waiting("h3")))
		assert.Equal(t, 1, queue.Position("shop", "h2"))
		assert.Equal(t, 2, queue.Position("shop", "h3"))
		assert.Equal(t, 0, queue.Position("shop", "nobody"))
		_, started := queue.NextToStart("shop")
		assert.False(t, started, "no room while the live agent runs")

		queue.Release("shop")
		next, started := queue.NextToStart("shop")

		require.True(t, started)
		assert.Equal(t, "h2", next.ID())
		assert.Equal(t, 1, queue.Position("shop", "h3"))
		_, started = queue.NextToStart("shop")
		assert.False(t, started, "the freed place is taken again")
	})
	t.Run("Removing a waiting agent closes the gap", func(t *testing.T) {
		queue := NewSpawnQueueDomain(1)
		queue.Enqueue("shop", waiting("h2"))
		queue.Enqueue("shop", waiting("h3"))

		assert.True(t, queue.Remove("shop", "h2"))
		assert.False(t, queue.Remove("shop", "h2"))
		assert.Equal(t, 1, queue.Position("shop", "h3"))
	})
	t.Run("An agent taken out of its line goes back to its place", func(t *testing.T) {
		queue := NewSpawnQueueDomain(1)
		queue.Enqueue("shop", waiting("h2"))
		queue.Enqueue("shop", waiting("h3"))
		queue.Enqueue("shop", waiting("h4"))

		taken, arrival, found := queue.Take("shop", "h3")
		require.True(t, found)
		assert.Equal(t, 0, queue.Position("shop", "h3"))
		queue.Restore("shop", taken, arrival)

		assert.Equal(t, []int{1, 2, 3}, []int{queue.Position("shop", "h2"), queue.Position("shop", "h3"), queue.Position("shop", "h4")})
	})
	t.Run("An agent goes back in front of the one behind it even when one ahead started meanwhile", func(t *testing.T) {
		queue := NewSpawnQueueDomain(1)
		queue.Enqueue("shop", waiting("h2"))
		queue.Enqueue("shop", waiting("h3"))
		queue.Enqueue("shop", waiting("h4"))
		taken, arrival, _ := queue.Take("shop", "h3")
		queue.Remove("shop", "h2")

		queue.Restore("shop", taken, arrival)

		assert.Equal(t, []int{1, 2}, []int{queue.Position("shop", "h3"), queue.Position("shop", "h4")})
	})
	t.Run("An agent goes back ahead of everyone who arrived after it, even when its follower left", func(t *testing.T) {
		queue := NewSpawnQueueDomain(1)
		queue.Enqueue("shop", waiting("h1"))
		queue.Enqueue("shop", waiting("h2"))
		queue.Enqueue("shop", waiting("h3"))
		taken, arrival, _ := queue.Take("shop", "h2")
		queue.Remove("shop", "h3")
		queue.Enqueue("shop", waiting("h4"))

		queue.Restore("shop", taken, arrival)

		assert.Equal(t, []int{1, 2, 3}, []int{queue.Position("shop", "h1"), queue.Position("shop", "h2"), queue.Position("shop", "h4")})
	})
	t.Run("Taking an agent that is not waiting finds nothing", func(t *testing.T) {
		_, _, found := NewSpawnQueueDomain(1).Take("shop", "ghost")

		assert.False(t, found)
	})
	t.Run("Releasing never goes below zero", func(t *testing.T) {
		queue := NewSpawnQueueDomain(1)
		queue.Release("shop")

		admission, _ := queue.Admit("shop", true)

		assert.Equal(t, AdmissionStart, admission)
		again, _ := queue.Admit("shop", true)
		assert.Equal(t, AdmissionQueue, again)
	})
	t.Run("A frozen project admits nothing and starts nobody from its line; frozen agents still count as live", func(t *testing.T) {
		queue := NewSpawnQueueDomain(1)
		_, _ = queue.Admit("shop", true)
		queue.Enqueue("shop", waiting("h2"))

		queue.Freeze("shop")
		_, err := queue.Admit("shop", false)
		queue.Release("shop")
		_, started := queue.NextToStart("shop")

		assert.ErrorIs(t, err, ErrProjectFrozen)
		assert.False(t, started)
		assert.True(t, queue.IsFrozen("shop"))
		assert.Equal(t, []string{"shop"}, queue.FrozenProjectIDs())

		queue.Thaw("shop")
		next, started := queue.NextToStart("shop")
		assert.True(t, started)
		assert.Equal(t, "h2", next.ID())
		assert.Empty(t, queue.FrozenProjectIDs())
	})
	t.Run("Projects with agents are the ones with live or waiting agents, sorted", func(t *testing.T) {
		queue := NewSpawnQueueDomain(1)
		_, _ = queue.Admit("shop", true)
		queue.Enqueue("blog", waiting("b"))
		queue.Freeze("empty")

		assert.Equal(t, []string{"blog", "shop"}, queue.ProjectIDsWithAgents())
	})
	t.Run("Draining empties every line and returns everyone waiting", func(t *testing.T) {
		queue := NewSpawnQueueDomain(1)
		queue.Enqueue("shop", waiting("h2"))
		queue.Enqueue("blog", waiting("b"))

		drained := queue.DrainAll()

		ids := []string{}
		for _, agent := range drained {
			ids = append(ids, agent.ID())
		}
		assert.ElementsMatch(t, []string{"h2", "b"}, ids)
		assert.Equal(t, 0, queue.Position("shop", "h2"))
		assert.Empty(t, queue.DrainAll())
	})
	t.Run("AdmitUnlessFull refuses a full or frozen project instead of queueing", func(t *testing.T) {
		queue := NewSpawnQueueDomain(1)
		require.NoError(t, queue.AdmitUnlessFull("shop"))
		assert.ErrorIs(t, queue.AdmitUnlessFull("shop"), ErrProjectFull)

		queue.Release("shop")
		queue.Freeze("shop")
		assert.ErrorIs(t, queue.AdmitUnlessFull("shop"), ErrProjectFrozen)

		queue.Thaw("shop")
		assert.NoError(t, queue.AdmitUnlessFull("shop"))

		unlimited := NewSpawnQueueDomain(0)
		for range 3 {
			assert.NoError(t, unlimited.AdmitUnlessFull("shop"))
		}
	})
}

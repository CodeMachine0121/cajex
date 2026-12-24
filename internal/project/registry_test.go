package project

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestProjectContextRegistry(t *testing.T) {
	first := time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC)
	registry := NewProjectContextRegistry()

	_, openBefore := registry.Get("a")
	assert.False(t, openBefore, "a project starts closed")

	opened := registry.Open("a", first)
	again := registry.Open("a", first.Add(time.Hour))
	assert.Equal(t, first, opened.OpenedAt)
	assert.Equal(t, first, again.OpenedAt, "opening again keeps the original moment")

	registry.Open("b", first)
	assert.True(t, registry.Close("a"), "it was open")
	assert.False(t, registry.Close("a"), "it was closed already")
	_, aOpen := registry.Get("a")
	_, bOpen := registry.Get("b")
	assert.False(t, aOpen)
	assert.True(t, bOpen, "closing one project leaves the other open")
}

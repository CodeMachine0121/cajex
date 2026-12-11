package domainerror

import (
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestError(t *testing.T) {
	sentinel := New(NotFound, "project not found")

	tests := []struct {
		name    string
		err     error
		matches bool
	}{
		{name: "sentinel matches itself", err: sentinel, matches: true},
		{name: "wrapped sentinel still matches", err: fmt.Errorf("load: %w", sentinel), matches: true},
		{name: "another error with the same text does not match", err: New(NotFound, "project not found"), matches: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.matches, errors.Is(tt.err, sentinel))
		})
	}

	t.Run("carries kind and message", func(t *testing.T) {
		var found *Error
		assert.True(t, errors.As(fmt.Errorf("wrap: %w", sentinel), &found))
		assert.Equal(t, NotFound, found.Kind)
		assert.Equal(t, "project not found", found.Error())
	})
}

func TestError_WithDetail(t *testing.T) {
	sentinel := New(FailedPrecondition, "folder has uncommitted changes")

	detailed := sentinel.WithDetail("/repo")

	assert.Equal(t, "folder has uncommitted changes: /repo", detailed.Error())
	assert.Equal(t, FailedPrecondition, detailed.Kind)
	assert.ErrorIs(t, detailed, sentinel)
	assert.ErrorIs(t, fmt.Errorf("wrap: %w", detailed), sentinel)
	assert.NotErrorIs(t, sentinel, detailed)
	assert.Nil(t, errors.Unwrap(sentinel))
}

func TestError_WithSubject(t *testing.T) {
	sentinel := New(AlreadyExists, "folder lies inside the Project")

	named := sentinel.WithSubject("workspace")

	assert.Equal(t, "folder lies inside the Project workspace", named.Error())
	assert.Equal(t, AlreadyExists, named.Kind)
	assert.ErrorIs(t, named, sentinel)
	assert.NotErrorIs(t, sentinel, named)
}

func TestError_Reworded(t *testing.T) {
	sentinel := New(FailedPrecondition, "agent program is not installed")

	reworded := sentinel.Reworded("OpenCode is not installed")

	assert.Equal(t, "OpenCode is not installed", reworded.Error())
	assert.Equal(t, FailedPrecondition, reworded.Kind)
	assert.ErrorIs(t, reworded, sentinel)
	assert.NotErrorIs(t, sentinel, reworded)
}

package shell

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestShellNamingDomain(t *testing.T) {
	existing := func(place string, numbers ...int) []ShellDto {
		dtos := []ShellDto{}
		for _, number := range numbers {
			dtos = append(dtos, ShellDto{PlaceName: place, Number: number})
		}
		return dtos
	}
	tests := []struct {
		name           string
		place          string
		existing       []ShellDto
		expectedNumber int
		expectedName   string
	}{
		{name: "Success: first terminal gets the plain name", place: "main", existing: nil, expectedNumber: 1, expectedName: "main"},
		{name: "Success: second terminal in the same place is numbered 2", place: "main", existing: existing("main", 1), expectedNumber: 2, expectedName: "main (2)"},
		{name: "Success: third terminal is numbered 3", place: "main", existing: existing("main", 1, 2), expectedNumber: 3, expectedName: "main (3)"},
		{name: "Success: a freed number is reused", place: "main", existing: existing("main", 1, 3), expectedNumber: 2, expectedName: "main (2)"},
		{name: "Success: a freed first name is reused", place: "main", existing: existing("main", 2), expectedNumber: 1, expectedName: "main"},
		{name: "Success: another place does not count", place: "auth-worker", existing: existing("main", 1, 2), expectedNumber: 1, expectedName: "auth-worker"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			naming := ShellNamingDomain{}

			number, name := naming.Choose(tt.place, tt.existing)

			assert.Equal(t, tt.expectedNumber, number)
			assert.Equal(t, tt.expectedName, name)
		})
	}
}

func TestShellDomain(t *testing.T) {
	now := time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC)

	t.Run("Success: a new shell runs in its place", func(t *testing.T) {
		domain := NewShellDomain("p1", NewWorktreePlaceVo("w1", "/wt/auth", "auth-worker"), "auth-worker", 1, now)

		dto := domain.ToDto()

		assert.False(t, domain.IsExited())
		assert.Regexp(t, `^sh-[0-9a-f]{8}$`, dto.ShellID)
		assert.Equal(t, ShellDto{
			ShellID: dto.ShellID, ProjectID: "p1", Name: "auth-worker", PlaceName: "auth-worker", Number: 1, WorktreeID: "w1",
			WorkingDirectory: "/wt/auth", Status: ShellStatusRunning, CreatedAt: now,
		}, dto)
	})

	t.Run("Success: the project folder place is called main", func(t *testing.T) {
		domain := NewShellDomain("p1", NewProjectFolderPlaceVo("/w/alpha"), "main", 1, now)

		assert.Equal(t, "main", domain.ToDto().PlaceName)
		assert.Equal(t, "/w/alpha", domain.ToDto().WorkingDirectory)
		assert.Empty(t, domain.ToDto().WorktreeID)
	})

	t.Run("Success: every shell gets an identity of its own", func(t *testing.T) {
		first := NewShellDomain("p1", NewProjectFolderPlaceVo("/w/alpha"), "main", 1, now)
		second := NewShellDomain("p1", NewProjectFolderPlaceVo("/w/alpha"), "main", 2, now)

		assert.NotEqual(t, first.ID(), second.ID())
	})

	t.Run("Success: exiting records the exit code", func(t *testing.T) {
		domain := NewShellDomain("p1", NewProjectFolderPlaceVo("/w/alpha"), "main", 1, now)

		domain.MarkExited(3)

		assert.True(t, domain.IsExited())
		assert.Equal(t, ShellStatusExited, domain.ToDto().Status)
		assert.Equal(t, 3, *domain.ToDto().ExitCode)
	})
}

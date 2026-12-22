package shell

import (
	"strings"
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

func TestShellNamingDomain_Keep(t *testing.T) {
	existing := []ShellDto{{PlaceName: "main", Number: 1}, {PlaceName: "auth-worker", Number: 2}}
	tests := []struct {
		name           string
		place          string
		number         int
		rememberedName string
		expectedNumber int
		expectedName   string
	}{
		{name: "a free number is kept", place: "main", number: 2, rememberedName: "main (2)", expectedNumber: 2, expectedName: "main (2)"},
		{name: "a Developer's name holds no number and is kept", place: "main", number: 0, rememberedName: "tests", expectedNumber: 0, expectedName: "tests"},
		{name: "number one keeps the plain name", place: "auth-worker", number: 1, expectedNumber: 1, expectedName: "auth-worker"},
		{name: "a taken number gives way to the next free one", place: "main", number: 1, expectedNumber: 2, expectedName: "main (2)"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			number, name := ShellNamingDomain{}.Keep(tt.place, tt.number, tt.rememberedName, existing)

			assert.Equal(t, tt.expectedNumber, number)
			assert.Equal(t, tt.expectedName, name)
		})
	}
}

func TestShell_RoundTrip(t *testing.T) {
	openedAt := time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)
	place := NewWorktreePlaceVo("w1", "/wt/auth", "auth-worker")
	domain := NewShellDomain("alpha", place, "auth-worker (2)", 2, openedAt)

	record := domain.ToEntity()
	restored := record.ToDomain(place).ToDto()

	assert.Equal(t, Shell{ID: domain.ID(), ProjectID: "alpha", WorktreeID: "w1", PlaceName: "auth-worker", Name: "auth-worker (2)", Number: 2, CreatedAt: openedAt}, record)
	assert.Equal(t, domain.ToDto(), restored)
}

func TestShellDomain_Rename(t *testing.T) {
	now := time.Date(2026, 12, 22, 10, 0, 0, 0, time.UTC)
	tests := []struct {
		name           string
		exited         bool
		newName        string
		expectedErr    error
		expectedName   string
		expectedNumber int
	}{
		{name: "Success: a running shell takes the Developer's name and gives its number back", newName: "tests", expectedName: "tests", expectedNumber: 0},
		{name: "Success: the name is trimmed", newName: "  build  ", expectedName: "build", expectedNumber: 0},
		{name: "Success: a name of 64 characters is kept", newName: strings.Repeat("測", 64), expectedName: strings.Repeat("測", 64), expectedNumber: 0},
		{name: "Fail: a name over 64 characters is refused and the old name stays", newName: strings.Repeat("x", 65), expectedErr: ErrTerminalNameTooLong, expectedName: "main (2)", expectedNumber: 2},
		{name: "Fail: a blank name is refused and the old name stays", newName: " \t ", expectedErr: ErrTerminalNameBlank, expectedName: "main (2)", expectedNumber: 2},
		{name: "Fail: an exited shell cannot be renamed", exited: true, newName: "tests", expectedErr: ErrShellNotRunning, expectedName: "main (2)", expectedNumber: 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			domain := NewShellDomain("p1", NewProjectFolderPlaceVo("/w/alpha"), "main (2)", 2, now)
			if tt.exited {
				domain.MarkExited(0)
			}

			err := domain.Rename(tt.newName)

			assert.ErrorIs(t, err, tt.expectedErr)
			assert.Equal(t, tt.expectedName, domain.ToDto().Name)
			assert.Equal(t, tt.expectedNumber, domain.ToDto().Number)
			assert.Equal(t, NewProjectFolderPlaceVo("/w/alpha"), domain.Place())
		})
	}
}

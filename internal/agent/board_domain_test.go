package agent

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewBoardNameVo(t *testing.T) {
	tests := []struct {
		name          string
		raw           string
		expectedName  string
		expectedKey   string
		expectedMain  bool
		expectedError error
	}{
		{name: "Success: trims spaces and keeps case", raw: "  Search  ", expectedName: "Search", expectedKey: "search"},
		{name: "Success: recognises Main case-insensitively", raw: "  MAIN ", expectedName: "Main", expectedKey: "main", expectedMain: true},
		{name: "Fail: blank name", raw: "   ", expectedError: ErrBoardNameBlank},
		{name: "Fail: empty name", raw: "", expectedError: ErrBoardNameBlank},
		{name: "Fail: slash in name", raw: "a/b", expectedError: ErrBoardNameNotAFolderName},
		{name: "Fail: backslash in name", raw: `a\b`, expectedError: ErrBoardNameNotAFolderName},
		{name: "Fail: single dot", raw: ".", expectedError: ErrBoardNameNotAFolderName},
		{name: "Fail: double dot", raw: "..", expectedError: ErrBoardNameNotAFolderName},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			vo, err := NewBoardNameVo(tt.raw)
			if tt.expectedError != nil {
				assert.ErrorIs(t, err, tt.expectedError)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.expectedName, vo.Name())
			assert.Equal(t, tt.expectedKey, vo.Key())
			assert.Equal(t, tt.expectedMain, vo.IsMain())
		})
	}
}

func TestBoardDomain(t *testing.T) {
	now := time.Date(2026, 12, 14, 9, 0, 0, 0, time.UTC)

	t.Run("Main Board is virtual and cannot be closed", func(t *testing.T) {
		mainBoard := NewMainBoardDomain("p1")
		assert.True(t, mainBoard.IsMain())
		assert.False(t, mainBoard.IsClosed())
		assert.Empty(t, mainBoard.ID())
		assert.Equal(t, MainBoardName, mainBoard.Name())
		assert.ErrorIs(t, mainBoard.Close(now), ErrMainBoardNotClosable)
	})

	t.Run("NewBoardDomain creates a board with fresh id and closes it", func(t *testing.T) {
		name, err := NewBoardNameVo("boards")
		require.NoError(t, err)

		board, err := NewBoardDomain("p1", name, now)
		require.NoError(t, err)
		assert.False(t, board.IsMain())
		assert.False(t, board.IsClosed())
		assert.NotEmpty(t, board.ID())
		assert.Equal(t, "p1", board.ProjectID())
		assert.Equal(t, "boards", board.Name())
		assert.Equal(t, "boards", board.NameKey())

		closeAt := now.Add(time.Minute)
		require.NoError(t, board.Close(closeAt))
		assert.True(t, board.IsClosed())

		entity := board.ToEntity()
		assert.Equal(t, board.ID(), entity.ID)
		assert.Equal(t, &closeAt, entity.ClosedAt)

		reloaded := entity.ToDomain()
		assert.True(t, reloaded.IsClosed())
		assert.Equal(t, board.ToDto(), entity.ToDto())
	})

	t.Run("NewBoardDomain refuses missing project or Main name", func(t *testing.T) {
		name, _ := NewBoardNameVo("search")
		_, err := NewBoardDomain("", name, now)
		assert.ErrorIs(t, err, ErrProjectRequired)

		mainName, _ := NewBoardNameVo("main")
		_, err = NewBoardDomain("p1", mainName, now)
		assert.ErrorIs(t, err, ErrBoardNameTaken)
	})
}

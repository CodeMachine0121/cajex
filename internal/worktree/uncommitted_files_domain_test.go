package worktree

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestUncommittedFilesDomain_RefuseLoss(t *testing.T) {
	numbered := func(count int) []string {
		paths := []string{}
		for number := count; number >= 1; number-- {
			paths = append(paths, fmt.Sprintf("f%02d.go", number))
		}
		return paths
	}
	firstTwenty := "f01.go, f02.go, f03.go, f04.go, f05.go, f06.go, f07.go, f08.go, f09.go, f10.go, " +
		"f11.go, f12.go, f13.go, f14.go, f15.go, f16.go, f17.go, f18.go, f19.go, f20.go"
	tests := []struct {
		name     string
		paths    []string
		expected string
	}{
		{name: "Success: nothing would be lost"},
		{name: "Fail: the files are named in order", paths: []string{"b.go", "a.go"}, expected: "worktree has uncommitted changes: a.go, b.go"},
		{name: "Fail: twenty files are all named", paths: numbered(20), expected: "worktree has uncommitted changes: " + firstTwenty},
		{name: "Fail: further files are counted", paths: numbered(22), expected: "worktree has uncommitted changes: " + firstTwenty + " and 2 more"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := NewUncommittedFilesDomain(tt.paths).RefuseLoss()

			if tt.expected == "" {
				require.NoError(t, err)
				return
			}
			require.ErrorIs(t, err, ErrWorktreeHasUncommittedChanges)
			assert.EqualError(t, err, tt.expected)
		})
	}
}

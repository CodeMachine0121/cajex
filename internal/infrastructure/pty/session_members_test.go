package pty

import (
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/sys/unix"
)

func TestSessionMembers(t *testing.T) {
	t.Run("the members of a session are exactly the processes in it, the asker included", func(t *testing.T) {
		session, err := unix.Getsid(os.Getpid())
		require.NoError(t, err)

		// Every process the system has is asked; one that cannot be asked (another user's, or gone meanwhile) is passed
		// over without losing the others.
		members := sessionMembers(session)

		assert.Contains(t, members, os.Getpid())
		for _, member := range members {
			memberSession, err := unix.Getsid(member)
			if err == nil {
				assert.Equal(t, session, memberSession)
			}
		}
	})
	t.Run("a session nobody is in has no members", func(t *testing.T) {
		assert.Empty(t, sessionMembers(1<<30))
	})
}

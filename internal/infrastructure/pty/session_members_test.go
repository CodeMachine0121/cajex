package pty

import (
	"os"
	"os/exec"
	"syscall"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/sys/unix"
)

func TestSessionMembers(t *testing.T) {
	ownSession, err := unix.Getsid(os.Getpid())
	require.NoError(t, err)
	child := exec.Command("sleep", "600")
	child.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	require.NoError(t, child.Start())
	t.Cleanup(func() {
		_ = child.Process.Kill()
		_ = child.Wait()
	})
	childID := child.Process.Pid

	t.Run("a session of its own holds exactly the program that leads it", func(t *testing.T) {
		assert.Equal(t, []int{childID}, sessionMembers(childID))
	})
	t.Run("a program in a session of its own is no member of the session it came from", func(t *testing.T) {
		members := sessionMembers(ownSession)

		assert.NotContains(t, members, childID)
		assert.Contains(t, members, os.Getpid())
		assert.NotContains(t, members, 0, "the kernel's process 0 is never a member, whatever getsid(0) answers")
	})
	t.Run("a session nobody is in has no members", func(t *testing.T) {
		assert.Empty(t, sessionMembers(1<<30))
	})
}

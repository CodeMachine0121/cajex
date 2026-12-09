package pty

import (
	"os"
	"strconv"

	"golang.org/x/sys/unix"
)

// sessionMembers lists the processes of a session, found by asking every process in /proc for its session.
func sessionMembers(sessionID int) []int {
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return nil
	}
	members := make([]int, 0, 4)
	for _, entry := range entries {
		processID, err := strconv.Atoi(entry.Name())
		if err != nil {
			continue
		}
		if session, err := unix.Getsid(processID); err == nil && session == sessionID {
			members = append(members, processID)
		}
	}
	return members
}

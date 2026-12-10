package pty

import "golang.org/x/sys/unix"

// sessionMembers lists the processes of a session by asking every process the kernel reports for its session.
// (The kernel's own per-session listing, kern.proc.session, reports nothing on current macOS.)
func sessionMembers(sessionID int) []int {
	processes, err := unix.SysctlKinfoProcSlice("kern.proc.all")
	if err != nil {
		return nil
	}
	members := make([]int, 0, 4)
	for _, process := range processes {
		processID := int(process.Proc.P_pid)
		// The kernel lists itself as process 0, and getsid(0) answers for the caller: never a member.
		if processID <= 0 {
			continue
		}
		if session, err := unix.Getsid(processID); err == nil && session == sessionID {
			members = append(members, processID)
		}
	}
	return members
}

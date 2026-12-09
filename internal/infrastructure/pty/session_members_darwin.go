package pty

import "golang.org/x/sys/unix"

// sessionMembers lists the processes of a session, as the kernel's process table reports them.
func sessionMembers(sessionID int) []int {
	processes, err := unix.SysctlKinfoProcSlice("kern.proc.session", sessionID)
	if err != nil {
		return nil
	}
	members := make([]int, 0, len(processes))
	for _, process := range processes {
		members = append(members, int(process.Proc.P_pid))
	}
	return members
}

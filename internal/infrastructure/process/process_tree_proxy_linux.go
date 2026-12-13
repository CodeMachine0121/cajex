package process

import (
	"os"
	"strconv"
	"strings"

	"golang.org/x/sys/unix"
)

// peerProcessID asks the kernel for the process at the other end of a Unix socket.
func peerProcessID(descriptor int) (int, error) {
	credentials, err := unix.GetsockoptUcred(descriptor, unix.SOL_SOCKET, unix.SO_PEERCRED)
	if err != nil {
		return 0, err
	}
	return int(credentials.Pid), nil
}

// parentProcessID reads a process's parent from /proc/<pid>/stat; the fields after the command name, which may hold
// spaces and parentheses, start with the state and then the parent.
func parentProcessID(processID int) (int, error) {
	stat, err := os.ReadFile("/proc/" + strconv.Itoa(processID) + "/stat")
	if err != nil {
		return 0, err
	}
	text := string(stat)
	fields := strings.Fields(text[strings.LastIndexByte(text, ')')+1:])
	if len(fields) < 2 {
		return 0, unix.EINVAL
	}
	return strconv.Atoi(fields[1])
}

// processExecutable reads the executable image path from /proc/<pid>/exe.
func processExecutable(processID int) string {
	execPath, err := os.Readlink("/proc/" + strconv.Itoa(processID) + "/exe")
	if err != nil {
		return ""
	}
	return execPath
}

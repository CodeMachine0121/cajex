package process

import (
	"bytes"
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

// processExecutable reads the executable path and up to the first two argv entries from /proc/<pid>.
func processExecutable(processID int) (string, []string) {
	prefix := "/proc/" + strconv.Itoa(processID)
	execPath, err := os.Readlink(prefix + "/exe")
	if err != nil {
		return "", nil
	}
	cmdline, err := os.ReadFile(prefix + "/cmdline") // #nosec G304 -- reading kernel procfs entry for an ancestor pid
	if err != nil {
		return execPath, nil
	}
	argv := make([]string, 0, 2)
	for len(argv) < 2 && len(cmdline) > 0 {
		next := bytes.IndexByte(cmdline, 0)
		if next < 0 {
			argv = append(argv, string(cmdline))
			break
		}
		argv = append(argv, string(cmdline[:next]))
		cmdline = cmdline[next+1:]
	}
	return execPath, argv
}

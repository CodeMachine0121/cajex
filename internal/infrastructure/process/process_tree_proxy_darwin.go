package process

import (
	"bytes"
	"encoding/binary"

	"golang.org/x/sys/unix"
)

// peerProcessID asks the kernel for the process at the other end of a Unix socket.
func peerProcessID(descriptor int) (int, error) {
	return unix.GetsockoptInt(descriptor, unix.SOL_LOCAL, unix.LOCAL_PEERPID)
}

// parentProcessID reads a process's parent from the kernel's process table; a process that is gone is an error.
func parentProcessID(processID int) (int, error) {
	info, err := unix.SysctlKinfoProc("kern.proc.pid", processID)
	if err != nil {
		return 0, err
	}
	return int(info.Eproc.Ppid), nil
}

// processExecutable reads the executable path and up to the first two argv entries of processID via kern.procargs2.
func processExecutable(processID int) (string, []string) {
	raw, err := unix.SysctlRaw("kern.procargs2", processID)
	if err != nil || len(raw) < 4 {
		return "", nil
	}
	argc := int(binary.LittleEndian.Uint32(raw[:4]))
	body := raw[4:]
	end := bytes.IndexByte(body, 0)
	if end <= 0 {
		return "", nil
	}
	execPath := string(body[:end])
	rest := body[end+1:]
	for len(rest) > 0 && rest[0] == 0 {
		rest = rest[1:]
	}
	argv := make([]string, 0, 2)
	for len(argv) < 2 && len(argv) < argc && len(rest) > 0 {
		next := bytes.IndexByte(rest, 0)
		if next < 0 {
			argv = append(argv, string(rest))
			break
		}
		argv = append(argv, string(rest[:next]))
		rest = rest[next+1:]
	}
	return execPath, argv
}

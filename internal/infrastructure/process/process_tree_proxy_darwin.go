package process

import (
	"bytes"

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

// processExecutable reads the executable image path of processID via kern.procargs2.
func processExecutable(processID int) string {
	raw, err := unix.SysctlRaw("kern.procargs2", processID)
	if err != nil || len(raw) < 4 {
		return ""
	}
	body := raw[4:]
	end := bytes.IndexByte(body, 0)
	if end <= 0 {
		return ""
	}
	return string(body[:end])
}

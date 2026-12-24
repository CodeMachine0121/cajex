package process

import (
	"os"
	"syscall"
)

// ExitCode is the code a shell would report for an ended process: its exit code, or 128 plus the signal that ended it.
func ExitCode(state *os.ProcessState) int {
	if status, ok := state.Sys().(syscall.WaitStatus); ok && status.Signaled() {
		return 128 + int(status.Signal())
	}
	return state.ExitCode()
}

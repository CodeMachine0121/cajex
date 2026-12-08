// Package attach lets the Developer's terminal stand in for an agent's terminal.
package attach

import (
	"bytes"

	"github.com/CodeMachine0121/cajex/internal/domainerror"
)

// detachByte is ctrl+] as a terminal sends it.
const detachByte = 0x1d

// Refusals and endings the attach feature raises.
var (
	ErrNotATerminal        = domainerror.New(domainerror.InvalidArgument, "standard input is not a terminal")
	ErrAgentNotFound       = domainerror.New(domainerror.NotFound, "agent not found")
	ErrAgentNotRunning     = domainerror.New(domainerror.FailedPrecondition, "agent is not running")
	ErrDaemonUnreachable   = domainerror.New(domainerror.FailedPrecondition, "cannot reach the cajex daemon")
	ErrTerminalWriteFailed = domainerror.New(domainerror.FailedPrecondition, "cannot write to the terminal")
	ErrConnectionLost      = domainerror.New(domainerror.FailedPrecondition, "connection to the cajex daemon was lost")
)

// KeystrokeFilterDomain decides which keystrokes go to the agent: all of them, up to the detach key.
type KeystrokeFilterDomain struct {
	detach byte
}

// NewKeystrokeFilterDomain uses ctrl+] as the detach key.
func NewKeystrokeFilterDomain() KeystrokeFilterDomain {
	return KeystrokeFilterDomain{detach: detachByte}
}

// Filter returns the bytes before the first detach key, and whether the detach key was pressed; the rest is dropped.
func (k KeystrokeFilterDomain) Filter(keystrokes []byte) ([]byte, bool) {
	position := bytes.IndexByte(keystrokes, k.detach)
	if position < 0 {
		return keystrokes, false
	}
	return keystrokes[:position], true
}

// TerminalSizeVo is the size of a terminal window in character cells.
type TerminalSizeVo struct {
	Columns uint16
	Rows    uint16
}

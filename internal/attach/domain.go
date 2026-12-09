// Package attach lets the Developer's terminal stand in for an agent's terminal.
package attach

import (
	"slices"
	"strconv"
	"strings"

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

// maxPendingBytes bounds how much of an unfinished escape sequence is held back before it is forwarded as typed.
const maxPendingBytes = 32

// Modifier bits of the terminal keyboard protocols, counted from zero after subtracting one from the wire value.
const (
	modifierCtrl              = 4
	modifierCapsLock          = 64
	modifierNumLock           = 128
	keyReleaseEvent           = 3
	rightBracketCode          = 93 // "]"
	modifyOtherKeys           = 27
	escapeByte                = 0x1b
	controlSequenceIntroducer = '['
)

// KeystrokeFilterDomain decides which keystrokes go to the agent: all of them, up to the detach key (ctrl+]).
// A terminal may send ctrl+] as its plain control byte, in the kitty keyboard protocol form (CSI 93 ; 5 u) or in the
// xterm modifyOtherKeys form (CSI 27 ; 5 ; 93 ~), and the bytes of one key may arrive split across reads, so the
// filter keeps the unfinished tail of a sequence until the next read.
type KeystrokeFilterDomain struct {
	pending []byte
}

// NewKeystrokeFilterDomain starts a filter with nothing held back.
func NewKeystrokeFilterDomain() *KeystrokeFilterDomain {
	return &KeystrokeFilterDomain{}
}

// Filter returns what to forward to the agent and whether the detach key was pressed; bytes after it are dropped.
// Everything that is not the detach key passes through byte for byte.
func (k *KeystrokeFilterDomain) Filter(keystrokes []byte) ([]byte, bool) {
	input := slices.Concat(k.pending, keystrokes)
	k.pending = nil
	forward := make([]byte, 0, len(input))
	for position := 0; position < len(input); {
		if input[position] == detachByte {
			return forward, true
		}
		if input[position] != escapeByte || position+1 >= len(input) || input[position+1] != controlSequenceIntroducer {
			forward = append(forward, input[position])
			position++
			continue
		}
		sequence, complete := NewControlSequenceVo(input[position:])
		switch {
		case !complete && len(input)-position <= maxPendingBytes:
			k.pending = slices.Clone(input[position:])
			return forward, false
		case !complete:
			forward = append(forward, input[position:]...)
			return forward, false
		case sequence.IsDetachKey():
			return forward, true
		case sequence.IsDetachKeyRelease():
			position += len(sequence.Raw)
		default:
			forward = append(forward, sequence.Raw...)
			position += len(sequence.Raw)
		}
	}
	return forward, false
}

// ControlSequenceVo is one "ESC [ …" sequence as typed, with its parameters split out.
type ControlSequenceVo struct {
	Raw    []byte
	final  byte
	fields [][]int
}

// NewControlSequenceVo reads the sequence at the start of input, which must begin with ESC [. It reports false when
// input ends before the sequence's final byte. A control byte inside the sequence cuts it short: the result then holds
// only the bytes before it and is no key.
func NewControlSequenceVo(input []byte) (ControlSequenceVo, bool) {
	end := 2
	for end < len(input) && (input[end] == ';' || input[end] == ':' || (input[end] >= '0' && input[end] <= '9')) {
		end++
	}
	if end >= len(input) {
		return ControlSequenceVo{}, false
	}
	if input[end] < 0x20 {
		// A control byte (such as ctrl+]) ends the sequence before it was finished: hand back only what was typed
		// before it, so the control byte is handled on its own.
		return ControlSequenceVo{Raw: input[:end]}, true
	}
	sequence := ControlSequenceVo{Raw: input[:end+1], final: input[end]}
	for _, field := range strings.Split(string(input[2:end]), ";") {
		var numbers []int
		for _, part := range strings.Split(field, ":") {
			// An empty or unreadable parameter counts as 0, as terminals read it.
			number, _ := strconv.Atoi(part)
			numbers = append(numbers, number)
		}
		sequence.fields = append(sequence.fields, numbers)
	}
	return sequence, true
}

// IsDetachKey is true for ctrl+] in the kitty and modifyOtherKeys forms, unless it is a key release.
func (c ControlSequenceVo) IsDetachKey() bool {
	return c.isCtrlRightBracket() && !c.isRelease()
}

// IsDetachKeyRelease is true for the release report of ctrl+]; it is swallowed so the agent never sees half a key.
func (c ControlSequenceVo) IsDetachKeyRelease() bool {
	return c.isCtrlRightBracket() && c.isRelease()
}

func (c ControlSequenceVo) isCtrlRightBracket() bool {
	var code, modifiers int
	switch {
	case c.final == 'u' && len(c.fields) >= 1:
		code, modifiers = c.fields[0][0], c.modifierField(1)
	case c.final == '~' && len(c.fields) == 3 && c.fields[0][0] == modifyOtherKeys:
		code, modifiers = c.fields[2][0], c.modifierField(1)
	default:
		return false
	}
	return code == rightBracketCode && (modifiers-1)&^(modifierCapsLock|modifierNumLock) == modifierCtrl
}

// modifierField is the modifier value of field index (1 when absent, the protocols' "no modifier").
func (c ControlSequenceVo) modifierField(index int) int {
	if index >= len(c.fields) || c.fields[index][0] == 0 {
		return 1
	}
	return c.fields[index][0]
}

func (c ControlSequenceVo) isRelease() bool {
	return c.final == 'u' && len(c.fields) > 1 && len(c.fields[1]) > 1 && c.fields[1][1] == keyReleaseEvent
}

// TerminalSizeVo is the size of a terminal window in character cells.
type TerminalSizeVo struct {
	Columns uint16
	Rows    uint16
}

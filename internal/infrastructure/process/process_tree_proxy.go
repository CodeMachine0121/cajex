// Package process asks the operating system about processes: the peers of the daemon's connections and their lineage,
// and the detached programs a client starts.
package process

import (
	"net"
	"path/filepath"
	"slices"
	"strings"
	"syscall"

	"golang.org/x/sys/unix"

	"github.com/CodeMachine0121/cajex/internal/authorization"
)

// maxAncestors bounds the walk up the parent chain.
const maxAncestors = 64

// scriptInterpreters are base names of interpreters whose first non-flag argument names the script they execute,
// distinguishing a script stand-in (/bin/sh /tmp/standin) from an inline hook shell (/bin/sh -c ...).
var scriptInterpreters = []string{"sh", "bash", "zsh", "dash", "ash", "ksh", "fish", "python", "python3", "node", "bun", "deno", "ruby", "perl"}

// ProcessTreeProxy identifies the peer process of a Unix socket connection and its lineage.
type ProcessTreeProxy struct{}

// NewProcessTreeProxy creates the proxy.
func NewProcessTreeProxy() *ProcessTreeProxy {
	return &ProcessTreeProxy{}
}

// Lineage returns the peer process with its group, session and ancestors (with each ancestor's executable identity).
// A peer that cannot be identified comes back unknown, and so does one that is gone; a walk that breaks off keeps the
// ancestors found so far.
func (p *ProcessTreeProxy) Lineage(conn net.Conn) authorization.ProcessLineageVo {
	socket, ok := conn.(syscall.Conn)
	if !ok {
		return authorization.ProcessLineageVo{}
	}
	raw, err := socket.SyscallConn()
	if err != nil {
		return authorization.ProcessLineageVo{}
	}
	processID, peerErr := 0, error(nil)
	if err := raw.Control(func(descriptor uintptr) { processID, peerErr = peerProcessID(int(descriptor)) }); err != nil || peerErr != nil || processID <= 0 {
		return authorization.ProcessLineageVo{}
	}
	// A peer that is gone by now cannot be placed in any agent's work: it is unknown (fail closed).
	processGroupID, groupErr := unix.Getpgid(processID)
	sessionID, sessionErr := unix.Getsid(processID)
	if groupErr != nil || sessionErr != nil {
		return authorization.ProcessLineageVo{}
	}
	ancestorIDs := make([]int, 0, 8)
	ancestors := make([]authorization.ProcessAncestorVo, 0, 8)
	for current := processID; len(ancestorIDs) < maxAncestors; {
		parent, err := parentProcessID(current)
		if err != nil || parent <= 1 || parent == current {
			break
		}
		ancestorIDs = append(ancestorIDs, parent)
		execPath, argv := processExecutable(parent)
		ancestors = append(ancestors, authorization.ProcessAncestorVo{
			ProcessID:  parent,
			Executable: executableIdentity(execPath, argv),
		})
		current = parent
	}
	return authorization.ProcessLineageVo{
		ProcessID: processID, ProcessGroupID: processGroupID, SessionID: sessionID,
		AncestorIDs: ancestorIDs, Ancestors: ancestors, Known: true,
	}
}

func executableIdentity(execPath string, argv []string) string {
	if execPath == "" {
		return ""
	}
	cleaned := filepath.Clean(execPath)
	if resolved, err := filepath.EvalSymlinks(cleaned); err == nil {
		cleaned = filepath.Clean(resolved)
	}
	if len(argv) >= 2 && slices.Contains(scriptInterpreters, filepath.Base(cleaned)) {
		script := argv[1]
		if script != "" && !strings.HasPrefix(script, "-") {
			scriptCleaned := filepath.Clean(script)
			if resolved, err := filepath.EvalSymlinks(scriptCleaned); err == nil {
				scriptCleaned = filepath.Clean(resolved)
			}
			return cleaned + "\x00" + scriptCleaned
		}
	}
	return cleaned
}

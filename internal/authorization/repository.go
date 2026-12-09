package authorization

import "net"

// IProcessTreeProxy identifies the process at the other end of a connection.
type IProcessTreeProxy interface {
	// Lineage never fails: a process that cannot be identified comes back with Known false.
	Lineage(conn net.Conn) ProcessLineageVo
}

// ILiveAgentDirectory finds the agent a process belongs to.
type ILiveAgentDirectory interface {
	// LiveAgentByProcessIDs returns the agent whose program has one of the identifiers and has not ended.
	LiveAgentByProcessIDs(ids []int) (agentID string, found bool)
}

// ILiveTerminalDirectory finds whether a process runs in one of the Developer's Terminals.
type ILiveTerminalDirectory interface {
	// HasLiveShellAmongProcessIDs reports whether one of the identifiers is the shell of a Terminal still running.
	HasLiveShellAmongProcessIDs(ids []int) bool
}

package authorization

import (
	"context"
	"net"
)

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

// IAgentTreeReader reads the agents an Agent Subtree is made of.
type IAgentTreeReader interface {
	// ProjectAgentsOf returns every agent, whatever its status, of the project the agent belongs to.
	ProjectAgentsOf(ctx context.Context, agentID string) ([]AgentNodeVo, error)
	// LiveAgentIDsWorkingIn returns the agents of any project that have not exited and work in the folder or in a
	// folder inside it.
	LiveAgentIDsWorkingIn(ctx context.Context, folder string) ([]string, error)
}

// IWorktreeCutReader finds the agent a Worktree was cut for.
type IWorktreeCutReader interface {
	// WorktreeCutFor returns the agent a spawn cut the Worktree for; found is false when no spawn cut it.
	WorktreeCutFor(ctx context.Context, worktreeID string) (cut CutWorktreeVo, found bool, err error)
}

// IMergeTargetReader finds the Worktree a merge would write into.
type IMergeTargetReader interface {
	// MergeTargetOf returns the base branch the Worktree merges into and the Worktree whose branch that is, if any.
	MergeTargetOf(ctx context.Context, worktreeID string) (MergeTargetVo, error)
}

// IAgentTokenReader finds the agent an Agent Token acts for.
type IAgentTokenReader interface {
	// FindAgentByToken returns the agent of a valid token whose agent has not exited and, when the call comes from inside
	// an agent's work, is that agent; any other token is refused as missing or invalid.
	FindAgentByToken(ctx context.Context, raw string, caller CallerVo) (string, error)
}

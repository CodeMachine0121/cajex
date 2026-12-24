package main

// exceptionVo is a function or method that may stand although it is used in one place only.
type exceptionVo struct {
	// function is its folder, its type if it is a method, and its name, as the findings write them.
	function string
	reason   string
}

// agreedExceptions are those the owner agreed to. A new one needs the owner's word; one that is no longer needed fails
// the check. Where the agreement is written: .sdd/2026-12-24-conventional-code/DESIGN.md.
var agreedExceptions = []exceptionVo{
	// Agreed one by one.
	{function: "cmd/cajex.endingNote", reason: "stateless formatter that tests call directly"},
	{function: "cmd/cajex.formatResumeProjectOutput", reason: "stateless formatter that tests call directly"},
	{function: "cmd/cajex.markedText", reason: "stateless formatter that tests call directly"},
	{function: "cmd/cajex.messageListText", reason: "stateless formatter that tests call directly"},
	{function: "cmd/cajex.parseLineRange", reason: "stateless parser that tests call directly"},
	{function: "cmd/cajex.programVersion", reason: "stateless formatter that tests call directly"},
	{function: "internal/agent.AgentUseCase.resumeOne", reason: "holds one agent exclusively while it is resumed, and lets go with defer inside a loop"},
	{function: "internal/infrastructure/git.parseHunks", reason: "stateless parser that tests call directly"},
	{function: "internal/infrastructure/git.parseRaw", reason: "stateless parser that tests call directly"},
	{function: "internal/orchestrator.addAgentTools", reason: "registers one group of MCP tools"},
	{function: "internal/orchestrator.addBoardTools", reason: "registers one group of MCP tools"},
	{function: "internal/orchestrator.addProgramTools", reason: "registers one group of MCP tools"},
	{function: "internal/orchestrator.addTeamTools", reason: "registers one group of MCP tools"},
	{function: "internal/orchestrator.addWorktreeTools", reason: "registers one group of MCP tools"},
	{function: "internal/orchestrator.unifiedDiff", reason: "stateless formatter of a generated type, which can have no method"},

	// Those that frame a lock, which the rule allows.
	{function: "cmd/cajex.remoteRuntimeController.clearIfCurrent", reason: "frames the lock, which is free again before the listener closes"},
	{function: "internal/infrastructure/agentprogram/claudecode.AgentProgramProxy.trust", reason: "frames the lock of the settings file"},
	{function: "internal/infrastructure/git.ChangeSnapshotStore.acquire", reason: "frames the lock of the store"},
	{function: "internal/infrastructure/git.ChangeSnapshotStore.newFolder", reason: "frames the lock of the store"},
	{function: "internal/infrastructure/git.ChangeSnapshotStore.release", reason: "frames the lock of the store"},
	{function: "internal/orchestrator.AgentWakeUseCase.followUpTry", reason: "frames the lock of one agent's wake state, which must be free before Deliver"},
	{function: "internal/worktree.RemovalRequestUseCase.enqueue", reason: "frames the lock of the waiting requests"},
	{function: "tui/screen.inputDelivery.drop", reason: "frames the lock of the pending input"},
	{function: "tui/screen.inputDelivery.enqueue", reason: "frames the lock of the pending input"},
	{function: "tui/screen.inputDelivery.take", reason: "frames the lock of the pending input"},

	// Agreed as the commands of cajex: each is one entry of a table or switch that chooses by name.
	{function: "cmd/cajex.addProject", reason: "an action of `cajex project`"},
	{function: "cmd/cajex.closeBoard", reason: "an action of `cajex board`"},
	{function: "cmd/cajex.closeProjectContext", reason: "an action of `cajex project`"},
	{function: "cmd/cajex.createWorktree", reason: "an action of `cajex worktree`"},
	{function: "cmd/cajex.diffWorktree", reason: "an action of `cajex worktree`"},
	{function: "cmd/cajex.disableRemote", reason: "an action of `cajex remote`"},
	{function: "cmd/cajex.enableRemote", reason: "an action of `cajex remote`"},
	{function: "cmd/cajex.listBoards", reason: "an action of `cajex board`"},
	{function: "cmd/cajex.listProjectRepositories", reason: "an action of `cajex project`"},
	{function: "cmd/cajex.listProjects", reason: "an action of `cajex project`"},
	{function: "cmd/cajex.listRemoteDevices", reason: "an action of `cajex remote`"},
	{function: "cmd/cajex.listTeam", reason: "an action of `cajex orchestrator`"},
	{function: "cmd/cajex.listWorktrees", reason: "an action of `cajex worktree`"},
	{function: "cmd/cajex.lookAtAgent", reason: "an action of `cajex orchestrator`"},
	{function: "cmd/cajex.lookAtPrograms", reason: "an action of `cajex orchestrator`"},
	{function: "cmd/cajex.markWorktreeFileViewed", reason: "an action of `cajex worktree`"},
	{function: "cmd/cajex.mergeWorktree", reason: "an action of `cajex worktree`"},
	{function: "cmd/cajex.openBoard", reason: "an action of `cajex board`"},
	{function: "cmd/cajex.openProjectContext", reason: "an action of `cajex project`"},
	{function: "cmd/cajex.pairRemoteDevice", reason: "an action of `cajex remote`"},
	{function: "cmd/cajex.removeWorktree", reason: "an action of `cajex worktree`"},
	{function: "cmd/cajex.reportResult", reason: "an action of `cajex orchestrator`"},
	{function: "cmd/cajex.resumeProject", reason: "an action of `cajex project`"},
	{function: "cmd/cajex.revokeRemoteDevices", reason: "an action of `cajex remote`"},
	{function: "cmd/cajex.runAgent", reason: "a sub-command of `cajex`"},
	{function: "cmd/cajex.runAttach", reason: "a sub-command of `cajex`"},
	{function: "cmd/cajex.runBoard", reason: "a sub-command of `cajex`"},
	{function: "cmd/cajex.runCodexHost", reason: "a sub-command of `cajex`"},
	{function: "cmd/cajex.runDaemon", reason: "a sub-command of `cajex`"},
	{function: "cmd/cajex.runFreeze", reason: "a sub-command of `cajex`"},
	{function: "cmd/cajex.runInbox", reason: "a sub-command of `cajex`"},
	{function: "cmd/cajex.runMcp", reason: "a sub-command of `cajex`"},
	{function: "cmd/cajex.runMessages", reason: "a sub-command of `cajex`"},
	{function: "cmd/cajex.runOrchestrator", reason: "a sub-command of `cajex`"},
	{function: "cmd/cajex.runProject", reason: "a sub-command of `cajex`"},
	{function: "cmd/cajex.runRemote", reason: "a sub-command of `cajex`"},
	{function: "cmd/cajex.runReportSession", reason: "an action of `cajex agent`"},
	{function: "cmd/cajex.runStatusLine", reason: "an action of `cajex agent`"},
	{function: "cmd/cajex.runThaw", reason: "a sub-command of `cajex`"},
	{function: "cmd/cajex.runTui", reason: "a sub-command of `cajex`"},
	{function: "cmd/cajex.runWorktree", reason: "a sub-command of `cajex`"},
	{function: "cmd/cajex.sendMessage", reason: "an action of `cajex orchestrator`"},
	{function: "cmd/cajex.serveDaemon", reason: "an action of `cajex daemon`"},
	{function: "cmd/cajex.showRemoteStatus", reason: "an action of `cajex remote`"},
	{function: "cmd/cajex.showWorktreeChanges", reason: "an action of `cajex worktree`"},
	{function: "cmd/cajex.spawnSubAgent", reason: "an action of `cajex orchestrator`"},
	{function: "cmd/cajex.startDaemon", reason: "an action of `cajex daemon`"},
	{function: "cmd/cajex.stopDaemon", reason: "an action of `cajex daemon`"},
	{function: "cmd/cajex.typeToAgent", reason: "an action of `cajex orchestrator`"},
	{function: "cmd/cajex.unregisterProject", reason: "an action of `cajex project`"},

	// Agreed as the two that hold the program together.
	{function: "cmd/cajex.registerFeatures", reason: "the composition root, which tests wire the features through"},
	{function: "cmd/cajex.run", reason: "chooses the sub-command and returns the exit code; main can do neither under a test"},

	// Agreed as written once per system, so none can move into its caller.
	{function: "internal/infrastructure/process.parentProcessID", reason: "asks macOS and Linux in different ways"},
	{function: "internal/infrastructure/process.peerProcessID", reason: "asks macOS and Linux in different ways"},
	{function: "internal/infrastructure/process.processExecutable", reason: "asks macOS and Linux in different ways"},
}

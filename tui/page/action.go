package page

// The action ids; keys and the command palette both dispatch through them.
const (
	ActionAddProject    = "add-project"
	ActionSwitchProject = "switch-project"
	ActionCloseProject  = "close-project"
	ActionStartAgent    = "start-agent"
	ActionStopAgent     = "stop-agent"
	ActionSwitchAgent   = "switch-agent"
	ActionZoom          = "zoom"
	ActionReviewChanges = "review-changes"
	ActionMergeWorktree = "merge-worktree"
	ActionFreezeProject = "freeze-project"
	ActionThawProject   = "thaw-project"
	// ActionSwitchFreeze freezes the project, or thaws it when it is frozen.
	ActionSwitchFreeze    = "switch-freeze"
	ActionFreezeAll       = "freeze-all"
	ActionThawAll         = "thaw-all"
	ActionShowMessages    = "show-messages"
	ActionClearWarning    = "clear-warning"
	ActionOpenBoard       = "open-board"
	ActionCloseBoard      = "close-board"
	ActionGoToBoardPrefix = "go-to-board:"
	ActionAnswerRemoval   = "answer-removal"
	ActionShowPalette     = "show-palette"
	ActionShowKeys        = "show-keys"
	ActionRemoteSettings  = "remote-settings"
	ActionRefresh         = "refresh"
	ActionQuit            = "quit"
)

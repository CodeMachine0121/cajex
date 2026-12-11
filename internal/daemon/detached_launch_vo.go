package daemon

// DetachedLaunchVo is how to start a detached program and where its output goes.
type DetachedLaunchVo struct {
	ProgramPath string
	Arguments   []string
	Environment []string
	LogPath     string
	// RotatedLogPath keeps the previous log once it reached RotateAtBytes.
	RotatedLogPath string
	RotateAtBytes  int64
}

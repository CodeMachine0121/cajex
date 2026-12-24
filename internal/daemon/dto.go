package daemon

// GuardrailSettingsSourcesDto is the text given for each guardrail: chosen at start-up and from the environment.
type GuardrailSettingsSourcesDto struct {
	ChosenMaxSpawnDepth           string
	EnvironmentMaxSpawnDepth      string
	ChosenProjectConcurrency      string
	EnvironmentProjectConcurrency string
	ChosenMessageRate             string
	EnvironmentMessageRate        string
}

// DaemonStopDto is the Daemon's answer to a stop request.
type DaemonStopDto struct {
	ProcessID int
}

// StartDaemonDto is how to start a Daemon for a Cajex Home.
type StartDaemonDto struct {
	Home HomeDomain
	// ProgramPath and Arguments run the Daemon (cajex itself, "daemon serve" and its settings).
	ProgramPath string
	Arguments   []string
	Environment []string
}

// DaemonStartStatus is what a start found or did.
type DaemonStartStatus string

const (
	// DaemonStartStatusStarted means a new Daemon was started and answers.
	DaemonStartStatusStarted DaemonStartStatus = "started"
	// DaemonStartStatusAlreadyRunning means a Daemon already answered for the home; nothing was started.
	DaemonStartStatusAlreadyRunning DaemonStartStatus = "already running"
)

// DaemonStartDto is the result of a start.
type DaemonStartDto struct {
	Status DaemonStartStatus
	// ProcessID is the new Daemon's process; 0 when one was already running.
	ProcessID int
	LogPath   string
}

// DaemonStopStatus is what a stop found or did.
type DaemonStopStatus string

const (
	// DaemonStopStatusStopped means the Daemon was asked to stop and has ended.
	DaemonStopStatusStopped DaemonStopStatus = "stopped"
	// DaemonStopStatusNotRunning means no Daemon answered for the home.
	DaemonStopStatusNotRunning DaemonStopStatus = "not running"
)

// DaemonStopResultDto is the result of a stop. ProcessID is set whenever a Daemon was asked to stop, also when it did
// not end in time.
type DaemonStopResultDto struct {
	Status    DaemonStopStatus
	ProcessID int
}

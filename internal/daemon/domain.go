// Package daemon holds the Cajex home folder rules shared by the daemon and its clients.
package daemon

import (
	"cmp"
	"errors"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const (
	hiddenDirectoryName = ".cajex"
	socketFileName      = "cajex.sock"
	lockFileName        = "cajex.lock"
	databaseFileName    = "cajex.db"
	tokenSecretFileName = "agent-token.key"
	agentFilesFolder    = "agents"
	snapshotsFolder     = "snapshots"
	worktreesFolder     = "worktrees"
	tailscaleFolder     = "tailscale"
	logFileName         = "daemon.log"
	rotatedLogFileName  = "daemon.log.1"
)

// HomeDomain is the Cajex home folder and every path derived from it.
type HomeDomain struct {
	directory string
}

// NewHomeDomain resolves the home folder: chosen at start-up, else from the environment, else <userHome>/.cajex.
func NewHomeDomain(chosen, environment, userHome string) HomeDomain {
	return HomeDomain{directory: cmp.Or(chosen, environment, filepath.Join(userHome, hiddenDirectoryName))}
}

// Directory is the home folder itself.
func (h HomeDomain) Directory() string {
	return h.directory
}

// SocketPath is the daemon's private address.
func (h HomeDomain) SocketPath() string {
	return filepath.Join(h.directory, socketFileName)
}

// LockPath is the file that guarantees one daemon per home folder.
func (h HomeDomain) LockPath() string {
	return filepath.Join(h.directory, lockFileName)
}

// DatabaseSource resolves the record store location: chosen, else from the environment, else <home>/cajex.db.
func (h HomeDomain) DatabaseSource(chosen, environment string) string {
	return cmp.Or(chosen, environment, filepath.Join(h.directory, databaseFileName))
}

// AgentTokenSecretPath is the owner-only file holding the secret that signs Agent Tokens.
func (h HomeDomain) AgentTokenSecretPath() string {
	return filepath.Join(h.directory, tokenSecretFileName)
}

// AgentFilesDirectory is the folder holding each agent's launch files.
func (h HomeDomain) AgentFilesDirectory() string {
	return filepath.Join(h.directory, agentFilesFolder)
}

// SnapshotsDirectory is the folder holding the change snapshots of the Worktrees the Daemon looks at.
func (h HomeDomain) SnapshotsDirectory() string {
	return filepath.Join(h.directory, snapshotsFolder)
}

// LogPath is the owner-only file a Daemon running in the background writes what it logs to.
func (h HomeDomain) LogPath() string {
	return filepath.Join(h.directory, logFileName)
}

// RotatedLogPath is where the previous Daemon Log is kept once it grew too large.
func (h HomeDomain) RotatedLogPath() string {
	return filepath.Join(h.directory, rotatedLogFileName)
}

// WorktreeHome resolves the folder new worktrees are kept in: chosen at start-up, else from the environment, else
// <home>/worktrees. isDefault tells the caller it lies in the Cajex Home and is owner-only like it.
func (h HomeDomain) WorktreeHome(chosen, environment string) (folder string, isDefault bool) {
	return h.folderOr(chosen, environment, worktreesFolder)
}

// TailscaleStateDirectory resolves where the embedded Tailscale node keeps its persistent identity state: chosen at
// start-up, else from the environment, else <home>/tailscale. isDefault tells the caller it lies in the Cajex Home.
func (h HomeDomain) TailscaleStateDirectory(chosen, environment string) (folder string, isDefault bool) {
	return h.folderOr(chosen, environment, tailscaleFolder)
}

// folderOr is the folder chosen at start-up, else the one from the environment, else the home's own folder of that name.
func (h HomeDomain) folderOr(chosen, environment, name string) (folder string, isDefault bool) {
	if given := cmp.Or(chosen, environment); given != "" {
		return filepath.Clean(given), false
	}
	return filepath.Join(h.directory, name), true
}

const (
	defaultMaxSpawnDepth      = 2
	defaultProjectConcurrency = 24
	defaultMessageRate        = 20
)

// GuardrailSettingsDomain holds the three limits chosen when the daemon starts; 0 means no limit.
type GuardrailSettingsDomain struct {
	maxSpawnDepth        int
	projectConcurrency   int
	messageRatePerMinute int
}

// NewGuardrailSettingsDomain resolves each limit: chosen at start-up, else from the environment, else the default.
// A value that is not a whole number of zero or more is refused, naming the setting.
func NewGuardrailSettingsDomain(sources GuardrailSettingsSourcesDto) (GuardrailSettingsDomain, error) {
	settings := GuardrailSettingsDomain{}
	for _, limit := range []struct {
		name                string
		chosen, environment string
		fallback            int
		target              *int
	}{
		{"max spawn depth", sources.ChosenMaxSpawnDepth, sources.EnvironmentMaxSpawnDepth, defaultMaxSpawnDepth, &settings.maxSpawnDepth},
		{"project concurrency", sources.ChosenProjectConcurrency, sources.EnvironmentProjectConcurrency, defaultProjectConcurrency, &settings.projectConcurrency},
		{"message rate", sources.ChosenMessageRate, sources.EnvironmentMessageRate, defaultMessageRate, &settings.messageRatePerMinute},
	} {
		*limit.target = limit.fallback
		text := cmp.Or(limit.chosen, limit.environment)
		if text == "" {
			continue
		}
		value, err := strconv.Atoi(text)
		if err != nil || value < 0 {
			return GuardrailSettingsDomain{}, fmt.Errorf("invalid %s %q (use a whole number, 0 for no limit)", limit.name, text)
		}
		*limit.target = value
	}
	return settings, nil
}

// MaxSpawnDepth is the deepest Spawn Depth an agent may have.
func (g GuardrailSettingsDomain) MaxSpawnDepth() int { return g.maxSpawnDepth }

// ProjectConcurrency is the most live agents a project may have.
func (g GuardrailSettingsDomain) ProjectConcurrency() int { return g.projectConcurrency }

// MessageRatePerMinute is the most messages a project's agents may send in a minute.
func (g GuardrailSettingsDomain) MessageRatePerMinute() int { return g.messageRatePerMinute }

// FolderTrustSettingsDomain says whether the Daemon marks each agent's starting folder trusted, for every Agent
// Program that asks about folder trust, before it starts there.
type FolderTrustSettingsDomain struct {
	enabled bool
}

// NewFolderTrustSettingsDomain resolves the switch: chosen at start-up, else from the environment, else on. Anything
// but on or off is refused.
func NewFolderTrustSettingsDomain(chosen, environment string) (FolderTrustSettingsDomain, error) {
	switch text := cmp.Or(chosen, environment, "on"); strings.ToLower(text) {
	case "on":
		return FolderTrustSettingsDomain{enabled: true}, nil
	case "off":
		return FolderTrustSettingsDomain{enabled: false}, nil
	default:
		return FolderTrustSettingsDomain{}, fmt.Errorf("invalid folder trust switch %q (use on or off)", text)
	}
}

// Enabled says whether folders are trusted.
func (f FolderTrustSettingsDomain) Enabled() bool { return f.enabled }

const (
	defaultQuietTime = 2 * time.Minute
	// quietCheckInterval is how often the Daemon looks for Sub-agents that have been quiet for the Quiet Time.
	quietCheckInterval = time.Second
)

// QuietTimeSettingsDomain is how long a Sub-agent may be quiet before its Parent Agent is told; 0 turns Quiet Notices off.
type QuietTimeSettingsDomain struct {
	quietTime time.Duration
}

// NewQuietTimeSettingsDomain resolves the Quiet Time: chosen at start-up, else from the environment, else two minutes.
// Anything but a duration of zero or more is refused.
func NewQuietTimeSettingsDomain(chosen, environment string) (QuietTimeSettingsDomain, error) {
	text := cmp.Or(chosen, environment)
	if text == "" {
		return QuietTimeSettingsDomain{quietTime: defaultQuietTime}, nil
	}
	quietTime, err := time.ParseDuration(text)
	if err != nil || quietTime < 0 {
		return QuietTimeSettingsDomain{}, fmt.Errorf("invalid quiet time %q (use a duration such as 2m, or 0 to turn quiet notices off)", text)
	}
	return QuietTimeSettingsDomain{quietTime: quietTime}, nil
}

// QuietTime is how long a Sub-agent may be quiet; 0 means no Quiet Notice is sent.
func (q QuietTimeSettingsDomain) QuietTime() time.Duration { return q.quietTime }

// WithoutBackgroundJobs is the setting when no background jobs run: nobody looks for quiet Sub-agents then, so no Quiet
// Notice is sent at all, not even about one that ended.
func (q QuietTimeSettingsDomain) WithoutBackgroundJobs() QuietTimeSettingsDomain {
	q.quietTime = 0
	return q
}

// CheckInterval is the time between two looks for quiet Sub-agents; 0 when Quiet Notices are off.
func (q QuietTimeSettingsDomain) CheckInterval() time.Duration {
	if q.quietTime == 0 {
		return 0
	}
	return quietCheckInterval
}

const (
	defaultWakeWait = 30 * time.Second
	// wakeCheckInterval is the longest time between two looks at the agents being woken.
	wakeCheckInterval = time.Second
)

// AgentWakeSettingsDomain is whether idle agents are woken when something arrives for them, and how long a woken agent
// may take to begin.
type AgentWakeSettingsDomain struct {
	enabled  bool
	wakeWait time.Duration
}

// NewAgentWakeSettingsDomain resolves Agent Wake: each value chosen at start-up, else from the environment, else on and
// 30 seconds. Anything but on or off, and a wait that is not positive, is refused.
func NewAgentWakeSettingsDomain(chosen, environment, chosenWait, environmentWait string) (AgentWakeSettingsDomain, error) {
	settings := AgentWakeSettingsDomain{enabled: true, wakeWait: defaultWakeWait}
	switch value := cmp.Or(chosen, environment); value {
	case "", "on":
	case "off":
		settings.enabled = false
	default:
		return AgentWakeSettingsDomain{}, fmt.Errorf("invalid agent wake %q (use on or off)", value)
	}
	if text := cmp.Or(chosenWait, environmentWait); text != "" {
		wakeWait, err := time.ParseDuration(text)
		if err != nil || wakeWait <= 0 {
			return AgentWakeSettingsDomain{}, fmt.Errorf("invalid wake wait %q (use a duration such as 30s)", text)
		}
		settings.wakeWait = wakeWait
	}
	return settings, nil
}

// Enabled reports whether idle agents are woken.
func (a AgentWakeSettingsDomain) Enabled() bool { return a.enabled }

// WakeWait is how long a woken agent may take to begin its turn.
func (a AgentWakeSettingsDomain) WakeWait() time.Duration { return a.wakeWait }

// CheckInterval is the time between two looks at the agents being woken; 0 when nobody is woken.
func (a AgentWakeSettingsDomain) CheckInterval() time.Duration {
	if !a.enabled {
		return 0
	}
	return min(a.wakeWait, wakeCheckInterval)
}

// ErrDaemonUnreachable means no Daemon listens on the home's socket.
var ErrDaemonUnreachable = errors.New("no daemon answers")

// ErrDaemonConnectionLost means a Daemon was there, but the connection broke off before it had answered.
var ErrDaemonConnectionLost = errors.New("connection to the cajex daemon was lost; it may still be running")

// ErrDaemonStartTimedOut means a started Daemon did not answer within the start limit; it was ended.
var ErrDaemonStartTimedOut = errors.New("the daemon did not answer in time")

// ErrDaemonStopTimedOut means a Daemon asked to stop did not end within the stop limit.
var ErrDaemonStopTimedOut = errors.New("the daemon did not end in time")

// DaemonExitedEarlyError means a started Daemon ended before it answered: its exit code and what it logged.
type DaemonExitedEarlyError struct {
	ExitCode int
	Output   string
}

func (e *DaemonExitedEarlyError) Error() string {
	return fmt.Sprintf("the daemon did not start (exit %d)", e.ExitCode)
}

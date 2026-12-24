package main

import (
	"cmp"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/CodeMachine0121/cajex/internal/agentprogram"
	"github.com/CodeMachine0121/cajex/internal/daemon"
	"github.com/CodeMachine0121/cajex/internal/job"
	"github.com/CodeMachine0121/cajex/internal/remote"
)

// daemonSettings are the Daemon's start-up settings, every one validated.
type daemonSettings struct {
	chosenHome         string
	chosenDatabase     string
	chosenWorktreeHome string
	guardrails         daemon.GuardrailSettingsDomain
	programs           agentprogram.AgentProgramSettingsDomain
	folderTrust        daemon.FolderTrustSettingsDomain
	quietTime          daemon.QuietTimeSettingsDomain
	agentWake          daemon.AgentWakeSettingsDomain
	jobs               job.BackgroundJobSettingsDomain
	remote             remote.RemoteSettingsDomain
}

// FeaturesAt is what the features of a Daemon at the place are given.
func (s daemonSettings) FeaturesAt(place daemonPlace, stopRequester daemon.IStopRequester) featureSettings {
	return featureSettings{
		Version: version, Jobs: s.jobs, Home: place.home, ProgramPath: place.programPath, Guardrails: s.guardrails, ShellProgram: place.shellProgram,
		Programs: s.programs, FolderTrust: s.folderTrust, QuietTime: s.quietTime, AgentWake: s.agentWake,
		ClaudeConfigDirectory: os.Getenv("CLAUDE_CONFIG_DIR"), UserHome: place.userHome, WorktreeHome: place.worktreeHome, StopRequester: stopRequester,
	}
}

// parseDaemonSettings reads the Daemon's flags, each falling back to its environment variable, and validates them. A
// bad setting is reported on stderr and gives false: a usage error, before anything starts.
func parseDaemonSettings(name string, args []string, stderr io.Writer) (daemonSettings, bool) {
	flags := flag.NewFlagSet(name, flag.ContinueOnError)
	flags.SetOutput(stderr)
	chosen := newDaemonFlags(flags)
	if err := flags.Parse(args); err != nil {
		return daemonSettings{}, false
	}
	settings, err := chosen.Settings()
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "cajex daemon: %v\n", err)
		return daemonSettings{}, false
	}
	return settings, true
}

// daemonFlags are the Daemon's flags as they were given; empty when they were not.
type daemonFlags struct {
	home                    string
	database                string
	backgroundJobs          string
	worktreeInterval        string
	defaultProgram          string
	highestLevel            string
	folderTrust             string
	quietTime               string
	agentWake               string
	wakeWait                string
	maxSpawnDepth           string
	projectConcurrency      string
	messageRate             string
	worktreeHome            string
	tailscale               string
	tailscaleHostname       string
	tailscaleStateDirectory string
	tailscaleAuthKey        string
	tailscaleAddress        string
	tailscaleTLS            string
	programPaths            repeatedFlag
	programArguments        repeatedFlag
	programModels           repeatedFlag
}

// newDaemonFlags declares the flags; they hold their values once the set is parsed.
func newDaemonFlags(flags *flag.FlagSet) *daemonFlags {
	chosen := &daemonFlags{}
	flags.StringVar(&chosen.home, "home", "", homeFlagUsage)
	flags.StringVar(&chosen.database, "database", "", "record store location (default $CAJEX_DATABASE, else <home>/cajex.db)")
	flags.StringVar(&chosen.backgroundJobs, "background-jobs", "", "background jobs switch: on or off (default $CAJEX_BACKGROUND_JOBS, else on)")
	flags.StringVar(&chosen.worktreeInterval, "worktree-cleanup-interval", "", "time between worktree clean-ups, 0 turns it off (default $CAJEX_WORKTREE_CLEANUP_INTERVAL, else 10m)")
	flags.StringVar(&chosen.defaultProgram, "default-program", "", "Agent Program run when none is named: claude-code, codex, opencode, junie or antigravity (default $CAJEX_DEFAULT_PROGRAM, else claude-code)")
	flags.Var(&chosen.programPaths, "program-path", "<program>=<absolute place> of an Agent Program, repeatable (default $CAJEX_PROGRAM_PATH_<PROGRAM>, else its usual names on PATH)")
	flags.Var(&chosen.programArguments, "program-arguments", "<program>=<extra options>, split like a shell splits words, repeatable (default $CAJEX_PROGRAM_ARGUMENTS_<PROGRAM>, else none)")
	flags.Var(&chosen.programModels, "program-models", "<program>=<comma-separated Allowed Models> a spawner is limited to, repeatable (default $CAJEX_PROGRAM_MODELS_<PROGRAM>, else any model)")
	flags.StringVar(&chosen.highestLevel, "highest-permission-level", "", "highest Permission Level a spawner may give a Sub-agent: ask_every_time, approve_edits, auto or approve_everything (default $CAJEX_HIGHEST_PERMISSION_LEVEL, else auto)")
	flags.StringVar(&chosen.folderTrust, "folder-trust", "", "mark each agent's starting folder trusted first, for every Agent Program that asks: on or off (default $CAJEX_FOLDER_TRUST, else on)")
	flags.StringVar(&chosen.quietTime, "quiet-time", "", "how long a Sub-agent's screen may stand still before its Parent Agent is told, 0 turns quiet notices off (default $CAJEX_QUIET_TIME, else 2m)")
	flags.StringVar(&chosen.agentWake, "agent-wake", "", "wake idle agents when something arrives for them: on or off (default $CAJEX_AGENT_WAKE, else on)")
	flags.StringVar(&chosen.wakeWait, "wake-wait", "", "how long a woken agent may take to begin before it is tried again (default $CAJEX_WAKE_WAIT, else 30s)")
	flags.StringVar(&chosen.maxSpawnDepth, "max-spawn-depth", "", "deepest Spawn Depth an agent may have, 0 for no limit (default $CAJEX_MAX_SPAWN_DEPTH, else 2)")
	flags.StringVar(&chosen.projectConcurrency, "project-concurrency", "", "most live agents per project, 0 for no limit (default $CAJEX_PROJECT_CONCURRENCY, else 24)")
	flags.StringVar(&chosen.messageRate, "message-rate", "", "most agent messages per project per minute, 0 for no limit (default $CAJEX_MESSAGE_RATE, else 20)")
	flags.StringVar(&chosen.worktreeHome, "worktree-home", "", "folder new worktrees are kept in, sorted by project, repository and branch (default $CAJEX_WORKTREE_HOME, else <home>/worktrees)")
	flags.StringVar(&chosen.tailscale, "tailscale", "", "embedded Tailscale remote listener switch: on or off (default $CAJEX_TAILSCALE, else off)")
	flags.StringVar(&chosen.tailscaleHostname, "tailscale-hostname", "", "Tailscale node hostname (default $CAJEX_TAILSCALE_HOSTNAME, else cajex)")
	flags.StringVar(&chosen.tailscaleStateDirectory, "tailscale-state-directory", "", "persistent Tailscale node state directory (default $CAJEX_TAILSCALE_STATE_DIRECTORY, else <home>/tailscale)")
	flags.StringVar(&chosen.tailscaleAuthKey, "tailscale-auth-key", "", "optional Tailscale auth key for non-interactive node registration (default $CAJEX_TAILSCALE_AUTH_KEY)")
	flags.StringVar(&chosen.tailscaleAddress, "tailscale-address", "", "Tailscale listener address (default $CAJEX_TAILSCALE_ADDRESS, else :41643 or :443 with TLS)")
	flags.StringVar(&chosen.tailscaleTLS, "tailscale-tls", "", "serve HTTPS with Tailscale automatic certificates: on or off (default $CAJEX_TAILSCALE_TLS, else off)")
	renamedFlags{
		"program-args":         "program-arguments",
		"worktree-gc-interval": "worktree-cleanup-interval",
		"tailscale-addr":       "tailscale-address",
		"tailscale-state-dir":  "tailscale-state-directory",
	}.DeclareOn(flags)
	return chosen
}

// Settings validates the flags, each falling back to its environment variable. Of several bad settings the first in this
// order is told.
func (f *daemonFlags) Settings() (daemonSettings, error) {
	guardrails, err := daemon.NewGuardrailSettingsDomain(daemon.GuardrailSettingsSourcesDto{
		ChosenMaxSpawnDepth: f.maxSpawnDepth, EnvironmentMaxSpawnDepth: os.Getenv("CAJEX_MAX_SPAWN_DEPTH"),
		ChosenProjectConcurrency: f.projectConcurrency, EnvironmentProjectConcurrency: os.Getenv("CAJEX_PROJECT_CONCURRENCY"),
		ChosenMessageRate: f.messageRate, EnvironmentMessageRate: os.Getenv("CAJEX_MESSAGE_RATE"),
	})
	if err != nil {
		return daemonSettings{}, err
	}
	environment := map[string]string{}
	for _, entry := range os.Environ() {
		if name, value, found := strings.Cut(entry, "="); found && strings.HasPrefix(name, "CAJEX_") {
			environment[name] = value
		}
	}
	programs, err := agentprogram.NewAgentProgramSettingsDomain(agentprogram.AgentProgramSettingsSourcesDto{
		ChosenDefaultProgram: f.defaultProgram, ChosenHighestLevel: f.highestLevel,
		ChosenPaths: f.programPaths, ChosenArguments: f.programArguments, ChosenModels: f.programModels, Environment: environment,
	})
	if err != nil {
		return daemonSettings{}, err
	}
	folderTrust, err := daemon.NewFolderTrustSettingsDomain(f.folderTrust, os.Getenv("CAJEX_FOLDER_TRUST"))
	if err != nil {
		return daemonSettings{}, err
	}
	quietTime, err := daemon.NewQuietTimeSettingsDomain(f.quietTime, os.Getenv("CAJEX_QUIET_TIME"))
	if err != nil {
		return daemonSettings{}, err
	}
	agentWake, err := daemon.NewAgentWakeSettingsDomain(f.agentWake, os.Getenv("CAJEX_AGENT_WAKE"), f.wakeWait, os.Getenv("CAJEX_WAKE_WAIT"))
	if err != nil {
		return daemonSettings{}, err
	}
	jobSettings, err := job.NewBackgroundJobSettingsDomain(f.backgroundJobs, os.Getenv("CAJEX_BACKGROUND_JOBS"),
		f.worktreeInterval, cmp.Or(os.Getenv("CAJEX_WORKTREE_CLEANUP_INTERVAL"), os.Getenv("CAJEX_WORKTREE_GC_INTERVAL")))
	if err != nil {
		return daemonSettings{}, err
	}
	remoteSettings, err := remote.NewRemoteSettingsDomain(remote.RemoteSettingsSourcesDto{
		ChosenEnabled:             f.tailscale,
		EnvironmentEnabled:        os.Getenv("CAJEX_TAILSCALE"),
		ChosenHostname:            f.tailscaleHostname,
		EnvironmentHostname:       os.Getenv("CAJEX_TAILSCALE_HOSTNAME"),
		ChosenStateDirectory:      f.tailscaleStateDirectory,
		EnvironmentStateDirectory: cmp.Or(os.Getenv("CAJEX_TAILSCALE_STATE_DIRECTORY"), os.Getenv("CAJEX_TAILSCALE_STATE_DIR")),
		ChosenAuthKey:             f.tailscaleAuthKey,
		EnvironmentAuthKey:        os.Getenv("CAJEX_TAILSCALE_AUTH_KEY"),
		ChosenListenAddress:       f.tailscaleAddress,
		EnvironmentListenAddress:  cmp.Or(os.Getenv("CAJEX_TAILSCALE_ADDRESS"), os.Getenv("CAJEX_TAILSCALE_ADDR")),
		ChosenTLS:                 f.tailscaleTLS,
		EnvironmentTLS:            os.Getenv("CAJEX_TAILSCALE_TLS"),
	})
	if err != nil {
		return daemonSettings{}, err
	}
	return daemonSettings{
		chosenHome: f.home, chosenDatabase: f.database, chosenWorktreeHome: f.worktreeHome,
		guardrails: guardrails, programs: programs, folderTrust: folderTrust, quietTime: quietTime, agentWake: agentWake, jobs: jobSettings, remote: remoteSettings,
	}, nil
}

// repeatedFlag collects every value of a flag given more than once.
type repeatedFlag []string

// String is the values given so far.
func (r *repeatedFlag) String() string { return strings.Join(*r, " ") }

// Set adds one value.
func (r *repeatedFlag) Set(value string) error {
	*r = append(*r, value)
	return nil
}

package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"gorm.io/gorm"

	"github.com/CodeMachine0121/cajex/gen/cajex/agent/v1/agentv1connect"
	"github.com/CodeMachine0121/cajex/gen/cajex/change/v1/changev1connect"
	"github.com/CodeMachine0121/cajex/gen/cajex/daemon/v1/daemonv1connect"
	"github.com/CodeMachine0121/cajex/gen/cajex/health/v1/healthv1connect"
	"github.com/CodeMachine0121/cajex/gen/cajex/orchestrator/v1/orchestratorv1connect"
	"github.com/CodeMachine0121/cajex/gen/cajex/project/v1/projectv1connect"
	"github.com/CodeMachine0121/cajex/gen/cajex/remote/v1/remotev1connect"
	"github.com/CodeMachine0121/cajex/gen/cajex/worktree/v1/worktreev1connect"
	"github.com/CodeMachine0121/cajex/internal/agent"
	"github.com/CodeMachine0121/cajex/internal/agentprogram"
	"github.com/CodeMachine0121/cajex/internal/authorization"
	"github.com/CodeMachine0121/cajex/internal/change"
	"github.com/CodeMachine0121/cajex/internal/daemon"
	"github.com/CodeMachine0121/cajex/internal/health"
	"github.com/CodeMachine0121/cajex/internal/infrastructure/agentprogram/antigravity"
	"github.com/CodeMachine0121/cajex/internal/infrastructure/agentprogram/claudecode"
	"github.com/CodeMachine0121/cajex/internal/infrastructure/agentprogram/codex"
	"github.com/CodeMachine0121/cajex/internal/infrastructure/agentprogram/junie"
	"github.com/CodeMachine0121/cajex/internal/infrastructure/agentprogram/opencode"
	"github.com/CodeMachine0121/cajex/internal/infrastructure/agentprogram/reportcommand"
	antigravitywake "github.com/CodeMachine0121/cajex/internal/infrastructure/agentwake/antigravity"
	codexwake "github.com/CodeMachine0121/cajex/internal/infrastructure/agentwake/codex"
	"github.com/CodeMachine0121/cajex/internal/infrastructure/agentwake/waitingline"
	"github.com/CodeMachine0121/cajex/internal/infrastructure/filesystem"
	"github.com/CodeMachine0121/cajex/internal/infrastructure/git"
	"github.com/CodeMachine0121/cajex/internal/infrastructure/process"
	"github.com/CodeMachine0121/cajex/internal/infrastructure/pty"
	"github.com/CodeMachine0121/cajex/internal/infrastructure/sqlite"
	"github.com/CodeMachine0121/cajex/internal/infrastructure/tailscale"
	"github.com/CodeMachine0121/cajex/internal/infrastructure/terminal"
	"github.com/CodeMachine0121/cajex/internal/infrastructure/uds"
	"github.com/CodeMachine0121/cajex/internal/job"
	"github.com/CodeMachine0121/cajex/internal/orchestrator"
	"github.com/CodeMachine0121/cajex/internal/project"
	"github.com/CodeMachine0121/cajex/internal/remote"
	"github.com/CodeMachine0121/cajex/internal/shell"
	"github.com/CodeMachine0121/cajex/internal/worktree"
)

// The agents and the Terminals stop side by side, then the snapshots go. Each budget ends with a forced end; what
// follows it is bounded too (an agent's last output: up to 2 s; a forced Terminal: up to 3 s), so a Daemon whose
// programs end when forced stops within about 5 s, and every stop ends.
const (
	// agentsStopBudget is when an agent that ignores the polite request is forced to end during the Daemon's stop
	// (sooner than a single Stop's grace, so the Daemon's stop stays short).
	agentsStopBudget = 3 * time.Second
	// terminalsStopBudget gives the Terminals their whole hang-up grace, then a second to end by force.
	terminalsStopBudget = shell.CloseGracePeriod + time.Second
	// snapshotsStopBudget bounds removing the change snapshots once nothing looks at a Worktree any more.
	snapshotsStopBudget = 3 * time.Second
)

// stopHook is one feature's part of stopping the Daemon, with a budget of its own: one hook running long never takes
// another's time, so the Terminals always get their hang-up grace however long the agents take.
type stopHook struct {
	stop   func(context.Context)
	budget time.Duration
}

// stopStages stop the Daemon's features stage after stage; the hooks of one stage run side by side.
type stopStages [][]stopHook

// run runs every hook with a context of its own budget and returns once the last stage is done.
func (s stopStages) run() {
	for _, stage := range s {
		var stopping sync.WaitGroup
		for _, hook := range stage {
			stopping.Go(func() {
				hookContext, cancelHook := context.WithTimeout(context.Background(), hook.budget)
				defer cancelHook()
				hook.stop(hookContext)
			})
		}
		stopping.Wait()
	}
}

// featureSettings is everything the composition root hands to the features; a future feature adds a field here
// instead of another parameter.
type featureSettings struct {
	Version string
	Jobs    job.BackgroundJobSettingsDomain
	Home    daemon.HomeDomain
	// Programs are the Developer's Agent Program settings.
	Programs    agentprogram.AgentProgramSettingsDomain
	ProgramPath string
	Guardrails  daemon.GuardrailSettingsDomain
	// ShellProgram is the program every Terminal runs.
	ShellProgram string
	FolderTrust  daemon.FolderTrustSettingsDomain
	QuietTime    daemon.QuietTimeSettingsDomain
	AgentWake    daemon.AgentWakeSettingsDomain
	// ClaudeConfigDirectory ($CLAUDE_CONFIG_DIR) and UserHome locate the Agent Programs' own settings.
	ClaudeConfigDirectory string
	UserHome              string
	// WorktreeHome is the folder new worktrees are kept in, links resolved.
	WorktreeHome string
	// StopRequester begins the Daemon's stop when the Developer asks for it over the socket.
	StopRequester daemon.IStopRequester
	// RemoteEndpointReader reports the embedded Tailscale listener status when remote access is enabled.
	RemoteEndpointReader remote.IRemoteEndpointReader
}

// servedFeatures is what the wired features hand back to the daemon.
type servedFeatures struct {
	// Handler serves every feature behind the local UDS authorization guard.
	Handler http.Handler
	// RemoteHandler serves every feature behind the Tailscale Device Token guard.
	RemoteHandler http.Handler
	// RemoteUseCase manages device pairing, tokens, and remote endpoint status.
	RemoteUseCase *remote.RemoteUseCase
	// ConnContext identifies the caller of each connection for the guard.
	ConnContext func(context.Context, net.Conn) context.Context
	Jobs        []job.IBackgroundJob
	// StopBegins run, one after the other and at once, the moment the daemon begins to stop, before any stage: a
	// feature marks itself stopping there, so what ends during the stop is seen as part of it.
	StopBegins []func()
	// AdoptLegacyWorktrees reports Projects nested before Folder Projects and gives worktree records with no known
	// Project the Project holding them; it runs once before the background jobs start.
	AdoptLegacyWorktrees func(context.Context)
	// StopStages run when the daemon is asked to stop, before serving ends and the store closes: stage after stage,
	// the hooks of one stage side by side.
	StopStages stopStages
}

// agentServices are the services agents may use whole: the Health Check and the agent tools.
var agentServices = []string{healthv1connect.HealthServiceName, orchestratorv1connect.OrchestratorServiceName}

// remotePublicProcedures may be called over the Tailscale remote listener without a Device Token: reachability check,
// one-time code pairing, and refresh-token rotation.
var remotePublicProcedures = []string{
	healthv1connect.HealthServiceCheckProcedure,
	remotev1connect.RemoteServicePairDeviceProcedure,
	remotev1connect.RemoteServiceRefreshDeviceTokenProcedure,
}

// remoteAllowedProcedures is the explicit allow-list of protected RPCs reachable by a paired remote device over Tailscale.
// Every other procedure (ShellService, AgentProgramService, OrchestratorService, MessageService, Project register/unregister,
// Worktree create, and local remote-admin RPCs such as CreatePairingCode / EnableRemote / DisableRemote / ListPairedDevices /
// RevokeAllPairedDevices) fails closed as PermissionDenied. RevokePairedDevice is further restricted to self-revocation in its handler.
var remoteAllowedProcedures = []string{
	remotev1connect.RemoteServiceGetRemoteStatusProcedure,
	remotev1connect.RemoteServiceRevokePairedDeviceProcedure,
	projectv1connect.ProjectServiceListProjectsProcedure,
	projectv1connect.ProjectServiceGetProjectProcedure,
	projectv1connect.ProjectServiceOpenProjectProcedure,
	projectv1connect.ProjectServiceCloseProjectProcedure,
	projectv1connect.ProjectServiceListProjectRepositoriesProcedure,
	agentv1connect.AgentServiceListAgentsProcedure,
	agentv1connect.AgentServiceGetAgentProcedure,
	agentv1connect.AgentServiceStartAgentProcedure,
	agentv1connect.AgentServiceStopAgentProcedure,
	agentv1connect.AgentServiceSendInputProcedure,
	agentv1connect.AgentServiceResizeAgentProcedure,
	agentv1connect.AgentServiceStreamOutputProcedure,
	agentv1connect.AgentServiceFreezeProjectsProcedure,
	agentv1connect.AgentServiceThawProjectsProcedure,
	agentv1connect.AgentServiceListBoardsProcedure,
	agentv1connect.AgentServiceOpenBoardProcedure,
	agentv1connect.AgentServiceCloseBoardProcedure,
	worktreev1connect.WorktreeServiceListWorktreesProcedure,
	worktreev1connect.WorktreeServiceDiffWorktreeProcedure,
	worktreev1connect.WorktreeServiceMergeWorktreeProcedure,
	worktreev1connect.WorktreeServiceRemoveWorktreeProcedure,
	changev1connect.ChangeServiceListChangesProcedure,
	changev1connect.ChangeServiceGetFileChangeProcedure,
	changev1connect.ChangeServiceGetUnchangedLinesProcedure,
	changev1connect.ChangeServiceMarkViewedProcedure,
	changev1connect.ChangeServiceUnmarkViewedProcedure,
	daemonv1connect.DaemonServiceStopDaemonProcedure,
}

// subtreeProcedures are the Subtree Actions: Developer actions an agent may do on its own Agent Subtree. Their handlers
// check the target; every procedure not listed here or in agentServices stays for the Developer only.
var subtreeProcedures = []string{
	agentv1connect.AgentServiceGetAgentProcedure, agentv1connect.AgentServiceListAgentsProcedure,
	agentv1connect.AgentServiceStopAgentProcedure, agentv1connect.AgentServiceSendInputProcedure,
	agentv1connect.AgentServiceResizeAgentProcedure, agentv1connect.AgentServiceStreamOutputProcedure,
	agentv1connect.AgentServiceListBoardsProcedure, agentv1connect.AgentServiceCloseBoardProcedure,
	worktreev1connect.WorktreeServiceMergeWorktreeProcedure, worktreev1connect.WorktreeServiceRemoveWorktreeProcedure,
	worktreev1connect.WorktreeServiceDiffWorktreeProcedure,
	changev1connect.ChangeServiceListChangesProcedure, changev1connect.ChangeServiceGetFileChangeProcedure,
	changev1connect.ChangeServiceGetUnchangedLinesProcedure, changev1connect.ChangeServiceMarkViewedProcedure,
	changev1connect.ChangeServiceUnmarkViewedProcedure,
}

// registerFeatures is the only place features are wired: one statement (or block) per feature, all behind the guard
// that keeps agents to the Health Check, the agent tools and the Subtree Actions on their own Agent Subtree.
func registerFeatures(store *gorm.DB, settings featureSettings) (servedFeatures, error) {
	mux := http.NewServeMux()
	health.Register(mux, health.Deps{Version: settings.Version, ProcessID: os.Getpid()})
	daemon.Register(mux, daemon.Deps{StopRequester: settings.StopRequester, ProcessID: os.Getpid()})

	projectRepository, err := sqlite.NewProjectRepository(store)
	if err != nil {
		return servedFeatures{}, err
	}
	projectUseCase := project.Register(mux, project.Deps{
		ProjectRepository: projectRepository, RepositoryProxy: git.NewRepositoryProxy(), WorktreeHome: settings.WorktreeHome,
	})

	privateFiles := filesystem.NewPrivateFileProxy()
	tokenSecret, err := privateFiles.ReadOrCreateSecret(settings.Home.AgentTokenSecretPath())
	if err != nil {
		return servedFeatures{}, err
	}
	tokenKey, err := orchestrator.NewAgentTokenKeyDomain(tokenSecret)
	if err != nil {
		return servedFeatures{}, err
	}
	programUseCase := agentprogram.NewAgentProgramUseCase(settings.Programs, process.NewExecutableLocatorProxy())
	agentprogram.Register(mux, agentprogram.Deps{UseCase: programUseCase})
	reportCommand := reportcommand.NewReportCommand(settings.Home.Directory())
	programReportUseCase := agentprogram.NewProgramReportUseCase(programUseCase, map[agentprogram.AgentProgramKind]agentprogram.IProgramReportProxy{
		agentprogram.AgentProgramClaudeCode:  claudecode.NewReportProxy(),
		agentprogram.AgentProgramCodex:       codex.NewReportProxy(reportCommand),
		agentprogram.AgentProgramOpenCode:    opencode.NewReportProxy(reportCommand),
		agentprogram.AgentProgramJunie:       junie.NewReportProxy(reportCommand),
		agentprogram.AgentProgramAntigravity: antigravity.NewReportProxy(reportCommand),
	}, reportCommand, time.Now, agentprogram.ReportPatience)
	programProxies := map[agentprogram.AgentProgramKind]orchestrator.IAgentProgramProxy{
		agentprogram.AgentProgramClaudeCode:  claudecode.NewAgentProgramProxy(privateFiles, settings.ClaudeConfigDirectory, settings.UserHome),
		agentprogram.AgentProgramCodex:       codex.NewAgentProgramProxy(privateFiles),
		agentprogram.AgentProgramOpenCode:    opencode.NewAgentProgramProxy(privateFiles),
		agentprogram.AgentProgramJunie:       junie.NewAgentProgramProxy(privateFiles),
		agentprogram.AgentProgramAntigravity: antigravity.NewAgentProgramProxy(privateFiles, settings.UserHome),
	}
	launchPreparer := orchestrator.NewAgentLaunchPreparer(tokenKey, privateFiles, programProxies, orchestrator.LaunchSettingsVo{
		ProgramPath:         settings.ProgramPath,
		HomeDirectory:       settings.Home.Directory(),
		AgentFilesDirectory: settings.Home.AgentFilesDirectory(),
		TrustFolders:        settings.FolderTrust.Enabled(),
		WakeAgents:          settings.AgentWake.Enabled(),
	}, time.Now)

	agentRepository, err := sqlite.NewAgentRepository(store)
	if err != nil {
		return servedFeatures{}, err
	}
	boardRepository, err := sqlite.NewBoardRepository(store)
	if err != nil {
		return servedFeatures{}, err
	}
	agentUseCase, err := agent.Register(mux, agent.Deps{
		AgentRepository: agentRepository, BoardRepository: boardRepository, ProcessProxy: pty.NewProcessProxy(),
		ProjectReader: projectUseCase, LaunchPreparer: launchPreparer, ProgramChooser: programUseCase,
		FolderProxy: filesystem.NewFolderProxy(), ScreenProxy: terminal.NewScreenProxy(), ConcurrencyCap: settings.Guardrails.ProjectConcurrency(),
	})
	if err != nil {
		return servedFeatures{}, err
	}
	projectUseCase.UseActiveAgentCounter(agentUseCase)
	projectUseCase.AddOpenListener(agentUseCase)
	projectUseCase.AddUnregisterListener(agentUseCase)

	worktreeRepository, err := sqlite.NewWorktreeRepository(store)
	if err != nil {
		return servedFeatures{}, err
	}
	// One git proxy serves worktrees and change looks, so they share its snapshots and memos.
	worktreeProxy := git.NewWorktreeProxy(settings.Home.SnapshotsDirectory())
	worktreeUseCase, removalRequestUseCase := worktree.Register(mux, worktree.Deps{
		WorktreeRepository: worktreeRepository, WorktreeProxy: worktreeProxy, AgentPresenceReader: agentUseCase, AgentReader: agentUseCase,
		ProjectLister: projectUseCase, ProjectReader: projectUseCase, WorktreeHome: settings.WorktreeHome,
	})

	viewedMarkRepository, err := sqlite.NewViewedMarkRepository(store)
	if err != nil {
		return servedFeatures{}, err
	}
	change.Register(mux, change.Deps{
		ProjectReader: projectUseCase, WorktreeReader: worktreeUseCase, AgentReader: agentUseCase, WorktreeProxy: worktreeProxy, ViewedMarkRepository: viewedMarkRepository,
	})

	messageRepository, err := sqlite.NewMessageRepository(store)
	if err != nil {
		return servedFeatures{}, err
	}
	agentWorktreeRepository, err := sqlite.NewAgentWorktreeRepository(store)
	if err != nil {
		return servedFeatures{}, err
	}
	waitingLine := waitingline.NewWaitingLineWakeProxy()
	agentWakeUseCase := orchestrator.NewAgentWakeUseCase(agentUseCase, messageRepository, programReportUseCase, map[agentprogram.AgentProgramKind]orchestrator.IAgentWakeProxy{
		agentprogram.AgentProgramClaudeCode:  waitingLine,
		agentprogram.AgentProgramOpenCode:    waitingLine,
		agentprogram.AgentProgramCodex:       codexwake.NewCodexWakeProxy(reportCommand, settings.Home.AgentFilesDirectory()),
		agentprogram.AgentProgramAntigravity: antigravitywake.NewAntigravityWakeProxy(reportCommand, settings.UserHome),
	}, waitingLine, orchestrator.AgentWakeSettingsVo{
		Enabled: settings.AgentWake.Enabled(), WakeWait: settings.AgentWake.WakeWait(), Retries: settings.Jobs.Enabled(),
	}, time.Now)
	agentUseCase.AddActivityListener(agentWakeUseCase)
	agentUseCase.UseWakeOutlookReader(agentWakeUseCase)
	orchestratorUseCase := orchestrator.Register(mux, orchestrator.Deps{
		TokenKey: tokenKey, ProjectReader: projectUseCase, WorktreeProvisioner: worktreeUseCase, WorktreeChangeCounter: worktreeUseCase, AgentRunner: agentUseCase,
		ProgramSessionRecorder: agentUseCase, MessageRepository: messageRepository, AgentWorktreeRepository: agentWorktreeRepository, ProgramChooser: programUseCase,
		Inboxes: agentWakeUseCase, ProgramReporter: programReportUseCase, AgentTreeReader: agentUseCase, MergeTargetReader: worktreeUseCase,
		Limits: orchestrator.GuardrailLimitsVo{
			MaxSpawnDepth: settings.Guardrails.MaxSpawnDepth(), MessageRatePerMinute: settings.Guardrails.MessageRatePerMinute(),
		},
	})

	worktreeUseCase.AddRemovalListener(orchestratorUseCase)
	projectUseCase.AddRegisterListener(worktreeUseCase)
	projectUseCase.AddUnregisterListener(orchestratorUseCase)

	quietTime := settings.QuietTime.WithBackgroundJobs(settings.Jobs.Enabled())
	quietNoticeUseCase := orchestrator.NewQuietNoticeUseCase(agentUseCase, messageRepository, agentWakeUseCase, quietTime.QuietTime(), time.Now)
	agentUseCase.AddEndListener(quietNoticeUseCase)

	shellRepository, err := sqlite.NewShellRepository(store)
	if err != nil {
		return servedFeatures{}, err
	}
	shellTabRepository, err := sqlite.NewShellTabRepository(store)
	if err != nil {
		return servedFeatures{}, err
	}
	shellUseCase := shell.Register(mux, shell.Deps{
		ProcessProxy: pty.NewProcessProxy(), ShellRepository: shellRepository, TabRepository: shellTabRepository, ProjectReader: projectUseCase,
		WorktreeLister: worktreeUseCase, Program: settings.ShellProgram,
	})
	projectUseCase.AddCloseListener(shellUseCase)
	projectUseCase.AddOpenListener(shellUseCase)
	projectUseCase.AddUnregisterListener(shellUseCase)

	pairedDeviceRepository, err := sqlite.NewPairedDeviceRepository(store)
	if err != nil {
		return servedFeatures{}, err
	}
	remoteUseCase := remote.Register(mux, remote.Deps{
		PairedDeviceRepository: pairedDeviceRepository,
		EndpointReader:         settings.RemoteEndpointReader,
		Now:                    time.Now,
	})
	remoteGuard := remote.NewRemoteCallerGuard(
		remoteUseCase,
		remote.NewRemoteAccessPolicyDomain(remotePublicProcedures, remoteAllowedProcedures),
	)

	jobs := []job.IBackgroundJob{
		job.NewWorktreeGarbageCollectionJob(worktreeUseCase, settings.Jobs.WorktreeGarbageCollectionInterval()),
		job.NewQuietNoticeJob(quietNoticeUseCase, quietTime.CheckInterval()),
		job.NewAgentWakeJob(agentWakeUseCase, settings.AgentWake.CheckInterval()),
	}
	guard := authorization.NewCallerGuard(process.NewProcessTreeProxy(), agentUseCase, shellUseCase, orchestratorUseCase,
		authorization.NewReachUseCase(agentUseCase, orchestratorUseCase, worktreeUseCase),
		authorization.NewCallerPolicyDomain(agentServices, subtreeProcedures, os.Getpid()))
	// The snapshots go last: agents and terminals have ended, so nothing looks at a Worktree any more.
	closeSnapshots := func(context.Context) {
		if err := worktreeProxy.Close(); err != nil {
			slog.Error("remove change snapshots", "error", err)
		}
	}
	return servedFeatures{
		Handler: guard.Wrap(mux), RemoteHandler: remoteGuard.Wrap(mux), RemoteUseCase: remoteUseCase,
		ConnContext: guard.ConnContext, Jobs: jobs, StopBegins: []func(){shellUseCase.BeginStop, programReportUseCase.Stop, removalRequestUseCase.Stop, agentWakeUseCase.Stop},
		AdoptLegacyWorktrees: func(ctx context.Context) {
			projectUseCase.ReportNestedProjects(ctx)
			worktreeUseCase.AdoptLegacy(ctx)
		},
		StopStages: stopStages{
			{{stop: agentUseCase.StopAll, budget: agentsStopBudget}, {stop: shellUseCase.StopAll, budget: terminalsStopBudget}},
			{{stop: closeSnapshots, budget: snapshotsStopBudget}},
		},
	}, nil
}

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

// parseDaemonSettings reads the Daemon's flags, each falling back to its environment variable, and validates them. A
// bad setting is reported on stderr and gives false: a usage error, before anything starts.
func parseDaemonSettings(name string, args []string, stderr io.Writer) (daemonSettings, bool) {
	flags := flag.NewFlagSet(name, flag.ContinueOnError)
	flags.SetOutput(stderr)
	chosenHome := flags.String("home", "", "Cajex home folder (default $CAJEX_HOME, else ~/.cajex)")
	chosenDatabase := flags.String("database", "", "record store location (default $CAJEX_DATABASE, else <home>/cajex.db)")
	chosenBackgroundJobs := flags.String("background-jobs", "", "background jobs switch: on or off (default $CAJEX_BACKGROUND_JOBS, else on)")
	chosenWorktreeInterval := flags.String("worktree-gc-interval", "", "time between worktree clean-ups, 0 turns it off (default $CAJEX_WORKTREE_GC_INTERVAL, else 10m)")
	chosenDefaultProgram := flags.String("default-program", "", "Agent Program run when none is named: claude-code, codex, opencode, junie or antigravity (default $CAJEX_DEFAULT_PROGRAM, else claude-code)")
	chosenPaths, chosenArguments, chosenModels := repeatedFlag{}, repeatedFlag{}, repeatedFlag{}
	flags.Var(&chosenPaths, "program-path", "<program>=<absolute place> of an Agent Program, repeatable (default $CAJEX_PROGRAM_PATH_<PROGRAM>, else its usual names on PATH)")
	flags.Var(&chosenArguments, "program-args", "<program>=<extra options>, split like a shell splits words, repeatable (default $CAJEX_PROGRAM_ARGS_<PROGRAM>, else none)")
	flags.Var(&chosenModels, "program-models", "<program>=<comma-separated Allowed Models> a spawner is limited to, repeatable (default $CAJEX_PROGRAM_MODELS_<PROGRAM>, else any model)")
	chosenHighestLevel := flags.String("highest-permission-level", "", "highest Permission Level a spawner may give a Sub-agent: ask_every_time, approve_edits, auto or approve_everything (default $CAJEX_HIGHEST_PERMISSION_LEVEL, else auto)")
	chosenFolderTrust := flags.String("folder-trust", "", "mark each agent's starting folder trusted first, for every Agent Program that asks: on or off (default $CAJEX_FOLDER_TRUST, else on)")
	chosenQuietTime := flags.String("quiet-time", "", "how long a Sub-agent's screen may stand still before its Parent Agent is told, 0 turns quiet notices off (default $CAJEX_QUIET_TIME, else 2m)")
	chosenAgentWake := flags.String("agent-wake", "", "wake idle agents when something arrives for them: on or off (default $CAJEX_AGENT_WAKE, else on)")
	chosenWakeWait := flags.String("wake-wait", "", "how long a woken agent may take to begin before it is tried again (default $CAJEX_WAKE_WAIT, else 30s)")
	chosenMaxSpawnDepth := flags.String("max-spawn-depth", "", "deepest Spawn Depth an agent may have, 0 for no limit (default $CAJEX_MAX_SPAWN_DEPTH, else 2)")
	chosenProjectConcurrency := flags.String("project-concurrency", "", "most live agents per project, 0 for no limit (default $CAJEX_PROJECT_CONCURRENCY, else 24)")
	chosenMessageRate := flags.String("message-rate", "", "most agent messages per project per minute, 0 for no limit (default $CAJEX_MESSAGE_RATE, else 20)")
	chosenWorktreeHome := flags.String("worktree-home", "", "folder new worktrees are kept in, sorted by project, repository and branch (default $CAJEX_WORKTREE_HOME, else <home>/worktrees)")
	chosenTailscale := flags.String("tailscale", "", "embedded Tailscale remote listener switch: on or off (default $CAJEX_TAILSCALE, else off)")
	chosenTailscaleHostname := flags.String("tailscale-hostname", "", "Tailscale node hostname (default $CAJEX_TAILSCALE_HOSTNAME, else cajex)")
	chosenTailscaleStateDir := flags.String("tailscale-state-dir", "", "persistent Tailscale node state directory (default $CAJEX_TAILSCALE_STATE_DIR, else <home>/tailscale)")
	chosenTailscaleAuthKey := flags.String("tailscale-auth-key", "", "optional Tailscale auth key for non-interactive node registration (default $CAJEX_TAILSCALE_AUTH_KEY)")
	chosenTailscaleAddr := flags.String("tailscale-addr", "", "Tailscale listener address (default $CAJEX_TAILSCALE_ADDR, else :41643 or :443 with TLS)")
	chosenTailscaleTLS := flags.String("tailscale-tls", "", "serve HTTPS with Tailscale automatic certificates: on or off (default $CAJEX_TAILSCALE_TLS, else off)")
	if err := flags.Parse(args); err != nil {
		return daemonSettings{}, false
	}
	refuse := func(err error) (daemonSettings, bool) {
		_, _ = fmt.Fprintf(stderr, "cajex daemon: %v\n", err)
		return daemonSettings{}, false
	}
	guardrails, err := daemon.NewGuardrailSettingsDomain(daemon.GuardrailSettingsSourcesDto{
		ChosenMaxSpawnDepth: *chosenMaxSpawnDepth, EnvironmentMaxSpawnDepth: os.Getenv("CAJEX_MAX_SPAWN_DEPTH"),
		ChosenProjectConcurrency: *chosenProjectConcurrency, EnvironmentProjectConcurrency: os.Getenv("CAJEX_PROJECT_CONCURRENCY"),
		ChosenMessageRate: *chosenMessageRate, EnvironmentMessageRate: os.Getenv("CAJEX_MESSAGE_RATE"),
	})
	if err != nil {
		return refuse(err)
	}
	environment := map[string]string{}
	for _, entry := range os.Environ() {
		if name, value, found := strings.Cut(entry, "="); found && strings.HasPrefix(name, "CAJEX_") {
			environment[name] = value
		}
	}
	programs, err := agentprogram.NewAgentProgramSettingsDomain(agentprogram.AgentProgramSettingsSourcesDto{
		ChosenDefaultProgram: *chosenDefaultProgram, ChosenHighestLevel: *chosenHighestLevel,
		ChosenPaths: chosenPaths, ChosenArguments: chosenArguments, ChosenModels: chosenModels, Environment: environment,
	})
	if err != nil {
		return refuse(err)
	}
	folderTrust, err := daemon.NewFolderTrustSettingsDomain(*chosenFolderTrust, os.Getenv("CAJEX_FOLDER_TRUST"))
	if err != nil {
		return refuse(err)
	}
	quietTime, err := daemon.NewQuietTimeSettingsDomain(*chosenQuietTime, os.Getenv("CAJEX_QUIET_TIME"))
	if err != nil {
		return refuse(err)
	}
	agentWake, err := daemon.NewAgentWakeSettingsDomain(*chosenAgentWake, os.Getenv("CAJEX_AGENT_WAKE"), *chosenWakeWait, os.Getenv("CAJEX_WAKE_WAIT"))
	if err != nil {
		return refuse(err)
	}
	jobSettings, err := job.NewBackgroundJobSettingsDomain(*chosenBackgroundJobs, os.Getenv("CAJEX_BACKGROUND_JOBS"),
		*chosenWorktreeInterval, os.Getenv("CAJEX_WORKTREE_GC_INTERVAL"))
	if err != nil {
		return refuse(err)
	}
	remoteSettings, err := remote.NewRemoteSettingsDomain(remote.RemoteSettingsSourcesDto{
		ChosenEnabled:    *chosenTailscale,
		EnvEnabled:       os.Getenv("CAJEX_TAILSCALE"),
		ChosenHostname:   *chosenTailscaleHostname,
		EnvHostname:      os.Getenv("CAJEX_TAILSCALE_HOSTNAME"),
		ChosenStateDir:   *chosenTailscaleStateDir,
		EnvStateDir:      os.Getenv("CAJEX_TAILSCALE_STATE_DIR"),
		ChosenAuthKey:    *chosenTailscaleAuthKey,
		EnvAuthKey:       os.Getenv("CAJEX_TAILSCALE_AUTH_KEY"),
		ChosenListenAddr: *chosenTailscaleAddr,
		EnvListenAddr:    os.Getenv("CAJEX_TAILSCALE_ADDR"),
		ChosenTLS:        *chosenTailscaleTLS,
		EnvTLS:           os.Getenv("CAJEX_TAILSCALE_TLS"),
	})
	if err != nil {
		return refuse(err)
	}
	return daemonSettings{
		chosenHome: *chosenHome, chosenDatabase: *chosenDatabase, chosenWorktreeHome: *chosenWorktreeHome,
		guardrails: guardrails, programs: programs, folderTrust: folderTrust, quietTime: quietTime, agentWake: agentWake, jobs: jobSettings, remote: remoteSettings,
	}, true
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

// stopRequest begins the Daemon's stop when the Daemon is asked to stop over its socket.
type stopRequest context.CancelFunc

// RequestStop begins the stop.
func (s stopRequest) RequestStop() { s() }

// serveDaemon is the Daemon itself (the hidden `cajex daemon serve`, which `cajex daemon start` runs detached): it owns
// the home folder, serves the features on the private socket until stopped, and returns the exit code.
func serveDaemon(args []string, stderr io.Writer) int {
	settings, ok := parseDaemonSettings("cajex daemon serve", args, stderr)
	if !ok {
		return 2
	}
	logger := slog.New(slog.NewTextHandler(stderr, nil))
	shellProgram := os.Getenv("SHELL")
	if shellProgram == "" {
		shellProgram = "/bin/sh"
	}
	// The daemon leads its own process group, so every program it runs (version control and whatever that runs, even
	// in the background) keeps the daemon's process id as its group and is never taken for the Developer. A session
	// leader (a Daemon `cajex daemon start` started) already leads its group and may not change it.
	_ = syscall.Setpgid(0, 0)
	if syscall.Getpgrp() != os.Getpid() {
		_, _ = fmt.Fprintln(stderr, "cajex daemon: cannot lead its own process group")
		return 1
	}
	programPath, err := runningProgramPath()
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "cajex daemon: %v\n", err)
		return 1
	}
	home, userHome, err := prepareHome(settings.chosenHome)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "cajex daemon: %v\n", err)
		return 1
	}
	worktreeHome, err := prepareWorktreeHome(home, settings.chosenWorktreeHome, os.Getenv("CAJEX_WORKTREE_HOME"))
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "cajex daemon: %v\n", err)
		return 1
	}

	// The daemon stops on interrupt or terminate, and when it is asked to stop over its socket.
	stopRequested, requestStop := context.WithCancel(context.Background())
	defer requestStop()
	ctx, stop := signal.NotifyContext(stopRequested, syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	listener, err := uds.Listen(home.SocketPath(), home.LockPath())
	if errors.Is(err, uds.ErrAlreadyRunning) {
		_, _ = fmt.Fprintf(stderr, "cajex daemon: %v (home %s)\n", err, home.Directory())
		return 1
	}
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "cajex daemon: %v\n", err)
		return 1
	}
	defer func() { _ = listener.Close() }()
	// Only the Daemon holding the home lock owns the snapshots: whatever a Daemon that crashed left there goes now.
	if err := os.RemoveAll(home.SnapshotsDirectory()); err != nil {
		_, _ = fmt.Fprintf(stderr, "cajex daemon: cannot clear %s: %v\n", home.SnapshotsDirectory(), err)
		return 1
	}

	store, err := sqlite.Open(home.DatabaseDsn(settings.chosenDatabase, os.Getenv("CAJEX_DATABASE")))
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "cajex daemon: %v\n", err)
		return 1
	}
	defer func() {
		if sqlDB, err := store.DB(); err == nil {
			_ = sqlDB.Close()
		}
	}()

	served, err := registerFeatures(store, featureSettings{
		Version: version, Jobs: settings.jobs, Home: home, ProgramPath: programPath, Guardrails: settings.guardrails, ShellProgram: shellProgram,
		Programs: settings.programs, FolderTrust: settings.folderTrust, QuietTime: settings.quietTime, AgentWake: settings.agentWake, ClaudeConfigDirectory: os.Getenv("CLAUDE_CONFIG_DIR"), UserHome: userHome,
		WorktreeHome: worktreeHome, StopRequester: stopRequest(requestStop),
	})
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "cajex daemon: %v\n", err)
		return 1
	}
	// Worktrees made before they knew their Project are adopted before Clean-up first looks at them.
	served.AdoptLegacyWorktrees(ctx)
	jobContext, stopJobs := context.WithCancel(ctx)
	scheduler := job.NewJobScheduler(served.Jobs, settings.jobs, logger)
	scheduler.Start(jobContext)
	jobsStopped := false
	stopBackgroundJobs := func() {
		if jobsStopped {
			return
		}
		jobsStopped = true
		stopJobs()
		scheduler.Wait()
	}
	// Runs before the store closes (deferred later than it), so no job touches a closed store.
	defer stopBackgroundJobs()

	remoteRuntime := newRemoteRuntimeController(
		home,
		settings.remote,
		tailscale.NewListenerProxy(logger),
		served.RemoteHandler,
		logger,
		func() { served.RemoteUseCase.SetEndpointReader(nil) },
	)
	served.RemoteUseCase.SetRuntimeController(remoteRuntime)
	if settings.remote.Enabled() {
		if _, err := served.RemoteUseCase.EnableRemote(ctx); err != nil {
			_, _ = fmt.Fprintf(stderr, "cajex daemon: %v\n", err)
			return 1
		}
	}

	logger.Info("cajex daemon listening on " + home.SocketPath())
	logger.Info("guardrails", "max_spawn_depth", settings.guardrails.MaxSpawnDepth(), "project_concurrency", settings.guardrails.ProjectConcurrency(),
		"message_rate_per_minute", settings.guardrails.MessageRatePerMinute(), "quiet_time", settings.quietTime.QuietTime(),
		"agent_wake", settings.agentWake.Enabled(), "wake_wait", settings.agentWake.WakeWait())
	logger.Info("agent programs", "default_program", settings.programs.DefaultProgram(),
		"highest_permission_level", settings.programs.HighestLevel(), "folder_trust", settings.folderTrust.Enabled())
	serveContext, cancelServe := context.WithCancel(context.Background())
	defer cancelServe()
	serving := make(chan error, 1)
	go func() { serving <- uds.Serve(serveContext, listener.NetListener(), served.Handler, served.ConnContext) }()

	// Graceful shutdown order: stop background jobs first, stop features, drain local UDS listener, stop any active
	// remote Tailscale HTTP server & tsnet node, and finally close the record store via defer.
	select {
	case <-ctx.Done():
	case err = <-serving:
	}
	stopBackgroundJobs()
	for _, begin := range served.StopBegins {
		begin()
	}
	served.StopStages.run()
	cancelServe()
	if err == nil {
		err = <-serving
	}
	if disableErr := remoteRuntime.Disable(context.Background()); disableErr != nil {
		err = errors.Join(err, disableErr)
	}
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "cajex daemon: %v\n", err)
		return 1
	}
	return 0
}

// runningProgramPath is the running cajex program, links resolved.
func runningProgramPath() (string, error) {
	programPath, err := os.Executable()
	if err == nil {
		programPath, err = filepath.EvalSymlinks(programPath)
	}
	if err != nil {
		return "", fmt.Errorf("cannot find the running program: %w", err)
	}
	return programPath, nil
}

// prepareHome resolves the Cajex Home (chosen, else $CAJEX_HOME, else in the user's home folder), creates it owner-only
// and returns it with the user's home folder.
func prepareHome(chosen string) (daemon.HomeDomain, string, error) {
	userHome, err := userHomeFolder()
	if err != nil && chosen == "" && os.Getenv("CAJEX_HOME") == "" {
		return daemon.HomeDomain{}, "", fmt.Errorf("cannot find the user's home folder: %w", err)
	}
	home := daemon.NewHomeDomain(chosen, os.Getenv("CAJEX_HOME"), userHome)
	if err := os.MkdirAll(home.Directory(), 0o700); err != nil {
		return daemon.HomeDomain{}, "", fmt.Errorf("cannot create home %s: %w", home.Directory(), err)
	}
	if err := os.Chmod(home.Directory(), 0o700); err != nil { // #nosec G302 -- a directory needs the execute bit; 0700 is owner-only
		return daemon.HomeDomain{}, "", fmt.Errorf("cannot restrict home %s: %w", home.Directory(), err)
	}
	return home, userHome, nil
}

// prepareWorktreeHome creates the Worktree Home (owner-only when it is the default one inside the Cajex Home) and
// returns it with links resolved.
func prepareWorktreeHome(home daemon.HomeDomain, chosen, environment string) (string, error) {
	folder, isDefault := home.WorktreeHome(chosen, environment)
	if !filepath.IsAbs(folder) {
		return "", fmt.Errorf("worktree home %s must be an absolute path", folder)
	}
	if err := os.MkdirAll(folder, 0o700); err != nil {
		return "", fmt.Errorf("cannot create worktree home %s: %w", folder, err)
	}
	if isDefault {
		if err := os.Chmod(folder, 0o700); err != nil { // #nosec G302 -- a directory needs the execute bit; 0700 is owner-only
			return "", fmt.Errorf("cannot restrict worktree home %s: %w", folder, err)
		}
	}
	resolved, err := filepath.EvalSymlinks(folder)
	if err != nil {
		return "", fmt.Errorf("cannot resolve worktree home %s: %w", folder, err)
	}
	return resolved, nil
}

// prepareTailscaleStateDirectory resolves and creates the owner-only Tailscale state folder so node identity persists
// across daemon restarts.
func prepareTailscaleStateDirectory(home daemon.HomeDomain, chosen string) (string, error) {
	folder, _ := home.TailscaleStateDirectory(chosen, "")
	if !filepath.IsAbs(folder) {
		return "", fmt.Errorf("tailscale state directory %s must be an absolute path", folder)
	}
	if err := os.MkdirAll(folder, 0o700); err != nil {
		return "", fmt.Errorf("cannot create tailscale state directory %s: %w", folder, err)
	}
	if err := os.Chmod(folder, 0o700); err != nil { // #nosec G302 -- directory needs execute bit; 0700 is owner-only
		return "", fmt.Errorf("cannot restrict tailscale state directory %s: %w", folder, err)
	}
	resolved, err := filepath.EvalSymlinks(folder)
	if err != nil {
		return "", fmt.Errorf("cannot resolve tailscale state directory %s: %w", folder, err)
	}
	return resolved, nil
}

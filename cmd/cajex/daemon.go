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
	"syscall"
	"time"

	"gorm.io/gorm"

	"github.com/CodeMachine0121/cajex/gen/cajex/agent/v1/agentv1connect"
	"github.com/CodeMachine0121/cajex/gen/cajex/change/v1/changev1connect"
	"github.com/CodeMachine0121/cajex/gen/cajex/health/v1/healthv1connect"
	"github.com/CodeMachine0121/cajex/gen/cajex/orchestrator/v1/orchestratorv1connect"
	"github.com/CodeMachine0121/cajex/gen/cajex/worktree/v1/worktreev1connect"
	"github.com/CodeMachine0121/cajex/internal/agent"
	"github.com/CodeMachine0121/cajex/internal/authorization"
	"github.com/CodeMachine0121/cajex/internal/change"
	"github.com/CodeMachine0121/cajex/internal/daemon"
	"github.com/CodeMachine0121/cajex/internal/health"
	"github.com/CodeMachine0121/cajex/internal/infrastructure/filesystem"
	"github.com/CodeMachine0121/cajex/internal/infrastructure/git"
	"github.com/CodeMachine0121/cajex/internal/infrastructure/process"
	"github.com/CodeMachine0121/cajex/internal/infrastructure/pty"
	"github.com/CodeMachine0121/cajex/internal/infrastructure/sqlite"
	"github.com/CodeMachine0121/cajex/internal/infrastructure/uds"
	"github.com/CodeMachine0121/cajex/internal/job"
	"github.com/CodeMachine0121/cajex/internal/orchestrator"
	"github.com/CodeMachine0121/cajex/internal/project"
	"github.com/CodeMachine0121/cajex/internal/shell"
	"github.com/CodeMachine0121/cajex/internal/worktree"
)

// stopFeaturesDeadline bounds how long running agents get to end when the daemon is asked to stop.
const stopFeaturesDeadline = 3 * time.Second

// featureSettings is everything the composition root hands to the features; a future feature adds a field here
// instead of another parameter.
type featureSettings struct {
	Version     string
	Jobs        job.BackgroundJobSettingsDomain
	Home        daemon.HomeDomain
	Spawn       orchestrator.SpawnSettingsDomain
	ProgramPath string
	Guardrails  daemon.GuardrailSettingsDomain
	// ShellProgram is the program every Terminal runs.
	ShellProgram string
}

// servedFeatures is what the wired features hand back to the daemon.
type servedFeatures struct {
	// Handler serves every feature behind the authorization guard.
	Handler http.Handler
	// ConnContext identifies the caller of each connection for the guard.
	ConnContext func(context.Context, net.Conn) context.Context
	Jobs        []job.IBackgroundJob
	// StopHooks run when the daemon is asked to stop, before serving ends and the store closes.
	StopHooks []func(context.Context)
}

// agentServices are the services agents may use whole: the Health Check and the agent tools.
var agentServices = []string{healthv1connect.HealthServiceName, orchestratorv1connect.OrchestratorServiceName}

// subtreeProcedures are the Subtree Actions: Developer actions an agent may do on its own Agent Subtree. Their handlers
// check the target; every procedure not listed here or in agentServices stays for the Developer only.
var subtreeProcedures = []string{
	agentv1connect.AgentServiceGetAgentProcedure, agentv1connect.AgentServiceListAgentsProcedure,
	agentv1connect.AgentServiceStopAgentProcedure, agentv1connect.AgentServiceSendInputProcedure,
	agentv1connect.AgentServiceResizeAgentProcedure, agentv1connect.AgentServiceStreamOutputProcedure,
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
	health.Register(mux, health.Deps{Version: settings.Version})

	projectRepository, err := sqlite.NewProjectRepository(store)
	if err != nil {
		return servedFeatures{}, err
	}
	projectUseCase := project.Register(mux, project.Deps{ProjectRepository: projectRepository, RepositoryProxy: git.NewRepositoryProxy()})

	privateFiles := filesystem.NewPrivateFileProxy()
	tokenSecret, err := privateFiles.ReadOrCreateSecret(settings.Home.AgentTokenSecretPath())
	if err != nil {
		return servedFeatures{}, err
	}
	tokenKey, err := orchestrator.NewAgentTokenKeyDomain(tokenSecret)
	if err != nil {
		return servedFeatures{}, err
	}
	launchPreparer := orchestrator.NewAgentLaunchPreparer(tokenKey, privateFiles, orchestrator.LaunchSettingsVo{
		ProgramPath:         settings.ProgramPath,
		HomeDirectory:       settings.Home.Directory(),
		AgentFilesDirectory: settings.Home.AgentFilesDirectory(),
	}, time.Now)

	agentRepository, err := sqlite.NewAgentRepository(store)
	if err != nil {
		return servedFeatures{}, err
	}
	agentUseCase, err := agent.Register(mux, agent.Deps{
		AgentRepository: agentRepository, ProcessProxy: pty.NewProcessProxy(),
		ProjectReader: projectUseCase, LaunchPreparer: launchPreparer,
		ConcurrencyCap: settings.Guardrails.ProjectConcurrency(),
	})
	if err != nil {
		return servedFeatures{}, err
	}

	worktreeRepository, err := sqlite.NewWorktreeRepository(store)
	if err != nil {
		return servedFeatures{}, err
	}
	// One git proxy serves worktrees and change looks, so they share its snapshots and memos.
	worktreeProxy := git.NewWorktreeProxy(settings.Home.SnapshotsDirectory())
	worktreeUseCase := worktree.Register(mux, worktree.Deps{
		WorktreeRepository: worktreeRepository, WorktreeProxy: worktreeProxy, AgentPresenceReader: agentUseCase,
	})

	viewedMarkRepository, err := sqlite.NewViewedMarkRepository(store)
	if err != nil {
		return servedFeatures{}, err
	}
	change.Register(mux, change.Deps{
		ProjectReader: projectUseCase, WorktreeReader: worktreeUseCase, WorktreeProxy: worktreeProxy, ViewedMarkRepository: viewedMarkRepository,
	})

	messageRepository, err := sqlite.NewMessageRepository(store)
	if err != nil {
		return servedFeatures{}, err
	}
	agentWorktreeRepository, err := sqlite.NewAgentWorktreeRepository(store)
	if err != nil {
		return servedFeatures{}, err
	}
	orchestratorUseCase := orchestrator.Register(mux, orchestrator.Deps{
		TokenKey: tokenKey, ProjectReader: projectUseCase, WorktreeManager: worktreeUseCase, AgentRunner: agentUseCase,
		MessageRepository: messageRepository, AgentWorktreeRepository: agentWorktreeRepository, SpawnSettings: settings.Spawn,
		Limits: orchestrator.GuardrailLimitsVo{
			MaxSpawnDepth: settings.Guardrails.MaxSpawnDepth(), MessageRatePerMinute: settings.Guardrails.MessageRatePerMinute(),
		},
	})

	shellUseCase := shell.Register(mux, shell.Deps{
		ProcessProxy: pty.NewProcessProxy(), ProjectReader: projectUseCase, WorktreeLister: worktreeUseCase,
		Program: settings.ShellProgram,
	})
	projectUseCase.AddCloseListener(shellUseCase)

	jobs := []job.IBackgroundJob{
		job.NewWorktreeGarbageCollectionJob(worktreeUseCase, settings.Jobs.WorktreeGarbageCollectionInterval()),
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
		Handler: guard.Wrap(mux), ConnContext: guard.ConnContext, Jobs: jobs,
		StopHooks: []func(context.Context){agentUseCase.StopAll, shellUseCase.StopAll, closeSnapshots},
	}, nil
}

// runDaemon owns the home folder, serves the features on the private socket until stopped, and returns the exit code.
func runDaemon(args []string, stderr io.Writer) int {
	flags := flag.NewFlagSet("cajex daemon", flag.ContinueOnError)
	flags.SetOutput(stderr)
	chosenHome := flags.String("home", "", "Cajex home folder (default $CAJEX_HOME, else ~/.cajex)")
	chosenDatabase := flags.String("database", "", "record store location (default $CAJEX_DATABASE, else <home>/cajex.db)")
	chosenBackgroundJobs := flags.String("background-jobs", "", "background jobs switch: on or off (default $CAJEX_BACKGROUND_JOBS, else on)")
	chosenWorktreeInterval := flags.String("worktree-gc-interval", "", "time between worktree clean-ups, 0 turns it off (default $CAJEX_WORKTREE_GC_INTERVAL, else 10m)")
	chosenSpawnProgram := flags.String("spawn-program", "", "program spawned agents run (default $CAJEX_SPAWN_PROGRAM, else claude)")
	chosenSpawnArguments := flags.String("spawn-args", "", "extra options spawned agents receive, separated by spaces (default $CAJEX_SPAWN_ARGS, else none)")
	chosenMaxSpawnDepth := flags.String("max-spawn-depth", "", "deepest Spawn Depth an agent may have, 0 for no limit (default $CAJEX_MAX_SPAWN_DEPTH, else 2)")
	chosenProjectConcurrency := flags.String("project-concurrency", "", "most live agents per project, 0 for no limit (default $CAJEX_PROJECT_CONCURRENCY, else 6)")
	chosenMessageRate := flags.String("message-rate", "", "most agent messages per project per minute, 0 for no limit (default $CAJEX_MESSAGE_RATE, else 20)")
	if err := flags.Parse(args); err != nil {
		return 2
	}
	guardrails, err := daemon.NewGuardrailSettingsDomain(*chosenMaxSpawnDepth, os.Getenv("CAJEX_MAX_SPAWN_DEPTH"),
		*chosenProjectConcurrency, os.Getenv("CAJEX_PROJECT_CONCURRENCY"), *chosenMessageRate, os.Getenv("CAJEX_MESSAGE_RATE"))
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "cajex daemon: %v\n", err)
		return 2
	}
	jobSettings, err := job.NewBackgroundJobSettingsDomain(*chosenBackgroundJobs, os.Getenv("CAJEX_BACKGROUND_JOBS"),
		*chosenWorktreeInterval, os.Getenv("CAJEX_WORKTREE_GC_INTERVAL"))
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "cajex daemon: %v\n", err)
		return 2
	}
	logger := slog.New(slog.NewTextHandler(stderr, nil))
	shellProgram := os.Getenv("SHELL")
	if shellProgram == "" {
		shellProgram = "/bin/sh"
	}
	supervisorLink := takeSupervisorLink()
	// The daemon leads its own process group, so every program it runs (version control and whatever that runs, even
	// in the background) keeps the daemon's process id as its group and is never taken for the Developer. A session
	// leader already leads its group and may not change it; a supervised daemon was started leading one.
	_ = syscall.Setpgid(0, 0)
	if syscall.Getpgrp() != os.Getpid() {
		_, _ = fmt.Fprintln(stderr, "cajex daemon: cannot lead its own process group")
		return 1
	}
	programPath, err := os.Executable()
	if err == nil {
		programPath, err = filepath.EvalSymlinks(programPath)
	}
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "cajex daemon: cannot find the running program: %v\n", err)
		return 1
	}

	userHome, err := os.UserHomeDir()
	if err != nil && *chosenHome == "" && os.Getenv("CAJEX_HOME") == "" {
		_, _ = fmt.Fprintf(stderr, "cajex daemon: cannot find the user's home folder: %v\n", err)
		return 1
	}
	home := daemon.NewHomeDomain(*chosenHome, os.Getenv("CAJEX_HOME"), userHome)
	if err := os.MkdirAll(home.Directory(), 0o700); err != nil {
		_, _ = fmt.Fprintf(stderr, "cajex daemon: cannot create home %s: %v\n", home.Directory(), err)
		return 1
	}
	if err := os.Chmod(home.Directory(), 0o700); err != nil { // #nosec G302 -- a directory needs the execute bit; 0700 is owner-only
		_, _ = fmt.Fprintf(stderr, "cajex daemon: cannot restrict home %s: %v\n", home.Directory(), err)
		return 1
	}

	// The daemon stops on interrupt or terminate, and when the supervisor that started it is gone.
	supervised, supervisorGone := context.WithCancel(context.Background())
	defer supervisorGone()
	if supervisorLink != nil {
		go func() {
			_, _ = io.Copy(io.Discard, supervisorLink)
			supervisorGone()
		}()
	}
	ctx, stop := signal.NotifyContext(supervised, syscall.SIGINT, syscall.SIGTERM)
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

	store, err := sqlite.Open(home.DatabaseDsn(*chosenDatabase, os.Getenv("CAJEX_DATABASE")))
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
		Version: version, Jobs: jobSettings, Home: home, ProgramPath: programPath, Guardrails: guardrails, ShellProgram: shellProgram,
		Spawn: orchestrator.NewSpawnSettingsDomain(*chosenSpawnProgram, os.Getenv("CAJEX_SPAWN_PROGRAM"), *chosenSpawnArguments, os.Getenv("CAJEX_SPAWN_ARGS")),
	})
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "cajex daemon: %v\n", err)
		return 1
	}
	jobContext, stopJobs := context.WithCancel(ctx)
	scheduler := job.NewJobScheduler(served.Jobs, jobSettings, logger)
	scheduler.Start(jobContext)
	// Runs before the store closes (deferred later than it), so no job touches a closed store.
	defer func() {
		stopJobs()
		scheduler.Wait()
	}()

	logger.Info("cajex daemon listening on " + home.SocketPath())
	logger.Info("guardrails", "max_spawn_depth", guardrails.MaxSpawnDepth(), "project_concurrency", guardrails.ProjectConcurrency(),
		"message_rate_per_minute", guardrails.MessageRatePerMinute())
	serveContext, cancelServe := context.WithCancel(context.Background())
	defer cancelServe()
	serving := make(chan error, 1)
	go func() { serving <- uds.Serve(serveContext, listener.NetListener(), served.Handler, served.ConnContext) }()

	// Features stop first (running agents end and their exits are recorded), then serving ends, then the store closes.
	select {
	case <-ctx.Done():
	case err = <-serving:
	}
	stopContext, cancelStop := context.WithTimeout(context.Background(), stopFeaturesDeadline)
	for _, stopHook := range served.StopHooks {
		stopHook(stopContext)
	}
	cancelStop()
	cancelServe()
	if err == nil {
		err = <-serving
	}
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "cajex daemon: %v\n", err)
		return 1
	}
	return 0
}

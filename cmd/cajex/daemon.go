package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"gorm.io/gorm"

	"github.com/CodeMachine0121/cajex/internal/agent"
	"github.com/CodeMachine0121/cajex/internal/change"
	"github.com/CodeMachine0121/cajex/internal/daemon"
	"github.com/CodeMachine0121/cajex/internal/health"
	"github.com/CodeMachine0121/cajex/internal/infrastructure/filesystem"
	"github.com/CodeMachine0121/cajex/internal/infrastructure/git"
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

// registerFeatures is the only place features are wired: one statement (or block) per feature. It returns the
// background jobs the features bring, and the stop hooks that run when the daemon is asked to stop, before serving
// ends and the store closes.
func registerFeatures(mux *http.ServeMux, store *gorm.DB, settings featureSettings) ([]job.IBackgroundJob, []func(context.Context), error) {
	health.Register(mux, health.Deps{Version: settings.Version})

	projectRepository, err := sqlite.NewProjectRepository(store)
	if err != nil {
		return nil, nil, err
	}
	projectUseCase := project.Register(mux, project.Deps{ProjectRepository: projectRepository, RepositoryProxy: git.NewRepositoryProxy()})

	worktreeRepository, err := sqlite.NewWorktreeRepository(store)
	if err != nil {
		return nil, nil, err
	}
	worktreeUseCase := worktree.Register(mux, worktree.Deps{WorktreeRepository: worktreeRepository, WorktreeProxy: git.NewWorktreeProxy()})

	viewedMarkRepository, err := sqlite.NewViewedMarkRepository(store)
	if err != nil {
		return nil, nil, err
	}
	change.Register(mux, change.Deps{
		ProjectReader: projectUseCase, WorktreeReader: worktreeUseCase, WorktreeProxy: git.NewWorktreeProxy(), ViewedMarkRepository: viewedMarkRepository,
	})

	privateFiles := filesystem.NewPrivateFileProxy()
	tokenSecret, err := privateFiles.ReadOrCreateSecret(settings.Home.AgentTokenSecretPath())
	if err != nil {
		return nil, nil, err
	}
	tokenKey, err := orchestrator.NewAgentTokenKeyDomain(tokenSecret)
	if err != nil {
		return nil, nil, err
	}
	launchPreparer := orchestrator.NewAgentLaunchPreparer(tokenKey, privateFiles, orchestrator.LaunchSettingsVo{
		ProgramPath:         settings.ProgramPath,
		HomeDirectory:       settings.Home.Directory(),
		AgentFilesDirectory: settings.Home.AgentFilesDirectory(),
	}, time.Now)

	agentRepository, err := sqlite.NewAgentRepository(store)
	if err != nil {
		return nil, nil, err
	}
	agentUseCase, err := agent.Register(mux, agent.Deps{
		AgentRepository: agentRepository, ProcessProxy: pty.NewProcessProxy(),
		ProjectReader: projectUseCase, LaunchPreparer: launchPreparer,
		ConcurrencyCap: settings.Guardrails.ProjectConcurrency(),
	})
	if err != nil {
		return nil, nil, err
	}

	messageRepository, err := sqlite.NewMessageRepository(store)
	if err != nil {
		return nil, nil, err
	}
	agentWorktreeRepository, err := sqlite.NewAgentWorktreeRepository(store)
	if err != nil {
		return nil, nil, err
	}
	orchestrator.Register(mux, orchestrator.Deps{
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
	return jobs, []func(context.Context){agentUseCase.StopAll, shellUseCase.StopAll}, nil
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
	if err := os.Chmod(home.Directory(), 0o700); err != nil {
		_, _ = fmt.Fprintf(stderr, "cajex daemon: cannot restrict home %s: %v\n", home.Directory(), err)
		return 1
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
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

	mux := http.NewServeMux()
	jobs, stopHooks, err := registerFeatures(mux, store, featureSettings{
		Version: version, Jobs: jobSettings, Home: home, ProgramPath: programPath, Guardrails: guardrails, ShellProgram: shellProgram,
		Spawn: orchestrator.NewSpawnSettingsDomain(*chosenSpawnProgram, os.Getenv("CAJEX_SPAWN_PROGRAM"), *chosenSpawnArguments, os.Getenv("CAJEX_SPAWN_ARGS")),
	})
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "cajex daemon: %v\n", err)
		return 1
	}
	jobContext, stopJobs := context.WithCancel(ctx)
	scheduler := job.NewJobScheduler(jobs, jobSettings, logger)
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
	served := make(chan error, 1)
	go func() { served <- uds.Serve(serveContext, listener.NetListener(), mux) }()

	// Features stop first (running agents end and their exits are recorded), then serving ends, then the store closes.
	select {
	case <-ctx.Done():
	case err = <-served:
	}
	stopContext, cancelStop := context.WithTimeout(context.Background(), stopFeaturesDeadline)
	for _, stopHook := range stopHooks {
		stopHook(stopContext)
	}
	cancelStop()
	cancelServe()
	if err == nil {
		err = <-served
	}
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "cajex daemon: %v\n", err)
		return 1
	}
	return 0
}

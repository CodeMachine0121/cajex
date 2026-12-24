package main

import (
	"context"
	"errors"
	"log/slog"

	"github.com/CodeMachine0121/cajex/internal/infrastructure/tailscale"
	"github.com/CodeMachine0121/cajex/internal/infrastructure/uds"
	"github.com/CodeMachine0121/cajex/internal/job"
	"github.com/CodeMachine0121/cajex/internal/remote"
)

// runningDaemon is a Daemon whose features are wired and whose background jobs run.
type runningDaemon struct {
	held          *heldHome
	settings      featureSettings
	served        servedFeatures
	remoteRuntime *remoteRuntimeController
	logger        *slog.Logger
}

// newRunningDaemon wires the features on the held home, starts the background jobs, and remote access when it is on.
// The jobs end with the held home, also when this fails.
func newRunningDaemon(ctx context.Context, held *heldHome, settings featureSettings, remoteSettings remote.RemoteSettingsDomain, logger *slog.Logger) (*runningDaemon, error) {
	served, err := registerFeatures(held.store, settings)
	if err != nil {
		return nil, err
	}
	// Worktrees made before they knew their Project are adopted before Clean-up first looks at them.
	served.AdoptLegacyWorktrees(ctx)
	held.StartJobs(ctx, job.NewJobScheduler(served.Jobs, settings.Jobs, logger))
	running := &runningDaemon{
		held: held, settings: settings, served: served, logger: logger,
		remoteRuntime: newRemoteRuntimeController(settings.Home, remoteSettings, tailscale.NewListenerProxy(logger), served.RemoteHandler, logger,
			func() { served.RemoteUseCase.SetEndpointReader(nil) }),
	}
	served.RemoteUseCase.SetRuntimeController(running.remoteRuntime)
	if !remoteSettings.Enabled() {
		return running, nil
	}
	if _, err := served.RemoteUseCase.EnableRemote(ctx); err != nil {
		return nil, err
	}
	return running, nil
}

// ServeUntil serves the features on the home's socket until ctx ends or serving fails, then stops everything in order:
// the background jobs, the features, the local socket, and remote access. The store and the home stay the caller's to
// close.
func (d *runningDaemon) ServeUntil(ctx context.Context) error {
	guardrails, agentWake, programs := d.settings.Guardrails, d.settings.AgentWake, d.settings.Programs
	d.logger.Info("cajex daemon listening on " + d.settings.Home.SocketPath())
	d.logger.Info("guardrails", "max_spawn_depth", guardrails.MaxSpawnDepth(), "project_concurrency", guardrails.ProjectConcurrency(),
		"message_rate_per_minute", guardrails.MessageRatePerMinute(), "quiet_time", d.settings.QuietTime.QuietTime(),
		"agent_wake", agentWake.Enabled(), "wake_wait", agentWake.WakeWait())
	d.logger.Info("agent programs", "default_program", programs.DefaultProgram(),
		"highest_permission_level", programs.HighestLevel(), "folder_trust", d.settings.FolderTrust.Enabled())

	serveContext, cancelServe := context.WithCancel(context.Background())
	defer cancelServe()
	serveResult, serveEnded := make(chan error, 1), make(chan struct{})
	go func() {
		serveResult <- uds.Serve(serveContext, d.held.listener.NetListener(), d.served.Handler, d.served.ConnContext)
		close(serveEnded)
	}()
	select {
	case <-ctx.Done():
	case <-serveEnded:
	}

	d.held.StopJobs()
	for _, begin := range d.served.StopBegins {
		begin()
	}
	d.served.StopStages.run()
	cancelServe()
	serveErr := <-serveResult
	return errors.Join(serveErr, d.remoteRuntime.Disable(context.Background()))
}

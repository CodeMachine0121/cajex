package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"sync"

	"github.com/CodeMachine0121/cajex/internal/daemon"
	"github.com/CodeMachine0121/cajex/internal/infrastructure/uds"
	"github.com/CodeMachine0121/cajex/internal/remote"
)

// remoteRuntimeController dynamically starts and stops the embedded Tailscale remote listener and its HTTP server
// while the Daemon is running, without affecting the local UDS server or running Agents/Terminals.
type remoteRuntimeController struct {
	home          daemon.HomeDomain
	settings      remote.RemoteSettingsDomain
	listenerProxy remote.IRemoteListenerProxy
	handler       http.Handler
	logger        *slog.Logger
	onStopped     func()

	mutex       sync.Mutex
	listener    remote.IRemoteListener
	cancelServe context.CancelFunc
	serveResult chan error
}

func newRemoteRuntimeController(
	home daemon.HomeDomain,
	settings remote.RemoteSettingsDomain,
	listenerProxy remote.IRemoteListenerProxy,
	handler http.Handler,
	logger *slog.Logger,
	onStopped func(),
) *remoteRuntimeController {
	if logger == nil {
		logger = slog.Default()
	}
	return &remoteRuntimeController{
		home:          home,
		settings:      settings,
		listenerProxy: listenerProxy,
		handler:       handler,
		logger:        logger,
		onStopped:     onStopped,
	}
}

// Enable starts the embedded Tailscale listener (reusing the persistent owner-only state directory) and begins serving
// RemoteHandler. Calling Enable when already active is idempotent and returns the current live listener.
func (c *remoteRuntimeController) Enable(ctx context.Context) (remote.IRemoteEndpointReader, error) {
	c.mutex.Lock()
	defer c.mutex.Unlock()

	if c.listener != nil {
		return c.listener, nil
	}

	// Kept across restarts of the Daemon, so that the node keeps its identity.
	stateFolder, _ := c.home.TailscaleStateDirectory(c.settings.StateDirectory(), "")
	stateDirectory, err := privateFolder{label: "tailscale state directory", path: stateFolder, ownerOnly: true}.MakeResolved()
	if err != nil {
		return nil, err
	}
	resolvedRemote := c.settings.WithResolvedStateDirectory(stateDirectory)
	listener, err := c.listenerProxy.Listen(ctx, resolvedRemote)
	if err != nil {
		return nil, err
	}

	serveContext, cancelServe := context.WithCancel(context.Background())
	done := make(chan error, 1)
	c.listener = listener
	c.cancelServe = cancelServe
	c.serveResult = done

	go func() {
		serveErr := uds.Serve(serveContext, listener.NetListener(), c.handler, nil)
		done <- serveErr
		if serveContext.Err() == nil {
			if serveErr != nil {
				c.logger.Error("cajex daemon remote tailscale stopped unexpectedly", "error", serveErr)
			}
			c.clearIfCurrent(listener)
		}
	}()

	c.logger.Info("cajex daemon remote tailscale listening",
		"hostname", resolvedRemote.Hostname(), "address", resolvedRemote.ListenAddress(), "state_directory", stateDirectory)
	return listener, nil
}

// Disable gracefully drains only the remote HTTP server and closes the embedded Tailscale listener/node.
// Calling Disable when already stopped is a no-op. The context is not used: draining has a time limit of its own.
func (c *remoteRuntimeController) Disable(_ context.Context) error {
	c.mutex.Lock()
	defer c.mutex.Unlock()

	if c.listener == nil {
		return nil
	}
	listener := c.listener
	cancelServe := c.cancelServe
	done := c.serveResult
	c.listener = nil
	c.cancelServe = nil
	c.serveResult = nil

	cancelServe()
	serveErr := <-done
	closeErr := listener.Close()
	c.logger.Info("cajex daemon remote tailscale stopped")
	return errors.Join(serveErr, closeErr)
}

func (c *remoteRuntimeController) clearIfCurrent(listener remote.IRemoteListener) {
	c.mutex.Lock()
	if c.listener != listener {
		c.mutex.Unlock()
		return
	}
	c.listener = nil
	c.cancelServe = nil
	c.serveResult = nil
	c.mutex.Unlock()

	_ = listener.Close()
	if c.onStopped != nil {
		c.onStopped()
	}
}

// Package tailscale embeds a Tailscale tsnet node as the Daemon's private remote network listener.
package tailscale

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"os"
	"strings"
	"sync"
	"time"

	"tailscale.com/tsnet"

	"github.com/CodeMachine0121/cajex/internal/remote"
)

const statusQueryTimeout = 2 * time.Second

// ListenerProxy starts embedded Tailscale tsnet listeners on the private tailnet.
type ListenerProxy struct {
	logger *slog.Logger
}

// NewListenerProxy creates a Tailscale listener proxy.
func NewListenerProxy(logger *slog.Logger) *ListenerProxy {
	if logger == nil {
		logger = slog.Default()
	}
	return &ListenerProxy{logger: logger}
}

// Listen starts an embedded tsnet node with persistent state in settings.StateDirectory() and listens on the tailnet.
func (p *ListenerProxy) Listen(_ context.Context, settings remote.RemoteSettingsDomain) (remote.IRemoteListener, error) {
	stateDir := settings.StateDirectory()
	if stateDir != "" {
		if err := os.MkdirAll(stateDir, 0o700); err != nil {
			return nil, fmt.Errorf("create tailscale state directory %s: %w", stateDir, err)
		}
		if err := os.Chmod(stateDir, 0o700); err != nil { // #nosec G302 -- directory requires execute bit; 0700 is owner-only
			return nil, fmt.Errorf("restrict tailscale state directory %s: %w", stateDir, err)
		}
	}

	active := &tailscaleListener{settings: settings}
	server := &tsnet.Server{
		Dir:      stateDir,
		Hostname: settings.Hostname(),
		AuthKey:  settings.AuthKey(),
		UserLogf: func(format string, args ...any) {
			message := fmt.Sprintf(format, args...)
			if index := strings.Index(message, "https://"); index >= 0 {
				urlField := strings.Fields(message[index:])
				if len(urlField) > 0 {
					active.setAuthURL(urlField[0])
				}
			}
			p.logger.Info("tailscale", "message", strings.TrimSpace(message))
		},
	}
	if err := server.Start(); err != nil {
		return nil, fmt.Errorf("start embedded tailscale node: %w", err)
	}

	var (
		netListener net.Listener
		err         error
	)
	if settings.TLSEnabled() {
		netListener, err = server.ListenTLS("tcp", settings.ListenAddress())
	} else {
		netListener, err = server.Listen("tcp", settings.ListenAddress())
	}
	if err != nil {
		_ = server.Close()
		return nil, fmt.Errorf("listen on tailscale %s: %w", settings.ListenAddress(), err)
	}

	active.server = server
	active.listener = netListener
	return active, nil
}

type tailscaleListener struct {
	settings remote.RemoteSettingsDomain
	server   *tsnet.Server
	listener net.Listener

	mu      sync.Mutex
	authURL string
	closed  bool
}

func (l *tailscaleListener) setAuthURL(url string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.authURL = url
}

// NetListener exposes the underlying Tailscale net.Listener for serving Connect-RPC.
func (l *tailscaleListener) NetListener() net.Listener {
	return l.listener
}

// EndpointStatus inspects the live tsnet node for Tailscale IPs, MagicDNS name, and any pending interactive login URL.
func (l *tailscaleListener) EndpointStatus() remote.RemoteEndpointVo {
	l.mu.Lock()
	if l.closed {
		l.mu.Unlock()
		return remote.RemoteEndpointVo{}
	}
	authURL := l.authURL
	l.mu.Unlock()

	status := remote.RemoteEndpointVo{
		Enabled:        true,
		Hostname:       l.settings.Hostname(),
		StateDirectory: l.settings.StateDirectory(),
		ListenAddress:  l.settings.ListenAddress(),
		AuthURL:        authURL,
	}

	if ip4, ip6 := l.server.TailscaleIPs(); ip4.IsValid() || ip6.IsValid() {
		if ip4.IsValid() {
			status.TailscaleIPs = append(status.TailscaleIPs, ip4.String())
		}
		if ip6.IsValid() {
			status.TailscaleIPs = append(status.TailscaleIPs, ip6.String())
		}
	}

	if localClient, err := l.server.LocalClient(); err == nil {
		ctx, cancel := context.WithTimeout(context.Background(), statusQueryTimeout)
		defer cancel()
		if nodeStatus, err := localClient.StatusWithoutPeers(ctx); err == nil && nodeStatus != nil {
			if nodeStatus.AuthURL != "" {
				status.AuthURL = nodeStatus.AuthURL
			}
			if nodeStatus.Self != nil && nodeStatus.Self.DNSName != "" {
				status.MagicDNSName = strings.TrimSuffix(nodeStatus.Self.DNSName, ".")
			}
			if len(status.TailscaleIPs) == 0 && len(nodeStatus.TailscaleIPs) > 0 {
				for _, addr := range nodeStatus.TailscaleIPs {
					status.TailscaleIPs = append(status.TailscaleIPs, addr.String())
				}
			}
		}
	}

	host := status.MagicDNSName
	if host == "" && len(status.TailscaleIPs) > 0 {
		host = status.TailscaleIPs[0]
	}
	status.Endpoint = l.settings.FormatEndpoint(host)
	return status
}

// Close stops accepting remote connections and shuts down the embedded tsnet node cleanly.
func (l *tailscaleListener) Close() error {
	l.mu.Lock()
	if l.closed {
		l.mu.Unlock()
		return nil
	}
	l.closed = true
	l.mu.Unlock()

	var errs []error
	if l.listener != nil {
		if err := l.listener.Close(); err != nil && !errors.Is(err, net.ErrClosed) {
			errs = append(errs, err)
		}
	}
	if l.server != nil {
		if err := l.server.Close(); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

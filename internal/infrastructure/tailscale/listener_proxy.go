// Package tailscale embeds a Tailscale tsnet node as the Daemon's private remote network listener.
package tailscale

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/netip"
	"os"
	"strings"
	"sync"
	"time"

	"tailscale.com/ipn/ipnstate"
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
	closed, authURL := l.closed, l.authURL
	l.mu.Unlock()
	if closed {
		return remote.RemoteEndpointVo{}
	}

	ip4, ip6 := l.server.TailscaleIPs()
	localClient, err := l.server.LocalClient()
	if err != nil {
		return newRemoteEndpoint(l.settings, authURL, []netip.Addr{ip4, ip6}, nil)
	}
	ctx, cancel := context.WithTimeout(context.Background(), statusQueryTimeout)
	defer cancel()
	node, err := localClient.StatusWithoutPeers(ctx)
	if err != nil {
		node = nil
	}
	return newRemoteEndpoint(l.settings, authURL, []netip.Addr{ip4, ip6}, node)
}

// newRemoteEndpoint is where the node is reached: addresses are its own, valid or not yet; node is what it answered
// about itself, nil when it did not. The login address in the answer is newer than authURL, the one it logged.
func newRemoteEndpoint(settings remote.RemoteSettingsDomain, authURL string, addresses []netip.Addr, node *ipnstate.Status) remote.RemoteEndpointVo {
	status := remote.RemoteEndpointVo{
		Enabled:        true,
		Hostname:       settings.Hostname(),
		StateDirectory: settings.StateDirectory(),
		ListenAddress:  settings.ListenAddress(),
		AuthURL:        authURL,
	}
	for _, address := range addresses {
		if address.IsValid() {
			status.TailscaleIPs = append(status.TailscaleIPs, address.String())
		}
	}
	if node != nil {
		if node.AuthURL != "" {
			status.AuthURL = node.AuthURL
		}
		if node.Self != nil && node.Self.DNSName != "" {
			status.MagicDNSName = strings.TrimSuffix(node.Self.DNSName, ".")
		}
		if len(status.TailscaleIPs) == 0 && len(node.TailscaleIPs) > 0 {
			for _, addr := range node.TailscaleIPs {
				status.TailscaleIPs = append(status.TailscaleIPs, addr.String())
			}
		}
	}
	host := status.MagicDNSName
	if host == "" && len(status.TailscaleIPs) > 0 {
		host = status.TailscaleIPs[0]
	}
	status.Endpoint = settings.FormatEndpoint(host)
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

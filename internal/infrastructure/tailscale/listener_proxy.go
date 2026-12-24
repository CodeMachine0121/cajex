// Package tailscale embeds a Tailscale tsnet node as the Daemon's private remote network listener.
package tailscale

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/netip"
	"os"
	"slices"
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
	stateDirectory := settings.StateDirectory()
	if stateDirectory != "" {
		if err := os.MkdirAll(stateDirectory, 0o700); err != nil {
			return nil, fmt.Errorf("create tailscale state directory %s: %w", stateDirectory, err)
		}
		if err := os.Chmod(stateDirectory, 0o700); err != nil { // #nosec G302 -- directory requires execute bit; 0700 is owner-only
			return nil, fmt.Errorf("restrict tailscale state directory %s: %w", stateDirectory, err)
		}
	}

	active := &tailscaleListener{settings: settings}
	server := &tsnet.Server{
		Dir:      stateDirectory,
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

	listen := server.Listen
	if settings.TLSEnabled() {
		listen = server.ListenTLS
	}
	netListener, err := listen("tcp", settings.ListenAddress())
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

	mutex   sync.Mutex
	authURL string
	closed  bool
}

func (l *tailscaleListener) setAuthURL(url string) {
	l.mutex.Lock()
	defer l.mutex.Unlock()
	l.authURL = url
}

// NetListener exposes the underlying Tailscale net.Listener for serving Connect-RPC.
func (l *tailscaleListener) NetListener() net.Listener {
	return l.listener
}

// EndpointStatus inspects the live tsnet node for Tailscale IPs, MagicDNS name, and any pending interactive login URL.
func (l *tailscaleListener) EndpointStatus() remote.RemoteEndpointVo {
	l.mutex.Lock()
	closed, authURL := l.closed, l.authURL
	l.mutex.Unlock()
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
	if node == nil {
		node = &ipnstate.Status{}
	}
	known := slices.DeleteFunc(slices.Clone(addresses), func(address netip.Addr) bool { return !address.IsValid() })
	if len(known) == 0 {
		known = node.TailscaleIPs
	}
	endpoint := remote.RemoteEndpointVo{
		Enabled:        true,
		Hostname:       settings.Hostname(),
		StateDirectory: settings.StateDirectory(),
		ListenAddress:  settings.ListenAddress(),
		AuthURL:        cmp.Or(node.AuthURL, authURL),
	}
	for _, address := range known {
		endpoint.TailscaleIPs = append(endpoint.TailscaleIPs, address.String())
	}
	if node.Self != nil {
		endpoint.MagicDNSName = strings.TrimSuffix(node.Self.DNSName, ".")
	}
	host := endpoint.MagicDNSName
	if host == "" && len(endpoint.TailscaleIPs) > 0 {
		host = endpoint.TailscaleIPs[0]
	}
	endpoint.Endpoint = settings.FormatEndpoint(host)
	return endpoint
}

// Close stops accepting remote connections and shuts down the embedded tsnet node cleanly.
func (l *tailscaleListener) Close() error {
	l.mutex.Lock()
	if l.closed {
		l.mutex.Unlock()
		return nil
	}
	l.closed = true
	l.mutex.Unlock()

	failures := []error{}
	if l.listener != nil {
		if err := l.listener.Close(); err != nil && !errors.Is(err, net.ErrClosed) {
			failures = append(failures, err)
		}
	}
	if l.server != nil {
		if err := l.server.Close(); err != nil {
			failures = append(failures, err)
		}
	}
	return errors.Join(failures...)
}

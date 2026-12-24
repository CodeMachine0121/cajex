package tailscale

import (
	"net/netip"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"tailscale.com/ipn/ipnstate"

	"github.com/CodeMachine0121/cajex/internal/remote"
)

func TestNewRemoteEndpoint(t *testing.T) {
	settings, err := remote.NewRemoteSettingsDomain(remote.RemoteSettingsSourcesDto{ChosenEnabled: "on", ChosenHostname: "desk", ChosenTLS: "on"})
	require.NoError(t, err)
	ip4, ip6 := netip.MustParseAddr("100.64.0.1"), netip.MustParseAddr("fd7a:115c:a1e0::1")
	tests := []struct {
		name         string
		addresses    []netip.Addr
		node         *ipnstate.Status
		expectedIPs  []string
		expectedName string
		expectedHost string
		expectedAuth string
	}{
		{
			name: "Success: the name goes before the addresses", addresses: []netip.Addr{ip4, ip6},
			node:        &ipnstate.Status{Self: &ipnstate.PeerStatus{DNSName: "desk.tail.ts.net."}},
			expectedIPs: []string{"100.64.0.1", "fd7a:115c:a1e0::1"}, expectedName: "desk.tail.ts.net", expectedHost: "desk.tail.ts.net", expectedAuth: "https://logged",
		},
		{
			name: "Edge: a node that does not answer is reached at its first address", addresses: []netip.Addr{{}, ip6},
			expectedIPs: []string{"fd7a:115c:a1e0::1"}, expectedHost: "fd7a:115c:a1e0::1", expectedAuth: "https://logged",
		},
		{
			name: "Edge: the answer's addresses stand in for ones not valid yet", addresses: []netip.Addr{{}, {}},
			node:        &ipnstate.Status{TailscaleIPs: []netip.Addr{ip6, ip4}},
			expectedIPs: []string{"fd7a:115c:a1e0::1", "100.64.0.1"}, expectedHost: "fd7a:115c:a1e0::1", expectedAuth: "https://logged",
		},
		{
			name: "Edge: the answer's addresses give way to the node's own", addresses: []netip.Addr{ip4, {}},
			node:        &ipnstate.Status{TailscaleIPs: []netip.Addr{ip4, ip6}, Self: &ipnstate.PeerStatus{}},
			expectedIPs: []string{"100.64.0.1"}, expectedHost: "100.64.0.1", expectedAuth: "https://logged",
		},
		{
			name: "Edge: a node that waits for a login has no address, and its login address is the newest", addresses: []netip.Addr{{}, {}},
			node: &ipnstate.Status{AuthURL: "https://answered"}, expectedAuth: "https://answered",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			endpoint := newRemoteEndpoint(settings, "https://logged", tt.addresses, tt.node)

			assert.Equal(t, remote.RemoteEndpointVo{
				Enabled: true, Hostname: "desk", StateDirectory: settings.StateDirectory(), ListenAddress: settings.ListenAddress(),
				TailscaleIPs: tt.expectedIPs, MagicDNSName: tt.expectedName, Endpoint: settings.FormatEndpoint(tt.expectedHost), AuthURL: tt.expectedAuth,
			}, endpoint)
		})
	}
}

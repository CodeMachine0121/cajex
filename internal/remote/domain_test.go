package remote

import (
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewRemoteSettingsDomain(t *testing.T) {
	tests := []struct {
		name         string
		sources      RemoteSettingsSourcesDto
		wantEnabled  bool
		wantHostname string
		wantAddr     string
		wantTLS      bool
		wantErr      string
	}{
		{
			name:         "defaults to disabled with standard hostname and port",
			sources:      RemoteSettingsSourcesDto{},
			wantEnabled:  false,
			wantHostname: "cajex",
			wantAddr:     ":41643",
			wantTLS:      false,
		},
		{
			name: "flags override environment variables",
			sources: RemoteSettingsSourcesDto{
				ChosenEnabled:       "on",
				EnvironmentEnabled:  "off",
				ChosenHostname:      "macbook-dev",
				EnvironmentHostname: "ignored",
				ChosenListenAddress: ":9443",
				ChosenTLS:           "on",
			},
			wantEnabled:  true,
			wantHostname: "macbook-dev",
			wantAddr:     ":9443",
			wantTLS:      true,
		},
		{
			name: "tls defaults port to 443",
			sources: RemoteSettingsSourcesDto{
				EnvironmentEnabled: "on",
				EnvironmentTLS:     "on",
			},
			wantEnabled:  true,
			wantHostname: "cajex",
			wantAddr:     ":443",
			wantTLS:      true,
		},
		{
			name:    "invalid tailscale switch refused",
			sources: RemoteSettingsSourcesDto{ChosenEnabled: "maybe"},
			wantErr: "invalid tailscale switch",
		},
		{
			name:    "invalid tls switch refused",
			sources: RemoteSettingsSourcesDto{ChosenTLS: "sometimes"},
			wantErr: "invalid tailscale tls switch",
		},
		{
			name:    "invalid hostname with space refused",
			sources: RemoteSettingsSourcesDto{ChosenHostname: "bad host"},
			wantErr: "invalid tailscale hostname",
		},
		{
			name:    "invalid listen address refused",
			sources: RemoteSettingsSourcesDto{ChosenListenAddress: "not-a-hostport"},
			wantErr: "invalid tailscale listen address",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			settings, err := NewRemoteSettingsDomain(tt.sources)
			if tt.wantErr != "" {
				require.Error(t, err)
				assert.ErrorContains(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.wantEnabled, settings.Enabled())
			assert.Equal(t, tt.wantHostname, settings.Hostname())
			assert.Equal(t, tt.wantAddr, settings.ListenAddress())
			assert.Equal(t, tt.wantTLS, settings.TLSEnabled())
		})
	}
}

func TestPairingCodeDomain_Redeem(t *testing.T) {
	now := time.Date(2026, 12, 12, 1, 0, 0, 0, time.UTC)

	t.Run("generates 6-digit NNN-NNN code, redeems once with flexible spacing/hyphens, then rejects replay", func(t *testing.T) {
		code, err := NewPairingCodeDomain(300, now)
		require.NoError(t, err)
		dto := code.ToDto("http://cajex.tailnet.ts.net:41643")
		assert.Regexp(t, regexp.MustCompile(`^\d{3}-\d{3}$`), dto.Code)
		assert.Contains(t, dto.PairingURI, "cajex://pair?")
		assert.Contains(t, dto.PairingURI, "code="+dto.Code)
		assert.Contains(t, dto.PairingURI, "endpoint=")

		withSpaces := "  " + strings.ReplaceAll(dto.Code, "-", " ") + " "
		require.NoError(t, code.Redeem(withSpaces, now.Add(time.Minute)))
		assert.ErrorIs(t, code.Redeem(dto.Code, now.Add(time.Minute)), ErrPairingCodeInvalid)
	})

	t.Run("redeems without hyphen", func(t *testing.T) {
		code, err := NewPairingCodeDomain(0, now)
		require.NoError(t, err)
		dto := code.ToDto("")
		assert.Equal(t, now.Add(300*time.Second).UnixMilli(), dto.ExpiresAtUnixMilli)

		plain := strings.ReplaceAll(dto.Code, "-", "")
		require.NoError(t, code.Redeem(plain, now.Add(10*time.Second)))
	})

	t.Run("rejects expired code", func(t *testing.T) {
		code, err := NewPairingCodeDomain(60, now)
		require.NoError(t, err)
		dto := code.ToDto("")

		assert.ErrorIs(t, code.Redeem(dto.Code, now.Add(61*time.Second)), ErrPairingCodeInvalid)
	})

	t.Run("invalidates after too many wrong attempts", func(t *testing.T) {
		code, err := NewPairingCodeDomain(300, now)
		require.NoError(t, err)
		dto := code.ToDto("")

		for range maxPairingAttempts {
			assert.ErrorIs(t, code.Redeem("000-000-wrong", now.Add(time.Second)), ErrPairingCodeInvalid)
		}
		assert.ErrorIs(t, code.Redeem(dto.Code, now.Add(2*time.Second)), ErrPairingCodeInvalid)
	})
}

func TestPairedDeviceDomain_TokenLifecycleAndRevocation(t *testing.T) {
	now := time.Date(2026, 12, 12, 1, 0, 0, 0, time.UTC)

	device, tokens, err := NewPairedDeviceDomain("dev-1", "James iPhone", "ios", now)
	require.NoError(t, err)
	assert.NotEmpty(t, tokens.Access)
	assert.NotEmpty(t, tokens.Refresh)
	assert.NotEqual(t, tokens.Access, device.ToEntity().AccessTokenHash, "entity must store token hash, never raw token")
	assert.NotEqual(t, tokens.Refresh, device.ToEntity().RefreshTokenHash, "entity must store refresh hash, never raw token")

	require.NoError(t, device.CheckAccessToken(tokens.Access, now.Add(10*time.Minute)))
	assert.ErrorIs(t, device.CheckAccessToken("wrong-token", now.Add(10*time.Minute)), ErrDeviceTokenInvalid)
	assert.ErrorIs(t, device.CheckAccessToken(tokens.Access, now.Add(2*time.Hour)), ErrDeviceTokenInvalid)

	require.NoError(t, device.CheckRefreshToken(tokens.Refresh, now.Add(2*time.Hour)))
	next, err := device.RotateTokens(now.Add(2 * time.Hour))
	require.NoError(t, err)
	assert.NotEqual(t, tokens.Access, next.Access)
	assert.NotEqual(t, tokens.Refresh, next.Refresh)
	assert.ErrorIs(t, device.CheckAccessToken(tokens.Access, now.Add(2*time.Hour+time.Minute)), ErrDeviceTokenInvalid)
	assert.ErrorIs(t, device.CheckRefreshToken(tokens.Refresh, now.Add(2*time.Hour+time.Minute)), ErrDeviceTokenInvalid)
	require.NoError(t, device.CheckAccessToken(next.Access, now.Add(2*time.Hour+time.Minute)))

	device.Revoke(now.Add(3 * time.Hour))
	assert.True(t, device.Revoked())
	assert.Empty(t, device.ToEntity().AccessTokenHash)
	assert.Empty(t, device.ToEntity().RefreshTokenHash)
	assert.ErrorIs(t, device.CheckAccessToken(next.Access, now.Add(3*time.Hour+time.Second)), ErrDeviceTokenInvalid)
	assert.ErrorIs(t, device.CheckRefreshToken(next.Refresh, now.Add(3*time.Hour+time.Second)), ErrDeviceTokenInvalid)
}

func TestRemoteAccessPolicyDomain_Decide(t *testing.T) {
	policy := NewRemoteAccessPolicyDomain(
		[]string{
			"/cajex.health.v1.HealthService/Check",
			"/cajex.remote.v1.RemoteService/PairDevice",
			"/cajex.remote.v1.RemoteService/RefreshDeviceToken",
		},
		[]string{
			"/cajex.project.v1.ProjectService/ListProjects",
			"/cajex.agent.v1.AgentService/StreamOutput",
			"/cajex.remote.v1.RemoteService/GetRemoteStatus",
		},
	)

	tests := []struct {
		procedure string
		want      RemoteAccessVerdict
	}{
		{"/cajex.health.v1.HealthService/Check", RemoteAccessPublic},
		{"/cajex.remote.v1.RemoteService/PairDevice", RemoteAccessPublic},
		{"/cajex.remote.v1.RemoteService/RefreshDeviceToken", RemoteAccessPublic},
		{"/cajex.project.v1.ProjectService/ListProjects", RemoteAccessRequireDeviceToken},
		{"/cajex.agent.v1.AgentService/StreamOutput", RemoteAccessRequireDeviceToken},
		{"/cajex.remote.v1.RemoteService/GetRemoteStatus", RemoteAccessRequireDeviceToken},
		// Unlisted procedures fail closed by default.
		{"/cajex.remote.v1.RemoteService/CreatePairingCode", RemoteAccessForbidden},
		{"/cajex.remote.v1.RemoteService/EnableRemote", RemoteAccessForbidden},
		{"/cajex.remote.v1.RemoteService/DisableRemote", RemoteAccessForbidden},
		{"/cajex.remote.v1.RemoteService/ListPairedDevices", RemoteAccessForbidden},
		{"/cajex.remote.v1.RemoteService/RevokeAllPairedDevices", RemoteAccessForbidden},
		{"/cajex.orchestrator.v1.OrchestratorService/SpawnAgent", RemoteAccessForbidden},
		{"/cajex.shell.v1.ShellService/OpenShell", RemoteAccessForbidden},
		{"/cajex.agentprogram.v1.AgentProgramService/ListAgentPrograms", RemoteAccessForbidden},
		{"/cajex.future.v1.NewService/DoSomething", RemoteAccessForbidden},
		{"/invalid", RemoteAccessForbidden},
		{"/../cajex.health.v1.HealthService/Check", RemoteAccessForbidden},
	}

	for _, tt := range tests {
		t.Run(tt.procedure, func(t *testing.T) {
			assert.Equal(t, tt.want, policy.Decide(tt.procedure))
		})
	}
}

func TestNewPairingCodeDomain_KeepsTheLifetimeInBounds(t *testing.T) {
	now := time.Date(2026, 12, 12, 1, 0, 0, 0, time.UTC)
	tests := []struct {
		name         string
		ttlSeconds   uint32
		wantLifetime time.Duration
	}{
		{name: "none asked for: five minutes", ttlSeconds: 0, wantLifetime: 300 * time.Second},
		{name: "too short: half a minute", ttlSeconds: 1, wantLifetime: 30 * time.Second},
		{name: "shortest", ttlSeconds: 30, wantLifetime: 30 * time.Second},
		{name: "between the bounds: as asked", ttlSeconds: 120, wantLifetime: 120 * time.Second},
		{name: "longest", ttlSeconds: 900, wantLifetime: 900 * time.Second},
		{name: "too long: a quarter of an hour", ttlSeconds: 901, wantLifetime: 900 * time.Second},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			code, err := NewPairingCodeDomain(tt.ttlSeconds, now)

			require.NoError(t, err)
			assert.Equal(t, now.Add(tt.wantLifetime).UnixMilli(), code.ToDto("").ExpiresAtUnixMilli)
		})
	}
}

func TestPairingCodeDomain_AnEmptyCandidateCountsAsAnAttempt(t *testing.T) {
	now := time.Date(2026, 12, 12, 1, 0, 0, 0, time.UTC)
	code, err := NewPairingCodeDomain(300, now)
	require.NoError(t, err)

	for range maxPairingAttempts {
		assert.ErrorIs(t, code.Redeem(" - ", now), ErrPairingCodeInvalid)
	}

	assert.ErrorIs(t, code.Redeem(code.ToDto("").Code, now), ErrPairingCodeInvalid)
}

func TestNewPairedDeviceDomain_Metadata(t *testing.T) {
	now := time.Date(2026, 12, 12, 1, 0, 0, 0, time.UTC)
	tests := []struct {
		name         string
		deviceName   string
		platform     string
		wantName     string
		wantPlatform string
		wantErr      error
	}{
		{name: "surrounding space is dropped", deviceName: "  Phone ", platform: " android ", wantName: "Phone", wantPlatform: "android"},
		{name: "no platform: ios", deviceName: "Phone", wantName: "Phone", wantPlatform: "ios"},
		{name: "too long: cut", deviceName: strings.Repeat("n", 121), platform: strings.Repeat("p", 61),
			wantName: strings.Repeat("n", 120), wantPlatform: strings.Repeat("p", 60)},
		{name: "too long: cut before the character that does not fit whole", deviceName: strings.Repeat("n", 119) + "é",
			platform: strings.Repeat("p", 58) + "手機", wantName: strings.Repeat("n", 119), wantPlatform: strings.Repeat("p", 58)},
		{name: "too long: a last character that fits whole stays", deviceName: strings.Repeat("手", 41),
			platform: strings.Repeat("手", 21), wantName: strings.Repeat("手", 40), wantPlatform: strings.Repeat("手", 20)},
		{name: "no name: refused", deviceName: "  ", wantErr: ErrDeviceNameRequired},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			device, _, err := NewPairedDeviceDomain("dev-1", tt.deviceName, tt.platform, now)

			if tt.wantErr != nil {
				assert.ErrorIs(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.wantName, device.ToDto().Name)
			assert.Equal(t, tt.wantPlatform, device.ToDto().Platform)
		})
	}
}

func TestPairedDeviceDomain_ARevokedDevice(t *testing.T) {
	now := time.Date(2026, 12, 12, 1, 0, 0, 0, time.UTC)
	device, _, err := NewPairedDeviceDomain("dev-1", "Phone", "ios", now)
	require.NoError(t, err)
	device.Revoke(now.Add(time.Minute))

	t.Run("keeps the time it was first revoked", func(t *testing.T) {
		device.Revoke(now.Add(time.Hour))
		assert.Equal(t, now.Add(time.Minute).UnixMilli(), device.ToDto().RevokedAtUnixMilli)
	})

	t.Run("gets no new tokens", func(t *testing.T) {
		tokens, err := device.RotateTokens(now.Add(time.Hour))
		assert.ErrorIs(t, err, ErrDeviceTokenInvalid)
		assert.Equal(t, DeviceTokensVo{}, tokens)
	})
}

func TestRemoteSettingsDomain_FormatEndpoint(t *testing.T) {
	tests := []struct {
		name          string
		listenAddress string
		tls           string
		host          string
		want          string
	}{
		{name: "the default port is shown", host: "cajex.tailnet.ts.net.", want: "http://cajex.tailnet.ts.net:41643"},
		{name: "port 80 of http is left out", listenAddress: ":80", host: "cajex", want: "http://cajex"},
		{name: "port 443 of http is shown", listenAddress: ":443", host: "cajex", want: "http://cajex:443"},
		{name: "port 443 of https is left out", tls: "on", host: "cajex", want: "https://cajex"},
		{name: "another port of https is shown", listenAddress: ":9443", tls: "on", host: "cajex", want: "https://cajex:9443"},
		{name: "an IPv6 address is put in brackets", host: "fd7a::1", want: "http://[fd7a::1]:41643"},
		{name: "no host: no endpoint", host: " ", want: ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			settings, err := NewRemoteSettingsDomain(RemoteSettingsSourcesDto{ChosenListenAddress: tt.listenAddress, ChosenTLS: tt.tls})

			require.NoError(t, err)
			assert.Equal(t, tt.want, settings.FormatEndpoint(tt.host))
		})
	}
}

func TestRemoteSettingsDomain_StateDirectoryAndAuthKey(t *testing.T) {
	settings, err := NewRemoteSettingsDomain(RemoteSettingsSourcesDto{
		ChosenStateDirectory: " /chosen ", EnvironmentStateDirectory: "/environment", EnvironmentAuthKey: " key ",
	})
	require.NoError(t, err)

	assert.Equal(t, "/chosen", settings.StateDirectory())
	assert.Equal(t, "key", settings.AuthKey())
	assert.Equal(t, "/resolved", settings.WithResolvedStateDirectory("/resolved").StateDirectory())
	assert.Equal(t, "/chosen", settings.StateDirectory(), "the copy leaves the settings alone")
}

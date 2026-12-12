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
				ChosenEnabled:    "on",
				EnvEnabled:       "off",
				ChosenHostname:   "macbook-dev",
				EnvHostname:      "ignored",
				ChosenListenAddr: ":9443",
				ChosenTLS:        "on",
			},
			wantEnabled:  true,
			wantHostname: "macbook-dev",
			wantAddr:     ":9443",
			wantTLS:      true,
		},
		{
			name: "tls defaults port to 443",
			sources: RemoteSettingsSourcesDto{
				EnvEnabled: "on",
				EnvTLS:     "on",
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
			sources: RemoteSettingsSourcesDto{ChosenListenAddr: "not-a-hostport"},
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

	device, accessToken, refreshToken, err := NewPairedDeviceDomain("dev-1", "James iPhone", "ios", now)
	require.NoError(t, err)
	assert.NotEmpty(t, accessToken)
	assert.NotEmpty(t, refreshToken)
	assert.NotEqual(t, accessToken, device.ToEntity().AccessTokenHash, "entity must store token hash, never raw token")
	assert.NotEqual(t, refreshToken, device.ToEntity().RefreshTokenHash, "entity must store refresh hash, never raw token")

	require.NoError(t, device.VerifyAccessToken(accessToken, now.Add(10*time.Minute)))
	assert.ErrorIs(t, device.VerifyAccessToken("wrong-token", now.Add(10*time.Minute)), ErrDeviceTokenInvalid)
	assert.ErrorIs(t, device.VerifyAccessToken(accessToken, now.Add(2*time.Hour)), ErrDeviceTokenInvalid)

	require.NoError(t, device.VerifyRefreshToken(refreshToken, now.Add(2*time.Hour)))
	nextAccess, nextRefresh, err := device.RotateTokens(now.Add(2 * time.Hour))
	require.NoError(t, err)
	assert.NotEqual(t, accessToken, nextAccess)
	assert.NotEqual(t, refreshToken, nextRefresh)
	assert.ErrorIs(t, device.VerifyAccessToken(accessToken, now.Add(2*time.Hour+time.Minute)), ErrDeviceTokenInvalid)
	assert.ErrorIs(t, device.VerifyRefreshToken(refreshToken, now.Add(2*time.Hour+time.Minute)), ErrDeviceTokenInvalid)
	require.NoError(t, device.VerifyAccessToken(nextAccess, now.Add(2*time.Hour+time.Minute)))

	device.Revoke(now.Add(3 * time.Hour))
	assert.True(t, device.Revoked())
	assert.Empty(t, device.ToEntity().AccessTokenHash)
	assert.Empty(t, device.ToEntity().RefreshTokenHash)
	assert.ErrorIs(t, device.VerifyAccessToken(nextAccess, now.Add(3*time.Hour+time.Second)), ErrDeviceTokenInvalid)
	assert.ErrorIs(t, device.VerifyRefreshToken(nextRefresh, now.Add(3*time.Hour+time.Second)), ErrDeviceTokenInvalid)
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

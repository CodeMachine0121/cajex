package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"connectrpc.com/connect"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	remotev1 "github.com/CodeMachine0121/cajex/gen/cajex/remote/v1"
	"github.com/CodeMachine0121/cajex/gen/cajex/remote/v1/remotev1connect"
	"github.com/CodeMachine0121/cajex/internal/agentprogram"
	"github.com/CodeMachine0121/cajex/internal/daemon"
	"github.com/CodeMachine0121/cajex/internal/infrastructure/sqlite"
	"github.com/CodeMachine0121/cajex/internal/infrastructure/uds"
	"github.com/CodeMachine0121/cajex/internal/job"
	"github.com/CodeMachine0121/cajex/internal/remote"
)

func TestRegisterFeatures_RemoteAuthEndToEnd(t *testing.T) {
	homeDir := shortHome(t)
	home := daemon.NewHomeDomain(homeDir, "", "")
	store, err := sqlite.Open("file::memory:")
	require.NoError(t, err)
	t.Cleanup(func() {
		if sqlDB, err := store.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})

	guardrails, err := daemon.NewGuardrailSettingsDomain(daemon.GuardrailSettingsSourcesDto{})
	require.NoError(t, err)
	programs, err := agentprogram.NewAgentProgramSettingsDomain(agentprogram.AgentProgramSettingsSourcesDto{})
	require.NoError(t, err)
	folderTrust, err := daemon.NewFolderTrustSettingsDomain("off", "")
	require.NoError(t, err)
	jobs, err := job.NewBackgroundJobSettingsDomain("off", "", "0", "")
	require.NoError(t, err)
	worktreeFolder, _ := home.WorktreeHome("", "")
	worktreeHome, err := privateFolder{label: "worktree home", path: worktreeFolder, ownerOnly: true}.MakeResolved()
	require.NoError(t, err)

	served, err := registerFeatures(store, featureSettings{
		Version: "test", Jobs: jobs, Home: home, ProgramPath: "/bin/true",
		Guardrails: guardrails, ShellProgram: "/bin/sh", Programs: programs,
		FolderTrust: folderTrust, WorktreeHome: worktreeHome,
	})
	require.NoError(t, err)

	postConnect := func(path string, body map[string]any, bearer string) *httptest.ResponseRecorder {
		payload, err := json.Marshal(body)
		require.NoError(t, err)
		req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(payload))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Connect-Protocol-Version", "1")
		if bearer != "" {
			req.Header.Set("Authorization", "Bearer "+bearer)
		}
		rec := httptest.NewRecorder()
		served.RemoteHandler.ServeHTTP(rec, req)
		return rec
	}

	// 1. Unpaired remote caller can reach HealthService.Check.
	healthRec := postConnect("/cajex.health.v1.HealthService/Check", map[string]any{}, "")
	assert.Equal(t, http.StatusOK, healthRec.Code)

	// 2. Unpaired remote caller is refused protected business RPCs.
	for _, protectedPath := range []string{
		"/cajex.project.v1.ProjectService/ListProjects",
		"/cajex.agent.v1.AgentService/ListAgents",
	} {
		unauthRec := postConnect(protectedPath, map[string]any{}, "")
		assert.Equal(t, http.StatusUnauthorized, unauthRec.Code, protectedPath)
		assert.Contains(t, unauthRec.Body.String(), connect.CodeUnauthenticated.String())
	}

	// 3. Remote caller cannot mint pairing codes or toggle remote runtime (local Developer only).
	for _, forbiddenPath := range []string{
		"/cajex.remote.v1.RemoteService/CreatePairingCode",
		"/cajex.remote.v1.RemoteService/EnableRemote",
		"/cajex.remote.v1.RemoteService/DisableRemote",
	} {
		rec := postConnect(forbiddenPath, map[string]any{}, "")
		assert.Equal(t, http.StatusForbidden, rec.Code, forbiddenPath)
	}

	// 4. Local Developer mints a one-time 6-digit pairing code via RemoteUseCase (equivalent to UDS CLI).
	codeDto, err := served.RemoteUseCase.CreatePairingCode(context.Background(), 300)
	require.NoError(t, err)
	assert.Regexp(t, regexp.MustCompile(`^\d{3}-\d{3}$`), codeDto.Code)

	// 5. iPhone App redeems the one-time code over the remote listener.
	pairRec := postConnect("/cajex.remote.v1.RemoteService/PairDevice", map[string]any{
		"code":           codeDto.Code,
		"deviceName":     "James iPhone",
		"devicePlatform": "ios",
	}, "")
	require.Equal(t, http.StatusOK, pairRec.Code, pairRec.Body.String())

	var pairResp struct {
		Device struct {
			DeviceId string `json:"deviceId"`
		} `json:"device"`
		AccessToken  string `json:"accessToken"`
		RefreshToken string `json:"refreshToken"`
	}
	require.NoError(t, json.Unmarshal(pairRec.Body.Bytes(), &pairResp))
	require.NotEmpty(t, pairResp.AccessToken)
	require.NotEmpty(t, pairResp.RefreshToken)
	require.NotEmpty(t, pairResp.Device.DeviceId)

	// 6. Paired iPhone App can now call protected business RPCs (ListProjects, ListAgents).
	listAuthedRec := postConnect("/cajex.project.v1.ProjectService/ListProjects", map[string]any{}, pairResp.AccessToken)
	assert.Equal(t, http.StatusOK, listAuthedRec.Code, listAuthedRec.Body.String())

	agentsAuthedRec := postConnect("/cajex.agent.v1.AgentService/ListAgents", map[string]any{}, pairResp.AccessToken)
	assert.Equal(t, http.StatusOK, agentsAuthedRec.Code, agentsAuthedRec.Body.String())

	// Even with a valid paired device bearer token, remote callers cannot reach non-allowlisted admin/shell/agent-tool RPCs.
	for _, forbiddenPath := range []string{
		"/cajex.remote.v1.RemoteService/CreatePairingCode",
		"/cajex.remote.v1.RemoteService/EnableRemote",
		"/cajex.remote.v1.RemoteService/DisableRemote",
		"/cajex.remote.v1.RemoteService/ListPairedDevices",
		"/cajex.remote.v1.RemoteService/RevokeAllPairedDevices",
		"/cajex.shell.v1.ShellService/OpenShell",
		"/cajex.shell.v1.ShellService/ListShells",
		"/cajex.agentprogram.v1.AgentProgramService/ListAgentPrograms",
		"/cajex.orchestrator.v1.OrchestratorService/ListAgents",
		"/cajex.project.v1.ProjectService/RegisterProject",
		"/cajex.project.v1.ProjectService/UnregisterProject",
		"/cajex.worktree.v1.WorktreeService/CreateWorktree",
	} {
		rec := postConnect(forbiddenPath, map[string]any{}, pairResp.AccessToken)
		assert.Equal(t, http.StatusForbidden, rec.Code, forbiddenPath)
	}

	// Paired device A cannot revoke another device B over the remote channel.
	revokeOtherRec := postConnect("/cajex.remote.v1.RemoteService/RevokePairedDevice", map[string]any{
		"deviceId": "other-device-id",
	}, pairResp.AccessToken)
	assert.Equal(t, http.StatusForbidden, revokeOtherRec.Code)

	// Remote GetRemoteStatus omits local host filesystem StateDirectory.
	statusRec := postConnect("/cajex.remote.v1.RemoteService/GetRemoteStatus", map[string]any{}, pairResp.AccessToken)
	require.Equal(t, http.StatusOK, statusRec.Code)
	var statusResp struct {
		StateDirectory string `json:"stateDirectory"`
	}
	require.NoError(t, json.Unmarshal(statusRec.Body.Bytes(), &statusResp))
	assert.Empty(t, statusResp.StateDirectory)

	// 7. Refreshing rotates tokens; old access token is rejected, new access token works.
	refreshRec := postConnect("/cajex.remote.v1.RemoteService/RefreshDeviceToken", map[string]any{
		"refreshToken": pairResp.RefreshToken,
	}, "")
	require.Equal(t, http.StatusOK, refreshRec.Code, refreshRec.Body.String())

	var refreshResp struct {
		AccessToken  string `json:"accessToken"`
		RefreshToken string `json:"refreshToken"`
	}
	require.NoError(t, json.Unmarshal(refreshRec.Body.Bytes(), &refreshResp))
	require.NotEqual(t, pairResp.AccessToken, refreshResp.AccessToken)

	oldTokenRec := postConnect("/cajex.project.v1.ProjectService/ListProjects", map[string]any{}, pairResp.AccessToken)
	assert.Equal(t, http.StatusUnauthorized, oldTokenRec.Code)

	newTokenRec := postConnect("/cajex.project.v1.ProjectService/ListProjects", map[string]any{}, refreshResp.AccessToken)
	assert.Equal(t, http.StatusOK, newTokenRec.Code)

	// 8. Revoking the paired device immediately blocks further operations and token refresh.
	_, err = served.RemoteUseCase.RevokePairedDevice(context.Background(), pairResp.Device.DeviceId)
	require.NoError(t, err)

	revokedRec := postConnect("/cajex.project.v1.ProjectService/ListProjects", map[string]any{}, refreshResp.AccessToken)
	assert.Equal(t, http.StatusUnauthorized, revokedRec.Code)

	revokedRefreshRec := postConnect("/cajex.remote.v1.RemoteService/RefreshDeviceToken", map[string]any{
		"refreshToken": refreshResp.RefreshToken,
	}, "")
	assert.Equal(t, http.StatusUnauthorized, revokedRefreshRec.Code)
}

// A device paired before names were cut at whole characters may be stored with half a character at the end, which no
// answer could carry.
func TestRegisterFeatures_ADeviceStoredWithHalfACharacterIsShownWithoutIt(t *testing.T) {
	homeDir := shortHome(t)
	store, err := sqlite.Open("file::memory:")
	require.NoError(t, err)
	t.Cleanup(func() {
		if connection, err := store.DB(); err == nil {
			_ = connection.Close()
		}
	})
	guardrails, err := daemon.NewGuardrailSettingsDomain(daemon.GuardrailSettingsSourcesDto{})
	require.NoError(t, err)
	programs, err := agentprogram.NewAgentProgramSettingsDomain(agentprogram.AgentProgramSettingsSourcesDto{})
	require.NoError(t, err)
	folderTrust, err := daemon.NewFolderTrustSettingsDomain("off", "")
	require.NoError(t, err)
	jobs, err := job.NewBackgroundJobSettingsDomain("off", "", "0", "")
	require.NoError(t, err)
	served, err := registerFeatures(store, featureSettings{
		Version: "test", Jobs: jobs, Home: daemon.NewHomeDomain(homeDir, "", ""), ProgramPath: "/bin/true",
		Guardrails: guardrails, ShellProgram: "/bin/sh", Programs: programs, FolderTrust: folderTrust, WorktreeHome: filepath.Join(homeDir, "worktrees"),
	})
	require.NoError(t, err)
	devices, err := sqlite.NewPairedDeviceRepository(store)
	require.NoError(t, err)
	ctx, stopServing := context.WithCancel(context.Background())
	t.Cleanup(stopServing)
	later := time.Now().Add(time.Hour).UnixMilli()
	require.NoError(t, devices.Create(ctx, remote.PairedDevice{
		DeviceID: "dev-1", Name: "Phone \xe6\x89", Platform: "ios \xc3", PairedAtUnixMilli: 1,
		AccessTokenHash: remote.RawSecretVo{Value: "access"}.SHA256Hex(), AccessTokenExpiresAtUnixMilli: later,
		RefreshTokenHash: remote.RawSecretVo{Value: "refresh"}.SHA256Hex(), RefreshTokenExpiresAtUnixMilli: later,
	}))
	listener, err := uds.Listen(filepath.Join(homeDir, "cajex.sock"), filepath.Join(homeDir, "test.lock"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = listener.Close() })
	go func() { _ = uds.Serve(ctx, listener.NetListener(), served.Handler, served.ConnContext) }()
	local := remotev1connect.NewRemoteServiceClient(uds.NewHTTPClient(filepath.Join(homeDir, "cajex.sock")), "http://cajex")
	remoteServer := httptest.NewServer(served.RemoteHandler)
	t.Cleanup(remoteServer.Close)
	phone := remotev1connect.NewRemoteServiceClient(remoteServer.Client(), remoteServer.URL)
	assertWhole := func(t *testing.T, device *remotev1.PairedDevice) {
		assert.Equal(t, "dev-1", device.GetDeviceId())
		assert.Equal(t, "Phone ", device.GetName())
		assert.Equal(t, "ios ", device.GetPlatform())
	}

	t.Run("the status the device asks for", func(t *testing.T) {
		request := connect.NewRequest(&remotev1.GetRemoteStatusRequest{})
		request.Header().Set("Authorization", "Bearer access")
		status, err := phone.GetRemoteStatus(ctx, request)
		require.NoError(t, err)
		assertWhole(t, status.Msg.GetCurrentDevice())
	})
	t.Run("the refresh of its tokens", func(t *testing.T) {
		refreshed, err := phone.RefreshDeviceToken(ctx, connect.NewRequest(&remotev1.RefreshDeviceTokenRequest{RefreshToken: "refresh"}))
		require.NoError(t, err)
		assertWhole(t, refreshed.Msg.GetDevice())
	})
	t.Run("the list of the Developer", func(t *testing.T) {
		listed, err := local.ListPairedDevices(ctx, connect.NewRequest(&remotev1.ListPairedDevicesRequest{}))
		require.NoError(t, err)
		require.Len(t, listed.Msg.GetDevices(), 1)
		assertWhole(t, listed.Msg.GetDevices()[0])
	})
	t.Run("cajex remote devices", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		code := runRemote([]string{"devices", "--home", homeDir}, &stdout, &stderr)
		assert.Equal(t, 0, code, stderr.String())
		assert.Contains(t, stdout.String(), "dev-1")
	})
	t.Run("its revocation", func(t *testing.T) {
		revoked, err := local.RevokePairedDevice(ctx, connect.NewRequest(&remotev1.RevokePairedDeviceRequest{DeviceId: "dev-1"}))
		require.NoError(t, err)
		assertWhole(t, revoked.Msg.GetDevice())
		assert.True(t, revoked.Msg.GetDevice().GetRevoked())
	})
}

type pipeAddr string

func (a pipeAddr) Network() string { return "pipe" }
func (a pipeAddr) String() string  { return string(a) }

type pipeListener struct {
	addr     pipeAddr
	conns    chan net.Conn
	closed   chan struct{}
	mu       sync.Mutex
	isClosed bool
}

func newPipeListener(addr string) *pipeListener {
	return &pipeListener{
		addr:   pipeAddr(addr),
		conns:  make(chan net.Conn, 8),
		closed: make(chan struct{}),
	}
}

func (l *pipeListener) Accept() (net.Conn, error) {
	select {
	case <-l.closed:
		return nil, net.ErrClosed
	default:
	}
	select {
	case conn := <-l.conns:
		return conn, nil
	case <-l.closed:
		return nil, net.ErrClosed
	}
}

func (l *pipeListener) Close() error {
	l.mu.Lock()
	if l.isClosed {
		l.mu.Unlock()
		return nil
	}
	l.isClosed = true
	close(l.closed)
	for {
		select {
		case conn := <-l.conns:
			_ = conn.Close()
		default:
			l.mu.Unlock()
			return nil
		}
	}
}

func (l *pipeListener) Addr() net.Addr { return l.addr }

func (l *pipeListener) DialContext(ctx context.Context, _, _ string) (net.Conn, error) {
	l.mu.Lock()
	if l.isClosed {
		l.mu.Unlock()
		return nil, net.ErrClosed
	}
	serverConn, clientConn := net.Pipe()
	select {
	case l.conns <- serverConn:
		l.mu.Unlock()
		return clientConn, nil
	case <-ctx.Done():
		l.mu.Unlock()
		_ = serverConn.Close()
		_ = clientConn.Close()
		return nil, ctx.Err()
	}
}

type fakeRemoteListener struct {
	netListener *pipeListener
	status      remote.RemoteEndpointVo
	closed      atomic.Bool
}

func (f *fakeRemoteListener) NetListener() net.Listener { return f.netListener }

func (f *fakeRemoteListener) EndpointStatus() remote.RemoteEndpointVo {
	if f.closed.Load() {
		return remote.RemoteEndpointVo{}
	}
	return f.status
}

func (f *fakeRemoteListener) Close() error {
	f.closed.Store(true)
	return f.netListener.Close()
}

type fakeRemoteListenerProxy struct {
	mu           sync.Mutex
	listenCalls  int
	stateDirs    []string
	lastListener *fakeRemoteListener
}

func (p *fakeRemoteListenerProxy) Listen(_ context.Context, settings remote.RemoteSettingsDomain) (remote.IRemoteListener, error) {
	pl := newPipeListener("cajex.tailnet.ts.net:41643")
	listener := &fakeRemoteListener{
		netListener: pl,
		status: remote.RemoteEndpointVo{
			Enabled:        true,
			Hostname:       settings.Hostname(),
			StateDirectory: settings.StateDirectory(),
			ListenAddress:  settings.ListenAddress(),
			TailscaleIPs:   []string{"100.64.0.42"},
			MagicDNSName:   "cajex.tailnet.ts.net",
			Endpoint:       "http://cajex.tailnet.ts.net:41643",
		},
	}
	p.mu.Lock()
	p.listenCalls++
	p.stateDirs = append(p.stateDirs, settings.StateDirectory())
	p.lastListener = listener
	p.mu.Unlock()
	return listener, nil
}

func TestRemoteRuntimeController_DynamicToggle(t *testing.T) {
	homeDir := shortHome(t)
	home := daemon.NewHomeDomain(homeDir, "", "")
	store, err := sqlite.Open("file::memory:")
	require.NoError(t, err)
	t.Cleanup(func() {
		if sqlDB, err := store.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})

	guardrails, err := daemon.NewGuardrailSettingsDomain(daemon.GuardrailSettingsSourcesDto{})
	require.NoError(t, err)
	programs, err := agentprogram.NewAgentProgramSettingsDomain(agentprogram.AgentProgramSettingsSourcesDto{})
	require.NoError(t, err)
	folderTrust, err := daemon.NewFolderTrustSettingsDomain("off", "")
	require.NoError(t, err)
	jobs, err := job.NewBackgroundJobSettingsDomain("off", "", "0", "")
	require.NoError(t, err)
	worktreeFolder, _ := home.WorktreeHome("", "")
	worktreeHome, err := privateFolder{label: "worktree home", path: worktreeFolder, ownerOnly: true}.MakeResolved()
	require.NoError(t, err)
	remoteSettings, err := remote.NewRemoteSettingsDomain(remote.RemoteSettingsSourcesDto{})
	require.NoError(t, err)

	served, err := registerFeatures(store, featureSettings{
		Version: "test", Jobs: jobs, Home: home, ProgramPath: "/bin/true",
		Guardrails: guardrails, ShellProgram: "/bin/sh", Programs: programs,
		FolderTrust: folderTrust, WorktreeHome: worktreeHome,
	})
	require.NoError(t, err)

	proxy := &fakeRemoteListenerProxy{}
	var logged lockedBuffer
	logger := slog.New(slog.NewTextHandler(&logged, nil))
	controller := newRemoteRuntimeController(home, remoteSettings, proxy, served.RemoteHandler, logger, func() {
		served.RemoteUseCase.SetEndpointReader(nil)
	})
	served.RemoteUseCase.SetRuntimeController(controller)
	t.Cleanup(func() { _ = controller.Disable(context.Background()) })

	ctx := context.Background()

	// Initially disabled; Disable when already off is a safe no-op.
	assert.False(t, served.RemoteUseCase.Status(nil).Endpoint.Enabled)
	disabledFirst, err := served.RemoteUseCase.DisableRemote(ctx)
	require.NoError(t, err)
	assert.False(t, disabledFirst.Endpoint.Enabled)

	// Enable starts listener, creates owner-only <home>/tailscale state dir, and serves RemoteHandler.
	enabled, err := served.RemoteUseCase.EnableRemote(ctx)
	require.NoError(t, err)
	assert.True(t, enabled.Endpoint.Enabled)
	assert.Equal(t, "cajex.tailnet.ts.net", enabled.Endpoint.MagicDNSName)
	require.NotEmpty(t, enabled.Endpoint.Endpoint)

	expectedStateDir, err := filepath.EvalSymlinks(filepath.Join(homeDir, "tailscale"))
	require.NoError(t, err)
	assert.Equal(t, expectedStateDir, enabled.Endpoint.StateDirectory)
	assert.Contains(t, logged.String(), " state_directory="+expectedStateDir)
	assert.NotContains(t, logged.String(), "state_dir=")
	info, err := os.Stat(expectedStateDir)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o700), info.Mode().Perm())

	// Remote HTTP server answers HealthService.Check over the dynamically enabled listener.
	httpClient := &http.Client{Transport: &http.Transport{
		DisableKeepAlives: true,
		DialContext:       proxy.lastListener.netListener.DialContext,
	}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, enabled.Endpoint.Endpoint+"/cajex.health.v1.HealthService/Check", bytes.NewReader([]byte("{}")))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Connect-Protocol-Version", "1")
	resp, err := httpClient.Do(req)
	require.NoError(t, err)
	_, _ = io.Copy(io.Discard, resp.Body)
	_ = resp.Body.Close()
	assert.Equal(t, http.StatusOK, resp.StatusCode)

	// Calling EnableRemote again while enabled is idempotent (no duplicate tsnet node).
	enabledAgain, err := served.RemoteUseCase.EnableRemote(ctx)
	require.NoError(t, err)
	assert.Equal(t, enabled.Endpoint.Endpoint, enabledAgain.Endpoint.Endpoint)
	assert.Equal(t, 1, proxy.listenCalls)

	firstListener := proxy.lastListener

	// Disable drains only the remote HTTP server and closes the listener.
	disabled, err := served.RemoteUseCase.DisableRemote(ctx)
	require.NoError(t, err)
	assert.False(t, disabled.Endpoint.Enabled)
	assert.True(t, firstListener.closed.Load())
	assert.False(t, served.RemoteUseCase.Status(nil).Endpoint.Enabled)

	// Subsequent request on the stopped listener fails.
	reqAfterDisable, err := http.NewRequestWithContext(ctx, http.MethodPost, enabled.Endpoint.Endpoint+"/cajex.health.v1.HealthService/Check", bytes.NewReader([]byte("{}")))
	require.NoError(t, err)
	respAfterDisable, err := httpClient.Do(reqAfterDisable)
	if respAfterDisable != nil {
		_ = respAfterDisable.Body.Close()
	}
	assert.Error(t, err)

	// Re-enabling reuses the exact same persistent state directory.
	reEnabled, err := served.RemoteUseCase.EnableRemote(ctx)
	require.NoError(t, err)
	assert.True(t, reEnabled.Endpoint.Enabled)
	assert.Equal(t, 2, proxy.listenCalls)
	assert.Equal(t, proxy.stateDirs[0], proxy.stateDirs[1])
}

func TestRemoteAllowList_EnumeratesEveryServiceProcedure(t *testing.T) {
	policy := remote.NewRemoteAccessPolicyDomain(remotePublicProcedures, remoteAllowedProcedures)

	tests := []struct {
		procedure string
		want      remote.RemoteAccessVerdict
	}{
		// Public
		{"/cajex.health.v1.HealthService/Check", remote.RemoteAccessPublic},
		{"/cajex.remote.v1.RemoteService/PairDevice", remote.RemoteAccessPublic},
		{"/cajex.remote.v1.RemoteService/RefreshDeviceToken", remote.RemoteAccessPublic},
		// RemoteService protected vs forbidden
		{"/cajex.remote.v1.RemoteService/GetRemoteStatus", remote.RemoteAccessRequireDeviceToken},
		{"/cajex.remote.v1.RemoteService/RevokePairedDevice", remote.RemoteAccessRequireDeviceToken},
		{"/cajex.remote.v1.RemoteService/CreatePairingCode", remote.RemoteAccessForbidden},
		{"/cajex.remote.v1.RemoteService/EnableRemote", remote.RemoteAccessForbidden},
		{"/cajex.remote.v1.RemoteService/DisableRemote", remote.RemoteAccessForbidden},
		{"/cajex.remote.v1.RemoteService/ListPairedDevices", remote.RemoteAccessForbidden},
		{"/cajex.remote.v1.RemoteService/RevokeAllPairedDevices", remote.RemoteAccessForbidden},
		// ProjectService
		{"/cajex.project.v1.ProjectService/ListProjects", remote.RemoteAccessRequireDeviceToken},
		{"/cajex.project.v1.ProjectService/GetProject", remote.RemoteAccessRequireDeviceToken},
		{"/cajex.project.v1.ProjectService/OpenProject", remote.RemoteAccessRequireDeviceToken},
		{"/cajex.project.v1.ProjectService/CloseProject", remote.RemoteAccessRequireDeviceToken},
		{"/cajex.project.v1.ProjectService/ListProjectRepositories", remote.RemoteAccessRequireDeviceToken},
		{"/cajex.project.v1.ProjectService/RegisterProject", remote.RemoteAccessForbidden},
		{"/cajex.project.v1.ProjectService/UnregisterProject", remote.RemoteAccessForbidden},
		// AgentService
		{"/cajex.agent.v1.AgentService/ListAgents", remote.RemoteAccessRequireDeviceToken},
		{"/cajex.agent.v1.AgentService/GetAgent", remote.RemoteAccessRequireDeviceToken},
		{"/cajex.agent.v1.AgentService/StartAgent", remote.RemoteAccessRequireDeviceToken},
		{"/cajex.agent.v1.AgentService/StopAgent", remote.RemoteAccessRequireDeviceToken},
		{"/cajex.agent.v1.AgentService/SendInput", remote.RemoteAccessRequireDeviceToken},
		{"/cajex.agent.v1.AgentService/ResizeAgent", remote.RemoteAccessRequireDeviceToken},
		{"/cajex.agent.v1.AgentService/StreamOutput", remote.RemoteAccessRequireDeviceToken},
		{"/cajex.agent.v1.AgentService/FreezeProjects", remote.RemoteAccessRequireDeviceToken},
		{"/cajex.agent.v1.AgentService/ThawProjects", remote.RemoteAccessRequireDeviceToken},
		// WorktreeService
		{"/cajex.worktree.v1.WorktreeService/ListWorktrees", remote.RemoteAccessRequireDeviceToken},
		{"/cajex.worktree.v1.WorktreeService/DiffWorktree", remote.RemoteAccessRequireDeviceToken},
		{"/cajex.worktree.v1.WorktreeService/MergeWorktree", remote.RemoteAccessRequireDeviceToken},
		{"/cajex.worktree.v1.WorktreeService/RemoveWorktree", remote.RemoteAccessRequireDeviceToken},
		{"/cajex.worktree.v1.WorktreeService/CreateWorktree", remote.RemoteAccessForbidden},
		// ChangeService
		{"/cajex.change.v1.ChangeService/ListChanges", remote.RemoteAccessRequireDeviceToken},
		{"/cajex.change.v1.ChangeService/GetFileChange", remote.RemoteAccessRequireDeviceToken},
		{"/cajex.change.v1.ChangeService/GetUnchangedLines", remote.RemoteAccessRequireDeviceToken},
		{"/cajex.change.v1.ChangeService/MarkViewed", remote.RemoteAccessRequireDeviceToken},
		{"/cajex.change.v1.ChangeService/UnmarkViewed", remote.RemoteAccessRequireDeviceToken},
		// DaemonService (explicitly part of mobile spec §5 with double-confirmation)
		{"/cajex.daemon.v1.DaemonService/StopDaemon", remote.RemoteAccessRequireDeviceToken},
		// Forbidden services (Shell, AgentProgram, Orchestrator, Message)
		{"/cajex.shell.v1.ShellService/OpenShell", remote.RemoteAccessForbidden},
		{"/cajex.shell.v1.ShellService/ListShells", remote.RemoteAccessForbidden},
		{"/cajex.shell.v1.ShellService/SendShellInput", remote.RemoteAccessForbidden},
		{"/cajex.agentprogram.v1.AgentProgramService/ListAgentPrograms", remote.RemoteAccessForbidden},
		{"/cajex.orchestrator.v1.OrchestratorService/SpawnAgent", remote.RemoteAccessForbidden},
		{"/cajex.orchestrator.v1.OrchestratorService/ListAgents", remote.RemoteAccessForbidden},
		{"/cajex.orchestrator.v1.MessageService/ListMessages", remote.RemoteAccessForbidden},
		{"/cajex.unknown.v1.FutureService/AnyMethod", remote.RemoteAccessForbidden},
	}

	for _, tt := range tests {
		t.Run(tt.procedure, func(t *testing.T) {
			assert.Equal(t, tt.want, policy.Decide(tt.procedure))
		})
	}
}

package remote

import (
	"context"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"connectrpc.com/connect"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"

	remotev1 "github.com/CodeMachine0121/cajex/gen/cajex/remote/v1"
	"github.com/CodeMachine0121/cajex/gen/cajex/remote/v1/remotev1connect"
	"github.com/CodeMachine0121/cajex/internal/authorization"
)

func TestRemoteCallerGuard_EnforcesDeviceTokenAndPolicy(t *testing.T) {
	policy := NewRemoteAccessPolicyDomain(
		[]string{
			"/cajex.health.v1.HealthService/Check",
			"/cajex.remote.v1.RemoteService/PairDevice",
			"/cajex.remote.v1.RemoteService/RefreshDeviceToken",
		},
		[]string{
			"/cajex.project.v1.ProjectService/ListProjects",
			"/cajex.remote.v1.RemoteService/GetRemoteStatus",
			"/cajex.remote.v1.RemoteService/RevokePairedDevice",
		},
	)

	t.Run("public health check passes without token", func(t *testing.T) {
		auth := new(MockDeviceTokenAuthenticator)
		guard := NewRemoteCallerGuard(auth, policy)

		reached := false
		handler := guard.Wrap(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			reached = true
			assert.Equal(t, authorization.CallerSourceRemoteDevice, authorization.CallerFromContext(r.Context()).Source)
			w.WriteHeader(http.StatusOK)
		}))

		req := httptest.NewRequest(http.MethodPost, "/cajex.health.v1.HealthService/Check", nil)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)

		assert.True(t, reached)
		assert.Equal(t, http.StatusOK, rec.Code)
	})

	t.Run("protected RPC without token is refused as unauthenticated", func(t *testing.T) {
		auth := new(MockDeviceTokenAuthenticator)
		auth.On("AuthenticateAccessToken", mock.Anything, "").Return(PairedDeviceDto{}, ErrDeviceTokenInvalid).Once()
		guard := NewRemoteCallerGuard(auth, policy)

		reached := false
		handler := guard.Wrap(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			reached = true
			w.WriteHeader(http.StatusOK)
		}))

		req := httptest.NewRequest(http.MethodPost, "/cajex.project.v1.ProjectService/ListProjects", nil)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Connect-Protocol-Version", "1")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)

		assert.False(t, reached)
		assert.Equal(t, http.StatusUnauthorized, rec.Code)
		assert.Contains(t, rec.Body.String(), connect.CodeUnauthenticated.String())
		auth.AssertExpectations(t)
	})

	t.Run("protected RPC with valid device token passes with Developer remote caller and device context", func(t *testing.T) {
		auth := new(MockDeviceTokenAuthenticator)
		expectedDevice := PairedDeviceDto{DeviceID: "dev-123", Name: "James iPhone", Platform: "ios"}
		auth.On("AuthenticateAccessToken", mock.Anything, "cjx_at_valid").Return(expectedDevice, nil).Once()
		guard := NewRemoteCallerGuard(auth, policy)

		var gotCaller authorization.CallerVo
		var gotDevice PairedDeviceDto
		var hasDevice bool
		handler := guard.Wrap(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			gotCaller = authorization.CallerFromContext(r.Context())
			gotDevice, hasDevice = RemoteDeviceFromContext(r.Context())
			w.WriteHeader(http.StatusOK)
		}))

		req := httptest.NewRequest(http.MethodPost, "/cajex.project.v1.ProjectService/ListProjects", nil)
		req.Header.Set("Authorization", "Bearer cjx_at_valid")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)

		require.Equal(t, http.StatusOK, rec.Code)
		assert.Equal(t, authorization.CallerKindDeveloper, gotCaller.Kind)
		assert.Equal(t, authorization.CallerSourceRemoteDevice, gotCaller.Source)
		assert.True(t, hasDevice)
		assert.Equal(t, expectedDevice, gotDevice)
		auth.AssertExpectations(t)
	})

	t.Run("forbidden local-only procedures are refused even with valid token", func(t *testing.T) {
		auth := new(MockDeviceTokenAuthenticator)
		guard := NewRemoteCallerGuard(auth, policy)

		for _, path := range []string{
			"/cajex.remote.v1.RemoteService/CreatePairingCode",
			"/cajex.remote.v1.RemoteService/EnableRemote",
			"/cajex.remote.v1.RemoteService/DisableRemote",
			"/cajex.remote.v1.RemoteService/ListPairedDevices",
			"/cajex.remote.v1.RemoteService/RevokeAllPairedDevices",
			"/cajex.orchestrator.v1.OrchestratorService/SpawnAgent",
			"/cajex.shell.v1.ShellService/OpenShell",
		} {
			req := httptest.NewRequest(http.MethodPost, path, nil)
			req.Header.Set("Authorization", "Bearer cjx_at_valid")
			rec := httptest.NewRecorder()
			guard.Wrap(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
				t.Fatalf("handler must not be reached for %s", path)
			})).ServeHTTP(rec, req)

			assert.Equal(t, http.StatusForbidden, rec.Code)
		}
		auth.AssertExpectations(t)
	})

	t.Run("remote caller defense-in-depth: admin RPCs refused, RevokePairedDevice is self-only, StateDirectory omitted", func(t *testing.T) {
		reader := new(MockRemoteEndpointReader)
		reader.On("EndpointStatus").Return(RemoteEndpointVo{
			Enabled:        true,
			Hostname:       "cajex",
			StateDirectory: "/Users/dev/.cajex/tailscale",
			Endpoint:       "http://cajex.tailnet.ts.net:41643",
		})
		handler := &Handler{useCase: NewRemoteUseCase(new(MockPairedDeviceRepository), reader, nil)}
		ctx := authorization.ContextWithCaller(context.Background(), authorization.CallerVo{
			Kind:   authorization.CallerKindDeveloper,
			Source: authorization.CallerSourceRemoteDevice,
		})
		ctx = ContextWithRemoteDevice(ctx, PairedDeviceDto{DeviceID: "dev-self", Name: "Self iPhone"})

		_, err := handler.CreatePairingCode(ctx, connect.NewRequest(&remotev1.CreatePairingCodeRequest{}))
		assert.ErrorIs(t, err, ErrLocalDeveloperRequired)

		_, err = handler.EnableRemote(ctx, connect.NewRequest(&remotev1.EnableRemoteRequest{}))
		assert.ErrorIs(t, err, ErrLocalDeveloperRequired)

		_, err = handler.DisableRemote(ctx, connect.NewRequest(&remotev1.DisableRemoteRequest{}))
		assert.ErrorIs(t, err, ErrLocalDeveloperRequired)

		_, err = handler.ListPairedDevices(ctx, connect.NewRequest(&remotev1.ListPairedDevicesRequest{}))
		assert.ErrorIs(t, err, ErrLocalDeveloperRequired)

		_, err = handler.RevokeAllPairedDevices(ctx, connect.NewRequest(&remotev1.RevokeAllPairedDevicesRequest{}))
		assert.ErrorIs(t, err, ErrLocalDeveloperRequired)

		_, err = handler.RevokePairedDevice(ctx, connect.NewRequest(&remotev1.RevokePairedDeviceRequest{DeviceId: "dev-other"}))
		assert.ErrorIs(t, err, ErrLocalDeveloperRequired)

		statusResp, err := handler.GetRemoteStatus(ctx, connect.NewRequest(&remotev1.GetRemoteStatusRequest{}))
		require.NoError(t, err)
		assert.Empty(t, statusResp.Msg.GetStateDirectory(), "remote callers must not see host filesystem paths")
		assert.Equal(t, "http://cajex.tailnet.ts.net:41643", statusResp.Msg.GetEndpoint())
	})

	t.Run("EnableRemote and DisableRemote succeed for local Developer", func(t *testing.T) {
		controller := new(MockRemoteRuntimeController)
		reader := new(MockRemoteEndpointReader)
		reader.On("EndpointStatus").Return(RemoteEndpointVo{
			Enabled:  true,
			Hostname: "cajex",
			Endpoint: "http://cajex.tailnet.ts.net:41643",
			AuthURL:  "https://login.tailscale.com/a/xyz",
		})
		controller.On("Enable", mock.Anything).Return(reader, nil).Once()
		controller.On("Disable", mock.Anything).Return(nil).Once()

		useCase := NewRemoteUseCase(new(MockPairedDeviceRepository), nil, nil)
		useCase.SetRuntimeController(controller)
		handler := &Handler{useCase: useCase}
		localCtx := authorization.ContextWithCaller(context.Background(), authorization.CallerVo{
			Kind: authorization.CallerKindDeveloper,
		})

		enabledResp, err := handler.EnableRemote(localCtx, connect.NewRequest(&remotev1.EnableRemoteRequest{}))
		require.NoError(t, err)
		assert.True(t, enabledResp.Msg.GetStatus().GetEnabled())
		assert.Equal(t, "http://cajex.tailnet.ts.net:41643", enabledResp.Msg.GetStatus().GetEndpoint())
		assert.Equal(t, "https://login.tailscale.com/a/xyz", enabledResp.Msg.GetStatus().GetAuthUrl())

		disabledResp, err := handler.DisableRemote(localCtx, connect.NewRequest(&remotev1.DisableRemoteRequest{}))
		require.NoError(t, err)
		assert.False(t, disabledResp.Msg.GetStatus().GetEnabled())

		controller.AssertExpectations(t)
	})
}

func TestRemoteCallerGuard_AFailingTokenCheckIsAnInternalError(t *testing.T) {
	policy := NewRemoteAccessPolicyDomain(nil, []string{"/cajex.project.v1.ProjectService/ListProjects"})
	tests := []struct {
		name        string
		contentType string
		wantInBody  string
	}{
		{name: "Connect-RPC request", contentType: "application/json", wantInBody: connect.CodeInternal.String()},
		{name: "plain HTTP request", contentType: "text/plain", wantInBody: "internal error"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			authenticator := new(MockDeviceTokenAuthenticator)
			authenticator.On("AuthenticateAccessToken", mock.Anything, "cjx_at_valid").Return(PairedDeviceDto{}, errStore).Once()
			request := httptest.NewRequest(http.MethodPost, "/cajex.project.v1.ProjectService/ListProjects", nil)
			request.Header.Set("Content-Type", tt.contentType)
			request.Header.Set("Authorization", "Bearer cjx_at_valid")
			recorder := httptest.NewRecorder()

			NewRemoteCallerGuard(authenticator, policy).Wrap(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
				t.Fatal("the call must not be let through")
			})).ServeHTTP(recorder, request)

			assert.Equal(t, http.StatusInternalServerError, recorder.Code)
			assert.Contains(t, recorder.Body.String(), tt.wantInBody)
			assert.NotContains(t, recorder.Body.String(), errStore.Error(), "the cause stays in the log")
			authenticator.AssertExpectations(t)
		})
	}
}

func TestRemoteCallerGuard_PlainHTTPWithoutTokenIsUnauthorized(t *testing.T) {
	authenticator := new(MockDeviceTokenAuthenticator)
	authenticator.On("AuthenticateAccessToken", mock.Anything, "").Return(PairedDeviceDto{}, ErrDeviceTokenInvalid).Once()
	policy := NewRemoteAccessPolicyDomain(nil, []string{"/cajex.project.v1.ProjectService/ListProjects"})
	request := httptest.NewRequest(http.MethodPost, "/cajex.project.v1.ProjectService/ListProjects", nil)
	request.Header.Set("Authorization", "Basic cjx_at_valid")
	recorder := httptest.NewRecorder()

	NewRemoteCallerGuard(authenticator, policy).Wrap(http.NotFoundHandler()).ServeHTTP(recorder, request)

	assert.Equal(t, http.StatusUnauthorized, recorder.Code)
	authenticator.AssertExpectations(t)
}

func TestRegister_ServesRemoteServiceToTheLocalDeveloper(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 12, 2, 0, 0, 0, time.UTC)
	// serve starts the service on a local server and returns a client for it.
	serve := func(t *testing.T, repository *MockPairedDeviceRepository, controller IRemoteRuntimeController) remotev1connect.RemoteServiceClient {
		reader := new(MockRemoteEndpointReader)
		reader.On("EndpointStatus").Return(RemoteEndpointVo{Endpoint: "http://cajex:41643"}).Maybe()
		mux := http.NewServeMux()
		Register(mux, Deps{PairedDeviceRepository: repository, EndpointReader: reader, RuntimeController: controller, Now: func() time.Time { return now }})
		server := httptest.NewServer(mux)
		t.Cleanup(server.Close)
		return remotev1connect.NewRemoteServiceClient(server.Client(), server.URL)
	}

	t.Run("Success: a device is paired with a code and refreshes its tokens", func(t *testing.T) {
		repository := new(MockPairedDeviceRepository)
		saved := PairedDevice{}
		repository.On("Create", mock.Anything, mock.Anything).Run(func(args mock.Arguments) {
			saved = args.Get(1).(PairedDevice)
		}).Return(nil).Once()
		client := serve(t, repository, nil)

		code, err := client.CreatePairingCode(ctx, connect.NewRequest(&remotev1.CreatePairingCodeRequest{TtlSeconds: 60}))
		require.NoError(t, err)
		assert.Equal(t, now.Add(time.Minute).UnixMilli(), code.Msg.GetExpiresAtUnixMilli())
		assert.Equal(t, "http://cajex:41643", code.Msg.GetEndpoint())
		assert.True(t, strings.HasPrefix(code.Msg.GetPairingUri(), "cajex://pair?code="+code.Msg.GetCode()))

		paired, err := client.PairDevice(ctx, connect.NewRequest(&remotev1.PairDeviceRequest{
			Code: code.Msg.GetCode(), DeviceName: "Phone", DevicePlatform: "android",
		}))
		require.NoError(t, err)
		assert.Equal(t, saved.DeviceID, paired.Msg.GetDevice().GetDeviceId())
		assert.Equal(t, "Phone", paired.Msg.GetDevice().GetName())
		assert.Equal(t, "android", paired.Msg.GetDevice().GetPlatform())
		assert.Equal(t, now.UnixMilli(), paired.Msg.GetDevice().GetPairedAtUnixMilli())
		assert.True(t, strings.HasPrefix(paired.Msg.GetAccessToken(), "cjx_at_"))
		assert.Equal(t, now.Add(time.Hour).UnixMilli(), paired.Msg.GetAccessTokenExpiresAtUnixMilli())
		assert.Equal(t, now.Add(30*24*time.Hour).UnixMilli(), paired.Msg.GetRefreshTokenExpiresAtUnixMilli())

		repository.On("FindByRefreshTokenHash", mock.Anything, saved.RefreshTokenHash).Return(&saved, nil).Once()
		repository.On("RotateTokens", mock.Anything, mock.Anything).Return(true, nil).Once()
		refreshed, err := client.RefreshDeviceToken(ctx, connect.NewRequest(&remotev1.RefreshDeviceTokenRequest{RefreshToken: paired.Msg.GetRefreshToken()}))
		require.NoError(t, err)
		assert.Equal(t, saved.DeviceID, refreshed.Msg.GetDevice().GetDeviceId())
		assert.True(t, strings.HasPrefix(refreshed.Msg.GetRefreshToken(), "cjx_rt_"))
		assert.NotEqual(t, paired.Msg.GetRefreshToken(), refreshed.Msg.GetRefreshToken())
		repository.AssertExpectations(t)
	})

	devices := []PairedDevice{{DeviceID: "dev-1", Name: "Phone"}, {DeviceID: "dev-2", Name: "Tablet", Revoked: true, RevokedAtUnixMilli: 7}}
	for _, tt := range []struct {
		name           string
		includeRevoked bool
		listing        string
		found          []PairedDevice
		wantIDs        []string
	}{
		{name: "Success: the active devices are listed", listing: "ListActive", found: devices[:1], wantIDs: []string{"dev-1"}},
		{name: "Success: the revoked devices are listed too when asked for", includeRevoked: true, listing: "List", found: devices, wantIDs: []string{"dev-1", "dev-2"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			repository := new(MockPairedDeviceRepository)
			repository.On(tt.listing, mock.Anything).Return(tt.found, nil).Once()

			listed, err := serve(t, repository, nil).ListPairedDevices(ctx, connect.NewRequest(&remotev1.ListPairedDevicesRequest{IncludeRevoked: tt.includeRevoked}))

			require.NoError(t, err)
			ids := []string{}
			for _, device := range listed.Msg.GetDevices() {
				ids = append(ids, device.GetDeviceId())
			}
			assert.Equal(t, tt.wantIDs, ids)
			repository.AssertExpectations(t)
		})
	}

	t.Run("Success: devices are revoked", func(t *testing.T) {
		repository := new(MockPairedDeviceRepository)
		repository.On("FindByID", mock.Anything, "dev-1").Return(&PairedDevice{DeviceID: "dev-1"}, nil).Once()
		repository.On("Revoke", mock.Anything, "dev-1", now.UnixMilli()).Return(true, nil).Once()
		repository.On("RevokeAll", mock.Anything, now.UnixMilli()).Return(int64(3), nil).Once()
		client := serve(t, repository, nil)

		revoked, err := client.RevokePairedDevice(ctx, connect.NewRequest(&remotev1.RevokePairedDeviceRequest{DeviceId: "dev-1"}))
		require.NoError(t, err)
		assert.True(t, revoked.Msg.GetDevice().GetRevoked())
		assert.Equal(t, now.UnixMilli(), revoked.Msg.GetDevice().GetRevokedAtUnixMilli())

		all, err := client.RevokeAllPairedDevices(ctx, connect.NewRequest(&remotev1.RevokeAllPairedDevicesRequest{}))
		require.NoError(t, err)
		assert.Equal(t, uint32(3), all.Msg.GetRevokedCount())
		repository.AssertExpectations(t)
	})

	t.Run("Fail: refusals keep their code", func(t *testing.T) {
		repository := new(MockPairedDeviceRepository)
		repository.On("FindByID", mock.Anything, "ghost").Return(nil, ErrDeviceNotFound)
		repository.On("ListActive", mock.Anything).Return(nil, errStore)
		repository.On("RevokeAll", mock.Anything, mock.Anything).Return(int64(0), errStore)
		controller := new(MockRemoteRuntimeController)
		controller.On("Enable", mock.Anything).Return(nil, errStore)
		controller.On("Disable", mock.Anything).Return(errStore)
		client := serve(t, repository, controller)

		_, pairErr := client.PairDevice(ctx, connect.NewRequest(&remotev1.PairDeviceRequest{Code: "000-000", DeviceName: "Phone"}))
		_, namelessErr := client.PairDevice(ctx, connect.NewRequest(&remotev1.PairDeviceRequest{Code: "000-000"}))
		_, refreshErr := client.RefreshDeviceToken(ctx, connect.NewRequest(&remotev1.RefreshDeviceTokenRequest{}))
		_, revokeErr := client.RevokePairedDevice(ctx, connect.NewRequest(&remotev1.RevokePairedDeviceRequest{DeviceId: "ghost"}))
		_, listErr := client.ListPairedDevices(ctx, connect.NewRequest(&remotev1.ListPairedDevicesRequest{}))
		_, revokeAllErr := client.RevokeAllPairedDevices(ctx, connect.NewRequest(&remotev1.RevokeAllPairedDevicesRequest{}))
		_, enableErr := client.EnableRemote(ctx, connect.NewRequest(&remotev1.EnableRemoteRequest{}))
		_, disableErr := client.DisableRemote(ctx, connect.NewRequest(&remotev1.DisableRemoteRequest{}))

		assert.Equal(t, connect.CodeUnauthenticated, connect.CodeOf(pairErr))
		assert.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(namelessErr))
		assert.Equal(t, connect.CodeUnauthenticated, connect.CodeOf(refreshErr))
		assert.Equal(t, connect.CodeNotFound, connect.CodeOf(revokeErr))
		for _, err := range []error{listErr, revokeAllErr, enableErr, disableErr} {
			assert.Equal(t, connect.CodeInternal, connect.CodeOf(err))
		}
	})
}

func TestHandler_ARemoteDeviceRevokesItself(t *testing.T) {
	repository := new(MockPairedDeviceRepository)
	repository.On("FindByID", mock.Anything, "dev-self").Return(&PairedDevice{DeviceID: "dev-self"}, nil).Once()
	repository.On("Revoke", mock.Anything, "dev-self", mock.Anything).Return(true, nil).Once()
	ctx := authorization.ContextWithCaller(context.Background(), authorization.CallerVo{
		Kind: authorization.CallerKindDeveloper, Source: authorization.CallerSourceRemoteDevice,
	})
	ctx = ContextWithRemoteDevice(ctx, PairedDeviceDto{DeviceID: "dev-self"})
	handler := &Handler{useCase: NewRemoteUseCase(repository, nil, nil)}

	revoked, err := handler.RevokePairedDevice(ctx, connect.NewRequest(&remotev1.RevokePairedDeviceRequest{DeviceId: " dev-self "}))

	require.NoError(t, err)
	assert.True(t, revoked.Msg.GetDevice().GetRevoked())
	repository.AssertExpectations(t)
}

// What a client reads must not depend on the name of the message: the bytes and the JSON were written down when the
// message was called GetRemoteStatusResponse.
func TestRemoteStatusDto_ToProto_ReadsAsItDidUnderItsOldName(t *testing.T) {
	status := RemoteStatusDto{
		Endpoint: RemoteEndpointVo{
			Enabled: true, Hostname: "cajex", StateDirectory: "/home/tailscale", ListenAddress: ":41643", TailscaleIPs: []string{"100.64.0.42", "fd7a::1"},
			MagicDNSName: "cajex.tailnet.ts.net", Endpoint: "http://cajex.tailnet.ts.net:41643", AuthURL: "https://login.example/a",
		},
		CurrentDevice: &PairedDeviceDto{DeviceID: "dev-1", Name: "Phone", Platform: "ios", PairedAtUnixMilli: 1000, LastSeenAtUnixMilli: 2000, Revoked: true, RevokedAtUnixMilli: 3000},
	}
	const wantBytes = "0801120563616a65781a0f2f686f6d652f7461696c7363616c6522063a34313634332a0b3130302e36342e302e34322a07666437613a3a31" +
		"321463616a65782e7461696c6e65742e74732e6e65743a21687474703a2f2f63616a65782e7461696c6e65742e74732e6e65743a3431363433" +
		"421768747470733a2f2f6c6f67696e2e6578616d706c652f614a1e0a056465762d31120550686f6e651a03696f7320e80728d00f300138b817"
	const wantJSON = `{"enabled": true, "hostname": "cajex", "stateDirectory": "/home/tailscale", "listenAddress": ":41643",
		"tailscaleIps": ["100.64.0.42", "fd7a::1"], "magicDnsName": "cajex.tailnet.ts.net",
		"endpoint": "http://cajex.tailnet.ts.net:41643", "authUrl": "https://login.example/a",
		"currentDevice": {"deviceId": "dev-1", "name": "Phone", "platform": "ios", "pairedAtUnixMilli": "1000",
			"lastSeenAtUnixMilli": "2000", "revoked": true, "revokedAtUnixMilli": "3000"}}`

	bytes, err := proto.MarshalOptions{Deterministic: true}.Marshal(status.ToProto())
	require.NoError(t, err)
	json, err := protojson.Marshal(status.ToProto())
	require.NoError(t, err)

	assert.Equal(t, wantBytes, hex.EncodeToString(bytes))
	assert.JSONEq(t, wantJSON, string(json))
}

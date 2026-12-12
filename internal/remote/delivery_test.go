package remote

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"connectrpc.com/connect"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	remotev1 "github.com/CodeMachine0121/cajex/gen/cajex/remote/v1"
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

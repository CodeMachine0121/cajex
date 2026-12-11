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
		[]string{"/cajex.health.v1.HealthService/Check", "/cajex.remote.v1.RemoteService/PairDevice"},
		[]string{"/cajex.remote.v1.RemoteService/CreatePairingCode"},
		[]string{"cajex.orchestrator.v1.OrchestratorService"},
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
			"/cajex.orchestrator.v1.OrchestratorService/SpawnAgent",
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

	t.Run("CreatePairingCode handler refuses remote caller as defense in depth", func(t *testing.T) {
		handler := &Handler{useCase: NewRemoteUseCase(new(MockPairedDeviceRepository), nil, nil)}
		ctx := authorization.ContextWithCaller(context.Background(), authorization.CallerVo{
			Kind:   authorization.CallerKindDeveloper,
			Source: authorization.CallerSourceRemoteDevice,
		})
		_, err := handler.CreatePairingCode(ctx, connect.NewRequest(&remotev1.CreatePairingCodeRequest{}))
		assert.ErrorIs(t, err, ErrLocalDeveloperRequired)
	})
}

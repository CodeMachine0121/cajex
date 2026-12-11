package health

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"connectrpc.com/connect"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	healthv1 "github.com/CodeMachine0121/cajex/gen/cajex/health/v1"
	"github.com/CodeMachine0121/cajex/gen/cajex/health/v1/healthv1connect"
)

func TestRegister_ServesHealthCheck(t *testing.T) {
	tests := []struct {
		name    string
		version string
	}{
		{name: "answers serving with the version it was given", version: "9.9.9"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mux := http.NewServeMux()
			Register(mux, Deps{Version: tt.version, ProcessID: 4242})
			server := httptest.NewServer(mux)
			defer server.Close()
			client := healthv1connect.NewHealthServiceClient(server.Client(), server.URL)

			response, err := client.Check(context.Background(), connect.NewRequest(&healthv1.CheckRequest{}))

			require.NoError(t, err)
			assert.Equal(t, healthv1.ServingStatus_SERVING_STATUS_SERVING, response.Msg.GetStatus())
			assert.Equal(t, tt.version, response.Msg.GetVersion())
			assert.Equal(t, int32(4242), response.Msg.GetProcessId())
		})
	}
}

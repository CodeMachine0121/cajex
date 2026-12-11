package daemon

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"connectrpc.com/connect"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	daemonv1 "github.com/CodeMachine0121/cajex/gen/cajex/daemon/v1"
	"github.com/CodeMachine0121/cajex/gen/cajex/daemon/v1/daemonv1connect"
)

func TestRegister_StopDaemonBeginsTheStopAndAnswersTheProcessID(t *testing.T) {
	requester := new(MockStopRequester)
	requester.On("RequestStop").Once()
	mux := http.NewServeMux()
	Register(mux, Deps{StopRequester: requester, ProcessID: 4242})
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	client := daemonv1connect.NewDaemonServiceClient(server.Client(), server.URL)

	response, err := client.StopDaemon(context.Background(), connect.NewRequest(&daemonv1.StopDaemonRequest{}))

	require.NoError(t, err)
	assert.Equal(t, int32(4242), response.Msg.GetProcessId())
	requester.AssertExpectations(t)
}

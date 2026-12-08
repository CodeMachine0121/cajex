package rpcerror

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"connectrpc.com/connect"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/CodeMachine0121/cajex/internal/domainerror"
)

func TestErrorMappingInterceptor_MapsErrors(t *testing.T) {
	notFound := domainerror.New(domainerror.NotFound, "project not found")
	tests := []struct {
		name            string
		returned        error
		expectedCode    connect.Code
		expectedMessage string
	}{
		{name: "invalid argument", returned: domainerror.New(domainerror.InvalidArgument, "bad"), expectedCode: connect.CodeInvalidArgument, expectedMessage: "bad"},
		{name: "not found", returned: notFound, expectedCode: connect.CodeNotFound, expectedMessage: "project not found"},
		{name: "wrapped not found", returned: fmt.Errorf("load: %w", notFound), expectedCode: connect.CodeNotFound, expectedMessage: "project not found"},
		{name: "already exists", returned: domainerror.New(domainerror.AlreadyExists, "dup"), expectedCode: connect.CodeAlreadyExists, expectedMessage: "dup"},
		{name: "failed precondition", returned: domainerror.New(domainerror.FailedPrecondition, "closed"), expectedCode: connect.CodeFailedPrecondition, expectedMessage: "closed"},
		{name: "permission denied", returned: domainerror.New(domainerror.PermissionDenied, "no"), expectedCode: connect.CodePermissionDenied, expectedMessage: "no"},
		{name: "unauthenticated", returned: domainerror.New(domainerror.Unauthenticated, "token"), expectedCode: connect.CodeUnauthenticated, expectedMessage: "token"},
		{name: "resource exhausted", returned: domainerror.New(domainerror.ResourceExhausted, "depth"), expectedCode: connect.CodeResourceExhausted, expectedMessage: "depth"},
		{name: "unknown kind is internal", returned: domainerror.New(domainerror.Kind(999), "odd"), expectedCode: connect.CodeInternal, expectedMessage: "odd"},
		{name: "connect error passes through", returned: connect.NewError(connect.CodeUnavailable, errors.New("down")), expectedCode: connect.CodeUnavailable, expectedMessage: "down"},
		{name: "unknown error never leaks", returned: errors.New("disk exploded"), expectedCode: connect.CodeInternal, expectedMessage: "internal error"},
	}
	for _, tt := range tests {
		t.Run(tt.name+" (unary)", func(t *testing.T) {
			interceptor := NewErrorMappingInterceptor()
			next := func(context.Context, connect.AnyRequest) (connect.AnyResponse, error) { return nil, tt.returned }

			_, err := interceptor.WrapUnary(next)(context.Background(), nil)

			var connectError *connect.Error
			require.ErrorAs(t, err, &connectError)
			assert.Equal(t, tt.expectedCode, connectError.Code())
			assert.Equal(t, tt.expectedMessage, connectError.Message())
		})
		t.Run(tt.name+" (streaming)", func(t *testing.T) {
			interceptor := NewErrorMappingInterceptor()
			next := func(context.Context, connect.StreamingHandlerConn) error { return tt.returned }

			err := interceptor.WrapStreamingHandler(next)(context.Background(), nil)

			var connectError *connect.Error
			require.ErrorAs(t, err, &connectError)
			assert.Equal(t, tt.expectedCode, connectError.Code())
			assert.Equal(t, tt.expectedMessage, connectError.Message())
		})
	}

	t.Run("success passes through", func(t *testing.T) {
		interceptor := NewErrorMappingInterceptor()
		next := func(context.Context, connect.AnyRequest) (connect.AnyResponse, error) { return nil, nil }

		_, err := interceptor.WrapUnary(next)(context.Background(), nil)

		assert.NoError(t, err)
		assert.NoError(t, interceptor.WrapStreamingHandler(func(context.Context, connect.StreamingHandlerConn) error { return nil })(context.Background(), nil))
	})

	t.Run("client streaming calls are untouched", func(t *testing.T) {
		interceptor := NewErrorMappingInterceptor()
		called := false
		next := func(ctx context.Context, spec connect.Spec) connect.StreamingClientConn {
			called = true
			return nil
		}

		interceptor.WrapStreamingClient(next)(context.Background(), connect.Spec{})

		assert.True(t, called)
	})
}

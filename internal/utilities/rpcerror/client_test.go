package rpcerror

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"testing"

	"connectrpc.com/connect"
	"github.com/stretchr/testify/assert"

	"github.com/CodeMachine0121/cajex/internal/domainerror"
)

func TestFromClient(t *testing.T) {
	plain := errors.New("decode failed")
	tests := []struct {
		name            string
		returned        error
		expectedMessage string
		unreachable     bool
		expectedKind    domainerror.Kind
	}{
		{name: "unavailable is an unreachable daemon", returned: connect.NewError(connect.CodeUnavailable, errors.New("dial unix")), expectedMessage: "cannot reach the cajex daemon: unavailable: dial unix", unreachable: true},
		{name: "a failed dial is an unreachable daemon", returned: &net.OpError{Op: "dial", Net: "unix", Err: errors.New("no such file")}, expectedMessage: "cannot reach the cajex daemon: dial unix: no such file", unreachable: true},
		{name: "an answer that breaks off is a lost daemon", returned: connect.NewError(connect.CodeUnknown, fmt.Errorf("read message: %w", io.ErrUnexpectedEOF)), expectedMessage: "cannot reach the cajex daemon: unknown: read message: unexpected EOF", unreachable: true},
		{name: "not found keeps its kind and only the reason", returned: connect.NewError(connect.CodeNotFound, errors.New("agent not found")), expectedMessage: "agent not found", expectedKind: domainerror.NotFound},
		{name: "failed precondition keeps its kind", returned: connect.NewError(connect.CodeFailedPrecondition, errors.New("agent is not running")), expectedMessage: "agent is not running", expectedKind: domainerror.FailedPrecondition},
		{name: "permission denied keeps its kind", returned: connect.NewError(connect.CodePermissionDenied, errors.New("not your agent")), expectedMessage: "not your agent", expectedKind: domainerror.PermissionDenied},
		{name: "a code without a kind keeps only the reason", returned: connect.NewError(connect.CodeInternal, errors.New("internal error")), expectedMessage: "internal error"},
		{name: "any other error passes through", returned: plain, expectedMessage: "decode failed"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := FromClient(tt.returned)

			assert.EqualError(t, err, tt.expectedMessage)
			assert.Equal(t, tt.unreachable, errors.Is(err, ErrUnreachable))
			var domainError *domainerror.Error
			if tt.expectedKind != 0 {
				assert.ErrorAs(t, err, &domainError)
				assert.Equal(t, tt.expectedKind, domainError.Kind)
			} else {
				assert.False(t, errors.As(err, &domainError))
			}
		})
	}
	t.Run("nil stays nil", func(t *testing.T) {
		assert.NoError(t, FromClient(nil))
	})
	t.Run("a refusal travels back to its domain kind through a real handler", func(t *testing.T) {
		refusal := domainerror.New(domainerror.AlreadyExists, "name taken")
		next := func(context.Context, connect.AnyRequest) (connect.AnyResponse, error) { return nil, refusal }
		_, sent := NewErrorMappingInterceptor().WrapUnary(next)(context.Background(), nil)

		err := FromClient(sent)

		var domainError *domainerror.Error
		assert.ErrorAs(t, err, &domainError)
		assert.Equal(t, domainerror.AlreadyExists, domainError.Kind)
		assert.EqualError(t, err, "name taken")
	})
}

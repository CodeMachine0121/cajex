// Package rpcerror maps domain errors to Connect error codes, so handlers return domain errors unchanged.
package rpcerror

import (
	"context"
	"errors"
	"log/slog"

	"connectrpc.com/connect"

	"github.com/CodeMachine0121/cajex/internal/domainerror"
)

// ErrorMappingInterceptor turns domain errors into Connect errors for unary and streaming handlers.
type ErrorMappingInterceptor struct{}

// NewErrorMappingInterceptor creates the interceptor every feature registers with its handler.
func NewErrorMappingInterceptor() *ErrorMappingInterceptor {
	return &ErrorMappingInterceptor{}
}

// WrapUnary maps the error of a unary handler.
func (i *ErrorMappingInterceptor) WrapUnary(next connect.UnaryFunc) connect.UnaryFunc {
	return func(ctx context.Context, request connect.AnyRequest) (connect.AnyResponse, error) {
		response, err := next(ctx, request)
		return response, i.mapError(err)
	}
}

// WrapStreamingClient leaves client calls untouched.
func (i *ErrorMappingInterceptor) WrapStreamingClient(next connect.StreamingClientFunc) connect.StreamingClientFunc {
	return next
}

// WrapStreamingHandler maps the error of a streaming handler.
func (i *ErrorMappingInterceptor) WrapStreamingHandler(next connect.StreamingHandlerFunc) connect.StreamingHandlerFunc {
	return func(ctx context.Context, conn connect.StreamingHandlerConn) error {
		return i.mapError(next(ctx, conn))
	}
}

func (i *ErrorMappingInterceptor) mapError(err error) error {
	if err == nil {
		return nil
	}
	var connectError *connect.Error
	if errors.As(err, &connectError) {
		return err
	}
	var domainError *domainerror.Error
	if errors.As(err, &domainError) {
		return connect.NewError(codeOf(domainError.Kind), domainError)
	}
	slog.Error("unhandled error", "error", err)
	return connect.NewError(connect.CodeInternal, errors.New("internal error"))
}

func codeOf(kind domainerror.Kind) connect.Code {
	switch kind {
	case domainerror.InvalidArgument:
		return connect.CodeInvalidArgument
	case domainerror.NotFound:
		return connect.CodeNotFound
	case domainerror.AlreadyExists:
		return connect.CodeAlreadyExists
	case domainerror.FailedPrecondition:
		return connect.CodeFailedPrecondition
	case domainerror.PermissionDenied:
		return connect.CodePermissionDenied
	case domainerror.Unauthenticated:
		return connect.CodeUnauthenticated
	case domainerror.ResourceExhausted:
		return connect.CodeResourceExhausted
	default:
		return connect.CodeInternal
	}
}

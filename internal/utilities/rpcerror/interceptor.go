// Package rpcerror maps domain errors to Connect error codes and back: handlers return domain errors unchanged, and
// clients of the daemon get its refusals back as domain errors.
package rpcerror

import (
	"context"
	"errors"
	"log/slog"

	"connectrpc.com/connect"

	"github.com/CodeMachine0121/cajex/internal/domainerror"
)

// connectCodes maps each domain error kind to its Connect code; an unlisted kind reads as internal.
var connectCodes = map[domainerror.Kind]connect.Code{
	domainerror.InvalidArgument:    connect.CodeInvalidArgument,
	domainerror.NotFound:           connect.CodeNotFound,
	domainerror.AlreadyExists:      connect.CodeAlreadyExists,
	domainerror.FailedPrecondition: connect.CodeFailedPrecondition,
	domainerror.PermissionDenied:   connect.CodePermissionDenied,
	domainerror.Unauthenticated:    connect.CodeUnauthenticated,
	domainerror.ResourceExhausted:  connect.CodeResourceExhausted,
}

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
		code := connect.CodeInternal
		if mapped, ok := connectCodes[domainError.Kind]; ok {
			code = mapped
		}
		return connect.NewError(code, domainError)
	}
	slog.Error("unhandled error", "error", err)
	return connect.NewError(connect.CodeInternal, errors.New("internal error"))
}

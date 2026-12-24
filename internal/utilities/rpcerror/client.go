package rpcerror

import (
	"errors"
	"fmt"
	"io"
	"net"

	"connectrpc.com/connect"

	"github.com/CodeMachine0121/cajex/internal/domainerror"
)

// ErrUnreachable means a client could not reach the daemon at all: it is not running, or the connection to it broke.
var ErrUnreachable = errors.New("cannot reach the cajex daemon")

// FromClient turns the error of a call a client made to the daemon into one its caller can recognise: a lost daemon
// wraps ErrUnreachable; a refusal becomes a domain error of the kind the daemon refused with, carrying only the daemon's
// reason (an unknown code keeps the reason alone); any other error passes through. nil stays nil.
func FromClient(err error) error {
	if err == nil {
		return nil
	}
	// An answer that ends in the middle is a connection that broke; what the daemon itself says never wraps that error.
	brokeOff := errors.As(err, new(*net.OpError)) || errors.Is(err, io.ErrUnexpectedEOF)
	if connect.CodeOf(err) == connect.CodeUnavailable || brokeOff {
		return fmt.Errorf("%w: %w", ErrUnreachable, err)
	}
	var refused *connect.Error
	if !errors.As(err, &refused) {
		return err
	}
	for kind, code := range connectCodes {
		if code == refused.Code() {
			return domainerror.New(kind, refused.Message())
		}
	}
	return errors.New(refused.Message())
}

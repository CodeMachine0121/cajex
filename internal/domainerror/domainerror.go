// Package domainerror holds the business-neutral error categories every feature's sentinel errors are built from.
package domainerror

// Kind is the category of a domain error.
type Kind int

const (
	// InvalidArgument marks malformed input.
	InvalidArgument Kind = iota + 1
	// NotFound marks an unknown identifier.
	NotFound
	// AlreadyExists marks a uniqueness violation.
	AlreadyExists
	// FailedPrecondition marks valid input in the wrong state.
	FailedPrecondition
	// PermissionDenied marks access outside what the caller may touch.
	PermissionDenied
	// Unauthenticated marks a missing or bad credential.
	Unauthenticated
	// ResourceExhausted marks a limit that has been reached.
	ResourceExhausted
)

// Error is a categorised business error. Compare sentinels with errors.Is.
type Error struct {
	Kind    Kind
	message string
	cause   *Error
}

// New creates a sentinel error of the given kind.
func New(kind Kind, message string) *Error {
	return &Error{Kind: kind, message: message}
}

// Error returns the business message.
func (e *Error) Error() string {
	return e.message
}

// WithDetail returns a refusal of the same kind whose message adds the detail; errors.Is still matches the original.
func (e *Error) WithDetail(detail string) *Error {
	return &Error{Kind: e.Kind, message: e.message + ": " + detail, cause: e}
}

// WithSubject returns a refusal of the same kind whose message ends with what it is about ("folder lies inside the
// Project" + "workspace"); errors.Is still matches the original.
func (e *Error) WithSubject(subject string) *Error {
	return &Error{Kind: e.Kind, message: e.message + " " + subject, cause: e}
}

// Reworded returns a refusal of the same kind told in its own words ("OpenCode is not installed"); errors.Is still
// matches the original.
func (e *Error) Reworded(message string) *Error {
	return &Error{Kind: e.Kind, message: message, cause: e}
}

// Unwrap returns the sentinel this error was derived from, nil for a sentinel itself.
func (e *Error) Unwrap() error {
	if e.cause == nil {
		return nil
	}
	return e.cause
}

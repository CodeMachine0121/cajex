package agentprogram

import "context"

// IExecutableLocatorProxy finds programs the way the Daemon would start them.
type IExecutableLocatorProxy interface {
	// Find returns the absolute place of the first executable called name on the Daemon's PATH; shell aliases and
	// functions are invisible to it.
	Find(name string) (string, error)
	// Check returns an error unless place is an executable file.
	Check(place string) error
}

// IProgramReportProxy asks one Agent Program what it knows of itself. Its implementation is the only code that knows the
// program's report commands and their formats.
type IProgramReportProxy interface {
	// Models returns the ids of the models the program at executable reports, or ErrNotReported when the program has no
	// way to list them.
	Models(ctx context.Context, executable string) ([]string, error)
	// Allowance returns what is left of the program's usage limits, or ErrNotReported when the program has no command
	// that tells.
	Allowance(ctx context.Context, executable string) (AllowanceVo, error)
}

// IProgramVersionProxy asks an installed Agent Program for its version.
type IProgramVersionProxy interface {
	// Version returns what the program at executable prints about its version.
	Version(ctx context.Context, executable string) (string, error)
}

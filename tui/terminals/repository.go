package terminals

import "context"

// IShellProxy reads and changes the terminals the Daemon keeps for the Developer.
type IShellProxy interface {
	// ListShells lists the project's terminals, oldest first.
	ListShells(ctx context.Context, projectID string) ([]ShellDto, error)
	OpenShell(ctx context.Context, request OpenShellDto) (ShellDto, error)
	CloseShell(ctx context.Context, shellID string) error
	// SendShellInput types data into the shell.
	SendShellInput(ctx context.Context, shellID string, data []byte) error
	ResizeShell(ctx context.Context, shellID string, columns, rows int) error
	// StreamShellOutput calls onOutput for every chunk until the stream ends, ctx is cancelled or an error occurs.
	StreamShellOutput(ctx context.Context, shellID string, onOutput func([]byte)) error
}

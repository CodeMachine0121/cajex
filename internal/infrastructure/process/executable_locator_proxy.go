package process

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
)

// errNotExecutable says a place holds no program the Daemon could start.
var errNotExecutable = errors.New("not an executable file")

// ExecutableLocatorProxy implements agentprogram.IExecutableLocatorProxy on the Daemon's own PATH and file system.
type ExecutableLocatorProxy struct{}

// NewExecutableLocatorProxy creates the proxy.
func NewExecutableLocatorProxy() *ExecutableLocatorProxy {
	return &ExecutableLocatorProxy{}
}

// Find returns the absolute place of the first executable called name on PATH.
func (ExecutableLocatorProxy) Find(name string) (string, error) {
	found, err := exec.LookPath(name)
	if err != nil {
		return "", err
	}
	return filepath.Abs(found)
}

// Check returns an error unless place is a regular file someone may execute.
func (ExecutableLocatorProxy) Check(place string) error {
	info, err := os.Stat(place)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || info.Mode().Perm()&0o111 == 0 {
		return fmt.Errorf("%s: %w", place, errNotExecutable)
	}
	return nil
}

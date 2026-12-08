package tui

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"strings"
)

// CajexCommandProxy is the os/exec implementation of ICajexCommandProxy.
type CajexCommandProxy struct {
	executablePath string
	home           string
}

// NewCajexCommandProxy builds the proxy for one cajex binary; home is passed on as CAJEX_HOME when not empty.
func NewCajexCommandProxy(executablePath, home string) *CajexCommandProxy {
	return &CajexCommandProxy{executablePath: executablePath, home: home}
}

func (p *CajexCommandProxy) AttachCommand(agentID string) *exec.Cmd {
	command := exec.Command(p.executablePath, "attach", agentID)
	command.Env = p.environment()
	return command
}

func (p *CajexCommandProxy) Merge(ctx context.Context, worktreeID string) (MergeResultDto, error) {
	command := exec.CommandContext(ctx, p.executablePath, "worktree", "merge", worktreeID)
	command.Env = p.environment()
	output, err := command.CombinedOutput()
	message := strings.Join(strings.Fields(strings.ReplaceAll(string(output), "\n", " ")), " ")
	if err == nil {
		return MergeResultDto{Succeeded: true, Message: message}, nil
	}
	if errors.As(err, new(*exec.ExitError)) {
		return MergeResultDto{Succeeded: false, Message: message}, nil
	}
	return MergeResultDto{}, err
}

func (p *CajexCommandProxy) environment() []string {
	if p.home == "" {
		return os.Environ()
	}
	return append(os.Environ(), "CAJEX_HOME="+p.home)
}

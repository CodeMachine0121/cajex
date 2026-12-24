// Package reportcommand runs the commands Agent Programs report about themselves with, for their report proxies.
package reportcommand

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"time"

	"github.com/CodeMachine0121/cajex/internal/utilities/terminaltext"
)

const (
	// agentTokenEnvironment is the Agent Token of whoever started the Daemon; a report command never inherits it.
	agentTokenEnvironment = "CAJEX_AGENT_TOKEN"
	// outputLimit is the most a report command may print.
	outputLimit = 1 << 20
	// complaintLimit is the most characters of a program's own complaint a failure repeats.
	complaintLimit = 200
	// releaseDelay is how long output may stay open after a command was ended.
	releaseDelay = time.Second
)

// Failures of a report command.
var (
	// ErrNotUnderstood: the program answered in a form its proxy does not know, for example after an update.
	ErrNotUnderstood = errors.New("its answer was not understood")
	errTooLong       = errors.New("its answer is too long")
)

// ReportCommand runs report commands in one folder.
type ReportCommand struct {
	folder      string
	environment map[string]string
	secret      string
}

// NewReportCommand creates the runner; folder is where the commands run, a folder of Cajex's own so that no project
// setting changes what a program tells.
func NewReportCommand(folder string) ReportCommand {
	return ReportCommand{folder: folder}
}

// WithEnvironment is the runner whose commands get the variables on top of the Daemon's own.
func (c ReportCommand) WithEnvironment(environment map[string]string) ReportCommand {
	c.environment = environment
	return c
}

// WithSecret is the runner whose failures never repeat the secret, not even a part of it.
func (c ReportCommand) WithSecret(secret string) ReportCommand {
	c.secret = secret
	return c
}

// cappedBuffer keeps what is written to it up to a limit and refuses more.
type cappedBuffer struct {
	kept  []byte
	limit int
}

// Write refuses what does not fit, which ends the command that writes it.
func (b *cappedBuffer) Write(data []byte) (int, error) {
	if len(b.kept)+len(data) > b.limit {
		return 0, errTooLong
	}
	b.kept = append(b.kept, data...)
	return len(data), nil
}

// Output runs the program with the fixed arguments, never through a shell, and returns what it printed. The command
// runs without an Agent Token and without input; when ctx ends, and once it is done, everything it started is ended.
func (c ReportCommand) Output(ctx context.Context, executable string, arguments ...string) ([]byte, error) {
	command := exec.CommandContext(ctx, executable, arguments...) // #nosec G204 -- the installed program with its proxy's fixed arguments, no shell
	command.Dir = c.folder
	for _, variable := range os.Environ() {
		if !strings.HasPrefix(variable, agentTokenEnvironment+"=") {
			command.Env = append(command.Env, variable)
		}
	}
	for name, value := range c.environment {
		command.Env = append(command.Env, name+"="+value)
	}
	output, complaint := &cappedBuffer{limit: outputLimit}, &cappedBuffer{limit: outputLimit}
	command.Stdout, command.Stderr = output, complaint
	command.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	endGroup := func() error { return syscall.Kill(-command.Process.Pid, syscall.SIGKILL) }
	command.Cancel, command.WaitDelay = endGroup, releaseDelay
	if err := command.Start(); err != nil {
		return nil, fmt.Errorf("cannot run it: %w", err)
	}
	err := command.Wait()
	_ = endGroup() // helpers it left behind; none is the usual case
	switch {
	case ctx.Err() != nil:
		return nil, ctx.Err()
	case errors.Is(err, exec.ErrWaitDelay):
		// The program answered and ended; only a helper of it still held the output open.
	case err != nil:
		complained := terminaltext.TerminalTextSanitizer{}.Sanitize(string(complaint.kept))
		if c.secret != "" {
			// Before the cut below: half a secret would not be recognised.
			complained = strings.ReplaceAll(complained, c.secret, "<secret>")
		}
		lines := strings.Split(strings.TrimSpace(complained), "\n")
		said := []rune(lines[len(lines)-1])
		if len(said) == 0 {
			return nil, err
		}
		return nil, fmt.Errorf("%w: %s", err, string(said[:min(len(said), complaintLimit)]))
	}
	return output.kept, nil
}

// versionOption makes every Agent Program print its version and end.
const versionOption = "--version"

// Version implements agentprogram.IProgramVersionProxy: every Agent Program is asked the same way.
func (c ReportCommand) Version(ctx context.Context, executable string) (string, error) {
	output, err := c.Output(ctx, executable, versionOption)
	return string(output), err
}

// DecodeObject reads the JSON object in a program's answer, after any lines the program printed before it.
func DecodeObject[T any](answer []byte) (T, error) {
	var object T
	for line := range bytes.Lines(answer) {
		if bytes.HasPrefix(bytes.TrimSpace(line), []byte("{")) {
			break
		}
		answer = answer[len(line):]
	}
	if err := json.NewDecoder(bytes.NewReader(answer)).Decode(&object); err != nil {
		return object, ErrNotUnderstood
	}
	return object, nil
}

package claudecode

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"time"

	"github.com/CodeMachine0121/cajex/internal/agentprogram"
	"github.com/CodeMachine0121/cajex/internal/infrastructure/agentprogram/settingsfile"
	"github.com/CodeMachine0121/cajex/internal/utilities/orderedjson"
)

const (
	// claudeFolderName holds a folder's own settings, and the user's in their home.
	claudeFolderName      = ".claude"
	localSettingsFileName = "settings.local.json"
	statusLineKey         = "statusLine"
	statusLineTypeKey     = "type"
	statusLineCommandKey  = "command"
	commandStatusLineType = "command"
	// statusLineFileName holds the Developer's status line command in the agent's files folder.
	statusLineFileName = "status-line-command"
	// allowanceReportedFileName is written there at every Allowance report, and allowanceReportInterval is the least
	// time between two.
	allowanceReportedFileName = "allowance-reported"
	allowanceReportInterval   = 10 * time.Second
	// statusLineReleaseDelay is how long the status line's output may stay open after its command ended.
	statusLineReleaseDelay = time.Second
)

// StatusLineFolder is an agent's files folder as its status line command uses it.
type StatusLineFolder string

// Command is the Developer's status line command; empty when they set none.
func (f StatusLineFolder) Command() (string, error) {
	content, err := settingsfile.File(filepath.Join(string(f), statusLineFileName)).Content()
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	return string(content), err
}

// Draw runs the Developer's status line command as their program would, by the shell and with the program's input, and
// returns its exit code; without a folder or a command it draws nothing. When ctx ends, everything the command started
// ends with it.
func (f StatusLineFolder) Draw(ctx context.Context, input []byte, stdout, stderr io.Writer) int {
	if f == "" {
		return 0
	}
	command, err := f.Command()
	if err != nil || command == "" {
		return 0
	}
	line := exec.CommandContext(ctx, "/bin/sh", "-c", command) // #nosec G204 -- the Developer's own status line command, as their settings hold it
	line.Stdin, line.Stdout, line.Stderr = bytes.NewReader(input), stdout, stderr
	line.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	line.Cancel = func() error { return syscall.Kill(-line.Process.Pid, syscall.SIGKILL) }
	line.WaitDelay = statusLineReleaseDelay
	err = line.Run()
	var exited *exec.ExitError
	switch {
	case errors.As(err, &exited) && exited.ExitCode() > 0:
		return exited.ExitCode()
	case err != nil && !errors.Is(err, exec.ErrWaitDelay):
		return 1
	}
	return 0
}

// TakeReportTurn tells whether the Allowance may be reported now, and notes the report when so: Claude Code draws its
// status line far more often than its Allowance changes.
func (f StatusLineFolder) TakeReportTurn(now time.Time) bool {
	path := filepath.Join(string(f), allowanceReportedFileName)
	if last, err := os.Stat(path); err == nil && now.Sub(last.ModTime()) < allowanceReportInterval {
		return false
	}
	// Written anew each time, so that its time is that of the newest report.
	_ = os.WriteFile(path, []byte(now.Format(time.RFC3339)), 0o600)
	return true
}

// developerStatusLine is the status line an agent would show without Cajex.
type developerStatusLine struct {
	// setting is the whole setting, with its other fields; command is its command, empty when none is set.
	setting orderedjson.Object
	command string
}

// newDeveloperStatusLine reads the first status line set in the settings files; files that are missing, not
// plain small files or not understood set none.
func newDeveloperStatusLine(settingsPaths ...string) developerStatusLine {
	for _, path := range settingsPaths {
		content, err := settingsfile.File(path).Content()
		if err != nil {
			continue
		}
		held := struct {
			StatusLine struct {
				Type    string `json:"type"`
				Command string `json:"command"`
			} `json:"statusLine"`
		}{}
		if json.Unmarshal(content, &held) != nil || held.StatusLine.Type != commandStatusLineType || held.StatusLine.Command == "" {
			continue
		}
		// The settings were just read as objects, so they are objects here too.
		settings, _ := orderedjson.NewObject(content)
		raw, _ := settings.Get(statusLineKey)
		setting, _ := orderedjson.NewObject(raw)
		return developerStatusLine{setting: setting, command: held.StatusLine.Command}
	}
	return developerStatusLine{setting: orderedjson.Object{}.With(statusLineTypeKey, json.RawMessage(`"`+commandStatusLineType+`"`))}
}

// drawnBy is the setting with its command replaced.
func (s developerStatusLine) drawnBy(command string) json.RawMessage {
	encoded, _ := json.Marshal(command) // a string always encodes
	return s.setting.With(statusLineCommandKey, encoded).Encode()
}

// usageWindow is one usage limit in the status line command's input.
type usageWindow struct {
	UsedPercentage *float64 `json:"used_percentage"`
	ResetsAt       int64    `json:"resets_at"`
}

// StatusLineInput is what Claude Code hands its status line command.
type StatusLineInput struct {
	RateLimits struct {
		FiveHour *usageWindow `json:"five_hour"`
		SevenDay *usageWindow `json:"seven_day"`
	} `json:"rate_limits"`
}

// NewStatusLineInput reads the command's input.
func NewStatusLineInput(raw []byte) (StatusLineInput, error) {
	input := StatusLineInput{}
	if err := json.Unmarshal(raw, &input); err != nil {
		return StatusLineInput{}, fmt.Errorf("cannot read the status line input: %w", err)
	}
	return input, nil
}

// Allowance is the usage limits Claude Code told of; it tells none before a session's first answer, or to an account
// without limits.
func (i StatusLineInput) Allowance() agentprogram.AllowanceVo {
	allowance := agentprogram.AllowanceVo{}
	for _, window := range []struct {
		name string
		told *usageWindow
	}{{"Five hour limit", i.RateLimits.FiveHour}, {"Weekly limit", i.RateLimits.SevenDay}} {
		if window.told == nil || window.told.UsedPercentage == nil {
			continue
		}
		limit := agentprogram.AllowanceLimitVo{Name: window.name, PercentLeft: min(max(100-*window.told.UsedPercentage, 0), 100)}
		if window.told.ResetsAt > 0 {
			limit.ResetsAt = time.Unix(window.told.ResetsAt, 0)
		}
		allowance.Limits = append(allowance.Limits, limit)
	}
	return allowance
}

package claudecode

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/CodeMachine0121/cajex/internal/agentprogram"
	"github.com/CodeMachine0121/cajex/internal/infrastructure/agentprogram/launch"
	"github.com/CodeMachine0121/cajex/internal/orchestrator"
	"github.com/CodeMachine0121/cajex/internal/utilities/orderedjson"
)

const (
	// claudeFolderName holds a folder's own settings, and the user's in their home.
	claudeFolderName      = ".claude"
	localSettingsFileName = "settings.local.json"
	statusLineKey         = "statusLine"
	statusLineTypeKey     = "type"
	statusLineCommandKey  = "command"
	commandStatusLineType = `"command"`
	// statusLineFileName holds the Developer's status line command in the agent's files folder.
	statusLineFileName = "status-line-command"
)

// StatusLineFile is where the Developer's status line command is kept for the agent whose files folder it is.
type StatusLineFile string

// NewStatusLineFile finds the file in an agent's files folder.
func NewStatusLineFile(agentFilesFolder string) StatusLineFile {
	return StatusLineFile(filepath.Join(agentFilesFolder, statusLineFileName))
}

// Command is the Developer's status line command; empty when they set none.
func (f StatusLineFile) Command() (string, error) {
	content, err := os.ReadFile(string(f))
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	return string(content), err
}

// statusLine is the status line of the agent's launch settings: Cajex's command with the other fields of the status
// line the agent would have shown, whose own command it keeps in the agent's files folder. That one is the first set in
// the folder's local settings, the folder's settings and the user's settings, which are only read; settings that are
// missing or not understood set none.
func (p *AgentProgramProxy) statusLine(dto orchestrator.ProgramLaunchDto) (json.RawMessage, error) {
	configDirectory, chosen := dto.Environment[configDirectoryVariable]
	if !chosen {
		configDirectory = p.configDirectory
	}
	if configDirectory == "" {
		configDirectory = filepath.Join(p.userHome, claudeFolderName)
	}
	folderSettings := filepath.Join(dto.WorkingDirectory, claudeFolderName)
	line := orderedjson.Object{}.With(statusLineTypeKey, json.RawMessage(commandStatusLineType))
	for _, path := range []string{filepath.Join(folderSettings, localSettingsFileName), filepath.Join(folderSettings, settingsFileName), filepath.Join(configDirectory, settingsFileName)} {
		content, err := os.ReadFile(path) // #nosec G304 -- Claude Code's own settings files of the agent's folder and user, only read
		if err != nil {
			continue
		}
		held := struct {
			StatusLine struct {
				Type    string `json:"type"`
				Command string `json:"command"`
			} `json:"statusLine"`
		}{}
		if json.Unmarshal(content, &held) != nil || held.StatusLine.Type != "command" || held.StatusLine.Command == "" {
			continue
		}
		if err := p.files.WriteFile(string(NewStatusLineFile(dto.AgentFilesFolder)), []byte(held.StatusLine.Command)); err != nil {
			return nil, err
		}
		// The settings were just read as objects, so they are objects here too.
		settings, _ := orderedjson.NewObject(content)
		raw, _ := settings.Get(statusLineKey)
		line, _ = orderedjson.NewObject(raw)
		break
	}
	// A string always encodes.
	command, _ := json.Marshal(launch.CajexProgram(dto.CajexProgram).StatusLineCommand(hookProtocol, dto.AgentFilesFolder))
	return line.With(statusLineCommandKey, command).Encode(), nil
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

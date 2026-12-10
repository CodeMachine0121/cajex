// Package daemon holds the Cajex home folder rules shared by the daemon and its clients.
package daemon

import (
	"cmp"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
)

const (
	hiddenDirectoryName = ".cajex"
	socketFileName      = "cajex.sock"
	lockFileName        = "cajex.lock"
	databaseFileName    = "cajex.db"
	tokenSecretFileName = "agent-token.key"
	agentFilesFolder    = "agents"
	snapshotsFolder     = "snapshots"
	worktreesFolder     = "worktrees"
)

// HomeDomain is the Cajex home folder and every path derived from it.
type HomeDomain struct {
	directory string
}

// NewHomeDomain resolves the home folder: chosen at start-up, else from the environment, else <userHome>/.cajex.
func NewHomeDomain(chosen, environment, userHome string) HomeDomain {
	if chosen != "" {
		return HomeDomain{directory: chosen}
	}
	if environment != "" {
		return HomeDomain{directory: environment}
	}
	return HomeDomain{directory: filepath.Join(userHome, hiddenDirectoryName)}
}

// Directory is the home folder itself.
func (h HomeDomain) Directory() string {
	return h.directory
}

// SocketPath is the daemon's private address.
func (h HomeDomain) SocketPath() string {
	return filepath.Join(h.directory, socketFileName)
}

// LockPath is the file that guarantees one daemon per home folder.
func (h HomeDomain) LockPath() string {
	return filepath.Join(h.directory, lockFileName)
}

// DatabaseDsn resolves the record store location: chosen, else from the environment, else <home>/cajex.db.
func (h HomeDomain) DatabaseDsn(chosen, environment string) string {
	if chosen != "" {
		return chosen
	}
	if environment != "" {
		return environment
	}
	return filepath.Join(h.directory, databaseFileName)
}

// AgentTokenSecretPath is the owner-only file holding the secret that signs Agent Tokens.
func (h HomeDomain) AgentTokenSecretPath() string {
	return filepath.Join(h.directory, tokenSecretFileName)
}

// AgentFilesDirectory is the folder holding each agent's launch files.
func (h HomeDomain) AgentFilesDirectory() string {
	return filepath.Join(h.directory, agentFilesFolder)
}

// SnapshotsDirectory is the folder holding the change snapshots of the Worktrees the Daemon looks at.
func (h HomeDomain) SnapshotsDirectory() string {
	return filepath.Join(h.directory, snapshotsFolder)
}

// WorktreeHome resolves the folder new worktrees are kept in: chosen at start-up, else from the environment, else
// <home>/worktrees. isDefault tells the caller it lies in the Cajex Home and is owner-only like it.
func (h HomeDomain) WorktreeHome(chosen, environment string) (folder string, isDefault bool) {
	if chosen := cmp.Or(chosen, environment); chosen != "" {
		return filepath.Clean(chosen), false
	}
	return filepath.Join(h.directory, worktreesFolder), true
}

const (
	defaultMaxSpawnDepth      = 2
	defaultProjectConcurrency = 6
	defaultMessageRate        = 20
)

// GuardrailSettingsDomain holds the three limits chosen when the daemon starts; 0 means no limit.
type GuardrailSettingsDomain struct {
	maxSpawnDepth        int
	projectConcurrency   int
	messageRatePerMinute int
}

// NewGuardrailSettingsDomain resolves each limit: chosen at start-up, else from the environment, else the default.
// A value that is not a whole number of zero or more is refused, naming the setting.
func NewGuardrailSettingsDomain(chosenDepth, environmentDepth, chosenConcurrency, environmentConcurrency, chosenRate, environmentRate string) (GuardrailSettingsDomain, error) {
	settings := GuardrailSettingsDomain{}
	for _, limit := range []struct {
		name                string
		chosen, environment string
		fallback            int
		target              *int
	}{
		{"max spawn depth", chosenDepth, environmentDepth, defaultMaxSpawnDepth, &settings.maxSpawnDepth},
		{"project concurrency", chosenConcurrency, environmentConcurrency, defaultProjectConcurrency, &settings.projectConcurrency},
		{"message rate", chosenRate, environmentRate, defaultMessageRate, &settings.messageRatePerMinute},
	} {
		*limit.target = limit.fallback
		text := cmp.Or(limit.chosen, limit.environment)
		if text == "" {
			continue
		}
		value, err := strconv.Atoi(text)
		if err != nil || value < 0 {
			return GuardrailSettingsDomain{}, fmt.Errorf("invalid %s %q (use a whole number, 0 for no limit)", limit.name, text)
		}
		*limit.target = value
	}
	return settings, nil
}

// MaxSpawnDepth is the deepest Spawn Depth an agent may have.
func (g GuardrailSettingsDomain) MaxSpawnDepth() int { return g.maxSpawnDepth }

// ProjectConcurrency is the most live agents a project may have.
func (g GuardrailSettingsDomain) ProjectConcurrency() int { return g.projectConcurrency }

// MessageRatePerMinute is the most messages a project's agents may send in a minute.
func (g GuardrailSettingsDomain) MessageRatePerMinute() int { return g.messageRatePerMinute }

// FolderTrustSettingsDomain says whether the Daemon marks each Claude Code agent's starting folder trusted in Claude
// Code's settings before it starts there.
type FolderTrustSettingsDomain struct {
	enabled bool
}

// NewFolderTrustSettingsDomain resolves the switch: chosen at start-up, else from the environment, else on. Anything
// but on or off is refused.
func NewFolderTrustSettingsDomain(chosen, environment string) (FolderTrustSettingsDomain, error) {
	switch text := cmp.Or(chosen, environment, "on"); strings.ToLower(text) {
	case "on":
		return FolderTrustSettingsDomain{enabled: true}, nil
	case "off":
		return FolderTrustSettingsDomain{enabled: false}, nil
	default:
		return FolderTrustSettingsDomain{}, fmt.Errorf("invalid claude folder trust switch %q (use on or off)", text)
	}
}

// Enabled says whether folders are trusted.
func (f FolderTrustSettingsDomain) Enabled() bool { return f.enabled }

// Package daemon holds the Cajex home folder rules shared by the daemon and its clients.
package daemon

import "path/filepath"

const (
	hiddenDirectoryName = ".cajex"
	socketFileName      = "cajex.sock"
	lockFileName        = "cajex.lock"
	databaseFileName    = "cajex.db"
	tokenSecretFileName = "agent-token.key"
	agentFilesFolder    = "agents"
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

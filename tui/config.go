package tui

import (
	"time"

	"connectrpc.com/connect"
)

// Config carries everything the window needs from its host.
type Config struct {
	HTTPClient      connect.HTTPClient // h2c over the Daemon's socket
	BaseURL         string             // "http://cajex"
	SocketPath      string             // shown on the daemon-away screen
	Home            string             // passed to child commands as CAJEX_HOME
	ExecutablePath  string             // the cajex binary used for attach and merge
	AttachEnabled   bool               // false: attach answers "attach is not available yet"
	MergeEnabled    bool               // false: merge answers "merge is not available yet"
	RefreshInterval time.Duration      // default 1s
	RetryInterval   time.Duration      // default 2s while the Daemon is away
	DaemonProxy     IDaemonProxy       // optional override; nil builds the Connect proxy
	CommandProxy    ICajexCommandProxy // optional override; nil builds the exec proxy
}

// New builds the window model, filling defaults and any proxy the host did not inject.
func New(cfg Config) *Model {
	if cfg.RefreshInterval <= 0 {
		cfg.RefreshInterval = time.Second
	}
	if cfg.RetryInterval <= 0 {
		cfg.RetryInterval = 2 * time.Second
	}
	if cfg.DaemonProxy == nil {
		cfg.DaemonProxy = NewDaemonProxy(cfg.HTTPClient, cfg.BaseURL)
	}
	if cfg.CommandProxy == nil {
		cfg.CommandProxy = NewCajexCommandProxy(cfg.ExecutablePath, cfg.Home)
	}
	return &Model{cfg: cfg, workspace: NewWorkspaceDomain(), palette: NewPaletteDomain()}
}

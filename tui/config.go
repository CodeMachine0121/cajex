package tui

import (
	"os"
	"time"

	"connectrpc.com/connect"
)

// Config carries everything the window needs from its host.
type Config struct {
	HTTPClient      connect.HTTPClient // h2c over the Daemon's socket
	BaseURL         string             // "http://cajex"
	SocketPath      string             // shown on the daemon-away screen
	Home            string             // passed to child commands as CAJEX_HOME
	ExecutablePath  string             // the cajex binary used for merge
	MergeEnabled    bool               // false: merge answers "merge is not available yet"
	RefreshInterval time.Duration      // default 1s
	RetryInterval   time.Duration      // default 2s while the Daemon is away
	CountsInterval  time.Duration      // default 5s: how often tile titles learn the lines changed
	Clock           func() time.Time   // default time.Now: tells which agents ended before the window opened
	DaemonProxy     IDaemonProxy       // optional override; nil builds the Connect proxy
	CommandProxy    ICajexCommandProxy // optional override; nil builds the exec proxy
	ChangeProxy     IChangeProxy       // optional override; nil uses the Daemon proxy
	ShellProxy      IShellProxy        // optional override; nil builds the Connect proxy
	UserHome        string             // shortened to ~ in the Terminals tab row; default the user's home folder
	MacOptionKeys   bool               // true on macOS: Option+1-3 switch pages even when Option does not send Meta
}

// New builds the window model, filling defaults and any proxy the host did not inject.
func New(cfg Config) *Model {
	if cfg.RefreshInterval <= 0 {
		cfg.RefreshInterval = time.Second
	}
	if cfg.RetryInterval <= 0 {
		cfg.RetryInterval = 2 * time.Second
	}
	if cfg.CountsInterval <= 0 {
		cfg.CountsInterval = 5 * time.Second
	}
	if cfg.Clock == nil {
		cfg.Clock = time.Now
	}
	if cfg.DaemonProxy == nil {
		cfg.DaemonProxy = NewDaemonProxy(cfg.HTTPClient, cfg.BaseURL)
	}
	if cfg.CommandProxy == nil {
		cfg.CommandProxy = NewCajexCommandProxy(cfg.ExecutablePath, cfg.Home)
	}
	if cfg.ChangeProxy == nil {
		if changes, isChangeProxy := cfg.DaemonProxy.(IChangeProxy); isChangeProxy {
			cfg.ChangeProxy = changes
		} else {
			cfg.ChangeProxy = NewDaemonProxy(cfg.HTTPClient, cfg.BaseURL)
		}
	}
	if cfg.ShellProxy == nil {
		cfg.ShellProxy = NewShellProxy(cfg.HTTPClient, cfg.BaseURL)
	}
	if cfg.UserHome == "" {
		cfg.UserHome, _ = os.UserHomeDir()
	}
	workspace := NewWorkspaceDomain()
	pages := []IPage{NewAgentsPage(cfg, workspace), NewTerminalsPage(cfg, workspace), NewReviewPage(cfg.ChangeProxy, workspace)}
	return &Model{cfg: cfg, workspace: workspace, palette: NewPaletteDomain(), pages: pages, scope: NewKeyScopeDomain(cfg.MacOptionKeys)}
}

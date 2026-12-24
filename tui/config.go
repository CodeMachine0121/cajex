package tui

import (
	"os"
	"time"

	"connectrpc.com/connect"

	"github.com/CodeMachine0121/cajex/tui/agents"
	"github.com/CodeMachine0121/cajex/tui/client"
	"github.com/CodeMachine0121/cajex/tui/review"
	"github.com/CodeMachine0121/cajex/tui/terminals"
	"github.com/CodeMachine0121/cajex/tui/window"
)

// Config carries everything the window needs from its host.
type Config struct {
	HTTPClient      connect.HTTPClient // h2c over the Daemon's socket
	BaseURL         string             // "http://cajex"
	SocketPath      string             // shown on the daemon-away screen
	RefreshInterval time.Duration      // default 1s
	RetryInterval   time.Duration      // default 2s while the Daemon is away
	CountsInterval  time.Duration      // default 5s: how often tile titles learn the lines changed
	Clock           func() time.Time   // default time.Now: tells which agents ended before the window opened
	UserHome        string             // shortened to ~ in the Terminals tab row; default the user's home folder
	MacOptionKeys   bool               // true on macOS: Option+1-3 switch pages even when Option does not send Meta

	// The window reaches the Daemon through one Connect proxy over HTTPClient; a test injects its own for any part.
	WindowProxy IWindowProxy
	RemoteProxy IRemoteProxy
	AgentProxy  agents.IAgentProxy
	ChangeProxy review.IChangeProxy
	ShellProxy  terminals.IShellProxy
}

// New builds the window model, filling defaults and every proxy the host did not inject. It is the window's
// composition point: the frame, the pages and the one Daemon proxy they share are made here.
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
	if cfg.UserHome == "" {
		cfg.UserHome, _ = os.UserHomeDir()
	}
	daemon := client.NewDaemonProxy(cfg.HTTPClient, cfg.BaseURL)
	if cfg.WindowProxy == nil {
		cfg.WindowProxy = daemon
	}
	if cfg.RemoteProxy == nil {
		cfg.RemoteProxy = daemon
	}
	if cfg.AgentProxy == nil {
		cfg.AgentProxy = daemon
	}
	if cfg.ChangeProxy == nil {
		cfg.ChangeProxy = daemon
	}
	if cfg.ShellProxy == nil {
		cfg.ShellProxy = daemon
	}
	current := window.NewWindowDomain()
	pages := NewPagesDomain(
		agents.NewAgentsPage(cfg.AgentProxy, current, cfg.Clock(), cfg.CountsInterval),
		terminals.NewTerminalsPage(cfg.ShellProxy, current, cfg.UserHome),
		review.NewReviewPage(cfg.ChangeProxy, current),
	)
	refreshes := NewRefreshCycleDomain(cfg.WindowProxy, cfg.RefreshInterval, cfg.RetryInterval)
	return &Model{cfg: cfg, window: current, refreshes: refreshes, removals: NewRemovalPromptDomain(), palette: NewPaletteDomain(), pages: pages, scope: NewKeyScopeDomain(cfg.MacOptionKeys)}
}

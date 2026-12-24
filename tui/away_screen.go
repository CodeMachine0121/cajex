package tui

import (
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/x/ansi"

	"github.com/CodeMachine0121/cajex/tui/canvas"
)

// AwayScreenVo is the whole window while the Daemon cannot be reached.
type AwayScreenVo struct {
	SocketPath    string
	RetryInterval time.Duration
}

// View says, in the middle of the window, where the Daemon was looked for and how to start it.
func (a AwayScreenVo) View(width, height int) string {
	lines := []string{
		canvas.StyleRoseBold.Render("✗ Cannot reach the Cajex daemon"),
		"",
		"looked for: " + a.SocketPath,
		"start it with:  cajex daemon",
		"",
		canvas.StyleMuted.Render(fmt.Sprintf("retrying every %s · r retry now · q quit", a.RetryInterval)),
	}
	widest := 0
	for _, line := range lines {
		widest = max(widest, ansi.StringWidth(line))
	}
	indent := strings.Repeat(" ", max((width-widest)/2, 0))
	top := max((height-len(lines))/2, 0)
	rows := make([]string, max(height, 0))
	for index := range rows {
		if index >= top && index < top+len(lines) {
			rows[index] = ansi.Truncate(indent+lines[index-top], width, "…")
		}
	}
	return strings.Join(rows, "\n")
}

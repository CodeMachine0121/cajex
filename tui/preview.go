package tui

import (
	"io"
	"strings"

	"github.com/charmbracelet/x/vt" //nolint:staticcheck // the design pins x/vt, the same emulator the acceptance tests read the screen with
)

// PreviewDomain renders one agent's output stream through a terminal emulator.
type PreviewDomain struct {
	agentID  string
	emulator *vt.Emulator
}

// NewPreviewDomain creates the emulator for one agent. The emulator answers terminal queries (device attributes,
// cursor position) through an internal pipe whose Write blocks until someone reads it, so the replies are drained.
func NewPreviewDomain(agentID string, width, height int) *PreviewDomain {
	emulator := vt.NewEmulator(max(width, 1), max(height, 1))
	go func() { _, _ = io.Copy(io.Discard, emulator) }()
	return &PreviewDomain{agentID: agentID, emulator: emulator}
}

func (p *PreviewDomain) AgentID() string { return p.agentID }

func (p *PreviewDomain) Write(data []byte) {
	_, _ = p.emulator.Write(data)
}

func (p *PreviewDomain) Resize(width, height int) {
	p.emulator.Resize(max(width, 1), max(height, 1))
}

// Lines is the emulated screen as plain text, trailing spaces trimmed.
func (p *PreviewDomain) Lines() []string {
	lines := strings.Split(p.emulator.String(), "\n")
	for index, line := range lines {
		lines[index] = strings.TrimRight(line, " ")
	}
	return lines
}

// Close releases the emulator and stops the drain goroutine.
func (p *PreviewDomain) Close() {
	_ = p.emulator.Close()
}

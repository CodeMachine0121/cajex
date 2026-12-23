package orchestrator

import (
	"fmt"
	"strings"
	"time"

	"github.com/CodeMachine0121/cajex/internal/agent"
)

// QuietNoticeDomain is what a Parent Agent may have to be told about a Sub-agent that makes no progress any more.
type QuietNoticeDomain struct {
	look        agent.AgentLookDto
	reportedAt  time.Time
	workGivenAt time.Time
}

// NewQuietNoticeDomain gathers what the notice depends on: the Sub-agent as it is now, and when it last sent a Result
// Report and was last given work by its Parent Agent (zero for never).
func NewQuietNoticeDomain(look agent.AgentLookDto, reportedAt, workGivenAt time.Time) QuietNoticeDomain {
	return QuietNoticeDomain{look: look, reportedAt: reportedAt, workGivenAt: workGivenAt}
}

// OwesReport says whether the Parent Agent still waits for a Result Report: none was ever sent, or work was given since.
func (n QuietNoticeDomain) OwesReport() bool {
	return n.reportedAt.IsZero() || n.workGivenAt.After(n.reportedAt)
}

// QuietBody is the text of the notice about a Sub-agent that has been quiet for the time given.
func (n QuietNoticeDomain) QuietBody(quietFor time.Duration) string {
	return n.body(fmt.Sprintf("has been quiet for %s", quietFor.Truncate(time.Second)))
}

// EndedBody is the text of the notice about a Sub-agent that ended by itself.
func (n QuietNoticeDomain) EndedBody() string {
	return n.body("ended without a result report")
}

// body names the Sub-agent and what happened, without a cause, and holds as much of the newest output as a message can.
func (n QuietNoticeDomain) body(happened string) string {
	heading := fmt.Sprintf("%s (%s) %s", n.look.Agent.Name, n.look.Agent.ID, happened)
	if !n.look.OutputKept {
		return heading + "\n\nIts output is not available."
	}
	heading += "\n\nRecent output:\n"
	lines, size := n.look.Output, len(heading)
	first := len(lines)
	for first > 0 && size+len(lines[first-1])+1 <= maximumMessageBodyBytes {
		first--
		size += len(lines[first]) + 1
	}
	if first == len(lines) {
		return heading + "(none)"
	}
	return heading + strings.Join(lines[first:], "\n")
}

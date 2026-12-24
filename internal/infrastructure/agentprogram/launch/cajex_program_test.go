package launch

import (
	"os/exec"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCajexProgram_HookCommand(t *testing.T) {
	tests := []struct {
		name     string
		program  CajexProgram
		expected string
	}{
		{name: "Success: a plain place", program: "/opt/cajex", expected: `'/opt/cajex' inbox --hook codex`},
		{name: "Edge: blanks and a quote stay one word", program: `/Users/o'neil/my apps/cajex`, expected: `'/Users/o'\''neil/my apps/cajex' inbox --hook codex`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			command := tt.program.InboxHookCommand("codex")

			assert.Equal(t, tt.expected, command)
			words, err := exec.Command("sh", "-c", `for w in `+command+`; do printf '%s\n' "$w"; done`).Output()
			require.NoError(t, err)
			assert.Equal(t, string(tt.program)+"\ninbox\n--hook\ncodex\n", string(words), "a shell reads the place back as one word")
		})
	}
}

func TestCajexProgram_SessionHookCommand(t *testing.T) {
	tests := []struct {
		name     string
		program  CajexProgram
		protocol string
		expected string
	}{
		{name: "Success: a plain place", program: "/opt/cajex", protocol: "claude-code", expected: `'/opt/cajex' agent report-session --hook claude-code`},
		{name: "Edge: blanks and a quote stay one word", program: `/Users/o'neil/my apps/cajex`, protocol: "antigravity", expected: `'/Users/o'\''neil/my apps/cajex' agent report-session --hook antigravity`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			command := tt.program.SessionHookCommand(tt.protocol)

			assert.Equal(t, tt.expected, command)
			words, err := exec.Command("sh", "-c", `for w in `+command+`; do printf '%s\n' "$w"; done`).Output()
			require.NoError(t, err)
			assert.Equal(t, string(tt.program)+"\nagent\nreport-session\n--hook\n"+tt.protocol+"\n", string(words), "a shell reads the place back as one word")
		})
	}
}

func TestCajexProgram_StatusLineCommand(t *testing.T) {
	command := CajexProgram(`/Users/o'neil/my apps/cajex`).StatusLineCommand("claude-code", "/home/it's here/agents/a1")

	assert.Equal(t, `'/Users/o'\''neil/my apps/cajex' agent status-line --hook claude-code --files '/home/it'\''s here/agents/a1'`, command)
	words, err := exec.Command("sh", "-c", `for w in `+command+`; do printf '%s\n' "$w"; done`).Output()
	require.NoError(t, err)
	assert.Equal(t, "/Users/o'neil/my apps/cajex\nagent\nstatus-line\n--hook\nclaude-code\n--files\n/home/it's here/agents/a1\n", string(words))
}

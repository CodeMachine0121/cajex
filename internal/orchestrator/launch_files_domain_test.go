package orchestrator

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestClaudeLaunchFilesDomain(t *testing.T) {
	t.Run("the bridge runs this program with the agent's token and the home folder", func(t *testing.T) {
		files := NewClaudeLaunchFilesDomain("/opt/cajex", "token-1", "/home/.cajex")

		var config map[string]map[string]map[string]any
		require.NoError(t, json.Unmarshal(files.McpConfig(), &config))

		bridge := config["mcpServers"]["cajex-orchestrator"]
		assert.Equal(t, "stdio", bridge["type"])
		assert.Equal(t, "/opt/cajex", bridge["command"])
		assert.Equal(t, []any{"mcp"}, bridge["args"])
		assert.Equal(t, map[string]any{"CAJEX_AGENT_TOKEN": "token-1", "CAJEX_HOME": "/home/.cajex"}, bridge["env"])
	})
	t.Run("unread messages are shown when a turn begins and when the agent is about to stop", func(t *testing.T) {
		files := NewClaudeLaunchFilesDomain("/opt/cajex", "token-1", "/home/.cajex")

		var settings struct {
			Hooks map[string][]map[string][]map[string]string `json:"hooks"`
		}
		require.NoError(t, json.Unmarshal(files.Settings(), &settings))

		for _, event := range []string{"UserPromptSubmit", "Stop"} {
			require.Len(t, settings.Hooks[event], 1, event)
			hook := settings.Hooks[event][0]["hooks"][0]
			assert.Equal(t, "command", hook["type"])
			assert.Equal(t, "'/opt/cajex' inbox --hook", hook["command"])
		}
	})
	t.Run("the prompt suggests nothing, so the Developer types into an empty prompt", func(t *testing.T) {
		files := NewClaudeLaunchFilesDomain("/opt/cajex", "token-1", "/home/.cajex")

		var settings map[string]any
		require.NoError(t, json.Unmarshal(files.Settings(), &settings))

		assert.Equal(t, false, settings["promptSuggestionEnabled"])
	})
	t.Run("a program path with a quote is still one shell word", func(t *testing.T) {
		files := NewClaudeLaunchFilesDomain("/opt/it's here/cajex", "token-1", "/h")

		assert.Contains(t, string(files.Settings()), `'/opt/it'\\''s here/cajex' inbox --hook`)
	})
}

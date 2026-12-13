package agentprogram

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestNewAgentProgramKind(t *testing.T) {
	tests := []struct {
		name          string
		nameOrPlace   string
		expectedKind  AgentProgramKind
		expectedFound bool
	}{
		{name: "Success: an id", nameOrPlace: " codex ", expectedKind: AgentProgramCodex, expectedFound: true},
		{name: "Success: a display name", nameOrPlace: "Claude Code", expectedKind: AgentProgramClaudeCode, expectedFound: true},
		{name: "Success: a usual name", nameOrPlace: "agy", expectedKind: AgentProgramAntigravity, expectedFound: true},
		{name: "Success: a place whose program has a usual name", nameOrPlace: "/Applications/OpenCode.app/Contents/Resources/opencode-cli", expectedKind: AgentProgramOpenCode, expectedFound: true},
		{name: "Fail: any other program", nameOrPlace: "/bin/bash"},
		{name: "Fail: nothing", nameOrPlace: ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			kind, found := NewAgentProgramKind(tt.nameOrPlace)

			assert.Equal(t, tt.expectedFound, found)
			assert.Equal(t, tt.expectedKind, kind)
		})
	}
}

func TestAgentProgramCapabilities_Resumable(t *testing.T) {
	for _, kind := range []AgentProgramKind{AgentProgramClaudeCode, AgentProgramOpenCode, AgentProgramAntigravity} {
		assert.True(t, kind.Capabilities().Resumable, "%s should be resumable", kind)
	}
	for _, kind := range []AgentProgramKind{AgentProgramCodex, AgentProgramJunie} {
		assert.False(t, kind.Capabilities().Resumable, "%s should not be resumable", kind)
	}
	assert.True(t, AgentProgramAntigravity.Capabilities().DiscoversSession)
	for _, kind := range []AgentProgramKind{AgentProgramClaudeCode, AgentProgramCodex, AgentProgramOpenCode, AgentProgramJunie} {
		assert.False(t, kind.Capabilities().DiscoversSession, "%s should not discover its session", kind)
	}
}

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
	for _, kind := range AgentProgramKinds {
		assert.True(t, kind.Capabilities().Resumable, "every supported program is resumable: %s", kind)
	}
}

func TestProgramVersionVo_IsBefore(t *testing.T) {
	tests := []struct {
		name     string
		printed  string
		minimum  string
		expected bool
	}{
		{name: "older", printed: "2.1.334 (Claude Code)", minimum: "2.1.335", expected: true},
		{name: "the same", printed: "2.1.335 (Claude Code)", minimum: "2.1.335"},
		{name: "compared as numbers", printed: "2.1.1000", minimum: "2.1.335"},
		{name: "a higher first number", printed: "opencode v3.0.0", minimum: "2.1"},
		{name: "a missing part is zero", printed: "2.0.0", minimum: "2.0"},
		{name: "one release before", printed: "1.18.3", minimum: "2.0", expected: true},
		{name: "not known", printed: "nightly", minimum: "2.0"},
		{name: "no minimum", printed: "0.0.1", minimum: ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.expected, NewProgramVersionVo(tt.printed).IsBefore(NewProgramVersionVo(tt.minimum)))
		})
	}
}

func TestAgentProgramKind_IsRunBy(t *testing.T) {
	for executable, expected := range map[string]bool{
		"/opt/bin/codex": true, "/lib/codex-aarch64-apple-darwin": true, "/opt/bin/codexlike": false, "/opt/bin/claude": false, "": false,
	} {
		assert.Equal(t, expected, AgentProgramCodex.IsRunBy(executable), executable)
	}
}

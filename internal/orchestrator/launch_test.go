package orchestrator

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/CodeMachine0121/cajex/internal/agent"
)

func TestAgentLaunchPreparer_Prepare(t *testing.T) {
	key := newTestKey(t)
	settings := LaunchSettingsVo{ProgramPath: "/opt/cajex", HomeDirectory: "/home/.cajex", AgentFilesDirectory: "/home/.cajex/agents"}
	launch := agent.LaunchDto{AgentID: "a1", ProjectID: "p1", SpawnDepth: 1, Command: "claude"}

	tests := []struct {
		name              string
		launch            agent.LaunchDto
		setup             func(files *MockPrivateFileProxy)
		expectedArguments []string
		expectedError     error
	}{
		{
			name:   "Success: Claude Code gets the bridge and the turn reminders",
			launch: launch,
			setup: func(files *MockPrivateFileProxy) {
				files.On("WriteFile", "/home/.cajex/agents/a1/mcp.json", mock.MatchedBy(func(content []byte) bool {
					return strings.Contains(string(content), `"cajex-orchestrator"`)
				})).Return(nil)
				files.On("WriteFile", "/home/.cajex/agents/a1/settings.json", mock.MatchedBy(func(content []byte) bool {
					return strings.Contains(string(content), "inbox --hook")
				})).Return(nil)
			},
			expectedArguments: []string{"--mcp-config", "/home/.cajex/agents/a1/mcp.json", "--settings", "/home/.cajex/agents/a1/settings.json"},
		},
		{
			name:   "Success: Claude Code by full path is still Claude Code",
			launch: agent.LaunchDto{AgentID: "a1", ProjectID: "p1", Command: "/usr/local/bin/claude"},
			setup: func(files *MockPrivateFileProxy) {
				files.On("WriteFile", mock.Anything, mock.Anything).Return(nil)
			},
			expectedArguments: []string{"--mcp-config", "/home/.cajex/agents/a1/mcp.json", "--settings", "/home/.cajex/agents/a1/settings.json"},
		},
		{
			name:   "Success: another program only gets its token and the home folder",
			launch: agent.LaunchDto{AgentID: "a1", ProjectID: "p1", Command: "sh"},
			setup:  func(*MockPrivateFileProxy) {},
		},
		{
			name:   "Fail: the bridge file cannot be written",
			launch: launch,
			setup: func(files *MockPrivateFileProxy) {
				files.On("WriteFile", "/home/.cajex/agents/a1/mcp.json", mock.Anything).Return(errBoom)
			},
			expectedError: errBoom,
		},
		{
			name:   "Fail: the settings file cannot be written",
			launch: launch,
			setup: func(files *MockPrivateFileProxy) {
				files.On("WriteFile", "/home/.cajex/agents/a1/mcp.json", mock.Anything).Return(nil)
				files.On("WriteFile", "/home/.cajex/agents/a1/settings.json", mock.Anything).Return(errBoom)
			},
			expectedError: errBoom,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			files := new(MockPrivateFileProxy)
			tt.setup(files)
			preparer := NewAgentLaunchPreparer(key, files, new(MockFolderTrustProxy), settings, func() time.Time { return now })

			additions, err := preparer.Prepare(context.Background(), tt.launch)

			if tt.expectedError != nil {
				assert.ErrorIs(t, err, tt.expectedError)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.expectedArguments, additions.Arguments)
			assert.Equal(t, "/home/.cajex", additions.Environment["CAJEX_HOME"])
			claims, verifyErr := key.Verify(additions.Environment["CAJEX_AGENT_TOKEN"], now.Add(6*24*time.Hour))
			require.NoError(t, verifyErr, "the token binds the agent's project and is good for at least six days")
			assert.Equal(t, tt.launch.ProjectID, claims.ProjectID)
			assert.Equal(t, tt.launch.AgentID, claims.AgentID)
			assert.Equal(t, tt.launch.SpawnDepth, claims.SpawnDepth)
			_, expiredErr := key.Verify(additions.Environment["CAJEX_AGENT_TOKEN"], now.Add(8*24*time.Hour))
			assert.ErrorIs(t, expiredErr, ErrAgentTokenInvalid)
			files.AssertExpectations(t)
		})
	}

	t.Run("the token in the bridge file is the agent's own token", func(t *testing.T) {
		files := new(MockPrivateFileProxy)
		var written []byte
		files.On("WriteFile", mock.MatchedBy(func(path string) bool { return path == "/home/.cajex/agents/a1/mcp.json" }), mock.Anything).
			Run(func(args mock.Arguments) { written = args.Get(1).([]byte) }).Return(nil)
		files.On("WriteFile", mock.Anything, mock.Anything).Return(nil)
		preparer := NewAgentLaunchPreparer(key, files, new(MockFolderTrustProxy), settings, func() time.Time { return now })

		additions, err := preparer.Prepare(context.Background(), launch)

		require.NoError(t, err)
		assert.Contains(t, string(written), additions.Environment["CAJEX_AGENT_TOKEN"])
	})
}

func TestAgentLaunchPreparer_PrepareTrustsTheFolder(t *testing.T) {
	trusting := LaunchSettingsVo{ProgramPath: "/opt/cajex", HomeDirectory: "/home/.cajex", AgentFilesDirectory: "/home/.cajex/agents", TrustFolders: true}
	notTrusting := trusting
	notTrusting.TrustFolders = false
	tests := []struct {
		name          string
		settings      LaunchSettingsVo
		command       string
		trustError    error
		expectTrusted bool
	}{
		{name: "Success: Claude Code's starting folder is trusted first", settings: trusting, command: "claude", expectTrusted: true},
		{name: "Success: a folder that cannot be trusted still starts the agent", settings: trusting, command: "/usr/local/bin/claude", trustError: ErrFolderTrustUnavailable, expectTrusted: true},
		{name: "Success: nothing is trusted when the Developer turned it off", settings: notTrusting, command: "claude"},
		{name: "Success: another program is never affected", settings: trusting, command: "codex"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			files := new(MockPrivateFileProxy)
			files.On("WriteFile", mock.Anything, mock.Anything).Return(nil)
			folderTrust := new(MockFolderTrustProxy)
			folderTrust.On("Trust", "/work/blog", map[string]string{"CLAUDE_CONFIG_DIR": "/agent/config"}).Return(tt.trustError).Maybe()
			preparer := NewAgentLaunchPreparer(newTestKey(t), files, folderTrust, tt.settings, func() time.Time { return now })

			additions, err := preparer.Prepare(context.Background(), agent.LaunchDto{
				AgentID: "a1", ProjectID: "p1", Command: tt.command, WorkingDirectory: "/work/blog",
				Environment: map[string]string{"CLAUDE_CONFIG_DIR": "/agent/config"},
			})

			require.NoError(t, err)
			assert.NotEmpty(t, additions.Environment["CAJEX_AGENT_TOKEN"])
			if tt.expectTrusted {
				folderTrust.AssertCalled(t, "Trust", "/work/blog", map[string]string{"CLAUDE_CONFIG_DIR": "/agent/config"})
			} else {
				folderTrust.AssertNotCalled(t, "Trust", mock.Anything, mock.Anything)
			}
		})
	}
}

func TestAgentLaunchPreparer_Release(t *testing.T) {
	settings := LaunchSettingsVo{AgentFilesDirectory: "/home/.cajex/agents"}
	tests := []struct {
		name          string
		agentID       string
		removeError   error
		expectedPath  string
		expectedError bool
	}{
		{name: "Success: the agent's folder is removed", agentID: "a1", expectedPath: "/home/.cajex/agents/a1"},
		{name: "Fail: the folder cannot be removed", agentID: "a1", removeError: errBoom, expectedPath: "/home/.cajex/agents/a1", expectedError: true},
		{name: "Fail: an empty id is refused", agentID: "", expectedError: true},
		{name: "Fail: a parent folder is refused", agentID: "..", expectedError: true},
		{name: "Fail: the folder itself is refused", agentID: ".", expectedError: true},
		{name: "Fail: a path is refused", agentID: "../other", expectedError: true},
		{name: "Fail: a nested path is refused", agentID: "a/b", expectedError: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			files := new(MockPrivateFileProxy)
			if tt.expectedPath != "" {
				files.On("RemoveDirectory", tt.expectedPath).Return(tt.removeError)
			}
			preparer := NewAgentLaunchPreparer(newTestKey(t), files, new(MockFolderTrustProxy), settings, func() time.Time { return now })

			err := preparer.Release(context.Background(), tt.agentID)

			if tt.expectedError {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
			}
			files.AssertExpectations(t)
		})
	}
}

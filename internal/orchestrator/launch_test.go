package orchestrator

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/CodeMachine0121/cajex/internal/agent"
	"github.com/CodeMachine0121/cajex/internal/agentprogram"
)

func TestAgentLaunchPreparer_Prepare(t *testing.T) {
	key := newTestKey(t)
	launch := agent.LaunchDto{
		AgentID: "a1", ProjectID: "p1", SpawnDepth: 1, Program: agentprogram.AgentProgramCodex, Model: "gpt-5.5",
		PermissionLevel: agentprogram.PermissionLevelApproveEdits, Task: "review it", Arguments: []string{"--search"},
		WorkingDirectory: "/work/blog", Environment: map[string]string{"OWN": "yes"},
		ProgramSessionID: "sess-1", Resume: true,
	}
	tests := []struct {
		name          string
		launch        agent.LaunchDto
		trustFolders  bool
		noEnvironment bool
		proxyError    error
		expectedError error
	}{
		{name: "Success: the program's proxy frames the launch, folder trust on", launch: launch, trustFolders: true},
		{name: "Success: folder trust off reaches the proxy; a proxy that sets no environment still gets the token", launch: launch, noEnvironment: true},
		{name: "Fail: what the proxy cannot write fails the launch", launch: launch, proxyError: errBoom, expectedError: errBoom},
		{
			name: "Fail: a program without a proxy is refused", launch: agent.LaunchDto{AgentID: "a1", ProjectID: "p1", Program: "bash"},
			expectedError: agentprogram.ErrProgramUnsupported,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			proxy := new(MockAgentProgramProxy)
			var given ProgramLaunchDto
			programEnvironment, expectedEnvironment := map[string]string{"PROGRAM_SETTING": "on", "CAJEX_AGENT_TOKEN": "forged"}, map[string]string{"PROGRAM_SETTING": "on"}
			if tt.noEnvironment {
				programEnvironment, expectedEnvironment = nil, map[string]string{}
			}
			proxy.On("Prepare", mock.Anything, mock.Anything).Run(func(args mock.Arguments) { given = args.Get(1).(ProgramLaunchDto) }).
				Return(ProgramLaunchAdditionsDto{Arguments: []string{"-c", "x", "--search", "-m", "gpt-5.5"}, Environment: programEnvironment, ProgramSessionID: "sess-out"}, tt.proxyError).Maybe()
			settings := LaunchSettingsVo{ProgramPath: "/opt/cajex", HomeDirectory: "/home/.cajex", AgentFilesDirectory: "/home/.cajex/agents", TrustFolders: tt.trustFolders}
			preparer := NewAgentLaunchPreparer(key, new(MockPrivateFileProxy), map[agentprogram.AgentProgramKind]IAgentProgramProxy{
				agentprogram.AgentProgramCodex: proxy,
			}, settings, func() time.Time { return now })

			additions, err := preparer.Prepare(context.Background(), tt.launch)

			if tt.expectedError != nil {
				assert.ErrorIs(t, err, tt.expectedError)
				return
			}
			require.NoError(t, err)
			token := additions.Environment["CAJEX_AGENT_TOKEN"]
			assert.Equal(t, ProgramLaunchDto{
				AgentID: "a1", Token: token, CajexProgram: "/opt/cajex", CajexHome: "/home/.cajex", AgentFilesFolder: "/home/.cajex/agents/a1",
				WorkingDirectory: "/work/blog", Environment: map[string]string{"OWN": "yes"}, Options: []string{"--search"}, Model: "gpt-5.5",
				PermissionLevel: agentprogram.PermissionLevelApproveEdits, Task: "review it", TrustFolders: tt.trustFolders,
				ProgramSessionID: "sess-1", Resume: true,
			}, given)
			assert.Equal(t, []string{"-c", "x", "--search", "-m", "gpt-5.5"}, additions.Arguments)
			assert.Equal(t, "sess-out", additions.ProgramSessionID)
			expectedEnvironment["CAJEX_AGENT_TOKEN"], expectedEnvironment["CAJEX_HOME"] = token, "/home/.cajex"
			assert.Equal(t, expectedEnvironment, additions.Environment, "the token and the home win over anything the proxy sets")
			claims, verifyErr := key.Verify(token, now.Add(6*24*time.Hour))
			require.NoError(t, verifyErr, "the token binds the agent's project and is good for at least six days")
			assert.Equal(t, AgentTokenClaimsVo{ProjectID: "p1", AgentID: "a1", SpawnDepth: 1, ExpiresAt: claims.ExpiresAt}, claims)
			_, expiredErr := key.Verify(token, now.Add(8*24*time.Hour))
			assert.ErrorIs(t, expiredErr, ErrAgentTokenInvalid)
		})
	}
}

func TestAgentLaunchPreparer_Release(t *testing.T) {
	settings := LaunchSettingsVo{AgentFilesDirectory: "/home/.cajex/agents"}
	tests := []struct {
		name          string
		agentID       string
		program       agentprogram.AgentProgramKind
		releaseError  error
		removeError   error
		expectedPath  string
		expectedError bool
	}{
		{name: "Success: the program's proxy undoes its part first, then the agent's folder is removed", agentID: "a1", program: agentprogram.AgentProgramAntigravity, expectedPath: "/home/.cajex/agents/a1"},
		{name: "Success: an agent of no supported program only has its folder removed", agentID: "a1", program: "bash", expectedPath: "/home/.cajex/agents/a1"},
		{name: "Fail: what the proxy cannot undo is reported and the folder that records it is kept", agentID: "a1", program: agentprogram.AgentProgramAntigravity, releaseError: errBoom, expectedError: true},
		{name: "Fail: the folder cannot be removed", agentID: "a1", program: "bash", removeError: errBoom, expectedPath: "/home/.cajex/agents/a1", expectedError: true},
		{name: "Fail: an empty id is refused", agentID: "", expectedError: true},
		{name: "Fail: a parent folder is refused", agentID: "..", expectedError: true},
		{name: "Fail: a nested path is refused", agentID: "a/b", expectedError: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			files, proxy, order := new(MockPrivateFileProxy), new(MockAgentProgramProxy), []string{}
			proxy.On("Release", mock.Anything, ProgramLaunchDto{AgentID: "a1", AgentFilesFolder: "/home/.cajex/agents/a1", WorkingDirectory: "/work"}).
				Run(func(mock.Arguments) { order = append(order, "proxy") }).Return(tt.releaseError).Maybe()
			if tt.expectedPath != "" {
				files.On("RemoveDirectory", tt.expectedPath).Run(func(mock.Arguments) { order = append(order, "folder") }).Return(tt.removeError)
			}
			preparer := NewAgentLaunchPreparer(newTestKey(t), files, map[agentprogram.AgentProgramKind]IAgentProgramProxy{
				agentprogram.AgentProgramAntigravity: proxy,
			}, settings, func() time.Time { return now })

			err := preparer.Release(context.Background(), agent.LaunchDto{AgentID: tt.agentID, Program: tt.program, WorkingDirectory: "/work"})

			if tt.expectedError {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
			}
			files.AssertExpectations(t)
			if tt.program == agentprogram.AgentProgramAntigravity && tt.releaseError == nil {
				assert.Equal(t, []string{"proxy", "folder"}, order, "the proxy reads its marks before the folder goes")
			}
			if tt.releaseError != nil {
				files.AssertNotCalled(t, "RemoveDirectory", mock.Anything)
			}
			if tt.agentID != "a1" {
				proxy.AssertNotCalled(t, "Release", mock.Anything, mock.Anything)
			}
		})
	}
}

func TestAgentLaunchPreparer_FindSession(t *testing.T) {
	now := time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC)
	settings := LaunchSettingsVo{ProgramPath: "/opt/cajex", HomeDirectory: "/home/.cajex", AgentFilesDirectory: "/home/.cajex/agents"}

	t.Run("Success: forwards FindSession to the program proxy", func(t *testing.T) {
		proxy := new(MockAgentProgramProxy)
		proxy.On("FindSession", mock.Anything, ProgramLaunchDto{
			AgentID: "a1", WorkingDirectory: "/work/shop", Environment: map[string]string{"HOME": "/home/dev"},
		}).Return(ProgramSessionFindingVo{Status: ProgramSessionFound, SessionID: "conv-123"}, nil).Once()
		preparer := NewAgentLaunchPreparer(newTestKey(t), new(MockPrivateFileProxy), map[agentprogram.AgentProgramKind]IAgentProgramProxy{
			agentprogram.AgentProgramAntigravity: proxy,
		}, settings, func() time.Time { return now })

		finding, err := preparer.FindSession(context.Background(), agent.LaunchDto{
			AgentID: "a1", Program: agentprogram.AgentProgramAntigravity, WorkingDirectory: "/work/shop", Environment: map[string]string{"HOME": "/home/dev"},
		})

		require.NoError(t, err)
		assert.Equal(t, agent.SessionFindingVo{Status: agent.SessionDiscoveryFound, SessionID: "conv-123"}, finding)
		proxy.AssertExpectations(t)
	})

	t.Run("Success: unknown program returns not_yet", func(t *testing.T) {
		preparer := NewAgentLaunchPreparer(newTestKey(t), new(MockPrivateFileProxy), map[agentprogram.AgentProgramKind]IAgentProgramProxy{}, settings, func() time.Time { return now })

		finding, err := preparer.FindSession(context.Background(), agent.LaunchDto{AgentID: "a1", Program: "bash"})

		require.NoError(t, err)
		assert.Equal(t, agent.SessionFindingVo{Status: agent.SessionDiscoveryNotYet}, finding)
	})
}

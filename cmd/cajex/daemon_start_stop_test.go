package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"connectrpc.com/connect"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	projectv1 "github.com/CodeMachine0121/cajex/gen/cajex/project/v1"
	"github.com/CodeMachine0121/cajex/gen/cajex/project/v1/projectv1connect"
	"github.com/CodeMachine0121/cajex/internal/agentprogram"
	"github.com/CodeMachine0121/cajex/internal/daemon"
	"github.com/CodeMachine0121/cajex/internal/infrastructure/sqlite"
	"github.com/CodeMachine0121/cajex/internal/infrastructure/uds"
	"github.com/CodeMachine0121/cajex/internal/job"
)

func TestServeDaemon_ReportsTheFirstOfTwoBadSettings(t *testing.T) {
	tests := []struct {
		name     string
		args     []string
		expected string
	}{
		{name: "guardrails before programs", args: []string{"--default-program", "aider", "--project-concurrency=-1"}, expected: `cajex daemon: invalid project concurrency "-1"`},
		{name: "programs before folder trust", args: []string{"--folder-trust", "maybe", "--default-program", "aider"}, expected: `cajex daemon: default agent program "aider"`},
		{name: "folder trust before quiet time", args: []string{"--quiet-time", "-1m", "--folder-trust", "maybe"}, expected: "cajex daemon: invalid folder trust switch"},
		{name: "quiet time before agent wake", args: []string{"--agent-wake", "maybe", "--quiet-time", "-1m"}, expected: `cajex daemon: invalid quiet time "-1m"`},
		{name: "agent wake before jobs", args: []string{"--background-jobs", "maybe", "--agent-wake", "maybe"}, expected: `cajex daemon: invalid agent wake "maybe"`},
		{name: "jobs before remote access", args: []string{"--tailscale", "maybe", "--background-jobs", "maybe"}, expected: "cajex daemon: invalid background jobs switch"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var stderr bytes.Buffer

			code := serveDaemon(append([]string{"--home", shortHome(t)}, tt.args...), &stderr)

			assert.Equal(t, 2, code)
			assert.True(t, strings.HasPrefix(stderr.String(), tt.expected), stderr.String())
			assert.Equal(t, 1, strings.Count(stderr.String(), "\n"))
		})
	}
}

func TestServeDaemon_RemoteAccessThatCannotStartEndsTheDaemon(t *testing.T) {
	home := shortHome(t)
	blocker := filepath.Join(home, "file")
	require.NoError(t, os.WriteFile(blocker, nil, 0o600))
	var stderr lockedBuffer

	code := serveDaemon([]string{"--home", home, "--database", "file::memory:", "--tailscale", "on", "--tailscale-state-dir", filepath.Join(blocker, "state")}, &stderr)

	assert.Equal(t, 1, code)
	assert.Contains(t, stderr.String(), "cajex daemon: cannot create tailscale state directory "+filepath.Join(blocker, "state"))
	assert.NoFileExists(t, filepath.Join(home, "cajex.sock"))
}

func TestServeDaemon_ASecondDaemonLeavesTheSnapshotsAlone(t *testing.T) {
	home := startTestDaemon(t)
	kept := filepath.Join(home, "snapshots", "snapshot-of-the-first")
	require.NoError(t, os.MkdirAll(kept, 0o700))
	var stderr bytes.Buffer

	code := serveDaemon([]string{"--home", home, "--database", "file::memory:"}, &stderr)

	assert.Equal(t, 1, code)
	assert.Contains(t, stderr.String(), "(home "+home+")\n")
	assert.DirExists(t, kept)
}

func TestRegisterFeatures_AForgottenProjectIsClearedAgentsThenMessagesThenTerminals(t *testing.T) {
	homeDir := shortHome(t)
	store, err := sqlite.Open("file::memory:")
	require.NoError(t, err)
	t.Cleanup(func() {
		if connection, err := store.DB(); err == nil {
			_ = connection.Close()
		}
	})
	guardrails, err := daemon.NewGuardrailSettingsDomain(daemon.GuardrailSettingsSourcesDto{})
	require.NoError(t, err)
	programs, err := agentprogram.NewAgentProgramSettingsDomain(agentprogram.AgentProgramSettingsSourcesDto{})
	require.NoError(t, err)
	folderTrust, err := daemon.NewFolderTrustSettingsDomain("off", "")
	require.NoError(t, err)
	jobs, err := job.NewBackgroundJobSettingsDomain("off", "", "0", "")
	require.NoError(t, err)
	served, err := registerFeatures(store, featureSettings{
		Version: "test", Jobs: jobs, Home: daemon.NewHomeDomain(homeDir, "", ""), ProgramPath: "/bin/true",
		Guardrails: guardrails, ShellProgram: "/bin/sh", Programs: programs, FolderTrust: folderTrust, WorktreeHome: filepath.Join(homeDir, "worktrees"),
	})
	require.NoError(t, err)
	cleared := []string{}
	require.NoError(t, store.Callback().Delete().Before("gorm:delete").Register("test:note_table", func(statement *gorm.DB) {
		cleared = append(cleared, statement.Statement.Table)
	}))
	listener, err := uds.Listen(filepath.Join(homeDir, "test.sock"), filepath.Join(homeDir, "test.lock"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = listener.Close() })
	ctx, stopServing := context.WithCancel(context.Background())
	t.Cleanup(stopServing)
	go func() { _ = uds.Serve(ctx, listener.NetListener(), served.Handler, served.ConnContext) }()
	client := projectv1connect.NewProjectServiceClient(uds.NewHTTPClient(filepath.Join(homeDir, "test.sock")), "http://cajex")
	name := "shop"
	_, err = client.RegisterProject(ctx, connect.NewRequest(&projectv1.RegisterProjectRequest{Path: t.TempDir(), Name: &name}))
	require.NoError(t, err)

	_, err = client.UnregisterProject(ctx, connect.NewRequest(&projectv1.UnregisterProjectRequest{Project: name}))

	require.NoError(t, err)
	assert.Equal(t, []string{"projects", "agents", "messages", "agent_worktrees", "shells", "shell_tabs"}, cleared)
}

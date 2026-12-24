package main

import (
	"bytes"
	"context"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"connectrpc.com/connect"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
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

	code := serveDaemon([]string{"--home", home, "--database", "file::memory:", "--tailscale", "on", "--tailscale-state-directory", filepath.Join(blocker, "state")}, &stderr)

	assert.Equal(t, 1, code)
	assert.Contains(t, stderr.String(), "cajex daemon: cannot create tailscale state directory "+filepath.Join(blocker, "state"))
	assert.NoFileExists(t, filepath.Join(home, "cajex.sock"))
}

// holdHome holds a fresh home as a Daemon does.
func holdHome(t *testing.T) (daemonPlace, *heldHome) {
	t.Helper()
	place := daemonPlace{home: daemon.NewHomeDomain(shortHome(t), "", ""), programPath: "/bin/true", shellProgram: "/bin/sh", worktreeHome: t.TempDir()}
	held, err := place.Hold("file::memory:")
	require.NoError(t, err)
	return place, held
}

func TestHeldHome_Close_EndsTheJobsBeforeTheStoreCloses(t *testing.T) {
	tests := []struct {
		name  string
		close func(held *heldHome)
	}{
		{name: "jobs that still run", close: func(held *heldHome) { held.Close() }},
		{name: "jobs that were stopped before", close: func(held *heldHome) { held.StopJobs(); held.Close() }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, held := holdHome(t)
			connection, err := held.store.DB()
			require.NoError(t, err)
			begun, uses := make(chan struct{}), make(chan error, 100)
			begin := sync.OnceFunc(func() { close(begun) })
			backgroundJob := new(job.MockBackgroundJob)
			backgroundJob.On("Interval").Return(time.Millisecond)
			// A run that is told to end still uses the store for a while.
			backgroundJob.On("Run", mock.Anything).Run(func(args mock.Arguments) {
				begin()
				<-args.Get(0).(context.Context).Done()
				time.Sleep(50 * time.Millisecond)
				uses <- connection.Ping()
			}).Return(nil)
			settings, err := job.NewBackgroundJobSettingsDomain("on", "", "", "")
			require.NoError(t, err)
			held.StartJobs(t.Context(), job.NewJobScheduler([]job.IBackgroundJob{backgroundJob}, settings, slog.New(slog.DiscardHandler)))
			<-begun

			tt.close(held)

			require.NotEmpty(t, uses, "the home was let go while a job still ran")
			for len(uses) > 0 {
				assert.NoError(t, <-uses, "the store was closed while a job still ran")
			}
			assert.Error(t, connection.Ping(), "the store is closed")
		})
	}
}

func TestHeldHome_Close_WithoutJobs(t *testing.T) {
	place, held := holdHome(t)

	held.Close()

	again, err := place.Hold("file::memory:")
	require.NoError(t, err, "the home is free")
	again.Close()
}

func TestNewRunningDaemon_RemoteAccessThatCannotStartLeavesNoJobBehind(t *testing.T) {
	place, held := holdHome(t)
	blocker := filepath.Join(t.TempDir(), "file")
	require.NoError(t, os.WriteFile(blocker, nil, 0o600))
	var parsed bytes.Buffer
	settings, ok := parseDaemonSettings("cajex daemon serve", []string{
		"--folder-trust", "off", "--worktree-cleanup-interval", "1ms", "--tailscale", "on", "--tailscale-state-directory", filepath.Join(blocker, "state"),
	}, &parsed)
	require.True(t, ok, parsed.String())
	var logged lockedBuffer

	_, err := newRunningDaemon(t.Context(), held, settings.FeaturesAt(place, stopRequest(func() {})), settings.remote, slog.New(slog.NewTextHandler(&logged, nil)))
	held.Close()

	require.ErrorContains(t, err, "cannot create tailscale state directory")
	// A job left behind would run on the closed store, every millisecond.
	time.Sleep(50 * time.Millisecond)
	assert.NotContains(t, logged.String(), "background job failed")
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

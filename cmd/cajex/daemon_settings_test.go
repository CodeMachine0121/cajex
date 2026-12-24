package main

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// renamedSetting is a setting of the Daemon whose names changed, with two values for it.
type renamedSetting struct {
	flag, oldFlag               string
	environment, oldEnvironment string
	one, other                  string
	read                        func(settings daemonSettings) string
}

func TestDaemonSettings_RenamedOnesKeepTheirOldNames(t *testing.T) {
	settings := []renamedSetting{
		{
			flag: "--worktree-cleanup-interval", oldFlag: "--worktree-gc-interval",
			environment: "CAJEX_WORKTREE_CLEANUP_INTERVAL", oldEnvironment: "CAJEX_WORKTREE_GC_INTERVAL", one: "1m0s", other: "2m0s",
			read: func(settings daemonSettings) string {
				return settings.jobs.WorktreeGarbageCollectionInterval().Round(time.Second).String()
			},
		},
		{
			flag: "--tailscale-address", oldFlag: "--tailscale-addr", environment: "CAJEX_TAILSCALE_ADDRESS", oldEnvironment: "CAJEX_TAILSCALE_ADDR",
			one: ":1001", other: ":1002", read: func(settings daemonSettings) string { return settings.remote.ListenAddress() },
		},
		{
			flag: "--tailscale-state-directory", oldFlag: "--tailscale-state-dir",
			environment: "CAJEX_TAILSCALE_STATE_DIRECTORY", oldEnvironment: "CAJEX_TAILSCALE_STATE_DIR",
			one: "/state/one", other: "/state/two", read: func(settings daemonSettings) string { return settings.remote.StateDirectory() },
		},
	}
	for _, setting := range settings {
		tests := []struct {
			name        string
			args        []string
			environment map[string]string
			expected    string
		}{
			{name: "the new flag", args: []string{setting.flag, setting.one}, expected: setting.one},
			{name: "the old flag", args: []string{setting.oldFlag, setting.one}, expected: setting.one},
			{name: "both flags, the new one later", args: []string{setting.oldFlag, setting.one, setting.flag, setting.other}, expected: setting.other},
			{name: "both flags, the old one later", args: []string{setting.flag, setting.one, setting.oldFlag, setting.other}, expected: setting.other},
			{name: "the new variable", environment: map[string]string{setting.environment: setting.one}, expected: setting.one},
			{name: "the old variable", environment: map[string]string{setting.oldEnvironment: setting.one}, expected: setting.one},
			{name: "both variables: the new one counts", environment: map[string]string{setting.environment: setting.one, setting.oldEnvironment: setting.other}, expected: setting.one},
			{name: "the old flag counts before the new variable", args: []string{setting.oldFlag, setting.one}, environment: map[string]string{setting.environment: setting.other}, expected: setting.one},
		}
		for _, tt := range tests {
			t.Run(setting.flag+": "+tt.name, func(t *testing.T) {
				t.Setenv(setting.environment, tt.environment[setting.environment])
				t.Setenv(setting.oldEnvironment, tt.environment[setting.oldEnvironment])
				var stderr bytes.Buffer

				parsed, ok := parseDaemonSettings("cajex daemon start", tt.args, &stderr)

				require.True(t, ok, stderr.String())
				assert.Equal(t, tt.expected, setting.read(parsed))
			})
		}
		t.Run(setting.flag+": the help tells the new names only", func(t *testing.T) {
			var help bytes.Buffer

			_, ok := parseDaemonSettings("cajex daemon start", []string{"-h"}, &help)

			assert.False(t, ok)
			assert.True(t, strings.HasPrefix(help.String(), "Usage of cajex daemon start:\n"))
			assert.Contains(t, help.String(), "  -"+strings.TrimPrefix(setting.flag, "--")+" ")
			assert.Contains(t, help.String(), "$"+setting.environment)
			assert.NotContains(t, help.String(), strings.TrimPrefix(setting.oldFlag, "--")+" ")
			assert.NotContains(t, help.String(), setting.oldEnvironment+",")
		})
	}
}

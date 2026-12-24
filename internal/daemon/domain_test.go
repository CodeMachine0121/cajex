package daemon

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestHomeDomain_Directory(t *testing.T) {
	tests := []struct {
		name        string
		chosen      string
		environment string
		expected    string
	}{
		{name: "default is the hidden folder in the user's home", expected: "/users/dev/.cajex"},
		{name: "environment is used when nothing is chosen", environment: "/env", expected: "/env"},
		{name: "chosen wins over the environment", chosen: "/chosen", environment: "/env", expected: "/chosen"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			home := NewHomeDomain(tt.chosen, tt.environment, "/users/dev")

			assert.Equal(t, tt.expected, home.Directory())
			assert.Equal(t, tt.expected+"/cajex.sock", home.SocketPath())
			assert.Equal(t, tt.expected+"/cajex.lock", home.LockPath())
			assert.Equal(t, tt.expected+"/agent-token.key", home.AgentTokenSecretPath())
			assert.Equal(t, tt.expected+"/agents", home.AgentFilesDirectory())
			assert.Equal(t, tt.expected+"/snapshots", home.SnapshotsDirectory())
			assert.Equal(t, tt.expected+"/daemon.log", home.LogPath())
			assert.Equal(t, tt.expected+"/daemon.log.1", home.RotatedLogPath())
		})
	}
}

func TestHomeDomain_DatabaseDsn(t *testing.T) {
	tests := []struct {
		name        string
		chosen      string
		environment string
		expected    string
	}{
		{name: "default is the file in the home folder", expected: "/h/cajex.db"},
		{name: "environment is used when nothing is chosen", environment: "file::memory:", expected: "file::memory:"},
		{name: "chosen wins over the environment", chosen: "/x.db", environment: "/y.db", expected: "/x.db"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			home := NewHomeDomain("/h", "", "/users/dev")

			assert.Equal(t, tt.expected, home.DatabaseSource(tt.chosen, tt.environment))
		})
	}
}

func TestHomeDomain_WorktreeHome(t *testing.T) {
	tests := []struct {
		name            string
		chosen          string
		environment     string
		expected        string
		expectedDefault bool
	}{
		{name: "default is the worktrees folder in the Cajex Home", expected: "/h/worktrees", expectedDefault: true},
		{name: "environment is used when nothing is chosen", environment: "/trees/", expected: "/trees"},
		{name: "chosen wins over the environment", chosen: "/x/trees", environment: "/y/trees", expected: "/x/trees"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			folder, isDefault := NewHomeDomain("/h", "", "/users/dev").WorktreeHome(tt.chosen, tt.environment)

			assert.Equal(t, tt.expected, folder)
			assert.Equal(t, tt.expectedDefault, isDefault)
		})
	}
}

func TestGuardrailSettingsDomain(t *testing.T) {
	tests := []struct {
		name                                             string
		chosenDepth, environmentDepth                    string
		chosenConcurrency, environmentConcurrency        string
		chosenRate, environmentRate                      string
		expectedDepth, expectedConcurrency, expectedRate int
		expectedError                                    string
	}{
		{name: "Defaults apply when nothing is chosen", expectedDepth: 2, expectedConcurrency: 24, expectedRate: 20},
		{name: "The environment is used when nothing is chosen", environmentDepth: "1", environmentConcurrency: "4", environmentRate: "9", expectedDepth: 1, expectedConcurrency: 4, expectedRate: 9},
		{name: "A start option wins over the environment", chosenDepth: "3", environmentDepth: "1", expectedDepth: 3, expectedConcurrency: 24, expectedRate: 20},
		{name: "0 removes a limit", chosenDepth: "0", chosenConcurrency: "0", chosenRate: "0"},
		{name: "A negative depth is refused", chosenDepth: "-1", expectedError: `invalid max spawn depth "-1" (use a whole number, 0 for no limit)`},
		{name: "A concurrency that is not a number is refused", chosenConcurrency: "many", expectedError: `invalid project concurrency "many" (use a whole number, 0 for no limit)`},
		{name: "A bad environment rate is refused", environmentRate: "1.5", expectedError: `invalid message rate "1.5" (use a whole number, 0 for no limit)`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			settings, err := NewGuardrailSettingsDomain(GuardrailSettingsSourcesDto{
				ChosenMaxSpawnDepth: tt.chosenDepth, EnvironmentMaxSpawnDepth: tt.environmentDepth,
				ChosenProjectConcurrency: tt.chosenConcurrency, EnvironmentProjectConcurrency: tt.environmentConcurrency,
				ChosenMessageRate: tt.chosenRate, EnvironmentMessageRate: tt.environmentRate,
			})

			if tt.expectedError != "" {
				assert.EqualError(t, err, tt.expectedError)
				return
			}
			assert.NoError(t, err)
			assert.Equal(t, tt.expectedDepth, settings.MaxSpawnDepth())
			assert.Equal(t, tt.expectedConcurrency, settings.ProjectConcurrency())
			assert.Equal(t, tt.expectedRate, settings.MessageRatePerMinute())
		})
	}
}

func TestNewFolderTrustSettingsDomain(t *testing.T) {
	tests := []struct {
		name                string
		chosen, environment string
		expectedEnabled     bool
		expectedErrorText   string
	}{
		{name: "on by default", expectedEnabled: true},
		{name: "the environment turns it off", environment: "off", expectedEnabled: false},
		{name: "chosen wins over the environment", chosen: "on", environment: "off", expectedEnabled: true},
		{name: "the switch ignores case", chosen: "OFF", expectedEnabled: false},
		{name: "anything else is refused", chosen: "maybe", expectedErrorText: `invalid folder trust switch "maybe" (use on or off)`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			settings, err := NewFolderTrustSettingsDomain(tt.chosen, tt.environment)

			if tt.expectedErrorText != "" {
				assert.EqualError(t, err, tt.expectedErrorText)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.expectedEnabled, settings.Enabled())
		})
	}
}

func TestNewQuietTimeSettingsDomain(t *testing.T) {
	tests := []struct {
		name                string
		chosen, environment string
		expectedTime        time.Duration
		expectedInterval    time.Duration
		expectedError       string
	}{
		{name: "two minutes unless told otherwise", expectedTime: 2 * time.Minute, expectedInterval: time.Second},
		{name: "from the environment", environment: "5m", expectedTime: 5 * time.Minute, expectedInterval: time.Second},
		{name: "the chosen value beats the environment", chosen: "30s", environment: "5m", expectedTime: 30 * time.Second, expectedInterval: time.Second},
		{name: "zero turns notices off", chosen: "0", environment: "5m"},
		{name: "no duration is refused", chosen: "soon", expectedError: `invalid quiet time "soon" (use a duration such as 2m, or 0 to turn quiet notices off)`},
		{name: "a negative time is refused", environment: "-1m", expectedError: `invalid quiet time "-1m" (use a duration such as 2m, or 0 to turn quiet notices off)`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			settings, err := NewQuietTimeSettingsDomain(tt.chosen, tt.environment)

			if tt.expectedError != "" {
				assert.EqualError(t, err, tt.expectedError)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.expectedTime, settings.QuietTime())
			assert.Equal(t, tt.expectedInterval, settings.CheckInterval())
			assert.Equal(t, settings, settings.WithBackgroundJobs(true))
			assert.Zero(t, settings.WithBackgroundJobs(false).QuietTime(), "no notice without background jobs")
		})
	}
}

func TestNewAgentWakeSettingsDomain(t *testing.T) {
	tests := []struct {
		name                                             string
		chosen, environment, chosenWait, environmentWait string
		expectedEnabled                                  bool
		expectedWait, expectedInterval                   time.Duration
		expectedError                                    string
	}{
		{name: "on, thirty seconds, unless told otherwise", expectedEnabled: true, expectedWait: 30 * time.Second, expectedInterval: time.Second},
		{name: "off from the environment", environment: "off", expectedWait: 30 * time.Second},
		{name: "the chosen values beat the environment", chosen: "on", environment: "off", chosenWait: "1m", environmentWait: "5s", expectedEnabled: true, expectedWait: time.Minute, expectedInterval: time.Second},
		{name: "a short wait from the environment is looked at as often", environmentWait: "200ms", expectedEnabled: true, expectedWait: 200 * time.Millisecond, expectedInterval: 200 * time.Millisecond},
		{name: "anything but on or off is refused", chosen: "maybe", expectedError: `invalid agent wake "maybe" (use on or off)`},
		{name: "no duration is refused", chosenWait: "soon", expectedError: `invalid wake wait "soon" (use a duration such as 30s)`},
		{name: "no time at all is refused", environmentWait: "0", expectedError: `invalid wake wait "0" (use a duration such as 30s)`},
		{name: "a negative time is refused", chosenWait: "-1s", expectedError: `invalid wake wait "-1s" (use a duration such as 30s)`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			settings, err := NewAgentWakeSettingsDomain(tt.chosen, tt.environment, tt.chosenWait, tt.environmentWait)

			if tt.expectedError != "" {
				assert.EqualError(t, err, tt.expectedError)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.expectedEnabled, settings.Enabled())
			assert.Equal(t, tt.expectedWait, settings.WakeWait())
			assert.Equal(t, tt.expectedInterval, settings.CheckInterval())
		})
	}
}

package daemon

import (
	"testing"

	"github.com/stretchr/testify/assert"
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

			assert.Equal(t, tt.expected, home.DatabaseDsn(tt.chosen, tt.environment))
		})
	}
}

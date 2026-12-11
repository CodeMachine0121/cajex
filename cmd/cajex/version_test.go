package main

import (
	"runtime/debug"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestProgramVersion(t *testing.T) {
	tests := []struct {
		name     string
		stamped  string
		info     *debug.BuildInfo
		expected string
	}{
		{
			name:     "a version stamped at build time wins over the module version",
			stamped:  "v9.9.9",
			info:     &debug.BuildInfo{Main: debug.Module{Version: "v1.0.0"}},
			expected: "v9.9.9",
		},
		{
			name:     "go install of a tagged release reports the module version",
			info:     &debug.BuildInfo{Main: debug.Module{Version: "v1.0.0"}},
			expected: "v1.0.0",
		},
		{
			name: "a build inside a checkout reports the pseudo-version Go recorded",
			info: &debug.BuildInfo{
				Main:     debug.Module{Version: "v1.0.1-0.20261211080000-0123456789ab+dirty"},
				Settings: []debug.BuildSetting{{Key: "vcs.revision", Value: "0123456789abcdef0123"}},
			},
			expected: "v1.0.1-0.20261211080000-0123456789ab+dirty",
		},
		{
			name: "a devel build with a commit reports dev and the short commit",
			info: &debug.BuildInfo{
				Main:     debug.Module{Version: "(devel)"},
				Settings: []debug.BuildSetting{{Key: "vcs.revision", Value: "0123456789abcdef0123"}, {Key: "vcs.modified", Value: "false"}},
			},
			expected: "dev-0123456789ab",
		},
		{
			name: "a devel build with uncommitted changes says so",
			info: &debug.BuildInfo{
				Main:     debug.Module{Version: "(devel)"},
				Settings: []debug.BuildSetting{{Key: "vcs.revision", Value: "0123456789abcdef0123"}, {Key: "vcs.modified", Value: "true"}},
			},
			expected: "dev-0123456789ab-dirty",
		},
		{
			name:     "a devel build without version control information is dev",
			info:     &debug.BuildInfo{Main: debug.Module{Version: "(devel)"}},
			expected: "dev",
		},
		{
			name:     "an empty module version without version control information is dev",
			info:     &debug.BuildInfo{},
			expected: "dev",
		},
		{
			name:     "a binary without build information is dev",
			info:     nil,
			expected: "dev",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.expected, programVersion(tt.stamped, tt.info))
		})
	}
}

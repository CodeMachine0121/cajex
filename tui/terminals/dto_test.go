package terminals

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestShellDto_Labels(t *testing.T) {
	tests := []struct {
		name          string
		shell         ShellDto
		expectedName  string
		expectedLabel string
	}{
		{name: "Success: a running shell reads its name", shell: ShellDto{Name: "main (2)"}, expectedName: "main (2)", expectedLabel: "main (2)"},
		{name: "Success: an exited shell says so", shell: ShellDto{Name: "main", Exited: true}, expectedName: "main", expectedLabel: "main · exited"},
		{name: "Success: escape sequences in a name are dropped", shell: ShellDto{Name: "ma\x1b[2Jin"}, expectedName: "main", expectedLabel: "main"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.expectedName, tt.shell.DisplayName())
			assert.Equal(t, tt.expectedLabel, tt.shell.TabLabel())
		})
	}
}

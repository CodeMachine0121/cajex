package health

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestHealthUseCase_Check(t *testing.T) {
	tests := []struct {
		name    string
		version string
	}{
		{name: "reports serving with the program version", version: "1.2.3"},
		{name: "reports the development version", version: "dev"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			useCase := NewHealthUseCase(tt.version, 4242)

			dto := useCase.Check(context.Background())

			assert.Equal(t, HealthStatusServing, dto.Status)
			assert.Equal(t, tt.version, dto.Version)
			assert.Equal(t, 4242, dto.ProcessID)
		})
	}
}

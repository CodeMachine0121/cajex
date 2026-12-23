package claudecode

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/CodeMachine0121/cajex/internal/agentprogram"
)

func TestReportProxy_NothingIsReportedByACommand(t *testing.T) {
	proxy := NewReportProxy()

	_, modelsErr := proxy.Models(context.Background(), "/nowhere")
	_, allowanceErr := proxy.Allowance(context.Background(), "/nowhere")

	assert.ErrorIs(t, modelsErr, agentprogram.ErrNotReported)
	assert.ErrorIs(t, allowanceErr, agentprogram.ErrNotReported)
}

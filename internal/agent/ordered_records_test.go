package agent

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/CodeMachine0121/cajex/internal/agentprogram"
)

var errStoreFailed = errors.New("store failed")

func TestOrderedRecords(t *testing.T) {
	newAgent := func(t *testing.T) *AgentDomain {
		t.Helper()
		domain, err := NewAgentDomain(StartAgentDto{ProjectID: "p1"}, agentprogram.ProgramLaunchVo{Kind: agentprogram.AgentProgramClaudeCode, Executable: "/bin/claude"}, time.Now())
		require.NoError(t, err)
		domain.MarkRunning()
		return domain
	}
	newRecordedAgent := func(t *testing.T) *AgentDomain {
		t.Helper()
		record := newAgent(t).ToEntity()
		return record.ToDomain()
	}
	statuses := func(repository *MockAgentRepository) []string {
		written := []string{}
		for _, call := range repository.Calls {
			written = append(written, call.Arguments.Get(1).(*Agent).Status)
		}
		return written
	}
	tests := []struct {
		name     string
		run      func(records *orderedRecords, domain *AgentDomain) error
		updateOK bool
		expected []string
	}{
		{
			name: "Success: states written in order are all stored",
			run: func(records *orderedRecords, domain *AgentDomain) error {
				frozen := records.stage(domainWith(domain, (*AgentDomain).MarkFrozen))
				exited := records.stage(domainWith(domain, func(a *AgentDomain) { a.MarkExited(0, ExitReasonStopped, time.Now()) }))
				return errors.Join(records.write(context.Background(), frozen), records.write(context.Background(), exited))
			},
			updateOK: true,
			expected: []string{"frozen", "exited"},
		},
		{
			name: "Success: an older state written after a newer one is skipped",
			run: func(records *orderedRecords, domain *AgentDomain) error {
				frozen := records.stage(domainWith(domain, (*AgentDomain).MarkFrozen))
				exited := records.stage(domainWith(domain, func(a *AgentDomain) { a.MarkExited(0, ExitReasonStopped, time.Now()) }))
				return errors.Join(records.write(context.Background(), exited), records.write(context.Background(), frozen))
			},
			updateOK: true,
			expected: []string{"exited"},
		},
		{
			name: "Fail: a state that could not be stored does not hold back an older one",
			run: func(records *orderedRecords, domain *AgentDomain) error {
				frozen := records.stage(domainWith(domain, (*AgentDomain).MarkFrozen))
				thawed := records.stage(domainWith(domain, (*AgentDomain).MarkThawed))
				return errors.Join(records.write(context.Background(), thawed), records.write(context.Background(), frozen))
			},
			expected: []string{"running", "frozen"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repository := new(MockAgentRepository)
			if tt.updateOK {
				repository.On("Update", mock.Anything, mock.Anything).Return(nil)
			} else {
				repository.On("Update", mock.Anything, mock.Anything).Return(errStoreFailed)
			}
			records := newOrderedRecords(repository)

			err := tt.run(records, newRecordedAgent(t))

			if tt.updateOK {
				assert.NoError(t, err)
			} else {
				assert.ErrorIs(t, err, errStoreFailed)
			}
			assert.Equal(t, tt.expected, statuses(repository))
		})
	}
	t.Run("Success: an ended agent is forgotten once nothing of it is pending", func(t *testing.T) {
		repository := new(MockAgentRepository)
		repository.On("Create", mock.Anything, mock.Anything).Return(nil)
		repository.On("Update", mock.Anything, mock.Anything).Return(nil)
		records := newOrderedRecords(repository)
		domain := newAgent(t)

		require.NoError(t, records.write(context.Background(), records.stage(domain)))
		assert.Len(t, records.logs, 1, "a live agent's order is kept")
		domain.MarkExited(0, ExitReasonProcessExited, time.Now())
		require.NoError(t, records.write(context.Background(), records.stage(domain)))

		assert.Empty(t, records.logs)
	})
}

// domainWith returns the agent after the change, so each staged state is taken from the agent as it then is.
func domainWith(domain *AgentDomain, change func(*AgentDomain)) *AgentDomain {
	change(domain)
	return domain
}

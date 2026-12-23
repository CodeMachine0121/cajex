package agent

import (
	"context"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

func TestAgentUseCase_Type(t *testing.T) {
	tests := []struct {
		name            string
		text            string
		submit          bool
		failingWrite    int
		expectedWritten []string
		expectedError   error
	}{
		{name: "Success: a text, then Enter", text: "continue", submit: true, expectedWritten: []string{"continue", "\r"}},
		{name: "Success: a text that is not submitted yet", text: "continue", expectedWritten: []string{"continue"}},
		{name: "Success: Enter alone", submit: true, expectedWritten: []string{"\r"}},
		{name: "Success: several lines are pasted, then submitted", text: "a\nb", submit: true, expectedWritten: []string{"\x1b[200~a\nb\x1b[201~", "\r"}},
		{name: "Fail: nothing to type", expectedError: ErrNothingToType},
		{name: "Fail: the program does not take the text", text: "continue", submit: true, failingWrite: 1, expectedWritten: []string{"continue"}, expectedError: errStorage},
		{name: "Fail: the program does not take Enter", text: "continue", submit: true, failingWrite: 2, expectedWritten: []string{"continue", "\r"}, expectedError: errStorage},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				screen := newScreen()
				screen.On("Lines").Return([]string{})
				screen.On("TakesPastes").Return(true)
				fixture := newFixtureWithScreens(t, 0, screensOf(screen))
				process := newScriptedProcess(0)
				written := []string{}
				for attempt := 1; attempt <= 2; attempt++ {
					var failure error
					if attempt == tt.failingWrite {
						failure = errStorage
					}
					process.On("Write", mock.Anything).Run(func(args mock.Arguments) {
						written = append(written, string(args.Get(0).([]byte)))
					}).Return(1, failure).Once()
				}
				started := fixture.startSubAgent(t, "coder", "lead", process)

				err := fixture.useCase.Type(context.Background(), TypeDto{AgentID: started.ID, Text: tt.text, Submit: tt.submit, TypistID: "lead"})

				require.ErrorIs(t, err, tt.expectedError)
				assert.Equal(t, strings.Join(tt.expectedWritten, "|"), strings.Join(written, "|"))
				process.end()
			})
		})
	}
}

func TestAgentUseCase_Type_NotRunning(t *testing.T) {
	tests := []struct {
		name          string
		record        *Agent
		findError     error
		expectedError error
		expectedText  string
	}{
		{name: "Fail: an ended agent", record: &Agent{ID: "h", Status: "exited"}, expectedError: ErrAgentNotRunning, expectedText: "agent is not running"},
		{name: "Fail: a waiting agent", record: &Agent{ID: "h", Status: "queued"}, expectedError: ErrAgentWaiting, expectedText: "agent is waiting in the Spawn Queue"},
		{name: "Fail: an unknown agent", findError: ErrAgentNotFound, expectedError: ErrAgentNotFound, expectedText: "agent not found"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fixture := newFixture(t)
			fixture.repository.On("FindByID", mock.Anything, "h").Return(tt.record, tt.findError)

			err := fixture.useCase.Type(context.Background(), TypeDto{AgentID: "h", Text: "continue", Submit: true})

			require.ErrorIs(t, err, tt.expectedError)
			assert.EqualError(t, err, tt.expectedText)
		})
	}

	t.Run("Fail: a frozen agent", func(t *testing.T) {
		fixture := newFixture(t)
		process := newScriptedProcess(0)
		process.On("Signal", ProcessSignalPause).Return(nil)
		started := fixture.startScripted(t, process)
		_, err := fixture.useCase.Freeze(context.Background(), FreezeDto{ProjectReference: "p1"})
		require.NoError(t, err)

		err = fixture.useCase.Type(context.Background(), TypeDto{AgentID: started.ID, Text: "continue"})

		require.ErrorIs(t, err, ErrAgentFrozen)
		require.EqualError(t, err, "agent is frozen")
		process.end()
	})

	t.Run("Fail: a program that just ended", func(t *testing.T) {
		fixture := newFixture(t)
		process := newScriptedProcess(0)
		started := fixture.startScripted(t, process)
		process.endProgram()
		require.Eventually(t, func() bool { return fixture.useCase.HasProgramEnded(started.ID) }, 5*time.Second, time.Millisecond)

		err := fixture.useCase.Type(context.Background(), TypeDto{AgentID: started.ID, Text: "continue"})

		require.ErrorIs(t, err, ErrAgentNotRunning)
		process.endOutput()
	})
}

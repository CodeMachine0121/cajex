package agent

import (
	"context"
	"slices"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

// recordedTeam lets the fixture's repository answer with the records it was given, as the store would.
type recordedTeam struct {
	mutex   sync.Mutex
	records []Agent
}

func (r *recordedTeam) save(record Agent) {
	r.mutex.Lock()
	defer r.mutex.Unlock()
	if index := slices.IndexFunc(r.records, func(known Agent) bool { return known.ID == record.ID }); index >= 0 {
		r.records[index] = record
		return
	}
	r.records = append(r.records, record)
}

func names(agents []AgentDto) []string {
	found := []string{}
	for _, one := range agents {
		found = append(found, one.Name)
	}
	return found
}

func TestAgentUseCase_StopAloneAndStopWithTeam(t *testing.T) {
	// lead started coder; coder started tester, and helper, which waits in the Spawn Queue behind the cap of 4; other
	// is another Root Agent.
	tests := []struct {
		name string
		stop func(useCase *AgentUseCase, ids map[string]string) (StopAgentResultDto, error)
		// endFirst names the agents that have ended before.
		endFirst        []string
		brokenStops     bool
		expectedStopped []string
		expectedRunning []string
		expectedLater   []string
		expectedStatus  AgentStatus
	}{
		{
			name: "Success: agents below it keep running and are named",
			stop: func(useCase *AgentUseCase, ids map[string]string) (StopAgentResultDto, error) {
				return useCase.StopAlone(context.Background(), ids["coder"])
			},
			expectedStopped: []string{"coder"}, expectedRunning: []string{"tester", "helper"}, expectedStatus: AgentStatusExited,
		},
		{
			name: "Success: nobody runs below it",
			stop: func(useCase *AgentUseCase, ids map[string]string) (StopAgentResultDto, error) {
				return useCase.StopAlone(context.Background(), ids["tester"])
			},
			expectedStopped: []string{"tester"}, expectedRunning: []string{}, expectedStatus: AgentStatusExited,
		},
		{
			name: "Success: an agent that has ended already is told without an error",
			stop: func(useCase *AgentUseCase, ids map[string]string) (StopAgentResultDto, error) {
				return useCase.StopAlone(context.Background(), ids["tester"])
			},
			endFirst: []string{"tester"}, expectedStopped: []string{}, expectedRunning: []string{}, expectedStatus: AgentStatusExited,
		},
		{
			name: "Success: everyone below it is stopped, the waiting one first",
			stop: func(useCase *AgentUseCase, ids map[string]string) (StopAgentResultDto, error) {
				return useCase.StopWithTeam(context.Background(), ids["coder"], ids["lead"])
			},
			expectedStopped: []string{"helper", "coder", "tester"}, expectedRunning: []string{}, expectedStatus: AgentStatusExited,
		},
		{
			name: "Success: the team of an ended agent is stopped",
			stop: func(useCase *AgentUseCase, ids map[string]string) (StopAgentResultDto, error) {
				return useCase.StopWithTeam(context.Background(), ids["coder"], "")
			},
			endFirst: []string{"coder"}, expectedStopped: []string{"tester", "helper"}, expectedRunning: []string{}, expectedStatus: AgentStatusExited,
		},
		{
			name: "Success: a caller that stops its own team is answered first and stopped last",
			stop: func(useCase *AgentUseCase, ids map[string]string) (StopAgentResultDto, error) {
				return useCase.StopWithTeam(context.Background(), ids["coder"], ids["coder"])
			},
			expectedStopped: []string{"helper", "tester", "coder"}, expectedRunning: []string{}, expectedLater: []string{"coder"}, expectedStatus: AgentStatusRunning,
		},
		{
			name: "Success: a waiting agent that cannot be stopped is named, the others are stopped",
			stop: func(useCase *AgentUseCase, ids map[string]string) (StopAgentResultDto, error) {
				return useCase.StopWithTeam(context.Background(), ids["coder"], ids["lead"])
			},
			brokenStops: true, expectedStopped: []string{"coder", "tester"}, expectedRunning: []string{"helper"}, expectedStatus: AgentStatusExited,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				fixture := newFixtureWithCap(t, 4)
				team := &recordedTeam{}
				fixture.repository.ExpectedCalls = nil
				find := func(id string) *Agent {
					team.mutex.Lock()
					defer team.mutex.Unlock()
					index := slices.IndexFunc(team.records, func(known Agent) bool { return known.ID == id })
					record := team.records[index]
					return &record
				}
				fixture.repository.On("Create", mock.Anything, mock.Anything).Run(func(args mock.Arguments) {
					record := *args.Get(1).(*Agent)
					team.save(record)
					found := fixture.repository.On("FindByID", mock.Anything, record.ID)
					found.Run(func(mock.Arguments) { found.ReturnArguments = mock.Arguments{find(record.ID), nil} }).Maybe()
				}).Return(nil)
				listed := fixture.repository.On("FindAll", mock.Anything, "p1")
				listed.Run(func(mock.Arguments) {
					team.mutex.Lock()
					defer team.mutex.Unlock()
					listed.ReturnArguments = mock.Arguments{slices.Clone(team.records), nil}
				})
				if tt.brokenStops {
					fixture.repository.On("Update", mock.Anything, mock.MatchedBy(func(record *Agent) bool {
						return record.Name == "helper" && record.Status == "exited"
					})).Return(errStorage)
				}
				fixture.repository.On("Update", mock.Anything, mock.Anything).Run(func(args mock.Arguments) { team.save(*args.Get(1).(*Agent)) }).Return(nil)

				ids := map[string]string{}
				start := func(name, parent string) {
					process := newScriptedProcess(0)
					process.endsOn(ProcessSignalTerminate)
					launch := *launchOf(name)
					fixture.proxy.On("Start", mock.MatchedBy(func(spec ProcessSpecDto) bool { return spec.Command == launch.Executable })).Return(process, nil).Maybe()
					dto, err := fixture.useCase.Start(context.Background(), StartAgentDto{
						ProjectID: "p1", Board: "work", Name: name, Launch: &launch, ParentAgentID: ids[parent], QueueWhenFull: true,
					})
					require.NoError(t, err)
					ids[name] = dto.ID
				}
				start("lead", "")
				start("coder", "lead")
				start("tester", "coder")
				start("other", "")
				start("helper", "coder")
				for _, name := range tt.endFirst {
					_, err := fixture.useCase.Stop(context.Background(), ids[name])
					require.NoError(t, err)
				}
				synctest.Wait()

				result, err := tt.stop(fixture.useCase, ids)

				require.NoError(t, err)
				assert.Equal(t, tt.expectedStopped, names(result.Stopped))
				assert.Equal(t, tt.expectedRunning, names(result.StillRunning))
				assert.Equal(t, tt.expectedStatus, result.Agent.Status)
				for _, name := range tt.expectedLater {
					assert.Equal(t, "running", find(ids[name]).Status, "%s is answered first", name)
				}
				time.Sleep(2 * time.Second)
				for _, name := range tt.expectedLater {
					assert.Equal(t, "exited", find(ids[name]).Status)
				}
				assert.Equal(t, "running", find(ids["other"]).Status, "an agent beside the team is left alone")

				fixture.useCase.StopAll(context.Background())
				synctest.Wait()
			})
		})
	}
}

func TestAgentUseCase_StopAloneAndStopWithTeam_StorageFailures(t *testing.T) {
	stops := map[string]func(useCase *AgentUseCase) error{
		"alone": func(useCase *AgentUseCase) error {
			_, err := useCase.StopAlone(context.Background(), "h")
			return err
		},
		"with its team": func(useCase *AgentUseCase) error {
			_, err := useCase.StopWithTeam(context.Background(), "h", "")
			return err
		},
	}
	tests := []struct {
		name          string
		recordError   error
		listError     error
		expectedError error
	}{
		{name: "an unknown agent", recordError: ErrAgentNotFound, expectedError: ErrAgentNotFound},
		{name: "agents that cannot be listed", listError: errStorage, expectedError: errStorage},
	}
	for kind, stop := range stops {
		for _, tt := range tests {
			t.Run("Fail: stop "+kind+": "+tt.name, func(t *testing.T) {
				fixture := newFixture(t)
				fixture.repository.On("FindByID", mock.Anything, "h").Return(&Agent{ID: "h", ProjectID: "p1", Status: "exited"}, tt.recordError)
				fixture.repository.On("FindAll", mock.Anything, "p1").Return(nil, tt.listError)

				assert.ErrorIs(t, stop(fixture.useCase), tt.expectedError)
			})
		}
	}

	t.Run("Fail: stop alone: a stop that cannot be recorded", func(t *testing.T) {
		fixture := newFixture(t)
		fixture.repository.On("FindByID", mock.Anything, "h").Return(&Agent{ID: "h", ProjectID: "p1", Status: "queued"}, nil).Once()
		fixture.repository.On("FindByID", mock.Anything, "h").Return(nil, errStorage)

		_, err := fixture.useCase.StopAlone(context.Background(), "h")

		assert.ErrorIs(t, err, errStorage)
	})
}

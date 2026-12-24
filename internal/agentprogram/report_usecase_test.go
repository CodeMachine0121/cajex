package agentprogram

import (
	"context"
	"errors"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

var reportStart = time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)

// reportFixture is a report use case on mocked programs and a clock the test moves.
type reportFixture struct {
	useCase *ProgramReportUseCase
	proxies map[AgentProgramKind]*MockProgramReportProxy
	// versions knows no version unless a test says so.
	versions *MockProgramVersionProxy
	clock    *testClock
}

type testClock struct {
	mutex sync.Mutex
	now   time.Time
}

func (c *testClock) Now() time.Time {
	c.mutex.Lock()
	defer c.mutex.Unlock()
	return c.now
}

func (c *testClock) advance(by time.Duration) {
	c.mutex.Lock()
	defer c.mutex.Unlock()
	c.now = c.now.Add(by)
}

// newReportFixture installs the programs under the usual names given; Claude Code, OpenCode and Junie answer as they
// really do about what they cannot report.
func newReportFixture(t *testing.T, sources AgentProgramSettingsSourcesDto, patience time.Duration, installed ...string) *reportFixture {
	t.Helper()
	fixture := &reportFixture{proxies: map[AgentProgramKind]*MockProgramReportProxy{}, versions: new(MockProgramVersionProxy), clock: &testClock{now: reportStart}}
	proxies := map[AgentProgramKind]IProgramReportProxy{}
	for _, kind := range AgentProgramKinds {
		fixture.proxies[kind] = new(MockProgramReportProxy)
		proxies[kind] = fixture.proxies[kind]
	}
	fixture.proxies[AgentProgramClaudeCode].On("Models", mock.Anything, "/bin/claude").Return(nil, ErrNotReported).Maybe()
	fixture.proxies[AgentProgramClaudeCode].On("Allowance", mock.Anything, "/bin/claude").Return(AllowanceVo{}, ErrNotReported).Maybe()
	fixture.proxies[AgentProgramJunie].On("Allowance", mock.Anything, "/bin/junie").Return(AllowanceVo{}, ErrNotReported).Maybe()
	fixture.useCase = NewProgramReportUseCase(newUseCase(t, sources, installed, nil), proxies, fixture.versions, fixture.clock.Now, patience)
	fixture.versions.On("Version", mock.Anything, mock.Anything).Return("", errors.New("no version")).Maybe()
	t.Cleanup(fixture.useCase.Stop)
	return fixture
}

// look looks at the programs and returns them by id.
func (f *reportFixture) look(t *testing.T, fresh bool) map[AgentProgramKind]ProgramReportDto {
	t.Helper()
	look := f.useCase.Look
	if fresh {
		look = f.useCase.LookAfresh
	}
	reports, err := look(context.Background())
	require.NoError(t, err)
	byKind := map[AgentProgramKind]ProgramReportDto{}
	for _, report := range reports.Programs {
		byKind[report.ID] = report
	}
	return byKind
}

func weekly(percentLeft float64, resetsAt time.Time) AllowanceVo {
	return AllowanceVo{Limits: []AllowanceLimitVo{{Name: "weekly", PercentLeft: percentLeft, ResetsAt: resetsAt}}}
}

func TestProgramReportUseCase_Look(t *testing.T) {
	reset := reportStart.Add(48 * time.Hour)

	t.Run("a program reports its models and Allowance", func(t *testing.T) {
		fixture := newReportFixture(t, AgentProgramSettingsSourcesDto{ChosenHighestLevel: "approve_edits"}, time.Minute, "claude", "agy")
		fixture.proxies[AgentProgramAntigravity].On("Models", mock.Anything, "/bin/agy").Return([]string{"model-a"}, nil)
		fixture.proxies[AgentProgramAntigravity].On("Allowance", mock.Anything, "/bin/agy").Return(weekly(22, reset), nil)

		reports, err := fixture.useCase.Look(context.Background())

		require.NoError(t, err)
		require.Len(t, reports.Programs, 5)
		assert.Equal(t, PermissionLevelApproveEdits, reports.HighestLevel)
		antigravity := reports.Programs[4]
		assert.Equal(t, ProgramReportDto{
			AgentProgramDto: AgentProgramDto{ID: AgentProgramAntigravity, DisplayName: "Antigravity", Installed: true, OfferedLevels: permissionLevelOrder, ReceivesTurnReminders: true, Wake: WakeOutlookWoken, WasWakeTried: true},
			Models:          ModelsReportDto{State: ModelsStateListed, Names: []string{"model-a"}},
			Allowance:       AllowanceReportDto{State: AllowanceStateKnown, Limits: []AllowanceLimitVo{{Name: "weekly", PercentLeft: 22, ResetsAt: reset}}},
		}, antigravity)
		assert.True(t, reports.Programs[0].IsDefault)
	})

	t.Run("Claude Code cannot list its models, and its Allowance is unknown until an agent tells it", func(t *testing.T) {
		fixture := newReportFixture(t, AgentProgramSettingsSourcesDto{}, time.Minute, "claude")

		before := fixture.look(t, false)[AgentProgramClaudeCode]
		require.NoError(t, fixture.useCase.RecordAllowance(AgentProgramClaudeCode, weekly(60, reset)))
		fixture.clock.advance(40 * time.Minute)
		after := fixture.look(t, false)[AgentProgramClaudeCode]

		assert.Equal(t, ModelsStateNotListed, before.Models.State)
		assert.Equal(t, AllowanceStateUnknown, before.Allowance.State)
		assert.Equal(t, permissionLevelOrder, before.OfferedLevels)
		assert.Equal(t, AllowanceReportDto{State: AllowanceStateKnown, Limits: weekly(60, reset).Limits, LearnedAgo: 2400 * time.Second}, after.Allowance)
	})

	t.Run("the Developer's limit is shown, and the program is not asked for its models", func(t *testing.T) {
		fixture := newReportFixture(t, AgentProgramSettingsSourcesDto{ChosenModels: []string{"junie=opus"}}, time.Minute, "junie")

		junie := fixture.look(t, true)[AgentProgramJunie]

		assert.Equal(t, ModelsReportDto{State: ModelsStateLimited, Names: []string{"opus"}}, junie.Models)
		fixture.proxies[AgentProgramJunie].AssertNotCalled(t, "Models", mock.Anything, mock.Anything)
	})

	t.Run("a program that is not installed is never asked", func(t *testing.T) {
		fixture := newReportFixture(t, AgentProgramSettingsSourcesDto{}, time.Minute, "claude")

		codex := fixture.look(t, true)[AgentProgramCodex]

		assert.False(t, codex.Installed)
		fixture.proxies[AgentProgramCodex].AssertNotCalled(t, "Models", mock.Anything, mock.Anything)
		fixture.proxies[AgentProgramCodex].AssertNotCalled(t, "Allowance", mock.Anything, mock.Anything)
	})

	t.Run("one program failing does not hide the others, and is asked again at the next look", func(t *testing.T) {
		fixture := newReportFixture(t, AgentProgramSettingsSourcesDto{}, time.Minute, "junie", "agy")
		fixture.proxies[AgentProgramJunie].On("Models", mock.Anything, "/bin/junie").Return(nil, errors.New("exit status 1: not signed in")).Once()
		fixture.proxies[AgentProgramJunie].On("Models", mock.Anything, "/bin/junie").Return([]string{"model-j"}, nil).Once()
		fixture.proxies[AgentProgramAntigravity].On("Models", mock.Anything, "/bin/agy").Return([]string{"model-a"}, nil)
		fixture.proxies[AgentProgramAntigravity].On("Allowance", mock.Anything, "/bin/agy").Return(AllowanceVo{}, errors.New("its answer was not understood")).Once()
		fixture.proxies[AgentProgramAntigravity].On("Allowance", mock.Anything, "/bin/agy").Return(weekly(22, reset), nil).Once()

		first := fixture.look(t, false)
		second := fixture.look(t, false)

		assert.Equal(t, ModelsReportDto{State: ModelsStateFailed, Reason: "exit status 1: not signed in"}, first[AgentProgramJunie].Models)
		assert.Equal(t, []string{"model-a"}, first[AgentProgramAntigravity].Models.Names)
		assert.Equal(t, AllowanceReportDto{State: AllowanceStateFailed, Reason: "its answer was not understood"}, first[AgentProgramAntigravity].Allowance)
		assert.Equal(t, ModelsReportDto{State: ModelsStateListed, Names: []string{"model-j"}}, second[AgentProgramJunie].Models)
		assert.Equal(t, AllowanceStateKnown, second[AgentProgramAntigravity].Allowance.State)
	})

	t.Run("a program that does not answer is given up on", func(t *testing.T) {
		fixture := newReportFixture(t, AgentProgramSettingsSourcesDto{}, 20*time.Millisecond, "junie", "claude")
		fixture.proxies[AgentProgramJunie].On("Models", mock.Anything, "/bin/junie").
			Run(func(args mock.Arguments) { <-args.Get(0).(context.Context).Done() }).Return(nil, context.DeadlineExceeded)

		reports := fixture.look(t, false)

		assert.Equal(t, ModelsReportDto{State: ModelsStateFailed, Reason: "Junie did not answer in time"}, reports[AgentProgramJunie].Models)
		assert.Equal(t, ModelsStateNotListed, reports[AgentProgramClaudeCode].Models.State)
	})

	t.Run("what was learned is reused while it is fresh enough", func(t *testing.T) {
		tests := []struct {
			name              string
			wait              time.Duration
			fresh             bool
			expectedModels    []string
			expectedAllowance float64
		}{
			{name: "59 seconds later nothing is asked", wait: 59 * time.Second, expectedModels: []string{"old"}, expectedAllowance: 22},
			{name: "after more than a minute the Allowance is asked again", wait: 61 * time.Second, expectedModels: []string{"old"}, expectedAllowance: 10},
			{name: "59 minutes later the models are still reused", wait: 59 * time.Minute, expectedModels: []string{"old"}, expectedAllowance: 10},
			{name: "after more than an hour the models are asked again", wait: 61 * time.Minute, expectedModels: []string{"new"}, expectedAllowance: 10},
			{name: "a fresh look asks at once", wait: 10 * time.Second, fresh: true, expectedModels: []string{"new"}, expectedAllowance: 10},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				fixture := newReportFixture(t, AgentProgramSettingsSourcesDto{}, time.Minute, "agy")
				proxy := fixture.proxies[AgentProgramAntigravity]
				proxy.On("Models", mock.Anything, "/bin/agy").Return([]string{"old"}, nil).Once()
				proxy.On("Models", mock.Anything, "/bin/agy").Return([]string{"new"}, nil)
				proxy.On("Allowance", mock.Anything, "/bin/agy").Return(weekly(22, reset), nil).Once()
				proxy.On("Allowance", mock.Anything, "/bin/agy").Return(weekly(10, reset), nil)
				fixture.look(t, false)

				fixture.clock.advance(tt.wait)
				antigravity := fixture.look(t, tt.fresh)[AgentProgramAntigravity]

				assert.Equal(t, tt.expectedModels, antigravity.Models.Names)
				assert.InDelta(t, tt.expectedAllowance, antigravity.Allowance.Limits[0].PercentLeft, 0)
			})
		}
	})

	t.Run("two looks at once share one question, which goes on when one of them goes away", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			fixture := newReportFixture(t, AgentProgramSettingsSourcesDto{}, time.Minute, "junie")
			asked, answer := make(chan struct{}), make(chan struct{})
			fixture.proxies[AgentProgramJunie].On("Models", mock.Anything, "/bin/junie").Run(func(mock.Arguments) { close(asked); <-answer }).Return([]string{"model-j"}, nil).Once()
			impatient, leave := context.WithCancel(context.Background())
			left := make(chan error, 1)
			go func() {
				_, err := fixture.useCase.Look(impatient)
				left <- err
			}()
			<-asked
			stayed := make(chan map[AgentProgramKind]ProgramReportDto, 1)
			go func() { stayed <- fixture.look(t, false) }()
			// Everyone waits now, so the second look has joined the question before it is answered.
			synctest.Wait()

			leave()
			require.ErrorIs(t, <-left, context.Canceled)
			close(answer)

			assert.Equal(t, []string{"model-j"}, (<-stayed)[AgentProgramJunie].Models.Names)
		})
	})

	t.Run("stopping gives up on the questions still being asked", func(t *testing.T) {
		fixture := newReportFixture(t, AgentProgramSettingsSourcesDto{}, time.Hour, "junie")
		asked := make(chan struct{})
		fixture.proxies[AgentProgramJunie].On("Models", mock.Anything, "/bin/junie").
			Run(func(args mock.Arguments) { close(asked); <-args.Get(0).(context.Context).Done() }).Return(nil, context.Canceled).Once()
		looked := make(chan map[AgentProgramKind]ProgramReportDto, 1)
		go func() { looked <- fixture.look(t, false) }()
		<-asked

		fixture.useCase.Stop()

		assert.Equal(t, ModelsStateFailed, (<-looked)[AgentProgramJunie].Models.State)
	})
}

func TestProgramReportUseCase_RecordAllowance_OtherPrograms(t *testing.T) {
	reset := reportStart.Add(48 * time.Hour)
	fixture := newReportFixture(t, AgentProgramSettingsSourcesDto{}, time.Minute, "codex", "opencode", "junie", "agy")
	for kind, place := range map[AgentProgramKind]string{AgentProgramCodex: "/bin/codex", AgentProgramOpenCode: "/bin/opencode", AgentProgramJunie: "/bin/junie", AgentProgramAntigravity: "/bin/agy"} {
		fixture.proxies[kind].On("Models", mock.Anything, place).Return(nil, ErrNotReported)
	}
	fixture.proxies[AgentProgramCodex].On("Allowance", mock.Anything, "/bin/codex").Return(AllowanceVo{}, ErrNotReported)
	fixture.proxies[AgentProgramOpenCode].On("Allowance", mock.Anything, "/bin/opencode").Return(AllowanceVo{}, ErrNotReported)
	fixture.proxies[AgentProgramAntigravity].On("Allowance", mock.Anything, "/bin/agy").Return(weekly(22, reset), nil)
	before := fixture.look(t, false)

	for _, kind := range []AgentProgramKind{AgentProgramCodex, AgentProgramOpenCode, AgentProgramJunie, AgentProgramAntigravity} {
		t.Run(string(kind), func(t *testing.T) {
			err := fixture.useCase.RecordAllowance(kind, weekly(0, reset))

			assert.ErrorIs(t, err, ErrAllowanceNotFromAgents)
			assert.Equal(t, before[kind].Allowance, fixture.look(t, false)[kind].Allowance)
			assert.Empty(t, fixture.useCase.Reminders(context.Background(), kind, ""))
		})
	}
	assert.Equal(t, weekly(22, reset).Limits, before[AgentProgramAntigravity].Allowance.Limits)
}

func TestProgramReportUseCase_Reminders(t *testing.T) {
	six := time.Date(2026, 12, 23, 20, 0, 0, 0, time.FixedZone("two hours ahead", 2*60*60))
	seven := six.Add(time.Hour)

	t.Run("models", func(t *testing.T) {
		tests := []struct {
			name     string
			model    string
			reported []string
			failure  error
			expected []string
		}{
			{name: "a model the program did not report", model: "nova-9", reported: []string{"model-j"}, expected: []string{"Junie did not report the model nova-9"}},
			{name: "a model the program reported", model: "model-j", reported: []string{"model-j"}, expected: []string{}},
			{name: "the models cannot be learned", model: "nova-9", failure: errors.New("no"), expected: []string{}},
			{name: "no way to list them", model: "nova-9", failure: ErrNotReported, expected: []string{}},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				fixture := newReportFixture(t, AgentProgramSettingsSourcesDto{}, time.Minute, "junie")
				fixture.proxies[AgentProgramJunie].On("Models", mock.Anything, "/bin/junie").Return(tt.reported, tt.failure).Once()

				assert.Equal(t, tt.expected, fixture.useCase.Reminders(context.Background(), AgentProgramJunie, tt.model))
				fixture.proxies[AgentProgramJunie].AssertExpectations(t)
			})
		}
	})

	t.Run("no model named asks nothing", func(t *testing.T) {
		fixture := newReportFixture(t, AgentProgramSettingsSourcesDto{}, time.Minute, "junie")

		assert.Empty(t, fixture.useCase.Reminders(context.Background(), AgentProgramJunie, ""))
		fixture.proxies[AgentProgramJunie].AssertNotCalled(t, "Models", mock.Anything, mock.Anything)
	})

	t.Run("Allowance", func(t *testing.T) {
		tests := []struct {
			name     string
			limits   []AllowanceLimitVo
			now      time.Time
			expected []string
		}{
			{name: "used up until it resets", limits: weekly(0, six).Limits, expected: []string{"Antigravity's allowance is used up until 2026-12-23T18:00:00Z"}},
			{name: "something left", limits: weekly(0.1, six).Limits, expected: []string{}},
			{name: "the reset time has passed", limits: weekly(0, six).Limits, now: six, expected: []string{}},
			{name: "a used-up limit without a reset time", limits: weekly(0, time.Time{}).Limits, expected: []string{"Antigravity's allowance is used up"}},
			{
				name: "one limit of the only group used up", expected: []string{"Antigravity's allowance is used up until 2026-12-23T18:00:00Z"},
				limits: []AllowanceLimitVo{{Group: "a", PercentLeft: 0, ResetsAt: six}, {Group: "a", PercentLeft: 50, ResetsAt: seven}},
			},
			{
				name: "a group is still usable", expected: []string{},
				limits: []AllowanceLimitVo{{Group: "a", PercentLeft: 0, ResetsAt: six}, {Group: "b", PercentLeft: 100}},
			},
			{
				name: "every group used up: the earliest a whole group is usable again", expected: []string{"Antigravity's allowance is used up until 2026-12-23T19:00:00Z"},
				limits: []AllowanceLimitVo{
					{Group: "a", PercentLeft: 0, ResetsAt: six},
					{Group: "a", PercentLeft: 0, ResetsAt: seven},
					{Group: "b", PercentLeft: 0, ResetsAt: seven.Add(time.Hour)},
					{Group: "c", PercentLeft: 0},
				},
			},
			{name: "never learned", expected: []string{}},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				fixture := newReportFixture(t, AgentProgramSettingsSourcesDto{}, time.Minute, "agy")
				antigravity := fixture.proxies[AgentProgramAntigravity]
				antigravity.On("Models", mock.Anything, "/bin/agy").Return(nil, ErrNotReported)
				antigravity.On("Allowance", mock.Anything, "/bin/agy").Return(AllowanceVo{Limits: tt.limits}, nil)
				if tt.limits != nil {
					fixture.look(t, false)
				}
				antigravity.Calls = nil
				if !tt.now.IsZero() {
					fixture.clock.advance(tt.now.Sub(reportStart))
				}

				assert.Equal(t, tt.expected, fixture.useCase.Reminders(context.Background(), AgentProgramAntigravity, ""))
				fixture.proxies[AgentProgramAntigravity].AssertNotCalled(t, "Allowance", mock.Anything, mock.Anything)
			})
		}
	})
}

func TestProgramReportUseCase_WakeOutlook(t *testing.T) {
	tests := []struct {
		name     string
		printed  string
		failure  error
		expected WakeOutlook
	}{
		{name: "new enough", printed: "2.1.335 (Claude Code)", expected: WakeOutlookWoken},
		{name: "known to be too old", printed: "2.1.334 (Claude Code)", expected: WakeOutlookNotWoken},
		{name: "a version nobody can read", printed: "development build", expected: WakeOutlookWoken},
		{name: "no answer", failure: context.DeadlineExceeded, expected: WakeOutlookWoken},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				fixture := newReportFixture(t, AgentProgramSettingsSourcesDto{}, time.Minute, "claude")
				fixture.versions.ExpectedCalls = nil
				fixture.versions.On("Version", mock.Anything, "/bin/claude").Return(tt.printed, tt.failure).Once()
				assert.Equal(t, WakeOutlookWoken, fixture.useCase.WakeOutlook(AgentProgramClaudeCode), "nothing is known before it is asked")

				fixture.look(t, false)
				synctest.Wait()

				assert.Equal(t, tt.expected, fixture.useCase.WakeOutlook(AgentProgramClaudeCode))
				assert.Equal(t, tt.expected, fixture.look(t, false)[AgentProgramClaudeCode].Wake, "asked once, and shown from then on")
				fixture.versions.AssertExpectations(t)
			})
		})
	}

	t.Run("nobody waits for a program that keeps its version to itself", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			fixture := newReportFixture(t, AgentProgramSettingsSourcesDto{}, time.Hour, "claude")
			fixture.versions.ExpectedCalls = nil
			fixture.versions.On("Version", mock.Anything, "/bin/claude").Run(func(args mock.Arguments) { <-args.Get(0).(context.Context).Done() }).Return("", context.Canceled).Once()

			assert.Equal(t, WakeOutlookWoken, fixture.look(t, false)[AgentProgramClaudeCode].Wake)

			fixture.useCase.Stop()
			synctest.Wait()
		})
	})

	t.Run("only a program with a minimum version is asked", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			fixture := newReportFixture(t, AgentProgramSettingsSourcesDto{ChosenModels: []string{"junie=opus"}}, time.Minute, "junie")

			junie := fixture.look(t, false)[AgentProgramJunie]
			synctest.Wait()

			assert.Equal(t, WakeOutlookNotWoken, junie.Wake)
			assert.True(t, junie.WasWakeTried, "there is nothing to try")
			fixture.versions.AssertNotCalled(t, "Version", mock.Anything, mock.Anything)
		})
	})
}

package orchestrator

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/CodeMachine0121/cajex/internal/agent"
	"github.com/CodeMachine0121/cajex/internal/agentprogram"
	"github.com/CodeMachine0121/cajex/internal/authorization"
	"github.com/CodeMachine0121/cajex/internal/project"
	"github.com/CodeMachine0121/cajex/internal/worktree"
)

var (
	errBoom = errors.New("boom")
	now     = time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
)

type useCaseFixture struct {
	useCase   *OrchestratorUseCase
	projects  *MockProjectReader
	worktrees *MockWorktreeProvisioner
	counter   *MockWorktreeChangeCounter
	agents    *MockAgentRunner
	sessions  *MockProgramSessionRecorder
	messages  *MockMessageRepository
	links     *MockAgentWorktreeRepository
	chooser   *MockAgentProgramChooser
	reports   *MockProgramReporter
}

func newUseCaseFixture(t *testing.T) *useCaseFixture {
	t.Helper()
	return newUseCaseFixtureWithLimits(t, GuardrailLimitsVo{})
}

// newUseCaseFixtureWithLimits is newUseCaseFixture for a daemon started with the given guardrail limits.
func newUseCaseFixtureWithLimits(t *testing.T, limits GuardrailLimitsVo) *useCaseFixture {
	t.Helper()
	fixture := &useCaseFixture{
		projects: new(MockProjectReader), worktrees: new(MockWorktreeProvisioner), counter: new(MockWorktreeChangeCounter),
		agents: new(MockAgentRunner), sessions: new(MockProgramSessionRecorder), messages: new(MockMessageRepository), links: new(MockAgentWorktreeRepository), chooser: new(MockAgentProgramChooser), reports: new(MockProgramReporter),
	}
	fixture.agents.On("IsProjectFrozen", mock.Anything).Return(false).Maybe()
	fixture.chooser.On("Choose", mock.Anything).Return(claudeLaunch, nil).Maybe()
	fixture.reports.On("Reminders", mock.Anything, mock.Anything, mock.Anything).Return(nil).Maybe()
	fixture.useCase = NewOrchestratorUseCase(newTestKey(t), fixture.projects, fixture.worktrees, fixture.counter, fixture.agents,
		fixture.sessions, fixture.messages, newQuietInboxes(fixture.agents, fixture.messages), fixture.links, fixture.chooser, fixture.reports, limits, func() time.Time { return now })
	return fixture
}

// callerIsAnAgent answers, for a caller a test did not arm, an agent of p1 at no particular level; it never shadows what
// the test armed itself.
func (f *useCaseFixture) callerIsAnAgent() {
	f.agents.On("Get", mock.Anything, mock.Anything).Return(agent.AgentDto{ProjectID: "p1"}, nil).Maybe()
}

// programsRun answers, for an agent a test did not arm, that its program has not ended.
func (f *useCaseFixture) programsRun() {
	f.agents.On("HasProgramEnded", mock.Anything).Return(false).Maybe()
}

func (f *useCaseFixture) assertExpectations(t *testing.T) {
	t.Helper()
	f.projects.AssertExpectations(t)
	f.worktrees.AssertExpectations(t)
	f.counter.AssertExpectations(t)
	f.agents.AssertExpectations(t)
	f.sessions.AssertExpectations(t)
	f.messages.AssertExpectations(t)
	f.links.AssertExpectations(t)
}

func TestOrchestratorUseCase_FindAgentByToken(t *testing.T) {
	key := newTestKey(t)
	validToken := key.Issue(AgentTokenClaimsVo{ProjectID: "p1", AgentID: "r1", ExpiresAt: now.Add(time.Hour)})
	tests := []struct {
		name          string
		caller        authorization.CallerVo
		mockSetup     func(agents *MockAgentRunner)
		expectedAgent string
		expectedError error
	}{
		{
			name:   "Success: a live agent's token names its agent",
			caller: authorization.CallerVo{Kind: authorization.CallerKindAgent, Source: authorization.CallerSourceToken},
			mockSetup: func(agents *MockAgentRunner) {
				agents.On("Get", mock.Anything, "r1").Return(agent.AgentDto{ID: "r1", ProjectID: "p1", Status: agent.AgentStatusRunning}, nil)
				agents.On("HasProgramEnded", "r1").Return(false)
			},
			expectedAgent: "r1",
		},
		{
			name:          "Fail: a token borrowed from inside another agent's work names nobody",
			caller:        authorization.CallerVo{Kind: authorization.CallerKindAgent, AgentID: "h1", Source: authorization.CallerSourceAgentWork},
			mockSetup:     func(*MockAgentRunner) {},
			expectedError: ErrAgentTokenInvalid,
		},
		{
			name:   "Fail: an exited agent's token names nobody",
			caller: authorization.CallerVo{Kind: authorization.CallerKindAgent, Source: authorization.CallerSourceToken},
			mockSetup: func(agents *MockAgentRunner) {
				agents.On("Get", mock.Anything, "r1").Return(agent.AgentDto{ID: "r1", ProjectID: "p1", Status: agent.AgentStatusExited}, nil)
			},
			expectedError: ErrAgentTokenInvalid,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fixture := newUseCaseFixture(t)
			tt.mockSetup(fixture.agents)

			agentID, err := fixture.useCase.FindAgentByToken(context.Background(), validToken, tt.caller)

			assert.ErrorIs(t, err, tt.expectedError)
			assert.Equal(t, tt.expectedAgent, agentID)
			fixture.assertExpectations(t)
		})
	}
}

func TestOrchestratorUseCase_WorktreeCutFor(t *testing.T) {
	errStore := errors.New("store is down")
	tests := []struct {
		name          string
		mockSetup     func(links *MockAgentWorktreeRepository)
		expectedCut   authorization.CutWorktreeVo
		expectedFound bool
		expectedError error
	}{
		{
			name: "Success: a worktree a spawn cut names the agent it was cut for",
			mockSetup: func(links *MockAgentWorktreeRepository) {
				links.On("FindCutByWorktreeID", mock.Anything, "wt-1").Return(&AgentWorktree{AgentID: "h1", WorktreeID: "wt-1", CheckoutPath: "/repo/.worktrees/wt-1", CreatedForAgent: true}, nil)
			},
			expectedCut:   authorization.CutWorktreeVo{AgentID: "h1", CheckoutPath: "/repo/.worktrees/wt-1"},
			expectedFound: true,
		},
		{
			name: "Success: a worktree no spawn cut is not found",
			mockSetup: func(links *MockAgentWorktreeRepository) {
				links.On("FindCutByWorktreeID", mock.Anything, "wt-1").Return(nil, ErrAgentWorktreeNotFound)
			},
		},
		{
			name: "Fail: a failing store is reported as it is",
			mockSetup: func(links *MockAgentWorktreeRepository) {
				links.On("FindCutByWorktreeID", mock.Anything, "wt-1").Return(nil, errStore)
			},
			expectedError: errStore,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fixture := newUseCaseFixture(t)
			tt.mockSetup(fixture.links)

			cut, found, err := fixture.useCase.WorktreeCutFor(context.Background(), "wt-1")

			assert.ErrorIs(t, err, tt.expectedError)
			assert.Equal(t, tt.expectedCut, cut)
			assert.Equal(t, tt.expectedFound, found)
			fixture.assertExpectations(t)
		})
	}
}

func TestOrchestratorUseCase_Authenticate(t *testing.T) {
	key := newTestKey(t)
	validToken := key.Issue(AgentTokenClaimsVo{ProjectID: "p1", AgentID: "r1", SpawnDepth: 2, ExpiresAt: now.Add(time.Hour)})
	agentWith := func(status agent.AgentStatus) agent.AgentDto {
		return agent.AgentDto{ID: "r1", ProjectID: "p1", Status: status}
	}
	errStore := errors.New("store is down")

	tests := []struct {
		name          string
		token         string
		caller        authorization.CallerVo
		mockSetup     func(agents *MockAgentRunner)
		expectedError error
	}{
		{
			name: "a running agent's token from outside every agent's work yields its claims", token: validToken,
			caller: authorization.CallerVo{Kind: authorization.CallerKindAgent},
			mockSetup: func(agents *MockAgentRunner) {
				agents.On("Get", mock.Anything, "r1").Return(agentWith(agent.AgentStatusRunning), nil)
				agents.On("HasProgramEnded", "r1").Return(false)
			},
		},
		{
			name: "a running agent's token from its own work yields its claims", token: validToken,
			caller: authorization.CallerVo{Kind: authorization.CallerKindAgent, AgentID: "r1"},
			mockSetup: func(agents *MockAgentRunner) {
				agents.On("Get", mock.Anything, "r1").Return(agentWith(agent.AgentStatusRunning), nil)
				agents.On("HasProgramEnded", "r1").Return(false)
			},
		},
		{
			name: "a frozen agent's token yields its claims", token: validToken,
			caller: authorization.CallerVo{Kind: authorization.CallerKindAgent},
			mockSetup: func(agents *MockAgentRunner) {
				agents.On("Get", mock.Anything, "r1").Return(agentWith(agent.AgentStatusFrozen), nil)
				agents.On("HasProgramEnded", "r1").Return(false)
			},
		},
		{
			name: "a queued agent's token yields its claims", token: validToken,
			caller: authorization.CallerVo{Kind: authorization.CallerKindAgent},
			mockSetup: func(agents *MockAgentRunner) {
				agents.On("Get", mock.Anything, "r1").Return(agentWith(agent.AgentStatusQueued), nil)
				agents.On("HasProgramEnded", "r1").Return(false)
			},
		},
		{
			name: "an exited agent's token is refused", token: validToken,
			caller: authorization.CallerVo{Kind: authorization.CallerKindAgent},
			mockSetup: func(agents *MockAgentRunner) {
				agents.On("Get", mock.Anything, "r1").Return(agentWith(agent.AgentStatusExited), nil)
			},
			expectedError: ErrAgentTokenInvalid,
		},
		{
			name: "the token of an agent whose program ended while its exit is still being recorded is refused", token: validToken,
			caller: authorization.CallerVo{Kind: authorization.CallerKindAgent},
			mockSetup: func(agents *MockAgentRunner) {
				agents.On("Get", mock.Anything, "r1").Return(agentWith(agent.AgentStatusRunning), nil)
				agents.On("HasProgramEnded", "r1").Return(true)
			},
			expectedError: ErrAgentTokenInvalid,
		},
		{
			name: "the token of an agent with no record is refused", token: validToken,
			caller: authorization.CallerVo{Kind: authorization.CallerKindAgent},
			mockSetup: func(agents *MockAgentRunner) {
				agents.On("Get", mock.Anything, "r1").Return(agent.AgentDto{}, agent.ErrAgentNotFound)
			},
			expectedError: ErrAgentTokenInvalid,
		},
		{
			name: "another agent's token used from inside an agent's work is refused", token: validToken,
			caller:        authorization.CallerVo{Kind: authorization.CallerKindAgent, AgentID: "h1"},
			mockSetup:     func(*MockAgentRunner) {},
			expectedError: ErrAgentTokenInvalid,
		},
		{
			name: "a failing agent lookup is reported as it is", token: validToken,
			caller: authorization.CallerVo{Kind: authorization.CallerKindAgent},
			mockSetup: func(agents *MockAgentRunner) {
				agents.On("Get", mock.Anything, "r1").Return(agent.AgentDto{}, errStore)
			},
			expectedError: errStore,
		},
		{
			name:          "a token that ran out an hour ago is refused",
			token:         key.Issue(AgentTokenClaimsVo{ProjectID: "p1", AgentID: "r1", ExpiresAt: now.Add(-time.Hour)}),
			caller:        authorization.CallerVo{Kind: authorization.CallerKindAgent},
			mockSetup:     func(*MockAgentRunner) {},
			expectedError: ErrAgentTokenInvalid,
		},
		{
			name: "no token is refused", token: "",
			caller:        authorization.CallerVo{Kind: authorization.CallerKindDeveloper},
			mockSetup:     func(*MockAgentRunner) {},
			expectedError: ErrAgentTokenInvalid,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fixture := newUseCaseFixture(t)
			tt.mockSetup(fixture.agents)

			claims, err := fixture.useCase.Authenticate(context.Background(), tt.token, tt.caller)

			if tt.expectedError != nil {
				assert.ErrorIs(t, err, tt.expectedError)
				if !errors.Is(tt.expectedError, ErrAgentTokenInvalid) {
					assert.NotErrorIs(t, err, ErrAgentTokenInvalid)
				}
			} else {
				require.NoError(t, err)
				assert.Equal(t, AgentTokenClaimsVo{ProjectID: "p1", AgentID: "r1", SpawnDepth: 2, ExpiresAt: claims.ExpiresAt}, claims)
				assert.WithinDuration(t, now.Add(time.Hour), claims.ExpiresAt, time.Second)
			}
			fixture.assertExpectations(t)
		})
	}
}

// armCallerInFolder arms a caller of the Project p1 working in a folder, in no worktree, located in the repository at
// /repo (the Project Folder's own).
func armCallerInFolder(f *useCaseFixture, agentID, folder string) {
	f.agents.On("Get", mock.Anything, agentID).Return(agent.AgentDto{ID: agentID, ProjectID: "p1", WorkingDirectory: folder}, nil)
	f.links.On("FindByAgentID", mock.Anything, agentID).Return(nil, ErrAgentWorktreeNotFound)
	f.worktrees.On("ListByProject", mock.Anything, "p1").Return([]worktree.WorktreeDto{}, nil)
	f.projects.On("Locate", mock.Anything, project.LocatePlaceDto{ProjectID: "p1", From: folder}).
		Return(project.ProjectPlaceDto{ProjectID: "p1", ProjectName: "shop", RepositoryFolder: "/repo", RepositoryPlace: ".", SubFolder: "."}, nil)
}

func TestOrchestratorUseCase_SpawnAgent_AtAPlace(t *testing.T) {
	caller := AgentTokenClaimsVo{ProjectID: "p1", AgentID: "lead", SpawnDepth: 0}
	workspace := project.ProjectDto{ProjectID: "p1", Name: "workspace", RootPath: "/w", IsOpen: true}
	backendWorktree := worktree.WorktreeDto{
		WorktreeID: "wt-b", RepositoryPath: "/w/backend", RepositoryPlace: "backend", Branch: "develop-work", CheckoutPath: "/trees/workspace/backend/develop-work",
	}
	frontendPlace := project.ProjectPlaceDto{ProjectID: "p1", ProjectName: "workspace", RepositoryFolder: "/w/frontend", RepositoryPlace: "frontend", SubFolder: "."}
	backendPlace := project.ProjectPlaceDto{ProjectID: "p1", ProjectName: "workspace", RepositoryFolder: "/w/backend", RepositoryPlace: "backend", SubFolder: "."}
	cut := func(place project.ProjectPlaceDto, branch string) worktree.WorktreeDto {
		return worktree.WorktreeDto{
			WorktreeID: "wt-new", RepositoryPath: place.RepositoryFolder, RepositoryPlace: place.RepositoryPlace, Branch: branch,
			CheckoutPath: "/trees/workspace/" + place.RepositoryPlace + "/" + branch,
		}
	}
	// leadIn arms the lead working in a folder, in a worktree of backend when one is given.
	leadIn := func(f *useCaseFixture, folder string, own *worktree.WorktreeDto) {
		f.projects.On("Get", mock.Anything, "p1").Return(workspace, nil)
		f.agents.On("Get", mock.Anything, "lead").Return(agent.AgentDto{ID: "lead", ProjectID: "p1", WorkingDirectory: folder}, nil)
		if own != nil {
			f.links.On("FindByAgentID", mock.Anything, "lead").Return(&AgentWorktree{AgentID: "lead", WorktreeID: own.WorktreeID}, nil)
			f.worktrees.On("Get", mock.Anything, own.WorktreeID).Return(*own, nil)
			return
		}
		f.links.On("FindByAgentID", mock.Anything, "lead").Return(nil, ErrAgentWorktreeNotFound)
		f.worktrees.On("ListByProject", mock.Anything, "p1").Return([]worktree.WorktreeDto{}, nil)
	}
	started := func(f *useCaseFixture, folder string) {
		f.agents.On("Start", mock.Anything, mock.MatchedBy(func(dto agent.StartAgentDto) bool { return dto.WorkingDirectory == folder })).
			Return(agent.AgentDto{ID: "a-new", ProjectID: "p1", Name: "W", WorkingDirectory: folder, ParentAgentID: "lead", SpawnDepth: 1}, nil)
		f.links.On("Create", mock.Anything, mock.Anything).Return(nil)
	}
	tests := []struct {
		name               string
		input              SpawnAgentDto
		setup              func(f *useCaseFixture)
		expectedDirectory  string
		expectedRepository string
		expectedError      error
	}{
		{
			name:  "with no place named, the worktree is of the lead's own repository, from the lead's branch",
			input: SpawnAgentDto{Name: "W", Role: "coder", TaskPrompt: "t"},
			setup: func(f *useCaseFixture) {
				leadIn(f, backendWorktree.CheckoutPath, &backendWorktree)
				f.projects.On("Locate", mock.Anything, project.LocatePlaceDto{ProjectID: "p1", Place: "backend", From: backendWorktree.CheckoutPath}).Return(backendPlace, nil)
				f.worktrees.On("Create", mock.Anything, mock.MatchedBy(func(dto worktree.CreateWorktreeDto) bool {
					return dto.RepositoryPath == "/w/backend" && dto.RepositoryPlace == "backend" && dto.BaseBranch == "develop-work"
				})).Return(cut(backendPlace, "cajex/w"), nil)
				started(f, "/trees/workspace/backend/cajex/w")
			},
			expectedDirectory: "/trees/workspace/backend/cajex/w", expectedRepository: "backend",
		},
		{
			name:  "the lead names another repository: it is cut there, not from the lead's branch",
			input: SpawnAgentDto{Name: "W", Role: "coder", TaskPrompt: "t", Place: "frontend", Branch: "feature/login"},
			setup: func(f *useCaseFixture) {
				leadIn(f, backendWorktree.CheckoutPath, &backendWorktree)
				f.projects.On("Locate", mock.Anything, project.LocatePlaceDto{ProjectID: "p1", Place: "frontend", From: backendWorktree.CheckoutPath}).Return(frontendPlace, nil)
				f.worktrees.On("Create", mock.Anything, mock.MatchedBy(func(dto worktree.CreateWorktreeDto) bool {
					return dto.RepositoryPath == "/w/frontend" && dto.Branch == "feature/login" && dto.BaseBranch == ""
				})).Return(cut(frontendPlace, "feature/login"), nil)
				started(f, "/trees/workspace/frontend/feature/login")
			},
			expectedDirectory: "/trees/workspace/frontend/feature/login", expectedRepository: "frontend",
		},
		{
			name:  "naming a folder inside a repository starts the agent in that folder of the worktree",
			input: SpawnAgentDto{Name: "W", Role: "coder", TaskPrompt: "t", Place: "backend/src"},
			setup: func(f *useCaseFixture) {
				leadIn(f, "/w", nil)
				inside := backendPlace
				inside.SubFolder = "src"
				f.projects.On("Locate", mock.Anything, project.LocatePlaceDto{ProjectID: "p1", Place: "backend/src", From: "/w"}).Return(inside, nil)
				f.worktrees.On("Create", mock.Anything, mock.Anything).Return(cut(backendPlace, "cajex/w"), nil)
				started(f, "/trees/workspace/backend/cajex/w/src")
			},
			expectedDirectory: "/trees/workspace/backend/cajex/w/src", expectedRepository: "backend",
		},
		{
			name:  "a lead whose own worktree is gone works in no worktree",
			input: SpawnAgentDto{Name: "W", Role: "coder", TaskPrompt: "t", Place: "backend"},
			setup: func(f *useCaseFixture) {
				f.projects.On("Get", mock.Anything, "p1").Return(workspace, nil)
				f.agents.On("Get", mock.Anything, "lead").Return(agent.AgentDto{ID: "lead", ProjectID: "p1", WorkingDirectory: "/trees/gone"}, nil)
				f.links.On("FindByAgentID", mock.Anything, "lead").Return(&AgentWorktree{AgentID: "lead", WorktreeID: "wt-gone"}, nil)
				f.worktrees.On("Get", mock.Anything, "wt-gone").Return(worktree.WorktreeDto{}, worktree.ErrWorktreeNotFound)
				f.projects.On("Locate", mock.Anything, project.LocatePlaceDto{ProjectID: "p1", Place: "backend", From: "/trees/gone"}).Return(backendPlace, nil)
				f.worktrees.On("Create", mock.Anything, mock.MatchedBy(func(dto worktree.CreateWorktreeDto) bool { return dto.BaseBranch == "" })).Return(cut(backendPlace, "cajex/w"), nil)
				started(f, "/trees/workspace/backend/cajex/w")
			},
			expectedDirectory: "/trees/workspace/backend/cajex/w", expectedRepository: "backend",
		},
		{
			name: "a place in no repository is refused and nothing is cut", input: SpawnAgentDto{Name: "W", Role: "coder", TaskPrompt: "t"},
			setup: func(f *useCaseFixture) {
				leadIn(f, "/w", nil)
				f.projects.On("Locate", mock.Anything, project.LocatePlaceDto{ProjectID: "p1", From: "/w"}).Return(project.ProjectPlaceDto{}, project.ErrPlaceNotInRepository)
			},
			expectedError: project.ErrPlaceNotInRepository,
		},
		{
			name: "the caller cannot be read", input: SpawnAgentDto{Name: "W", Role: "coder", TaskPrompt: "t"},
			setup: func(f *useCaseFixture) {
				f.projects.On("Get", mock.Anything, "p1").Return(workspace, nil)
				f.agents.On("Get", mock.Anything, "lead").Return(agent.AgentDto{}, errBoom)
			},
			expectedError: errBoom,
		},
		{
			name: "the Project's worktrees cannot be listed for the caller", input: SpawnAgentDto{Name: "W", Role: "coder", TaskPrompt: "t"},
			setup: func(f *useCaseFixture) {
				f.projects.On("Get", mock.Anything, "p1").Return(workspace, nil)
				f.agents.On("Get", mock.Anything, "lead").Return(agent.AgentDto{ID: "lead", ProjectID: "p1", WorkingDirectory: "/w"}, nil)
				f.links.On("FindByAgentID", mock.Anything, "lead").Return(nil, ErrAgentWorktreeNotFound)
				f.worktrees.On("ListByProject", mock.Anything, "p1").Return(nil, errBoom)
			},
			expectedError: errBoom,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fixture := newUseCaseFixture(t)
			tt.setup(fixture)
			fixture.callerIsAnAgent()

			spawned, err := fixture.useCase.SpawnAgent(context.Background(), caller, tt.input)

			if tt.expectedError != nil {
				assert.ErrorIs(t, err, tt.expectedError)
				fixture.worktrees.AssertNotCalled(t, "Create", mock.Anything, mock.Anything)
				fixture.agents.AssertNotCalled(t, "Start", mock.Anything, mock.Anything)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.expectedDirectory, spawned.WorkingDirectory)
			assert.Equal(t, tt.expectedRepository, spawned.Repository)
			fixture.assertExpectations(t)
		})
	}
}

func TestOrchestratorUseCase_SpawnAgent(t *testing.T) {
	rootCaller := AgentTokenClaimsVo{ProjectID: "p1", AgentID: "r1", SpawnDepth: 0}
	subCaller := AgentTokenClaimsVo{ProjectID: "p1", AgentID: "h1", SpawnDepth: 1}
	openProject := project.ProjectDto{ProjectID: "p1", Name: "shop", RootPath: "/repo", IsOpen: true}
	createdWorktree := worktree.WorktreeDto{WorktreeID: "wt-1", RepositoryPath: "/repo", RepositoryPlace: ".", Branch: "cajex/worker-auth", BaseBranch: "main", CheckoutPath: "/repo/.worktrees/wt-1"}
	sharedWorktree := worktree.WorktreeDto{WorktreeID: "wt-1", RepositoryPath: "/repo", RepositoryPlace: ".", Branch: "cajex/h1", BaseBranch: "main", CheckoutPath: "/repo/.worktrees/wt-1"}
	shopPlace := project.ProjectPlaceDto{ProjectID: "p1", ProjectName: "shop", RepositoryFolder: "/repo", RepositoryPlace: ".", SubFolder: "."}
	shopRequest := func(baseBranch string) worktree.CreateWorktreeDto {
		return worktree.CreateWorktreeDto{ProjectID: "p1", ProjectName: "shop", RepositoryPath: "/repo", RepositoryPlace: ".", OwnerName: "Worker Auth", BaseBranch: baseBranch}
	}
	// inProjectFolder arms the root agent r1 working in the project folder, in no worktree, located in the repository there.
	inProjectFolder := func(f *useCaseFixture) {
		f.agents.On("Get", mock.Anything, "r1").Return(agent.AgentDto{ID: "r1", ProjectID: "p1", WorkingDirectory: "/repo"}, nil)
		f.links.On("FindByAgentID", mock.Anything, "r1").Return(nil, ErrAgentWorktreeNotFound)
		f.worktrees.On("ListByProject", mock.Anything, "p1").Return([]worktree.WorktreeDto{}, nil)
		f.projects.On("Locate", mock.Anything, project.LocatePlaceDto{ProjectID: "p1", From: "/repo"}).Return(shopPlace, nil)
	}
	startedAgent := agent.AgentDto{
		ID: "a-new", ProjectID: "p1", Name: "Worker Auth", Role: "coder", Status: agent.AgentStatusRunning,
		WorkingDirectory: "/repo/.worktrees/wt-1", ParentAgentID: "r1", SpawnDepth: 1, CreatedAt: now,
	}
	input := SpawnAgentDto{Name: "Worker Auth", Role: "coder", TaskPrompt: "add login"}
	expectedStart := func(parent string, depth int) agent.StartAgentDto {
		return agent.StartAgentDto{
			ProjectID: "p1", Name: "Worker Auth", Role: "coder", WorkingDirectory: "/repo/.worktrees/wt-1",
			Launch: &claudeLaunch, Task: "add login",
			ParentAgentID: parent, SpawnDepth: depth, QueueWhenFull: true,
		}
	}
	forcedRemoval := worktree.RemoveWorktreeDto{WorktreeID: "wt-1", Force: true}
	sharedLink := AgentWorktree{AgentID: "h1", ProjectID: "p1", WorktreeID: "wt-1", Branch: "cajex/h1", BaseBranch: "main", CheckoutPath: "/repo/.worktrees/wt-1"}
	sharedInput := func(agentID string) SpawnAgentDto {
		return SpawnAgentDto{Name: "Worker Auth", Role: "coder", TaskPrompt: "add login", Workspace: "shared_worktree", ShareWithAgentID: agentID}
	}

	tests := []struct {
		name          string
		caller        AgentTokenClaimsVo
		input         SpawnAgentDto
		setup         func(f *useCaseFixture)
		expected      TeamAgentDto
		expectedError error
	}{
		{
			name: "Success: a root agent spawns from the repository's current branch", caller: rootCaller, input: input,
			setup: func(f *useCaseFixture) {
				f.projects.On("Get", mock.Anything, "p1").Return(openProject, nil)
				inProjectFolder(f)
				f.worktrees.On("Create", mock.Anything, shopRequest("")).Return(createdWorktree, nil)
				f.agents.On("Start", mock.Anything, expectedStart("r1", 1)).Return(startedAgent, nil)
				f.links.On("Create", mock.Anything, &AgentWorktree{
					AgentID: "a-new", ProjectID: "p1", WorktreeID: "wt-1", Branch: "cajex/worker-auth", BaseBranch: "main",
					CheckoutPath: "/repo/.worktrees/wt-1", CreatedForAgent: true, CreatedAt: now,
				}).Return(nil)
			},
			expected: TeamAgentDto{
				Wake: agentprogram.WakeOutlookNotWoken, AgentID: "a-new", Name: "Worker Auth", Role: "coder", Status: "running", ParentAgentID: "r1", SpawnDepth: 1,
				Branch: "cajex/worker-auth", BaseBranch: "main", WorkingDirectory: "/repo/.worktrees/wt-1", WorktreeID: "wt-1", CreatedAt: now,
				Repository: ".",
			},
		},
		{
			name: "Success: a Sub-agent's Sub-agent starts from its parent's branch at depth 2", caller: subCaller, input: input,
			setup: func(f *useCaseFixture) {
				f.projects.On("Get", mock.Anything, "p1").Return(openProject, nil)
				f.agents.On("Get", mock.Anything, "h1").Return(agent.AgentDto{ID: "h1", ProjectID: "p1", WorkingDirectory: "/trees/shop/cajex/h"}, nil)
				f.links.On("FindByAgentID", mock.Anything, "h1").Return(&AgentWorktree{AgentID: "h1", WorktreeID: "wt-h", Branch: "cajex/worker-auth"}, nil)
				f.worktrees.On("Get", mock.Anything, "wt-h").Return(worktree.WorktreeDto{WorktreeID: "wt-h", RepositoryPath: "/repo", RepositoryPlace: ".", Branch: "cajex/worker-auth"}, nil)
				f.projects.On("Locate", mock.Anything, project.LocatePlaceDto{ProjectID: "p1", Place: ".", From: "/trees/shop/cajex/h"}).Return(shopPlace, nil)
				f.worktrees.On("Create", mock.Anything, shopRequest("cajex/worker-auth")).Return(createdWorktree, nil)
				deeper := startedAgent
				deeper.ParentAgentID, deeper.SpawnDepth = "h1", 2
				f.agents.On("Start", mock.Anything, expectedStart("h1", 2)).Return(deeper, nil)
				f.links.On("Create", mock.Anything, mock.Anything).Return(nil)
			},
			expected: TeamAgentDto{
				Wake: agentprogram.WakeOutlookNotWoken, AgentID: "a-new", Name: "Worker Auth", Role: "coder", Status: "running", ParentAgentID: "h1", SpawnDepth: 2,
				Branch: "cajex/worker-auth", BaseBranch: "main", WorkingDirectory: "/repo/.worktrees/wt-1", WorktreeID: "wt-1", CreatedAt: now,
				Repository: ".",
			},
		},
		{
			name: "Success: a named base branch is used", caller: rootCaller,
			input: SpawnAgentDto{Name: "Worker Auth", Role: "coder", TaskPrompt: "add login", BaseBranch: "develop"},
			setup: func(f *useCaseFixture) {
				f.projects.On("Get", mock.Anything, "p1").Return(openProject, nil)
				f.agents.On("Get", mock.Anything, "r1").Return(agent.AgentDto{ID: "r1", ProjectID: "p1", WorkingDirectory: "/trees/shop/cajex/other"}, nil)
				f.links.On("FindByAgentID", mock.Anything, "r1").Return(&AgentWorktree{WorktreeID: "wt-o", Branch: "cajex/other"}, nil)
				f.worktrees.On("Get", mock.Anything, "wt-o").Return(worktree.WorktreeDto{WorktreeID: "wt-o", RepositoryPath: "/repo", RepositoryPlace: ".", Branch: "cajex/other"}, nil)
				f.projects.On("Locate", mock.Anything, mock.Anything).Return(shopPlace, nil)
				f.worktrees.On("Create", mock.Anything, shopRequest("develop")).Return(createdWorktree, nil)
				f.agents.On("Start", mock.Anything, mock.Anything).Return(startedAgent, nil)
				f.links.On("Create", mock.Anything, mock.Anything).Return(nil)
			},
			expected: TeamAgentDto{
				Wake: agentprogram.WakeOutlookNotWoken, AgentID: "a-new", Name: "Worker Auth", Role: "coder", Status: "running", ParentAgentID: "r1", SpawnDepth: 1,
				Branch: "cajex/worker-auth", BaseBranch: "main", WorkingDirectory: "/repo/.worktrees/wt-1", WorktreeID: "wt-1", CreatedAt: now,
				Repository: ".",
			},
		},
		{name: "Fail: unknown role touches nothing", caller: rootCaller, input: SpawnAgentDto{Name: "Boss", Role: "manager", TaskPrompt: "t"}, setup: func(*useCaseFixture) {}, expectedError: ErrRoleUnknown},
		{name: "Fail: empty task touches nothing", caller: rootCaller, input: SpawnAgentDto{Name: "W", Role: "coder"}, setup: func(*useCaseFixture) {}, expectedError: ErrTaskRequired},
		{name: "Fail: empty name touches nothing", caller: rootCaller, input: SpawnAgentDto{Role: "coder", TaskPrompt: "t"}, setup: func(*useCaseFixture) {}, expectedError: ErrNameRequired},
		{
			name: "Fail: the project is closed", caller: rootCaller, input: input,
			setup: func(f *useCaseFixture) {
				f.projects.On("Get", mock.Anything, "p1").Return(project.ProjectDto{ProjectID: "p1", RootPath: "/repo", IsOpen: false}, nil)
			},
			expectedError: ErrProjectNotOpen,
		},
		{
			name: "Fail: the project cannot be read", caller: rootCaller, input: input,
			setup: func(f *useCaseFixture) {
				f.projects.On("Get", mock.Anything, "p1").Return(nil, project.ErrProjectNotFound)
			},
			expectedError: project.ErrProjectNotFound,
		},
		{
			name: "Fail: the caller's worktree link cannot be read", caller: rootCaller, input: input,
			setup: func(f *useCaseFixture) {
				f.projects.On("Get", mock.Anything, "p1").Return(openProject, nil)
				f.agents.On("Get", mock.Anything, "r1").Return(agent.AgentDto{ID: "r1", ProjectID: "p1", WorkingDirectory: "/repo"}, nil)
				f.links.On("FindByAgentID", mock.Anything, "r1").Return(nil, errBoom)
			},
			expectedError: errBoom,
		},
		{
			name: "Fail: the branch already exists and no agent starts", caller: rootCaller, input: input,
			setup: func(f *useCaseFixture) {
				f.projects.On("Get", mock.Anything, "p1").Return(openProject, nil)
				inProjectFolder(f)
				f.worktrees.On("Create", mock.Anything, mock.Anything).Return(nil, worktree.ErrWorktreeBranchExists)
			},
			expectedError: worktree.ErrWorktreeBranchExists,
		},
		{
			name: "Fail: the agent cannot start so its new worktree is removed again", caller: rootCaller, input: input,
			setup: func(f *useCaseFixture) {
				f.projects.On("Get", mock.Anything, "p1").Return(openProject, nil)
				inProjectFolder(f)
				f.worktrees.On("Create", mock.Anything, mock.Anything).Return(createdWorktree, nil)
				f.agents.On("Start", mock.Anything, mock.Anything).Return(nil, agent.ErrCannotStart)
				f.worktrees.On("Remove", mock.Anything, forcedRemoval).Return(nil)
			},
			expectedError: agent.ErrCannotStart,
		},
		{
			name: "Fail: the agent cannot start and the clean-up fails too, both are reported", caller: rootCaller, input: input,
			setup: func(f *useCaseFixture) {
				f.projects.On("Get", mock.Anything, "p1").Return(openProject, nil)
				inProjectFolder(f)
				f.worktrees.On("Create", mock.Anything, mock.Anything).Return(createdWorktree, nil)
				f.agents.On("Start", mock.Anything, mock.Anything).Return(nil, agent.ErrCannotStart)
				f.worktrees.On("Remove", mock.Anything, forcedRemoval).Return(errBoom)
			},
			expectedError: errBoom,
		},
		{
			name: "Fail: the link cannot be stored so the agent is stopped and its worktree removed", caller: rootCaller, input: input,
			setup: func(f *useCaseFixture) {
				f.projects.On("Get", mock.Anything, "p1").Return(openProject, nil)
				inProjectFolder(f)
				f.worktrees.On("Create", mock.Anything, mock.Anything).Return(createdWorktree, nil)
				f.agents.On("Start", mock.Anything, mock.Anything).Return(startedAgent, nil)
				f.links.On("Create", mock.Anything, mock.Anything).Return(errBoom)
				f.agents.On("Stop", mock.Anything, "a-new").Return(startedAgent, nil)
				f.worktrees.On("Remove", mock.Anything, forcedRemoval).Return(nil)
			},
			expectedError: errBoom,
		},
		// ---- project folder ----
		{
			name: "Success: a project-folder agent starts in the project folder with no worktree and no link", caller: rootCaller,
			input: SpawnAgentDto{Name: "Researcher", Role: "researcher", TaskPrompt: "read the code", Workspace: "project_folder"},
			setup: func(f *useCaseFixture) {
				f.projects.On("Get", mock.Anything, "p1").Return(openProject, nil)
				f.agents.On("Start", mock.Anything, mock.MatchedBy(func(dto agent.StartAgentDto) bool { return dto.WorkingDirectory == "/repo" })).
					Return(agent.AgentDto{ID: "a-new", Name: "Researcher", Role: "researcher", WorkingDirectory: "/repo", ParentAgentID: "r1", SpawnDepth: 1}, nil)
			},
			expected: TeamAgentDto{Wake: agentprogram.WakeOutlookNotWoken, AgentID: "a-new", Name: "Researcher", Role: "researcher", ParentAgentID: "r1", SpawnDepth: 1, WorkingDirectory: "/repo"},
		},
		{
			name: "Fail: a project-folder agent that cannot start removes nothing", caller: rootCaller,
			input: SpawnAgentDto{Name: "Researcher", Role: "researcher", TaskPrompt: "read", Workspace: "project_folder"},
			setup: func(f *useCaseFixture) {
				f.projects.On("Get", mock.Anything, "p1").Return(openProject, nil)
				f.agents.On("Start", mock.Anything, mock.Anything).Return(nil, agent.ErrCannotStart)
			},
			expectedError: agent.ErrCannotStart,
		},
		{
			name: "Fail: a base branch for the project folder touches nothing", caller: rootCaller,
			input:         SpawnAgentDto{Name: "W", Role: "coder", TaskPrompt: "t", Workspace: "project_folder", BaseBranch: "develop"},
			setup:         func(*useCaseFixture) {},
			expectedError: ErrBaseBranchUnexpected,
		},
		// ---- shared worktree ----
		{
			name: "Success: a shared-worktree agent joins the other agent's worktree and is linked to it", caller: rootCaller, input: sharedInput("h1"),
			setup: func(f *useCaseFixture) {
				f.projects.On("Get", mock.Anything, "p1").Return(openProject, nil)
				f.agents.On("Get", mock.Anything, "h1").Return(agent.AgentDto{ID: "h1", ProjectID: "p1", WorkingDirectory: "/repo/.worktrees/wt-1"}, nil)
				f.links.On("FindByAgentID", mock.Anything, "h1").Return(&sharedLink, nil)
				f.worktrees.On("Get", mock.Anything, "wt-1").Return(sharedWorktree, nil)
				f.agents.On("Start", mock.Anything, expectedStart("r1", 1)).Return(startedAgent, nil)
				f.links.On("Create", mock.Anything, &AgentWorktree{
					AgentID: "a-new", ProjectID: "p1", WorktreeID: "wt-1", Branch: "cajex/h1", BaseBranch: "main",
					CheckoutPath: "/repo/.worktrees/wt-1", CreatedAt: now,
				}).Return(nil)
			},
			expected: TeamAgentDto{
				Wake: agentprogram.WakeOutlookNotWoken, AgentID: "a-new", Name: "Worker Auth", Role: "coder", Status: "running", ParentAgentID: "r1", SpawnDepth: 1,
				Branch: "cajex/h1", BaseBranch: "main", WorkingDirectory: "/repo/.worktrees/wt-1", WorktreeID: "wt-1", CreatedAt: now,
				Repository: ".",
			},
		},
		{
			name: "Success: a Sub-agent shares its own worktree with its child", caller: subCaller, input: sharedInput("h1"),
			setup: func(f *useCaseFixture) {
				f.projects.On("Get", mock.Anything, "p1").Return(openProject, nil)
				f.agents.On("Get", mock.Anything, "h1").Return(agent.AgentDto{ID: "h1", ProjectID: "p1", WorkingDirectory: "/repo/.worktrees/wt-1"}, nil)
				f.links.On("FindByAgentID", mock.Anything, "h1").Return(&sharedLink, nil)
				f.worktrees.On("Get", mock.Anything, "wt-1").Return(sharedWorktree, nil)
				deeper := startedAgent
				deeper.ParentAgentID, deeper.SpawnDepth = "h1", 2
				f.agents.On("Start", mock.Anything, expectedStart("h1", 2)).Return(deeper, nil)
				f.links.On("Create", mock.Anything, mock.MatchedBy(func(link *AgentWorktree) bool { return link.WorktreeID == "wt-1" })).Return(nil)
			},
			expected: TeamAgentDto{
				Wake: agentprogram.WakeOutlookNotWoken, AgentID: "a-new", Name: "Worker Auth", Role: "coder", Status: "running", ParentAgentID: "h1", SpawnDepth: 2,
				Branch: "cajex/h1", BaseBranch: "main", WorkingDirectory: "/repo/.worktrees/wt-1", WorktreeID: "wt-1", CreatedAt: now,
				Repository: ".",
			},
		},
		{
			name: "Success: an agent the Developer started in a worktree folder is found by its folder", caller: rootCaller, input: sharedInput("r1"),
			setup: func(f *useCaseFixture) {
				f.projects.On("Get", mock.Anything, "p1").Return(openProject, nil)
				f.agents.On("Get", mock.Anything, "r1").Return(agent.AgentDto{ID: "r1", ProjectID: "p1", WorkingDirectory: "/repo/.worktrees/wt-1/"}, nil)
				f.links.On("FindByAgentID", mock.Anything, "r1").Return(nil, ErrAgentWorktreeNotFound)
				f.worktrees.On("ListByProject", mock.Anything, "p1").Return([]worktree.WorktreeDto{
					{WorktreeID: "wt-0", CheckoutPath: "/repo/.worktrees/wt-0"},
					{WorktreeID: "wt-1", Branch: "cajex/h1", BaseBranch: "main", CheckoutPath: "/repo/.worktrees/wt-1"},
				}, nil)
				f.agents.On("Start", mock.Anything, expectedStart("r1", 1)).Return(startedAgent, nil)
				f.links.On("Create", mock.Anything, mock.MatchedBy(func(link *AgentWorktree) bool {
					return link.WorktreeID == "wt-1" && link.Branch == "cajex/h1" && link.CheckoutPath == "/repo/.worktrees/wt-1" && !link.CreatedForAgent
				})).Return(nil)
			},
			expected: TeamAgentDto{
				Wake: agentprogram.WakeOutlookNotWoken, AgentID: "a-new", Name: "Worker Auth", Role: "coder", Status: "running", ParentAgentID: "r1", SpawnDepth: 1,
				Branch: "cajex/h1", BaseBranch: "main", WorkingDirectory: "/repo/.worktrees/wt-1", WorktreeID: "wt-1", CreatedAt: now,
			},
		},
		{
			name: "Fail: sharing with an agent in the project folder is refused", caller: rootCaller, input: sharedInput("r1"),
			setup: func(f *useCaseFixture) {
				f.projects.On("Get", mock.Anything, "p1").Return(openProject, nil)
				f.agents.On("Get", mock.Anything, "r1").Return(agent.AgentDto{ID: "r1", ProjectID: "p1", WorkingDirectory: "/repo"}, nil)
				f.links.On("FindByAgentID", mock.Anything, "r1").Return(nil, ErrAgentWorktreeNotFound)
				f.worktrees.On("ListByProject", mock.Anything, "p1").Return([]worktree.WorktreeDto{{WorktreeID: "wt-0", CheckoutPath: "/repo/.worktrees/wt-0"}}, nil)
			},
			expectedError: ErrNoWorktreeToShare,
		},
		{
			name: "Fail: sharing with a spawned agent whose worktree (and link) was removed says the worktree is gone", caller: rootCaller, input: sharedInput("h1"),
			setup: func(f *useCaseFixture) {
				f.projects.On("Get", mock.Anything, "p1").Return(openProject, nil)
				f.agents.On("Get", mock.Anything, "h1").Return(agent.AgentDto{ID: "h1", ProjectID: "p1", ParentAgentID: "r1", WorkingDirectory: "/repo/.worktrees/wt-1"}, nil)
				f.links.On("FindByAgentID", mock.Anything, "h1").Return(nil, ErrAgentWorktreeNotFound)
				f.worktrees.On("ListByProject", mock.Anything, "p1").Return([]worktree.WorktreeDto{{WorktreeID: "wt-0", CheckoutPath: "/repo/.worktrees/wt-0"}}, nil)
			},
			expectedError: ErrSharedWorktreeGone,
		},
		{
			name: "Fail: sharing with a spawned agent in the project folder is refused", caller: rootCaller, input: sharedInput("h1"),
			setup: func(f *useCaseFixture) {
				f.projects.On("Get", mock.Anything, "p1").Return(openProject, nil)
				f.agents.On("Get", mock.Anything, "h1").Return(agent.AgentDto{ID: "h1", ProjectID: "p1", ParentAgentID: "r1", WorkingDirectory: "/repo/"}, nil)
				f.links.On("FindByAgentID", mock.Anything, "h1").Return(nil, ErrAgentWorktreeNotFound)
				f.worktrees.On("ListByProject", mock.Anything, "p1").Return([]worktree.WorktreeDto{}, nil)
			},
			expectedError: ErrNoWorktreeToShare,
		},
		{
			name: "Fail: sharing with a Developer's agent in a folder that is no worktree is refused", caller: rootCaller, input: sharedInput("r1"),
			setup: func(f *useCaseFixture) {
				f.projects.On("Get", mock.Anything, "p1").Return(openProject, nil)
				f.agents.On("Get", mock.Anything, "r1").Return(agent.AgentDto{ID: "r1", ProjectID: "p1", WorkingDirectory: "/repo/docs"}, nil)
				f.links.On("FindByAgentID", mock.Anything, "r1").Return(nil, ErrAgentWorktreeNotFound)
				f.worktrees.On("ListByProject", mock.Anything, "p1").Return([]worktree.WorktreeDto{}, nil)
			},
			expectedError: ErrNoWorktreeToShare,
		},
		{
			name: "Fail: the worktrees cannot be listed", caller: rootCaller, input: sharedInput("r1"),
			setup: func(f *useCaseFixture) {
				f.projects.On("Get", mock.Anything, "p1").Return(openProject, nil)
				f.agents.On("Get", mock.Anything, "r1").Return(agent.AgentDto{ID: "r1", ProjectID: "p1", WorkingDirectory: "/repo"}, nil)
				f.links.On("FindByAgentID", mock.Anything, "r1").Return(nil, ErrAgentWorktreeNotFound)
				f.worktrees.On("ListByProject", mock.Anything, "p1").Return(nil, errBoom)
			},
			expectedError: errBoom,
		},
		{
			name: "Fail: an agent of another project reads as unknown", caller: rootCaller, input: sharedInput("b1"),
			setup: func(f *useCaseFixture) {
				f.projects.On("Get", mock.Anything, "p1").Return(openProject, nil)
				f.agents.On("Get", mock.Anything, "b1").Return(agent.AgentDto{ID: "b1", ProjectID: "p2", WorkingDirectory: "/blog/.worktrees/wt-9"}, nil)
			},
			expectedError: ErrAgentNotFound,
		},
		{
			name: "Fail: an unknown agent to share with", caller: rootCaller, input: sharedInput("ghost"),
			setup: func(f *useCaseFixture) {
				f.projects.On("Get", mock.Anything, "p1").Return(openProject, nil)
				f.agents.On("Get", mock.Anything, "ghost").Return(nil, agent.ErrAgentNotFound)
			},
			expectedError: agent.ErrAgentNotFound,
		},
		{
			name: "Fail: the other agent's link cannot be read", caller: rootCaller, input: sharedInput("h1"),
			setup: func(f *useCaseFixture) {
				f.projects.On("Get", mock.Anything, "p1").Return(openProject, nil)
				f.agents.On("Get", mock.Anything, "h1").Return(agent.AgentDto{ID: "h1", ProjectID: "p1"}, nil)
				f.links.On("FindByAgentID", mock.Anything, "h1").Return(nil, errBoom)
			},
			expectedError: errBoom,
		},
		{
			name: "Fail: a shared-worktree agent that cannot start leaves the shared worktree alone", caller: rootCaller, input: sharedInput("h1"),
			setup: func(f *useCaseFixture) {
				f.projects.On("Get", mock.Anything, "p1").Return(openProject, nil)
				f.agents.On("Get", mock.Anything, "h1").Return(agent.AgentDto{ID: "h1", ProjectID: "p1"}, nil)
				f.links.On("FindByAgentID", mock.Anything, "h1").Return(&sharedLink, nil)
				f.worktrees.On("Get", mock.Anything, "wt-1").Return(sharedWorktree, nil)
				f.agents.On("Start", mock.Anything, mock.Anything).Return(nil, agent.ErrCannotStart)
			},
			expectedError: agent.ErrCannotStart,
		},
		{
			name: "Fail: a shared-worktree link that cannot be stored stops the agent and leaves the worktree alone", caller: rootCaller, input: sharedInput("h1"),
			setup: func(f *useCaseFixture) {
				f.projects.On("Get", mock.Anything, "p1").Return(openProject, nil)
				f.agents.On("Get", mock.Anything, "h1").Return(agent.AgentDto{ID: "h1", ProjectID: "p1"}, nil)
				f.links.On("FindByAgentID", mock.Anything, "h1").Return(&sharedLink, nil)
				f.worktrees.On("Get", mock.Anything, "wt-1").Return(sharedWorktree, nil)
				f.agents.On("Start", mock.Anything, mock.Anything).Return(startedAgent, nil)
				f.links.On("Create", mock.Anything, mock.Anything).Return(errBoom)
				f.agents.On("Stop", mock.Anything, "a-new").Return(startedAgent, nil)
			},
			expectedError: errBoom,
		},
		{
			name: "Fail: sharing the worktree of an agent whose worktree was removed is refused", caller: rootCaller, input: sharedInput("h1"),
			setup: func(f *useCaseFixture) {
				f.projects.On("Get", mock.Anything, "p1").Return(openProject, nil)
				f.agents.On("Get", mock.Anything, "h1").Return(agent.AgentDto{ID: "h1", ProjectID: "p1", Status: agent.AgentStatusExited}, nil)
				f.links.On("FindByAgentID", mock.Anything, "h1").Return(&sharedLink, nil)
				f.worktrees.On("Get", mock.Anything, "wt-1").Return(nil, worktree.ErrWorktreeNotFound)
			},
			expectedError: ErrSharedWorktreeGone,
		},
		{
			name: "Fail: the shared worktree cannot be looked up", caller: rootCaller, input: sharedInput("h1"),
			setup: func(f *useCaseFixture) {
				f.projects.On("Get", mock.Anything, "p1").Return(openProject, nil)
				f.agents.On("Get", mock.Anything, "h1").Return(agent.AgentDto{ID: "h1", ProjectID: "p1"}, nil)
				f.links.On("FindByAgentID", mock.Anything, "h1").Return(&sharedLink, nil)
				f.worktrees.On("Get", mock.Anything, "wt-1").Return(nil, errBoom)
			},
			expectedError: errBoom,
		},
		{
			name: "Fail: an unknown workspace touches nothing", caller: rootCaller,
			input:         SpawnAgentDto{Name: "W", Role: "coder", TaskPrompt: "t", Workspace: "sandbox"},
			setup:         func(*useCaseFixture) {},
			expectedError: ErrWorkspaceUnknown,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fixture := newUseCaseFixture(t)
			tt.setup(fixture)
			fixture.callerIsAnAgent()

			spawned, err := fixture.useCase.SpawnAgent(context.Background(), tt.caller, tt.input)

			assert.ErrorIs(t, err, tt.expectedError)
			assert.Equal(t, tt.expected, spawned.TeamAgentDto)
			fixture.assertExpectations(t)
		})
	}

	t.Run("the clean-up still runs when the caller has gone away", func(t *testing.T) {
		fixture := newUseCaseFixture(t)
		cancelled, cancel := context.WithCancel(context.Background())
		fixture.projects.On("Get", mock.Anything, "p1").Return(openProject, nil)
		inProjectFolder(fixture)
		fixture.worktrees.On("Create", mock.Anything, mock.Anything).Return(createdWorktree, nil)
		fixture.agents.On("Start", mock.Anything, mock.Anything).Run(func(mock.Arguments) { cancel() }).Return(nil, agent.ErrCannotStart)
		fixture.worktrees.On("Remove", mock.MatchedBy(func(ctx context.Context) bool { return ctx.Err() == nil }), forcedRemoval).Return(nil)

		_, err := fixture.useCase.SpawnAgent(cancelled, rootCaller, input)

		assert.ErrorIs(t, err, agent.ErrCannotStart)
		fixture.worktrees.AssertExpectations(t)
	})
}

func TestOrchestratorUseCase_ListAgents(t *testing.T) {
	caller := AgentTokenClaimsVo{ProjectID: "p1", AgentID: "r1"}
	tests := []struct {
		name                 string
		setup                func(f *useCaseFixture)
		expectedIDs          []string
		expectedRepositories []string
		expectedError        error
	}{
		{
			name: "Success: oldest first, spawned agents show their branch, only the caller's project is asked",
			setup: func(f *useCaseFixture) {
				f.agents.On("List", mock.Anything, "p1").Return([]agent.AgentDto{{ID: "r1", Name: "R1", WorkingDirectory: "/w"}, {
					ID: "h1", Name: "H1", Role: "coder", ParentAgentID: "r1", SpawnDepth: 1, Status: agent.AgentStatusRunning, CreatedAt: now,
					Model: "big", Program: agentprogram.AgentProgramOpenCode, PermissionLevel: agentprogram.PermissionLevelApproveEdits,
				}}, nil)
				f.links.On("ListByProject", mock.Anything, "p1").Return([]AgentWorktree{{AgentID: "h1", WorktreeID: "wt-h", Branch: "cajex/h1", BaseBranch: "main"}}, nil)
				f.worktrees.On("ListByProject", mock.Anything, "p1").Return([]worktree.WorktreeDto{{WorktreeID: "wt-h", RepositoryPlace: "backend"}}, nil)
				f.projects.On("RepositoryPlaces", mock.Anything, "p1", []string{"/w"}).Return(map[string]string{}, nil)
			},
			expectedIDs: []string{"r1", "h1"}, expectedRepositories: []string{"", "backend"},
		},
		{
			name: "Success: each agent shows its repository: worktree, folder inside a repository, worktree found by folder",
			setup: func(f *useCaseFixture) {
				f.agents.On("List", mock.Anything, "p1").Return([]agent.AgentDto{
					{ID: "api", WorkingDirectory: "/trees/workspace/backend/x"}, {ID: "ui", WorkingDirectory: "/w/frontend/src"},
				}, nil)
				f.links.On("ListByProject", mock.Anything, "p1").Return([]AgentWorktree{}, nil)
				f.worktrees.On("ListByProject", mock.Anything, "p1").Return([]worktree.WorktreeDto{{WorktreeID: "wt-b", RepositoryPlace: "backend", CheckoutPath: "/trees/workspace/backend/x"}}, nil)
				f.projects.On("RepositoryPlaces", mock.Anything, "p1", []string{"/w/frontend/src"}).Return(map[string]string{"/w/frontend/src": "frontend"}, nil).Once()
			},
			expectedIDs: []string{"api", "ui"}, expectedRepositories: []string{"backend", "frontend"},
		},
		{
			name: "Success: when the repositories cannot be searched, agents outside a worktree show none",
			setup: func(f *useCaseFixture) {
				f.agents.On("List", mock.Anything, "p1").Return([]agent.AgentDto{{ID: "ui", WorkingDirectory: "/w/frontend"}}, nil)
				f.links.On("ListByProject", mock.Anything, "p1").Return([]AgentWorktree{}, nil)
				f.worktrees.On("ListByProject", mock.Anything, "p1").Return([]worktree.WorktreeDto{}, nil)
				f.projects.On("RepositoryPlaces", mock.Anything, "p1", []string{"/w/frontend"}).Return(nil, errBoom)
			},
			expectedIDs: []string{"ui"}, expectedRepositories: []string{""},
		},
		{name: "Success: an empty project lists nobody", setup: func(f *useCaseFixture) {
			f.agents.On("List", mock.Anything, "p1").Return(nil, nil)
			f.links.On("ListByProject", mock.Anything, "p1").Return(nil, nil)
			f.worktrees.On("ListByProject", mock.Anything, "p1").Return(nil, nil)
		}, expectedIDs: []string{}, expectedRepositories: []string{}},
		{
			name: "Fail: worktrees cannot be listed",
			setup: func(f *useCaseFixture) {
				f.agents.On("List", mock.Anything, "p1").Return([]agent.AgentDto{{ID: "r1"}}, nil)
				f.links.On("ListByProject", mock.Anything, "p1").Return(nil, nil)
				f.worktrees.On("ListByProject", mock.Anything, "p1").Return(nil, errBoom)
			},
			expectedError: errBoom,
		},
		{name: "Fail: agents cannot be listed", setup: func(f *useCaseFixture) { f.agents.On("List", mock.Anything, "p1").Return(nil, errBoom) }, expectedError: errBoom},
		{
			name: "Fail: links cannot be listed",
			setup: func(f *useCaseFixture) {
				f.agents.On("List", mock.Anything, "p1").Return([]agent.AgentDto{{ID: "r1"}}, nil)
				f.links.On("ListByProject", mock.Anything, "p1").Return(nil, errBoom)
			},
			expectedError: errBoom,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fixture := newUseCaseFixture(t)
			tt.setup(fixture)

			team, err := fixture.useCase.ListAgents(context.Background(), caller)

			if tt.expectedError != nil {
				assert.ErrorIs(t, err, tt.expectedError)
				return
			}
			require.NoError(t, err)
			ids, repositories := []string{}, []string{}
			for _, member := range team {
				ids = append(ids, member.AgentID)
				repositories = append(repositories, member.Repository)
			}
			assert.Equal(t, tt.expectedIDs, ids)
			assert.Equal(t, tt.expectedRepositories, repositories)
			if len(team) == 2 && team[1].AgentID == "h1" {
				assert.Equal(t, TeamAgentDto{
					AgentID: "h1", Name: "H1", Role: "coder", Status: "running", ParentAgentID: "r1", SpawnDepth: 1, Branch: "cajex/h1",
					BaseBranch: "main", WorktreeID: "wt-h", CreatedAt: now, Model: "big", Repository: "backend", Program: "opencode",
					PermissionLevel: "approve_edits", ReceivesTurnReminders: false, Wake: agentprogram.WakeOutlookNotWoken,
				}, team[1])
				assert.Empty(t, team[0].Branch)
			}
			fixture.assertExpectations(t)
		})
	}
}

func TestOrchestratorUseCase_SendMessage(t *testing.T) {
	caller := AgentTokenClaimsVo{ProjectID: "p1", AgentID: "r1"}
	sender := agent.AgentDto{ID: "r1", ProjectID: "p1", Name: "R1"}
	tests := []struct {
		name          string
		target, body  string
		setup         func(f *useCaseFixture)
		expectedError error
	}{
		{
			name: "Success: the message is stored for the target", target: "h1", body: "use JWT",
			setup: func(f *useCaseFixture) {
				f.agents.On("Get", mock.Anything, "r1").Return(sender, nil)
				f.agents.On("Get", mock.Anything, "h1").Return(agent.AgentDto{ID: "h1", ProjectID: "p1"}, nil)
				f.messages.On("Create", mock.Anything, mock.MatchedBy(func(record *Message) bool {
					return record.ProjectID == "p1" && record.SenderAgentID == "r1" && record.SenderName == "R1" &&
						record.RecipientAgentID == "h1" && record.Kind == "request" && record.Body == "use JWT" && record.CreatedAt.Equal(now)
				})).Return(nil)
			},
		},
		{
			name: "Success: a message from the Parent Agent is work given", target: "h1", body: "one more thing",
			setup: func(f *useCaseFixture) {
				f.agents.On("Get", mock.Anything, "r1").Return(sender, nil)
				f.agents.On("Get", mock.Anything, "h1").Return(agent.AgentDto{ID: "h1", ProjectID: "p1", ParentAgentID: "r1"}, nil)
				f.messages.On("Create", mock.Anything, mock.Anything).Return(nil)
				f.agents.On("RememberWorkGiven", "h1").Return()
			},
		},
		{
			name: "Fail: an agent of another project reads as unknown", target: "b1", body: "hello",
			setup: func(f *useCaseFixture) {
				f.agents.On("Get", mock.Anything, "r1").Return(sender, nil)
				f.agents.On("Get", mock.Anything, "b1").Return(agent.AgentDto{ID: "b1", ProjectID: "p2"}, nil)
			},
			expectedError: ErrAgentNotFound,
		},
		{
			name: "Fail: an unknown agent", target: "ghost", body: "hello",
			setup: func(f *useCaseFixture) {
				f.agents.On("Get", mock.Anything, "r1").Return(sender, nil)
				f.agents.On("Get", mock.Anything, "ghost").Return(nil, agent.ErrAgentNotFound)
			},
			expectedError: agent.ErrAgentNotFound,
		},
		{
			name: "Fail: an empty message is refused before the target is looked up", target: "h1", body: "",
			setup:         func(f *useCaseFixture) { f.agents.On("Get", mock.Anything, "r1").Return(sender, nil) },
			expectedError: ErrMessageBodyRequired,
		},
		{
			name: "Fail: the sender is not known", target: "h1", body: "hi",
			setup:         func(f *useCaseFixture) { f.agents.On("Get", mock.Anything, "r1").Return(nil, agent.ErrAgentNotFound) },
			expectedError: agent.ErrAgentNotFound,
		},
		{
			name: "Fail: the message cannot be stored", target: "h1", body: "hi",
			setup: func(f *useCaseFixture) {
				f.agents.On("Get", mock.Anything, "r1").Return(sender, nil)
				f.agents.On("Get", mock.Anything, "h1").Return(agent.AgentDto{ID: "h1", ProjectID: "p1"}, nil)
				f.messages.On("Create", mock.Anything, mock.Anything).Return(errBoom)
			},
			expectedError: errBoom,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fixture := newUseCaseFixture(t)
			tt.setup(fixture)
			fixture.programsRun()

			sent, err := fixture.useCase.SendMessage(context.Background(), caller, SendMessageDto{TargetAgentID: tt.target, Body: tt.body})

			if tt.expectedError != nil {
				assert.ErrorIs(t, err, tt.expectedError)
				assert.Empty(t, sent)
			} else {
				require.NoError(t, err)
				assert.Regexp(t, `^msg-[0-9a-f]{12}$`, sent.MessageID)
			}
			fixture.assertExpectations(t)
		})
	}
}

func TestOrchestratorUseCase_ReportResult(t *testing.T) {
	caller := AgentTokenClaimsVo{ProjectID: "p1", AgentID: "h1", SpawnDepth: 1}
	subAgent := agent.AgentDto{ID: "h1", ProjectID: "p1", Name: "H1", ParentAgentID: "r1", SpawnDepth: 1}
	link := &AgentWorktree{AgentID: "h1", WorktreeID: "wt-1", Branch: "cajex/h1", BaseBranch: "main"}
	tests := []struct {
		name            string
		summary         string
		setup           func(f *useCaseFixture)
		expected        ReportResultDto
		expectedBody    string
		expectedError   error
		expectNoMessage bool
	}{
		{
			name: "Success: the parent receives the summary with the change counts", summary: "login done",
			setup: func(f *useCaseFixture) {
				f.agents.On("Get", mock.Anything, "h1").Return(subAgent, nil)
				f.links.On("FindByAgentID", mock.Anything, "h1").Return(link, nil)
				f.counter.On("DiffStats", mock.Anything, "wt-1").Return(worktree.DiffStatsDto{FilesChanged: 1, Insertions: 3}, nil)
			},
			expected:     ReportResultDto{ParentAgentID: "r1", Stats: worktree.DiffStatsDto{FilesChanged: 1, Insertions: 3}},
			expectedBody: "Result report from H1 (h1) on branch cajex/h1 (base main)\n1 file changed, 3 insertions(+), 0 deletions(-)\n\nlogin done",
		},
		{
			name: "Success: nothing changed reports zero", summary: "nothing to do",
			setup: func(f *useCaseFixture) {
				f.agents.On("Get", mock.Anything, "h1").Return(subAgent, nil)
				f.links.On("FindByAgentID", mock.Anything, "h1").Return(link, nil)
				f.counter.On("DiffStats", mock.Anything, "wt-1").Return(worktree.DiffStatsDto{}, nil)
			},
			expected:     ReportResultDto{ParentAgentID: "r1"},
			expectedBody: "Result report from H1 (h1) on branch cajex/h1 (base main)\n0 files changed, 0 insertions(+), 0 deletions(-)\n\nnothing to do",
		},
		{
			name: "Success: an agent with no worktree link reports without counts", summary: "done",
			setup: func(f *useCaseFixture) {
				f.agents.On("Get", mock.Anything, "h1").Return(subAgent, nil)
				f.links.On("FindByAgentID", mock.Anything, "h1").Return(nil, ErrAgentWorktreeNotFound)
			},
			expected:     ReportResultDto{ParentAgentID: "r1"},
			expectedBody: "Result report from H1 (h1)\n0 files changed, 0 insertions(+), 0 deletions(-)\n\ndone",
		},
		{
			name: "Fail: a root agent has no parent to report to", summary: "done",
			setup: func(f *useCaseFixture) {
				f.agents.On("Get", mock.Anything, "h1").Return(agent.AgentDto{ID: "h1", Name: "R1"}, nil)
			},
			expectedError: ErrNoParent, expectNoMessage: true,
		},
		{
			name: "Fail: the caller is not known", summary: "done",
			setup:         func(f *useCaseFixture) { f.agents.On("Get", mock.Anything, "h1").Return(nil, agent.ErrAgentNotFound) },
			expectedError: agent.ErrAgentNotFound, expectNoMessage: true,
		},
		{
			name: "Fail: the link cannot be read", summary: "done",
			setup: func(f *useCaseFixture) {
				f.agents.On("Get", mock.Anything, "h1").Return(subAgent, nil)
				f.links.On("FindByAgentID", mock.Anything, "h1").Return(nil, errBoom)
			},
			expectedError: errBoom, expectNoMessage: true,
		},
		{
			name: "Success: a worktree removed meanwhile reports zero on its branch", summary: "done",
			setup: func(f *useCaseFixture) {
				f.agents.On("Get", mock.Anything, "h1").Return(subAgent, nil)
				f.links.On("FindByAgentID", mock.Anything, "h1").Return(link, nil)
				f.counter.On("DiffStats", mock.Anything, "wt-1").Return(nil, worktree.ErrWorktreeNotFound)
			},
			expected:     ReportResultDto{ParentAgentID: "r1"},
			expectedBody: "Result report from H1 (h1) on branch cajex/h1 (base main)\n0 files changed, 0 insertions(+), 0 deletions(-)\n\ndone",
		},
		{
			name: "Success: changes that cannot be counted still reach the parent, marked unavailable", summary: "done",
			setup: func(f *useCaseFixture) {
				f.agents.On("Get", mock.Anything, "h1").Return(subAgent, nil)
				f.links.On("FindByAgentID", mock.Anything, "h1").Return(link, nil)
				f.counter.On("DiffStats", mock.Anything, "wt-1").Return(nil, worktree.ErrBaseBranchNotFound)
			},
			expected:     ReportResultDto{ParentAgentID: "r1"},
			expectedBody: "Result report from H1 (h1) on branch cajex/h1 (base main)\nchange counts unavailable: base branch not found\n\ndone",
		},
		{
			name: "Success: the base the changes were counted against is named", summary: "done",
			setup: func(f *useCaseFixture) {
				f.agents.On("Get", mock.Anything, "h1").Return(subAgent, nil)
				f.links.On("FindByAgentID", mock.Anything, "h1").Return(&AgentWorktree{AgentID: "h1", WorktreeID: "wt-1", Branch: "cajex/h1", BaseBranch: "cajex/gone"}, nil)
				f.counter.On("DiffStats", mock.Anything, "wt-1").Return(worktree.DiffStatsDto{BaseBranch: "main", FilesChanged: 1}, nil)
			},
			expected:     ReportResultDto{ParentAgentID: "r1", Stats: worktree.DiffStatsDto{BaseBranch: "main", FilesChanged: 1}},
			expectedBody: "Result report from H1 (h1) on branch cajex/h1 (base main)\n1 file changed, 0 insertions(+), 0 deletions(-)\n\ndone",
		},
		{
			name: "Fail: a summary over 48 KiB is refused before anything is looked at", summary: strings.Repeat("x", 48<<10+1),
			setup:         func(*useCaseFixture) {},
			expectedError: ErrResultSummaryTooLong, expectNoMessage: true,
		},
		{
			name: "Fail: the report cannot be stored", summary: "done",
			setup: func(f *useCaseFixture) {
				f.agents.On("Get", mock.Anything, "h1").Return(subAgent, nil)
				f.links.On("FindByAgentID", mock.Anything, "h1").Return(nil, ErrAgentWorktreeNotFound)
				f.messages.On("Create", mock.Anything, mock.Anything).Return(errBoom)
			},
			expectedError: errBoom,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fixture := newUseCaseFixture(t)
			tt.setup(fixture)
			fixture.agents.On("Get", mock.Anything, "r1").Return(agent.AgentDto{ID: "r1"}, nil).Maybe()
			var stored *Message
			if tt.expectedError == nil {
				fixture.messages.On("Create", mock.Anything, mock.Anything).Run(func(args mock.Arguments) { stored = args.Get(1).(*Message) }).Return(nil)
			}

			reported, err := fixture.useCase.ReportResult(context.Background(), caller, tt.summary)

			if tt.expectedError != nil {
				assert.ErrorIs(t, err, tt.expectedError)
				if tt.expectNoMessage {
					fixture.messages.AssertNotCalled(t, "Create", mock.Anything, mock.Anything)
				}
				return
			}
			require.NoError(t, err)
			assert.Regexp(t, `^msg-[0-9a-f]{12}$`, reported.MessageID)
			assert.Equal(t, tt.expected.ParentAgentID, reported.ParentAgentID)
			assert.Equal(t, tt.expected.Stats, reported.Stats)
			require.NotNil(t, stored)
			assert.Equal(t, reported.MessageID, stored.ID)
			assert.Equal(t, "r1", stored.RecipientAgentID)
			assert.Equal(t, "h1", stored.SenderAgentID)
			assert.Equal(t, "result_report", stored.Kind)
			assert.Equal(t, tt.expectedBody, stored.Body)
			fixture.assertExpectations(t)
		})
	}
}

func TestOrchestratorUseCase_SpawnAgent_DepthLimit(t *testing.T) {
	input := SpawnAgentDto{Name: "Worker Auth", Role: "coder", TaskPrompt: "add login"}
	tests := []struct {
		name          string
		limits        GuardrailLimitsVo
		caller        AgentTokenClaimsVo
		input         SpawnAgentDto
		expectedError string
	}{
		{
			name: "A depth-2 agent is refused before anything is created", limits: GuardrailLimitsVo{MaxSpawnDepth: 2},
			caller: AgentTokenClaimsVo{ProjectID: "p1", AgentID: "h2", SpawnDepth: 2}, input: input,
			expectedError: "spawn depth limit reached: max 2, finish the task yourself instead of spawning another agent",
		},
		{
			name: "The depth check comes before the spawn details and the program choice are checked", limits: GuardrailLimitsVo{MaxSpawnDepth: 2},
			caller: AgentTokenClaimsVo{ProjectID: "p1", AgentID: "h2", SpawnDepth: 2}, input: SpawnAgentDto{Name: "x", Role: "wizard", TaskPrompt: "t", Program: "aider"},
			expectedError: "spawn depth limit reached: max 2, finish the task yourself instead of spawning another agent",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fixture := newUseCaseFixtureWithLimits(t, tt.limits)

			_, err := fixture.useCase.SpawnAgent(context.Background(), tt.caller, tt.input)

			assert.ErrorIs(t, err, ErrSpawnDepthLimit)
			assert.EqualError(t, err, tt.expectedError)
			fixture.assertExpectations(t) // no mock was told to expect a call: no project, worktree or agent was touched
			fixture.chooser.AssertNotCalled(t, "Choose", mock.Anything)
			fixture.assertExpectations(t) // no mock was told to expect a call: no project, worktree or agent was touched
		})
	}
}

func TestOrchestratorUseCase_SpawnAgent_QueuedSubAgentKeepsItsWorktree(t *testing.T) {
	fixture := newUseCaseFixtureWithLimits(t, GuardrailLimitsVo{MaxSpawnDepth: 2})
	caller := AgentTokenClaimsVo{ProjectID: "p1", AgentID: "r1"}
	fixture.projects.On("Get", mock.Anything, "p1").Return(project.ProjectDto{ProjectID: "p1", RootPath: "/repo", IsOpen: true}, nil)
	armCallerInFolder(fixture, "r1", "/repo")
	fixture.worktrees.On("Create", mock.Anything, mock.Anything).Return(worktree.WorktreeDto{WorktreeID: "wt-1", Branch: "cajex/h2", BaseBranch: "main", CheckoutPath: "/repo/.worktrees/wt-1"}, nil)
	fixture.agents.On("Start", mock.Anything, mock.MatchedBy(func(dto agent.StartAgentDto) bool { return dto.QueueWhenFull })).
		Return(agent.AgentDto{ID: "a-h2", Name: "H2", Role: "coder", Status: agent.AgentStatusQueued, QueuePosition: 1, ParentAgentID: "r1", SpawnDepth: 1}, nil)
	fixture.links.On("Create", mock.Anything, mock.Anything).Return(nil)

	spawned, err := fixture.useCase.SpawnAgent(context.Background(), caller, SpawnAgentDto{Name: "H2", Role: "coder", TaskPrompt: "t"})

	require.NoError(t, err)
	assert.Equal(t, "queued", spawned.Status)
	assert.Equal(t, 1, spawned.QueuePosition)
	fixture.assertExpectations(t)
}

func TestOrchestratorUseCase_SpawnAgent_FrozenProject(t *testing.T) {
	caller := AgentTokenClaimsVo{ProjectID: "p1", AgentID: "r1"}
	input := SpawnAgentDto{Name: "H2", Role: "coder", TaskPrompt: "t"}
	t.Run("A frozen project is refused before any worktree is made", func(t *testing.T) {
		fixture := newUseCaseFixture(t)
		fixture.agents.ExpectedCalls = nil
		fixture.agents.On("IsProjectFrozen", "p1").Return(true)
		fixture.callerIsAnAgent()
		fixture.projects.On("Get", mock.Anything, "p1").Return(project.ProjectDto{ProjectID: "p1", RootPath: "/repo", IsOpen: true}, nil)

		_, err := fixture.useCase.SpawnAgent(context.Background(), caller, input)

		assert.ErrorIs(t, err, agent.ErrProjectFrozen)
		fixture.worktrees.AssertNotCalled(t, "Create", mock.Anything, mock.Anything)
		fixture.assertExpectations(t)
	})
	t.Run("A project frozen after the check still leaves nothing behind", func(t *testing.T) {
		fixture := newUseCaseFixture(t)
		fixture.projects.On("Get", mock.Anything, "p1").Return(project.ProjectDto{ProjectID: "p1", RootPath: "/repo", IsOpen: true}, nil)
		armCallerInFolder(fixture, "r1", "/repo")
		fixture.worktrees.On("Create", mock.Anything, mock.Anything).Return(worktree.WorktreeDto{WorktreeID: "wt-1", CheckoutPath: "/repo/.worktrees/wt-1"}, nil)
		fixture.agents.On("Start", mock.Anything, mock.Anything).Return(agent.AgentDto{}, agent.ErrProjectFrozen)
		fixture.worktrees.On("Remove", mock.Anything, worktree.RemoveWorktreeDto{WorktreeID: "wt-1", Force: true}).Return(nil)

		_, err := fixture.useCase.SpawnAgent(context.Background(), caller, input)

		assert.ErrorIs(t, err, agent.ErrProjectFrozen)
		fixture.assertExpectations(t)
	})
}

func TestOrchestratorUseCase_SendMessage_KindsAndReplies(t *testing.T) {
	caller := AgentTokenClaimsVo{ProjectID: "p1", AgentID: "h1"}
	coder := agent.AgentDto{ID: "h1", ProjectID: "p1", Name: "coder", Status: agent.AgentStatusRunning}
	lead := agent.AgentDto{ID: "r1", ProjectID: "p1", Name: "lead", Status: agent.AgentStatusRunning, ParentAgentID: "h1"}
	fromLead := func(kind string) *Message {
		return &Message{ID: "m1", ProjectID: "p1", SenderAgentID: "r1", RecipientAgentID: "h1", Kind: kind}
	}
	notWoken := "lead is not woken by itself; it sees the message when it reads its inbox"
	tests := []struct {
		name          string
		dto           SendMessageDto
		answered      *Message
		answeredErr   error
		recipient     agent.AgentDto
		ended         bool
		expected      Message
		givesWork     bool
		expectedNote  string
		expectedError string
	}{
		{name: "a request, named", dto: SendMessageDto{Kind: "request"}, recipient: lead, expected: Message{Kind: "request", WakesRecipient: true}, givesWork: true, expectedNote: notWoken},
		{name: "a request, not named", recipient: lead, expected: Message{Kind: "request", WakesRecipient: true}, givesWork: true, expectedNote: notWoken},
		{name: "a note wakes nobody and gives no work", dto: SendMessageDto{Kind: "note"}, recipient: lead, expected: Message{Kind: "note"}, expectedNote: notWoken},
		{
			name: "a reply to a request wakes", dto: SendMessageDto{ReplyToMessageID: "m1"}, answered: fromLead("request"), recipient: lead,
			expected: Message{Kind: "reply", ReplyToMessageID: "m1", WakesRecipient: true}, expectedNote: notWoken,
		},
		{
			name: "a reply to a reply does not", dto: SendMessageDto{ReplyToMessageID: "m1"}, answered: fromLead("reply"), recipient: lead,
			expected: Message{Kind: "reply", ReplyToMessageID: "m1"}, expectedNote: notWoken,
		},
		{
			name: "nor one to a result report", dto: SendMessageDto{ReplyToMessageID: "m1"}, answered: fromLead("result_report"), recipient: lead,
			expected: Message{Kind: "reply", ReplyToMessageID: "m1"}, expectedNote: notWoken,
		},
		{
			name: "nor one to a quiet notice", dto: SendMessageDto{ReplyToMessageID: "m1"}, answered: fromLead("quiet_notice"), recipient: lead,
			expected: Message{Kind: "reply", ReplyToMessageID: "m1"}, expectedNote: notWoken,
		},
		{
			name: "a recipient that has ended is named", recipient: agent.AgentDto{ID: "r1", ProjectID: "p1", Name: "lead", Status: agent.AgentStatusExited},
			expected: Message{Kind: "request", WakesRecipient: true}, expectedNote: "lead has ended and will not answer",
		},
		{
			name: "so is one whose program just ended", recipient: agent.AgentDto{ID: "r1", ProjectID: "p1", Name: "lead", Status: agent.AgentStatusRunning}, ended: true,
			expected: Message{Kind: "request", WakesRecipient: true}, expectedNote: "lead has ended and will not answer",
		},
		{name: "an unknown kind is refused", dto: SendMessageDto{Kind: "order"}, recipient: lead, expectedError: "kind must be request or note"},
		{
			name: "a reply with a kind is refused", dto: SendMessageDto{Kind: "request", ReplyToMessageID: "m1"}, recipient: lead,
			expectedError: "a reply goes to the agent that sent the message, without a kind",
		},
		{
			name: "a reply to somebody else than the sender is refused", dto: SendMessageDto{ReplyToMessageID: "m1"},
			answered: &Message{ID: "m1", ProjectID: "p1", SenderAgentID: "x1", RecipientAgentID: "h1", Kind: "request"}, recipient: lead,
			expectedError: "a reply goes to the agent that sent the message, without a kind",
		},
		{
			name: "a reply to a message that another agent received is refused", dto: SendMessageDto{ReplyToMessageID: "m1"},
			answered: &Message{ID: "m1", ProjectID: "p1", SenderAgentID: "r1", RecipientAgentID: "x1", Kind: "request"}, recipient: lead,
			expectedError: "coder did not receive that message",
		},
		{
			name: "a reply to a message of another project is refused", dto: SendMessageDto{ReplyToMessageID: "m1"},
			answered: &Message{ID: "m1", ProjectID: "p2", SenderAgentID: "r1", RecipientAgentID: "h1", Kind: "request"}, recipient: lead,
			expectedError: "coder did not receive that message",
		},
		{
			name: "a reply to a message that does not exist is refused", dto: SendMessageDto{ReplyToMessageID: "m1"}, answeredErr: ErrMessageNotFound, recipient: lead,
			expectedError: "coder did not receive that message",
		},
		{name: "a store that fails is reported", dto: SendMessageDto{ReplyToMessageID: "m1"}, answeredErr: errBoom, recipient: lead, expectedError: "boom"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fixture := newUseCaseFixture(t)
			fixture.agents.On("Get", mock.Anything, "h1").Return(coder, nil).Maybe()
			fixture.agents.On("Get", mock.Anything, "r1").Return(tt.recipient, nil).Maybe()
			fixture.agents.On("HasProgramEnded", "r1").Return(tt.ended).Maybe()
			fixture.messages.On("FindByID", mock.Anything, "m1").Return(tt.answered, tt.answeredErr).Maybe()
			if tt.givesWork {
				fixture.agents.On("RememberWorkGiven", "r1").Return().Once()
			}
			if tt.expectedError == "" {
				fixture.messages.On("Create", mock.Anything, mock.MatchedBy(func(record *Message) bool {
					return record.Kind == tt.expected.Kind && record.ReplyToMessageID == tt.expected.ReplyToMessageID && record.WakesRecipient == tt.expected.WakesRecipient
				})).Return(nil).Once()
			}
			dto := tt.dto
			dto.TargetAgentID, dto.Body = "r1", "8080"

			sent, err := fixture.useCase.SendMessage(context.Background(), caller, dto)

			fixture.assertExpectations(t)
			if tt.expectedError != "" {
				assert.EqualError(t, err, tt.expectedError)
				fixture.messages.AssertNotCalled(t, "Create", mock.Anything, mock.Anything)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.expectedNote, sent.Notice)
		})
	}
}

func TestOrchestratorUseCase_SendMessage_RateLimit(t *testing.T) {
	caller := AgentTokenClaimsVo{ProjectID: "p1", AgentID: "r1"}
	fixture := newUseCaseFixtureWithLimits(t, GuardrailLimitsVo{MessageRatePerMinute: 2})
	fixture.programsRun()
	fixture.agents.On("Get", mock.Anything, "r1").Return(agent.AgentDto{ID: "r1", ProjectID: "p1", Name: "R1"}, nil)
	fixture.agents.On("Get", mock.Anything, "h1").Return(agent.AgentDto{ID: "h1", ProjectID: "p1", Name: "H1"}, nil)
	fixture.messages.On("Create", mock.Anything, mock.Anything).Return(nil).Twice()
	for range 2 {
		_, err := fixture.useCase.SendMessage(context.Background(), caller, SendMessageDto{TargetAgentID: "h1", Body: "hello"})
		require.NoError(t, err)
	}

	_, err := fixture.useCase.SendMessage(context.Background(), caller, SendMessageDto{TargetAgentID: "h1", Body: "hello again"})

	assert.ErrorIs(t, err, ErrMessageRateLimit)
	assert.EqualError(t, err, "message rate limit reached: 2 per minute in this project, stop sending messages and wait for the developer")
	fixture.messages.AssertNumberOfCalls(t, "Create", 2)
	warnings := fixture.useCase.RateLimitWarnings()
	assert.Equal(t, []RateLimitWarningDto{{ProjectID: "p1", RefusedCount: 1, LastRefusedAt: now, LimitPerMinute: 2}}, warnings)

	other := AgentTokenClaimsVo{ProjectID: "p2", AgentID: "b1"}
	fixture.agents.On("Get", mock.Anything, "b1").Return(agent.AgentDto{ID: "b1", ProjectID: "p2", Name: "B1"}, nil)
	fixture.agents.On("Get", mock.Anything, "b2").Return(agent.AgentDto{ID: "b2", ProjectID: "p2", Name: "B2"}, nil)
	fixture.messages.On("Create", mock.Anything, mock.Anything).Return(nil)
	_, err = fixture.useCase.SendMessage(context.Background(), other, SendMessageDto{TargetAgentID: "b2", Body: "hi"})
	assert.NoError(t, err, "the limit is per project")
}

func TestOrchestratorUseCase_ReportResult_IsNeverMetered(t *testing.T) {
	fixture := newUseCaseFixtureWithLimits(t, GuardrailLimitsVo{MessageRatePerMinute: 1})
	caller := AgentTokenClaimsVo{ProjectID: "p1", AgentID: "h1"}
	fixture.programsRun()
	fixture.agents.On("Get", mock.Anything, "h1").Return(agent.AgentDto{ID: "h1", ProjectID: "p1", Name: "H1", ParentAgentID: "r1"}, nil)
	fixture.agents.On("Get", mock.Anything, "r1").Return(agent.AgentDto{ID: "r1", ProjectID: "p1", Name: "R1"}, nil)
	fixture.links.On("FindByAgentID", mock.Anything, "h1").Return(nil, ErrAgentWorktreeNotFound)
	fixture.messages.On("Create", mock.Anything, mock.Anything).Return(nil)
	_, err := fixture.useCase.SendMessage(context.Background(), caller, SendMessageDto{TargetAgentID: "r1", Body: "one"})
	require.NoError(t, err)
	_, err = fixture.useCase.SendMessage(context.Background(), caller, SendMessageDto{TargetAgentID: "r1", Body: "two"})
	require.ErrorIs(t, err, ErrMessageRateLimit)

	_, err = fixture.useCase.ReportResult(context.Background(), caller, "login done")

	assert.NoError(t, err)
}

func TestOrchestratorUseCase_ListProjectMessages(t *testing.T) {
	read := now.Add(time.Minute)
	records := []Message{
		{ID: "m1", ProjectID: "p1", SenderAgentID: "r1", SenderName: "R1", RecipientAgentID: "h1", Kind: "request", Body: "use JWT", CreatedAt: now},
		{ID: "m2", ProjectID: "p1", SenderAgentID: "h1", SenderName: "H1", RecipientAgentID: "r1", Kind: "result_report", Body: "login done", CreatedAt: now.Add(time.Second), ReadAt: &read},
	}
	tests := []struct {
		name          string
		setup         func(f *useCaseFixture)
		expectedError error
		expectedNames []string
		expectedWarn  bool
	}{
		{
			name: "Success: oldest first with recipient names, nothing marked read",
			setup: func(f *useCaseFixture) {
				f.projects.On("Get", mock.Anything, "shop").Return(project.ProjectDto{ProjectID: "p1"}, nil)
				f.messages.On("ListByProject", mock.Anything, "p1", 50).Return(records, nil)
				f.agents.On("List", mock.Anything, "p1").Return([]agent.AgentDto{{ID: "r1", Name: "R1"}, {ID: "h1", Name: "H1"}}, nil)
			},
			expectedNames: []string{"H1", "R1"},
		},
		{
			name: "Success: a recipient that is gone has an empty name and a flagged project shows its warning",
			setup: func(f *useCaseFixture) {
				f.projects.On("Get", mock.Anything, "shop").Return(project.ProjectDto{ProjectID: "p1"}, nil)
				f.messages.On("ListByProject", mock.Anything, "p1", 50).Return(records[:1], nil)
				f.agents.On("List", mock.Anything, "p1").Return(nil, nil)
				f.useCase.rate = NewMessageRateDomain(1)
				f.useCase.rate.Allow("p1", now)
				f.useCase.rate.Allow("p1", now)
			},
			expectedNames: []string{""},
			expectedWarn:  true,
		},
		{name: "Fail: unknown project", setup: func(f *useCaseFixture) {
			f.projects.On("Get", mock.Anything, "shop").Return(nil, project.ErrProjectNotFound)
		}, expectedError: project.ErrProjectNotFound},
		{name: "Fail: messages cannot be read", setup: func(f *useCaseFixture) {
			f.projects.On("Get", mock.Anything, "shop").Return(project.ProjectDto{ProjectID: "p1"}, nil)
			f.messages.On("ListByProject", mock.Anything, "p1", 50).Return(nil, errBoom)
		}, expectedError: errBoom},
		{name: "Fail: agents cannot be listed", setup: func(f *useCaseFixture) {
			f.projects.On("Get", mock.Anything, "shop").Return(project.ProjectDto{ProjectID: "p1"}, nil)
			f.messages.On("ListByProject", mock.Anything, "p1", 50).Return(records, nil)
			f.agents.On("List", mock.Anything, "p1").Return(nil, errBoom)
		}, expectedError: errBoom},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fixture := newUseCaseFixture(t)
			tt.setup(fixture)

			listed, err := fixture.useCase.ListProjectMessages(context.Background(), "shop", 50)

			if tt.expectedError != nil {
				assert.ErrorIs(t, err, tt.expectedError)
				return
			}
			require.NoError(t, err)
			names := []string{}
			for _, message := range listed.Messages {
				names = append(names, message.RecipientName)
			}
			assert.Equal(t, tt.expectedNames, names)
			assert.Equal(t, "p1", listed.ProjectID)
			assert.Equal(t, tt.expectedWarn, listed.Warning != nil)
			if len(listed.Messages) == 2 {
				assert.False(t, listed.Messages[0].Read)
				assert.True(t, listed.Messages[1].Read)
				assert.Equal(t, MessageKindResultReport, listed.Messages[1].Kind)
			}
		})
	}
}

func TestOrchestratorUseCase_ClearRateLimitWarning(t *testing.T) {
	fixture := newUseCaseFixtureWithLimits(t, GuardrailLimitsVo{MessageRatePerMinute: 1})
	fixture.useCase.rate.Allow("p1", now)
	fixture.useCase.rate.Allow("p1", now)
	fixture.projects.On("Get", mock.Anything, "shop").Return(project.ProjectDto{ProjectID: "p1"}, nil)
	fixture.projects.On("Get", mock.Anything, "ghost").Return(nil, project.ErrProjectNotFound)

	require.NoError(t, fixture.useCase.ClearRateLimitWarning(context.Background(), "shop"))
	assert.Empty(t, fixture.useCase.RateLimitWarnings())
	assert.NoError(t, fixture.useCase.ClearRateLimitWarning(context.Background(), "shop"), "clearing nothing is fine")
	assert.ErrorIs(t, fixture.useCase.ClearRateLimitWarning(context.Background(), "ghost"), project.ErrProjectNotFound)
}

func TestOrchestratorUseCase_SendMessage_AMessageThatIsNotStoredDoesNotCount(t *testing.T) {
	caller := AgentTokenClaimsVo{ProjectID: "p1", AgentID: "r1"}
	fixture := newUseCaseFixtureWithLimits(t, GuardrailLimitsVo{MessageRatePerMinute: 1})
	fixture.programsRun()
	fixture.agents.On("Get", mock.Anything, "r1").Return(agent.AgentDto{ID: "r1", ProjectID: "p1", Name: "R1"}, nil)
	fixture.agents.On("Get", mock.Anything, "h1").Return(agent.AgentDto{ID: "h1", ProjectID: "p1", Name: "H1"}, nil)
	fixture.messages.On("Create", mock.Anything, mock.Anything).Return(errBoom).Once()
	fixture.messages.On("Create", mock.Anything, mock.Anything).Return(nil).Once()

	_, err := fixture.useCase.SendMessage(context.Background(), caller, SendMessageDto{TargetAgentID: "h1", Body: "first try"})
	require.ErrorIs(t, err, errBoom)
	_, err = fixture.useCase.SendMessage(context.Background(), caller, SendMessageDto{TargetAgentID: "h1", Body: "second try"})

	assert.NoError(t, err, "the failed store did not use up the allowance of 1 per minute")
	assert.Empty(t, fixture.useCase.RateLimitWarnings())
}

func TestOrchestratorUseCase_WorktreeRemoved(t *testing.T) {
	tests := []struct {
		name      string
		deleteErr error
	}{
		{name: "Success: the links of the removed worktree are deleted"},
		{name: "Success: a link that cannot be deleted does not fail the removal", deleteErr: errBoom},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newUseCaseFixture(t)
			f.links.On("DeleteByWorktreeID", mock.Anything, "wt-1").Return(tt.deleteErr).Once()

			f.useCase.WorktreeRemoved(context.Background(), "wt-1")

			f.assertExpectations(t)
		})
	}
}

func TestOrchestratorUseCase_WorktreeCutFor_EmptyIdentifier(t *testing.T) {
	fixture := newUseCaseFixture(t)

	_, found, err := fixture.useCase.WorktreeCutFor(context.Background(), "")

	require.NoError(t, err)
	assert.False(t, found, "no worktree has an empty identifier")
	fixture.links.AssertNotCalled(t, "FindCutByWorktreeID", mock.Anything, mock.Anything)
}

func TestOrchestratorUseCase_SpawnAgent_ProgramChoice(t *testing.T) {
	caller := AgentTokenClaimsVo{ProjectID: "p1", AgentID: "r1"}
	input := SpawnAgentDto{Name: "Reviewer", Role: "reviewer", TaskPrompt: "review", Workspace: "project_folder", Program: " codex ", Model: " gpt-5.5 ", PermissionLevel: " approve_edits "}
	codexLaunch := agentprogram.ProgramLaunchVo{
		Kind: agentprogram.AgentProgramCodex, Executable: "/opt/codex", Model: "gpt-5.5", PermissionLevel: agentprogram.PermissionLevelApproveEdits, ReceivesTurnReminders: true,
	}
	tooHigh := agentprogram.ErrPermissionLevelTooHigh.Reworded("permission level approve edits is above your own: ask every time")
	tests := []struct {
		name          string
		chooseError   error
		expectedError string
	}{
		{name: "Success: the choice, capped by the caller's own level, starts the Sub-agent"},
		{name: "Fail: a refused choice creates nothing", chooseError: tooHigh, expectedError: "permission level approve edits is above your own: ask every time"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fixture := newUseCaseFixture(t)
			fixture.agents.On("Get", mock.Anything, "r1").Return(agent.AgentDto{ID: "r1", ProjectID: "p1", PermissionLevel: agentprogram.PermissionLevelAskEveryTime}, nil)
			fixture.chooser.ExpectedCalls = nil
			fixture.chooser.On("Choose", agentprogram.ProgramChoiceDto{
				Program: "codex", Model: "gpt-5.5", PermissionLevel: "approve_edits", SpawnerLevel: agentprogram.PermissionLevelAskEveryTime,
			}).Return(codexLaunch, tt.chooseError)
			fixture.projects.On("Get", mock.Anything, "p1").Return(project.ProjectDto{ProjectID: "p1", RootPath: "/repo", IsOpen: true}, nil).Maybe()
			fixture.agents.On("Start", mock.Anything, mock.MatchedBy(func(dto agent.StartAgentDto) bool {
				return dto.Launch != nil && assert.ObjectsAreEqual(codexLaunch, *dto.Launch) && dto.Task == "review" && dto.WorkingDirectory == "/repo"
			})).Return(agent.AgentDto{ID: "a2", Program: agentprogram.AgentProgramCodex, PermissionLevel: agentprogram.PermissionLevelApproveEdits, ReceivesTurnReminders: true}, nil).Maybe()

			spawned, err := fixture.useCase.SpawnAgent(context.Background(), caller, input)

			if tt.expectedError != "" {
				assert.EqualError(t, err, tt.expectedError)
				assert.ErrorIs(t, err, agentprogram.ErrPermissionLevelTooHigh)
				fixture.projects.AssertNotCalled(t, "Get", mock.Anything, mock.Anything)
				fixture.agents.AssertNotCalled(t, "Start", mock.Anything, mock.Anything)
				fixture.worktrees.AssertNotCalled(t, "Create", mock.Anything, mock.Anything)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, "codex", spawned.Program)
			assert.Equal(t, "approve_edits", spawned.PermissionLevel)
			assert.True(t, spawned.ReceivesTurnReminders)
		})
	}
}

func TestOrchestratorUseCase_ProjectUnregistered(t *testing.T) {
	t.Run("deletes messages and agent worktree links of the forgotten project", func(t *testing.T) {
		fixture := newUseCaseFixture(t)
		fixture.messages.On("DeleteByProject", mock.Anything, "p1").Return(nil).Once()
		fixture.links.On("DeleteByProject", mock.Anything, "p1").Return(nil).Once()

		fixture.useCase.ProjectUnregistered(context.Background(), "p1")

		fixture.messages.AssertExpectations(t)
		fixture.links.AssertExpectations(t)
	})
	t.Run("storage errors are logged and do not abort cleanup", func(t *testing.T) {
		fixture := newUseCaseFixture(t)
		fixture.messages.On("DeleteByProject", mock.Anything, "p1").Return(errBoom).Once()
		fixture.links.On("DeleteByProject", mock.Anything, "p1").Return(errBoom).Once()

		assert.NotPanics(t, func() {
			fixture.useCase.ProjectUnregistered(context.Background(), "p1")
		})
		fixture.messages.AssertExpectations(t)
		fixture.links.AssertExpectations(t)
	})
}

func TestOrchestratorUseCase_ReportProgramSession(t *testing.T) {
	claims := AgentTokenClaimsVo{ProjectID: "p1", AgentID: "h1", SpawnDepth: 1}
	tests := []struct {
		name             string
		dto              ProgramSessionReportDto
		recorderRecorded bool
		recorderErr      error
		expectedRecorded bool
		expectedErr      error
	}{
		{
			name:             "Success: records session for the token's own agent",
			dto:              ProgramSessionReportDto{ProgramSessionID: "sess-B", Sequence: 7, Origin: agent.HookOriginVo{Protocol: "claude-code"}},
			recorderRecorded: true,
			expectedRecorded: true,
		},
		{
			name:             "Success: stale report returns recorded false",
			dto:              ProgramSessionReportDto{ProgramSessionID: "sess-A", Sequence: 5, Origin: agent.HookOriginVo{Protocol: "claude-code"}},
			recorderRecorded: false,
			expectedRecorded: false,
		},
		{
			name:        "Fail: invalid session error propagates",
			dto:         ProgramSessionReportDto{ProgramSessionID: "--bad", Sequence: 7},
			recorderErr: agent.ErrProgramSessionInvalid,
			expectedErr: agent.ErrProgramSessionInvalid,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fixture := newUseCaseFixture(t)
			fixture.sessions.On("RecordProgramSession", mock.Anything, agent.ProgramSessionReportDto{
				AgentID:          "h1",
				ProgramSessionID: tt.dto.ProgramSessionID,
				Sequence:         tt.dto.Sequence,
				Origin:           tt.dto.Origin,
			}).Return(tt.recorderRecorded, tt.recorderErr).Once()

			recorded, err := fixture.useCase.ReportProgramSession(context.Background(), claims, tt.dto)

			if tt.expectedErr != nil {
				assert.ErrorIs(t, err, tt.expectedErr)
			} else {
				require.NoError(t, err)
			}
			assert.Equal(t, tt.expectedRecorded, recorded)
			fixture.assertExpectations(t)
		})
	}
}

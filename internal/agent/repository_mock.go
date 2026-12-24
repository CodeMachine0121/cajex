package agent

import (
	"context"
	"time"

	"github.com/CodeMachine0121/cajex/internal/agentprogram"
	"github.com/CodeMachine0121/cajex/internal/project"

	"github.com/stretchr/testify/mock"
)

// MockAgentRepository is a testify mock of IAgentRepository.
type MockAgentRepository struct {
	mock.Mock
}

func (m *MockAgentRepository) Create(ctx context.Context, record *Agent) error {
	return m.Called(ctx, record).Error(0)
}

func (m *MockAgentRepository) Update(ctx context.Context, record *Agent) error {
	return m.Called(ctx, record).Error(0)
}

func (m *MockAgentRepository) FindByID(ctx context.Context, id string) (*Agent, error) {
	args := m.Called(ctx, id)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*Agent), args.Error(1)
}

func (m *MockAgentRepository) FindAll(ctx context.Context, projectID string) ([]Agent, error) {
	args := m.Called(ctx, projectID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]Agent), args.Error(1)
}

func (m *MockAgentRepository) FindActive(ctx context.Context) ([]Agent, error) {
	args := m.Called(ctx)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]Agent), args.Error(1)
}

func (m *MockAgentRepository) DeleteByProject(ctx context.Context, projectID string) error {
	return m.Called(ctx, projectID).Error(0)
}

// MockFolderProxy is a testify mock of IFolderProxy.
type MockFolderProxy struct {
	mock.Mock
}

func (m *MockFolderProxy) Exists(folder string) bool {
	return m.Called(folder).Bool(0)
}

// MockBoardRepository is a testify mock of IBoardRepository.
type MockBoardRepository struct {
	mock.Mock
}

func (m *MockBoardRepository) Create(ctx context.Context, record *Board) error {
	return m.Called(ctx, record).Error(0)
}

func (m *MockBoardRepository) Update(ctx context.Context, record *Board) error {
	return m.Called(ctx, record).Error(0)
}

func (m *MockBoardRepository) Delete(ctx context.Context, boardID string) error {
	return m.Called(ctx, boardID).Error(0)
}

func (m *MockBoardRepository) FindOpenByKey(ctx context.Context, projectID, nameKey string) (*Board, error) {
	args := m.Called(ctx, projectID, nameKey)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*Board), args.Error(1)
}

func (m *MockBoardRepository) ListByProject(ctx context.Context, projectID string) ([]Board, error) {
	args := m.Called(ctx, projectID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]Board), args.Error(1)
}

func (m *MockBoardRepository) ListOpenByProject(ctx context.Context, projectID string) ([]Board, error) {
	args := m.Called(ctx, projectID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]Board), args.Error(1)
}

func (m *MockBoardRepository) FindByIDs(ctx context.Context, ids []string) ([]Board, error) {
	args := m.Called(ctx, ids)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]Board), args.Error(1)
}

// MockProcessProxy is a testify mock of IProcessProxy.
type MockProcessProxy struct {
	mock.Mock
}

func (m *MockProcessProxy) Start(spec ProcessSpecDto) (IRunningProcess, error) {
	args := m.Called(spec)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(IRunningProcess), args.Error(1)
}

// MockRunningProcess is a testify mock of IRunningProcess.
type MockRunningProcess struct {
	mock.Mock
}

func (m *MockRunningProcess) Read(p []byte) (int, error) {
	args := m.Called(p)
	return args.Int(0), args.Error(1)
}

func (m *MockRunningProcess) Write(p []byte) (int, error) {
	args := m.Called(p)
	return args.Int(0), args.Error(1)
}

func (m *MockRunningProcess) Resize(size TerminalSizeVo) error {
	return m.Called(size).Error(0)
}

func (m *MockRunningProcess) Signal(signal ProcessSignal) error {
	return m.Called(signal).Error(0)
}

func (m *MockRunningProcess) HangUpSession() {
	m.Called()
}

func (m *MockRunningProcess) Wait() int {
	return m.Called().Int(0)
}

func (m *MockRunningProcess) Close() error {
	return m.Called().Error(0)
}

func (m *MockRunningProcess) ProcessID() int {
	return m.Called().Int(0)
}

// MockProjectReader is a testify mock of IProjectReader.
type MockProjectReader struct {
	mock.Mock
}

func (m *MockProjectReader) Get(ctx context.Context, reference string) (project.ProjectDto, error) {
	args := m.Called(ctx, reference)
	dto, _ := args.Get(0).(project.ProjectDto)
	return dto, args.Error(1)
}

// MockAgentLaunchPreparer is a testify mock of IAgentLaunchPreparer.
type MockAgentLaunchPreparer struct {
	mock.Mock
}

func (m *MockAgentLaunchPreparer) Prepare(ctx context.Context, dto LaunchDto) (LaunchAdditionsDto, error) {
	args := m.Called(ctx, dto)
	additions, _ := args.Get(0).(LaunchAdditionsDto)
	return additions, args.Error(1)
}

func (m *MockAgentLaunchPreparer) Release(ctx context.Context, dto LaunchDto) error {
	return m.Called(ctx, dto).Error(0)
}

// MockAgentProgramChooser is a testify mock of IAgentProgramChooser.
type MockAgentProgramChooser struct {
	mock.Mock
}

func (m *MockAgentProgramChooser) Choose(dto agentprogram.ProgramChoiceDto) (agentprogram.ProgramLaunchVo, error) {
	args := m.Called(dto)
	launch, _ := args.Get(0).(agentprogram.ProgramLaunchVo)
	return launch, args.Error(1)
}

// MockScreenProxy is a testify mock of IScreenProxy.
type MockScreenProxy struct {
	mock.Mock
}

func (m *MockScreenProxy) Open(size TerminalSizeVo) IScreen {
	return m.Called(size).Get(0).(IScreen)
}

// MockScreen is a testify mock of IScreen.
type MockScreen struct {
	mock.Mock
}

func (m *MockScreen) Write(output []byte) { m.Called(output) }

func (m *MockScreen) Resize(size TerminalSizeVo) { m.Called(size) }

func (m *MockScreen) Shown() string { return m.Called().String(0) }

func (m *MockScreen) Lines() []string {
	lines, _ := m.Called().Get(0).([]string)
	return lines
}

func (m *MockScreen) TakesPastes() bool { return m.Called().Bool(0) }

func (m *MockScreen) Close() { m.Called() }

// MockAgentEndListener is a testify mock of IAgentEndListener.
type MockAgentEndListener struct {
	mock.Mock
}

func (m *MockAgentEndListener) AgentEnded(ctx context.Context, ended EndedAgentDto) {
	m.Called(ctx, ended)
}

// MockAgentActivityListener is a testify mock of IAgentActivityListener.
type MockAgentActivityListener struct {
	mock.Mock
}

func (m *MockAgentActivityListener) AgentThawed(ctx context.Context, thawed AgentDto) {
	m.Called(ctx, thawed)
}

func (m *MockAgentActivityListener) AgentCameToRest(ctx context.Context, resting AgentDto, since time.Time) {
	m.Called(ctx, resting, since)
}

func (m *MockAgentActivityListener) AgentGone(agentID string) { m.Called(agentID) }

// MockWakeOutlookReader is the testify double of IWakeOutlookReader.
type MockWakeOutlookReader struct {
	mock.Mock
}

func (m *MockWakeOutlookReader) Outlook(dto AgentDto) agentprogram.WakeOutlook {
	return m.Called(dto).Get(0).(agentprogram.WakeOutlook)
}

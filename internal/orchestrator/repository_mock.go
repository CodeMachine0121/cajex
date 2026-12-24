package orchestrator

import (
	"context"
	"time"

	"github.com/stretchr/testify/mock"

	"github.com/CodeMachine0121/cajex/internal/agent"
	"github.com/CodeMachine0121/cajex/internal/agentprogram"
	"github.com/CodeMachine0121/cajex/internal/project"
	"github.com/CodeMachine0121/cajex/internal/worktree"
)

// MockMessageRepository is a testify mock of IMessageRepository.
type MockMessageRepository struct {
	mock.Mock
}

func (m *MockMessageRepository) Create(ctx context.Context, record *Message) error {
	return m.Called(ctx, record).Error(0)
}

func (m *MockMessageRepository) TakeUnread(ctx context.Context, projectID, recipientAgentID string, readAt time.Time) ([]Message, error) {
	args := m.Called(ctx, projectID, recipientAgentID, readAt)
	records, _ := args.Get(0).([]Message)
	return records, args.Error(1)
}

func (m *MockMessageRepository) MarkUnread(ctx context.Context, projectID, recipientAgentID string, ids []string) error {
	return m.Called(ctx, projectID, recipientAgentID, ids).Error(0)
}

func (m *MockMessageRepository) ListByProject(ctx context.Context, projectID string, limit int) ([]Message, error) {
	args := m.Called(ctx, projectID, limit)
	records, _ := args.Get(0).([]Message)
	return records, args.Error(1)
}

func (m *MockMessageRepository) DeleteByProject(ctx context.Context, projectID string) error {
	return m.Called(ctx, projectID).Error(0)
}

func (m *MockMessageRepository) FindLastBetween(ctx context.Context, projectID, senderAgentID, recipientAgentID string, kind MessageKind) (*Message, error) {
	args := m.Called(ctx, projectID, senderAgentID, recipientAgentID, kind)
	record, _ := args.Get(0).(*Message)
	return record, args.Error(1)
}

// MockAgentWorktreeRepository is a testify mock of IAgentWorktreeRepository.
type MockAgentWorktreeRepository struct {
	mock.Mock
}

func (m *MockAgentWorktreeRepository) Create(ctx context.Context, record *AgentWorktree) error {
	return m.Called(ctx, record).Error(0)
}

func (m *MockAgentWorktreeRepository) FindByAgentID(ctx context.Context, agentID string) (*AgentWorktree, error) {
	args := m.Called(ctx, agentID)
	record, _ := args.Get(0).(*AgentWorktree)
	return record, args.Error(1)
}

func (m *MockAgentWorktreeRepository) FindCutByWorktreeID(ctx context.Context, worktreeID string) (*AgentWorktree, error) {
	args := m.Called(ctx, worktreeID)
	record, _ := args.Get(0).(*AgentWorktree)
	return record, args.Error(1)
}

func (m *MockAgentWorktreeRepository) ListByProject(ctx context.Context, projectID string) ([]AgentWorktree, error) {
	args := m.Called(ctx, projectID)
	records, _ := args.Get(0).([]AgentWorktree)
	return records, args.Error(1)
}

// MockPrivateFileProxy is a testify mock of IPrivateFileProxy.
func (m *MockAgentWorktreeRepository) DeleteByWorktreeID(ctx context.Context, worktreeID string) error {
	return m.Called(ctx, worktreeID).Error(0)
}

func (m *MockAgentWorktreeRepository) DeleteByProject(ctx context.Context, projectID string) error {
	return m.Called(ctx, projectID).Error(0)
}

type MockPrivateFileProxy struct {
	mock.Mock
}

func (m *MockPrivateFileProxy) WriteFile(path string, content []byte) error {
	return m.Called(path, content).Error(0)
}

func (m *MockPrivateFileProxy) ReadOrCreateSecret(path string) ([]byte, error) {
	args := m.Called(path)
	secret, _ := args.Get(0).([]byte)
	return secret, args.Error(1)
}

func (m *MockPrivateFileProxy) RemoveDirectory(path string) error {
	return m.Called(path).Error(0)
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

// MockWorktreeProvisioner is a testify mock of IWorktreeProvisioner.
type MockWorktreeProvisioner struct {
	mock.Mock
}

func (m *MockWorktreeProvisioner) Create(ctx context.Context, dto worktree.CreateWorktreeDto) (worktree.WorktreeDto, error) {
	args := m.Called(ctx, dto)
	created, _ := args.Get(0).(worktree.WorktreeDto)
	return created, args.Error(1)
}

func (m *MockWorktreeProvisioner) Remove(ctx context.Context, dto worktree.RemoveWorktreeDto) error {
	return m.Called(ctx, dto).Error(0)
}

func (m *MockWorktreeProvisioner) Get(ctx context.Context, worktreeID string) (worktree.WorktreeDto, error) {
	args := m.Called(ctx, worktreeID)
	found, _ := args.Get(0).(worktree.WorktreeDto)
	return found, args.Error(1)
}

func (m *MockWorktreeProvisioner) ListByProject(ctx context.Context, projectID string) ([]worktree.WorktreeDto, error) {
	args := m.Called(ctx, projectID)
	worktrees, _ := args.Get(0).([]worktree.WorktreeDto)
	return worktrees, args.Error(1)
}

// MockWorktreeChangeCounter is a testify mock of IWorktreeChangeCounter.
type MockWorktreeChangeCounter struct {
	mock.Mock
}

func (m *MockWorktreeChangeCounter) DiffStats(ctx context.Context, worktreeID string) (worktree.DiffStatsDto, error) {
	args := m.Called(ctx, worktreeID)
	stats, _ := args.Get(0).(worktree.DiffStatsDto)
	return stats, args.Error(1)
}

// MockAgentRunner is a testify mock of IAgentRunner.
type MockAgentRunner struct {
	mock.Mock
}

func (m *MockAgentRunner) Start(ctx context.Context, dto agent.StartAgentDto) (agent.AgentDto, error) {
	args := m.Called(ctx, dto)
	started, _ := args.Get(0).(agent.AgentDto)
	return started, args.Error(1)
}

func (m *MockAgentRunner) Get(ctx context.Context, id string) (agent.AgentDto, error) {
	args := m.Called(ctx, id)
	found, _ := args.Get(0).(agent.AgentDto)
	return found, args.Error(1)
}

func (m *MockAgentRunner) List(ctx context.Context, projectID string) ([]agent.AgentDto, error) {
	args := m.Called(ctx, projectID)
	agents, _ := args.Get(0).([]agent.AgentDto)
	return agents, args.Error(1)
}

func (m *MockAgentRunner) Stop(ctx context.Context, id string) (agent.AgentDto, error) {
	args := m.Called(ctx, id)
	stopped, _ := args.Get(0).(agent.AgentDto)
	return stopped, args.Error(1)
}

func (m *MockAgentRunner) HasProgramEnded(agentID string) bool {
	return m.Called(agentID).Bool(0)
}

func (m *MockAgentRunner) IsProjectFrozen(projectID string) bool {
	return m.Called(projectID).Bool(0)
}

func (m *MockAgentRunner) CheckHookOrigin(agentID string, origin agent.HookOriginVo) error {
	return m.Called(agentID, origin).Error(0)
}

func (m *MockAgentRunner) Look(ctx context.Context, id string) (agent.AgentLookDto, error) {
	args := m.Called(ctx, id)
	return args.Get(0).(agent.AgentLookDto), args.Error(1)
}

func (m *MockAgentRunner) Type(ctx context.Context, dto agent.TypeDto) error {
	return m.Called(ctx, dto).Error(0)
}

func (m *MockAgentRunner) RememberWorkGiven(id string) { m.Called(id) }

func (m *MockAgentRunner) QuietSubAgents(atLeast time.Duration) []agent.QuietAgentDto {
	quiet, _ := m.Called(atLeast).Get(0).([]agent.QuietAgentDto)
	return quiet
}

func (m *MockAgentRunner) SettleQuietSpell(id string, since time.Time) { m.Called(id, since) }

// MockProgramReporter is a testify mock of IProgramReporter.
type MockProgramReporter struct {
	mock.Mock
}

func (m *MockProgramReporter) Look(ctx context.Context) (agentprogram.ProgramReportsDto, error) {
	args := m.Called(ctx)
	return args.Get(0).(agentprogram.ProgramReportsDto), args.Error(1)
}

func (m *MockProgramReporter) LookAfresh(ctx context.Context) (agentprogram.ProgramReportsDto, error) {
	args := m.Called(ctx)
	return args.Get(0).(agentprogram.ProgramReportsDto), args.Error(1)
}

func (m *MockProgramReporter) Reminders(ctx context.Context, kind agentprogram.AgentProgramKind, model string) []string {
	reminders, _ := m.Called(ctx, kind, model).Get(0).([]string)
	return reminders
}

func (m *MockProgramReporter) RecordAllowance(kind agentprogram.AgentProgramKind, allowance agentprogram.AllowanceVo) error {
	return m.Called(kind, allowance).Error(0)
}

// MockProgramSessionRecorder is a testify mock of IProgramSessionRecorder.
type MockProgramSessionRecorder struct {
	mock.Mock
}

func (m *MockProgramSessionRecorder) RecordProgramSession(ctx context.Context, dto agent.ProgramSessionReportDto) (bool, error) {
	args := m.Called(ctx, dto)
	return args.Bool(0), args.Error(1)
}

// MockAgentProgramProxy is a testify mock of IAgentProgramProxy.
type MockAgentProgramProxy struct {
	mock.Mock
}

func (m *MockAgentProgramProxy) Release(ctx context.Context, dto ProgramLaunchDto) error {
	return m.Called(ctx, dto).Error(0)
}

func (m *MockAgentProgramProxy) Prepare(ctx context.Context, dto ProgramLaunchDto) (ProgramLaunchAdditionsDto, error) {
	args := m.Called(ctx, dto)
	additions, _ := args.Get(0).(ProgramLaunchAdditionsDto)
	return additions, args.Error(1)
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

func (m *MockProjectReader) RepositoryPlaces(ctx context.Context, reference string, folders []string) (map[string]string, error) {
	args := m.Called(ctx, reference, folders)
	places, _ := args.Get(0).(map[string]string)
	return places, args.Error(1)
}

func (m *MockProjectReader) Locate(ctx context.Context, dto project.LocatePlaceDto) (project.ProjectPlaceDto, error) {
	args := m.Called(ctx, dto)
	return args.Get(0).(project.ProjectPlaceDto), args.Error(1)
}

func (m *MockMessageRepository) FindByID(ctx context.Context, id string) (*Message, error) {
	args := m.Called(ctx, id)
	record, _ := args.Get(0).(*Message)
	return record, args.Error(1)
}

func (m *MockMessageRepository) HasUnreadWakingMessage(ctx context.Context, projectID, recipientAgentID string) (bool, error) {
	args := m.Called(ctx, projectID, recipientAgentID)
	return args.Bool(0), args.Error(1)
}

func (m *MockAgentRunner) RunningProgram(id string) (agent.RunningProgramDto, error) {
	args := m.Called(id)
	running, _ := args.Get(0).(agent.RunningProgramDto)
	return running, args.Error(1)
}

// MockWakeOutlookReader is a testify mock of IWakeOutlookReader.
type MockWakeOutlookReader struct {
	mock.Mock
}

func (m *MockWakeOutlookReader) WakeOutlook(kind agentprogram.AgentProgramKind) agentprogram.WakeOutlook {
	return m.Called(kind).Get(0).(agentprogram.WakeOutlook)
}

// MockAgentWakeProxy is a testify mock of IAgentWakeProxy.
type MockAgentWakeProxy struct {
	mock.Mock
}

func (m *MockAgentWakeProxy) Wake(ctx context.Context, dto WakeAgentDto) error {
	return m.Called(ctx, dto).Error(0)
}

// MockWaitingLine is a testify mock of IWaitingLine.
type MockWaitingLine struct {
	mock.Mock
}

func (m *MockWaitingLine) Await(ctx context.Context, agentID string) (WakeCallVo, error) {
	args := m.Called(ctx, agentID)
	return args.Get(0).(WakeCallVo), args.Error(1)
}

func (m *MockWaitingLine) Dismiss(agentID string) { m.Called(agentID) }

func (m *MockWaitingLine) Close() { m.Called() }

package client

import (
	"context"
	"errors"
	"sync"
	"time"

	"connectrpc.com/connect"

	agentv1 "github.com/CodeMachine0121/cajex/gen/cajex/agent/v1"
	"github.com/CodeMachine0121/cajex/gen/cajex/agent/v1/agentv1connect"
	agentprogramv1 "github.com/CodeMachine0121/cajex/gen/cajex/agentprogram/v1"
	"github.com/CodeMachine0121/cajex/gen/cajex/agentprogram/v1/agentprogramv1connect"
	"github.com/CodeMachine0121/cajex/gen/cajex/change/v1/changev1connect"
	orchestratorv1 "github.com/CodeMachine0121/cajex/gen/cajex/orchestrator/v1"
	"github.com/CodeMachine0121/cajex/gen/cajex/orchestrator/v1/orchestratorv1connect"
	projectv1 "github.com/CodeMachine0121/cajex/gen/cajex/project/v1"
	"github.com/CodeMachine0121/cajex/gen/cajex/project/v1/projectv1connect"
	"github.com/CodeMachine0121/cajex/gen/cajex/remote/v1/remotev1connect"
	"github.com/CodeMachine0121/cajex/gen/cajex/shell/v1/shellv1connect"
	worktreev1 "github.com/CodeMachine0121/cajex/gen/cajex/worktree/v1"
	"github.com/CodeMachine0121/cajex/gen/cajex/worktree/v1/worktreev1connect"
	"github.com/CodeMachine0121/cajex/internal/utilities/rpcerror"
	"github.com/CodeMachine0121/cajex/tui/window"
)

// What the Daemon tells about waking an agent, or the agents of a program.
const (
	wakeWoken         = "woken"
	wakeCannotBeWoken = "cannot_be_woken"
)

// messageKinds are the words the Messages View shows for each kind of message; a kind of a newer Daemon shows none.
var messageKinds = map[orchestratorv1.MessageKind]string{
	orchestratorv1.MessageKind_MESSAGE_KIND_MESSAGE:             "request",
	orchestratorv1.MessageKind_MESSAGE_KIND_REPLY:               "reply",
	orchestratorv1.MessageKind_MESSAGE_KIND_NOTE:                "note",
	orchestratorv1.MessageKind_MESSAGE_KIND_RESULT_REPORT:       "report",
	orchestratorv1.MessageKind_MESSAGE_KIND_QUIET_NOTICE:        "quiet",
	orchestratorv1.MessageKind_MESSAGE_KIND_WAKE_FAILURE_NOTICE: "cannot be woken",
}

var agentStatuses = map[agentv1.AgentStatus]window.AgentStatus{
	agentv1.AgentStatus_AGENT_STATUS_STARTING: window.AgentStatusStarting,
	agentv1.AgentStatus_AGENT_STATUS_RUNNING:  window.AgentStatusRunning,
	agentv1.AgentStatus_AGENT_STATUS_EXITED:   window.AgentStatusExited,
	agentv1.AgentStatus_AGENT_STATUS_QUEUED:   window.AgentStatusQueued,
	agentv1.AgentStatus_AGENT_STATUS_FROZEN:   window.AgentStatusFrozen,
}

var agentExitReasons = map[agentv1.ExitReason]string{
	agentv1.ExitReason_EXIT_REASON_PROCESS_EXITED:         window.ExitReasonProcessExited,
	agentv1.ExitReason_EXIT_REASON_STOPPED:                window.ExitReasonStopped,
	agentv1.ExitReason_EXIT_REASON_INTERRUPTED_BY_RESTART: window.ExitReasonInterruptedByRestart,
	agentv1.ExitReason_EXIT_REASON_START_FAILED:           window.ExitReasonStartFailed,
	agentv1.ExitReason_EXIT_REASON_DAEMON_STOPPED:         window.ExitReasonDaemonStopped,
}

var resumeOutcomes = map[agentv1.ResumeOutcome]window.ResumeOutcome{
	agentv1.ResumeOutcome_RESUME_OUTCOME_RESUMED:       window.ResumeOutcomeResumed,
	agentv1.ResumeOutcome_RESUME_OUTCOME_QUEUED:        window.ResumeOutcomeQueued,
	agentv1.ResumeOutcome_RESUME_OUTCOME_NOT_RESUMABLE: window.ResumeOutcomeNotResumable,
	agentv1.ResumeOutcome_RESUME_OUTCOME_FAILED:        window.ResumeOutcomeFailed,
}

// DaemonProxy reaches the Daemon over Connect. It is the one way the window talks to the Daemon: it implements every
// capability the window's parts ask for (the window snapshot, agents, changes, terminals), turning the Daemon's messages into
// their DTOs and its failures into errors they recognise (see rpcerror.FromClient).
type DaemonProxy struct {
	projects  projectv1connect.ProjectServiceClient
	agents    agentv1connect.AgentServiceClient
	programs  agentprogramv1connect.AgentProgramServiceClient
	worktrees worktreev1connect.WorktreeServiceClient
	messages  orchestratorv1connect.MessageServiceClient
	changes   changev1connect.ChangeServiceClient
	shells    shellv1connect.ShellServiceClient
	remotes   remotev1connect.RemoteServiceClient

	// repositories is the last search for one project's repositories; it is repeated only after repositoriesLifetime
	// or for another project, so a refresh never waits on a search it did a moment ago.
	repositoriesMutex sync.Mutex
	repositories      repositoriesMemoVo
	clock             func() time.Time
}

// repositoriesLifetime is how long a project's repositories are shown before they are searched for again.
const repositoriesLifetime = 30 * time.Second

// repositoriesMemoVo is one project's repositories and when they were found.
type repositoriesMemoVo struct {
	projectID    string
	foundAt      time.Time
	repositories []window.RepositoryDto
}

// NewDaemonProxy builds the proxy over one HTTP client (h2c over the Daemon's socket).
func NewDaemonProxy(httpClient connect.HTTPClient, baseURL string) *DaemonProxy {
	return &DaemonProxy{
		projects:  projectv1connect.NewProjectServiceClient(httpClient, baseURL),
		agents:    agentv1connect.NewAgentServiceClient(httpClient, baseURL),
		programs:  agentprogramv1connect.NewAgentProgramServiceClient(httpClient, baseURL),
		worktrees: worktreev1connect.NewWorktreeServiceClient(httpClient, baseURL),
		messages:  orchestratorv1connect.NewMessageServiceClient(httpClient, baseURL),
		changes:   changev1connect.NewChangeServiceClient(httpClient, baseURL),
		shells:    shellv1connect.NewShellServiceClient(httpClient, baseURL),
		remotes:   remotev1connect.NewRemoteServiceClient(httpClient, baseURL),
		clock:     time.Now,
	}
}

func (p *DaemonProxy) Snapshot(ctx context.Context, projectID string) (window.WindowSnapshotDto, error) {
	listedProjects, err := p.projects.ListProjects(ctx, connect.NewRequest(&projectv1.ListProjectsRequest{}))
	if err != nil {
		return window.WindowSnapshotDto{}, rpcerror.FromClient(err)
	}
	listedAgents, err := p.agents.ListAgents(ctx, connect.NewRequest(&agentv1.ListAgentsRequest{}))
	if err != nil {
		return window.WindowSnapshotDto{}, rpcerror.FromClient(err)
	}

	listedWarnings, err := p.messages.ListRateLimitWarnings(ctx, connect.NewRequest(&orchestratorv1.ListRateLimitWarningsRequest{}))
	if err != nil {
		return window.WindowSnapshotDto{}, rpcerror.FromClient(err)
	}

	snapshot := window.WindowSnapshotDto{ProjectID: projectID, FrozenProjectIDs: listedAgents.Msg.GetFrozenProjectIds()}
	for _, warning := range listedWarnings.Msg.GetWarnings() {
		snapshot.Warnings = append(snapshot.Warnings, window.RateLimitWarningDto{ProjectID: warning.GetProjectId(), RefusedCount: int(warning.GetRefusedCount())})
	}
	for _, listed := range listedProjects.Msg.GetProjects() {
		snapshot.Projects = append(snapshot.Projects, window.ProjectDto{
			ProjectID: listed.GetProjectId(), Name: listed.GetName(), RootPath: listed.GetRootPath(), Open: listed.GetOpen(),
			CurrentBranch: listed.GetCurrentBranch(),
		})
	}
	listedRemovals, err := p.worktrees.ListRemovalRequests(ctx, connect.NewRequest(&worktreev1.ListRemovalRequestsRequest{}))
	// A Daemon from before agents had to ask knows no such list.
	if err != nil && connect.CodeOf(err) != connect.CodeUnimplemented {
		return window.WindowSnapshotDto{}, rpcerror.FromClient(err)
	}
	if err == nil {
		projectNames := map[string]string{}
		for _, listed := range snapshot.Projects {
			projectNames[listed.ProjectID] = listed.DisplayName()
		}
		for _, waiting := range listedRemovals.Msg.GetRequests() {
			snapshot.RemovalRequests = append(snapshot.RemovalRequests, window.RemovalRequestDto{
				RequestID: waiting.GetRequestId(), AgentName: waiting.GetAgentName(), ProjectName: projectNames[waiting.GetWorktree().GetProjectId()],
				Branch: waiting.GetWorktree().GetBranch(), CheckoutPath: waiting.GetWorktree().GetCheckoutPath(),
				LostFiles: waiting.GetLostFiles(), LosesUnmergedCommits: waiting.GetLosesUnmergedCommits(),
			})
		}
	}
	for _, listed := range listedAgents.Msg.GetAgents() {
		agent := window.AgentDto{
			AgentID: listed.GetAgentId(), ProjectID: listed.GetProjectId(), ParentAgentID: listed.GetParentAgentId(), Name: listed.GetName(),
			Status: agentStatuses[listed.GetStatus()], ExitReason: agentExitReasons[listed.GetExitReason()],
			CreatedAtUnixMilli: listed.GetCreatedAtUnixMilli(),
			QueuePosition:      int(listed.GetQueuePosition()), WorkingDirectory: listed.GetWorkingDirectory(),
			ExitedAtUnixMilli: listed.GetExitedAtUnixMilli(), NoTurnReminder: !listed.GetTurnReminder(),
			CannotBeWoken:      listed.GetWake() == wakeCannotBeWoken,
			UnsupportedProgram: listed.GetUnsupportedProgram(), Resumable: listed.GetResumable(),
			BoardID: listed.GetBoardId(), BoardName: listed.GetBoardName(),
		}
		if listed.ExitCode != nil {
			code := int(listed.GetExitCode())
			agent.ExitCode = &code
		}
		snapshot.Agents = append(snapshot.Agents, agent)
	}
	if projectID == "" {
		return snapshot, nil
	}
	listedBoards, err := p.agents.ListBoards(ctx, connect.NewRequest(&agentv1.ListBoardsRequest{ProjectId: projectID}))
	if err != nil {
		if translated := rpcerror.FromClient(err); errors.Is(translated, rpcerror.ErrUnreachable) {
			return window.WindowSnapshotDto{}, translated
		}
	} else {
		for _, listed := range listedBoards.Msg.GetBoards() {
			snapshot.Boards = append(snapshot.Boards, window.BoardDto{ID: listed.GetBoardId(), Name: listed.GetName()})
		}
	}
	listedWorktrees, err := p.worktrees.ListWorktrees(ctx, connect.NewRequest(&worktreev1.ListWorktreesRequest{Project: projectID}))
	if err != nil {
		// A project that cannot be read has no worktrees to show; only a lost Daemon fails the refresh.
		if translated := rpcerror.FromClient(err); errors.Is(translated, rpcerror.ErrUnreachable) {
			return window.WindowSnapshotDto{}, translated
		}
		return snapshot, nil
	}
	for _, listed := range listedWorktrees.Msg.GetWorktrees() {
		snapshot.Worktrees = append(snapshot.Worktrees, window.WorktreeDto{
			WorktreeID: listed.GetWorktreeId(), Branch: listed.GetBranch(), CheckoutPath: listed.GetCheckoutPath(),
			OwnerName: listed.GetOwnerName(), BaseBranch: listed.GetBaseBranch(), RepositoryPlace: listed.GetRepositoryPlace(),
		})
	}
	repositories, known, err := p.projectRepositories(ctx, projectID)
	if errors.Is(err, rpcerror.ErrUnreachable) {
		return window.WindowSnapshotDto{}, err
	}
	snapshot.Repositories, snapshot.RepositoriesKnown = repositories, known
	return snapshot, nil
}

// projectRepositories is the project's repositories and whether they are known: the last ones found while they are
// fresh, else a new search. A search that fails keeps showing the last ones found for the project.
func (p *DaemonProxy) projectRepositories(ctx context.Context, projectID string) ([]window.RepositoryDto, bool, error) {
	p.repositoriesMutex.Lock()
	memo := p.repositories
	p.repositoriesMutex.Unlock()
	now := p.clock()
	if memo.projectID == projectID && now.Sub(memo.foundAt) < repositoriesLifetime {
		return memo.repositories, true, nil
	}
	listed, err := p.projects.ListProjectRepositories(ctx, connect.NewRequest(&projectv1.ListProjectRepositoriesRequest{Project: projectID}))
	if err != nil {
		known := memo.projectID == projectID
		if !known {
			return nil, false, rpcerror.FromClient(err)
		}
		return memo.repositories, true, rpcerror.FromClient(err)
	}
	repositories := make([]window.RepositoryDto, 0, len(listed.Msg.GetRepositories()))
	for _, repository := range listed.Msg.GetRepositories() {
		repositories = append(repositories, window.RepositoryDto{Place: repository.GetPlace(), Folder: repository.GetFolder()})
	}
	p.repositoriesMutex.Lock()
	p.repositories = repositoriesMemoVo{projectID: projectID, foundAt: now, repositories: repositories}
	p.repositoriesMutex.Unlock()
	return repositories, true, nil
}

func (p *DaemonProxy) RegisterProject(ctx context.Context, request window.RegisterProjectDto) error {
	message := &projectv1.RegisterProjectRequest{Path: request.Path}
	if request.Name != "" {
		message.Name = &request.Name
	}
	_, err := p.projects.RegisterProject(ctx, connect.NewRequest(message))
	return rpcerror.FromClient(err)
}

func (p *DaemonProxy) OpenProject(ctx context.Context, projectID string) error {
	_, err := p.projects.OpenProject(ctx, connect.NewRequest(&projectv1.OpenProjectRequest{Project: projectID}))
	return rpcerror.FromClient(err)
}

func (p *DaemonProxy) CloseProject(ctx context.Context, projectID string) error {
	_, err := p.projects.CloseProject(ctx, connect.NewRequest(&projectv1.CloseProjectRequest{Project: projectID}))
	return rpcerror.FromClient(err)
}

func (p *DaemonProxy) UnregisterProject(ctx context.Context, projectID string) error {
	_, err := p.projects.UnregisterProject(ctx, connect.NewRequest(&projectv1.UnregisterProjectRequest{Project: projectID}))
	return rpcerror.FromClient(err)
}

func (p *DaemonProxy) StartAgent(ctx context.Context, request window.StartAgentDto) error {
	_, err := p.agents.StartAgent(ctx, connect.NewRequest(&agentv1.StartAgentRequest{
		ProjectId: request.ProjectID, WorkingDirectory: request.WorkingDirectory, Command: request.Command, Args: request.Args,
		PermissionLevel: request.PermissionLevel, Board: request.Board,
	}))
	return rpcerror.FromClient(err)
}

func (p *DaemonProxy) OpenBoard(ctx context.Context, projectID, name string) (window.BoardDto, error) {
	response, err := p.agents.OpenBoard(ctx, connect.NewRequest(&agentv1.OpenBoardRequest{
		ProjectId: projectID, Name: name,
	}))
	if err != nil {
		return window.BoardDto{}, rpcerror.FromClient(err)
	}
	board := response.Msg.GetBoard()
	return window.BoardDto{ID: board.GetBoardId(), Name: board.GetName()}, nil
}

func (p *DaemonProxy) CloseBoard(ctx context.Context, projectID, boardID string) error {
	_, err := p.agents.CloseBoard(ctx, connect.NewRequest(&agentv1.CloseBoardRequest{
		ProjectId: projectID, BoardId: boardID,
	}))
	return rpcerror.FromClient(err)
}

// ListAgentPrograms lists the supported Agent Programs in picker order, with whether each is installed.
func (p *DaemonProxy) ListAgentPrograms(ctx context.Context) ([]window.AgentProgramDto, error) {
	response, err := p.programs.ListAgentPrograms(ctx, connect.NewRequest(&agentprogramv1.ListAgentProgramsRequest{}))
	if err != nil {
		return nil, rpcerror.FromClient(err)
	}
	programs := make([]window.AgentProgramDto, 0, len(response.Msg.GetPrograms()))
	for _, listed := range response.Msg.GetPrograms() {
		programs = append(programs, window.AgentProgramDto{
			ID: listed.GetId(), DisplayName: listed.GetDisplayName(), Installed: listed.GetInstalled(),
			OfferedLevels: listed.GetOfferedLevels(), Default: listed.GetDefault(),
			Woken: listed.GetWake() == wakeWoken, WakeTried: listed.GetWakeTried(),
		})
	}
	return programs, nil
}

func (p *DaemonProxy) StopAgent(ctx context.Context, agentID string) error {
	_, err := p.agents.StopAgent(ctx, connect.NewRequest(&agentv1.StopAgentRequest{AgentId: agentID}))
	return rpcerror.FromClient(err)
}

func (p *DaemonProxy) ResumeProject(ctx context.Context, projectID string) (window.ResumeProjectDto, error) {
	response, err := p.agents.ResumeProject(ctx, connect.NewRequest(&agentv1.ResumeProjectRequest{Project: projectID}))
	if err != nil {
		return window.ResumeProjectDto{}, rpcerror.FromClient(err)
	}
	entries := make([]window.ResumedAgentDto, 0, len(response.Msg.GetAgents()))
	for _, entry := range response.Msg.GetAgents() {
		listed := entry.GetAgent()
		entries = append(entries, window.ResumedAgentDto{
			AgentID:       listed.GetAgentId(),
			Name:          listed.GetName(),
			Outcome:       resumeOutcomes[entry.GetOutcome()],
			QueuePosition: int(listed.GetQueuePosition()),
			Reason:        entry.GetReason(),
		})
	}
	return window.ResumeProjectDto{Agents: entries}, nil
}

func (p *DaemonProxy) Freeze(ctx context.Context, projectID string) error {
	_, err := p.agents.FreezeProjects(ctx, connect.NewRequest(&agentv1.FreezeProjectsRequest{Project: projectID, All: projectID == ""}))
	return rpcerror.FromClient(err)
}

func (p *DaemonProxy) Thaw(ctx context.Context, projectID string) error {
	_, err := p.agents.ThawProjects(ctx, connect.NewRequest(&agentv1.ThawProjectsRequest{Project: projectID, All: projectID == ""}))
	return rpcerror.FromClient(err)
}

func (p *DaemonProxy) ListMessages(ctx context.Context, projectID string) ([]window.MessageDto, error) {
	response, err := p.messages.ListMessages(ctx, connect.NewRequest(&orchestratorv1.ListMessagesRequest{Project: projectID}))
	if err != nil {
		return nil, rpcerror.FromClient(err)
	}
	messages := make([]window.MessageDto, 0, len(response.Msg.GetMessages()))
	for _, listed := range response.Msg.GetMessages() {
		messages = append(messages, window.MessageDto{
			SenderAgentID: listed.GetSenderAgentId(), SenderName: listed.GetSenderName(),
			RecipientAgentID: listed.GetRecipientAgentId(), RecipientName: listed.GetRecipientName(),
			Kind: messageKinds[listed.GetKind()],
			Body: listed.GetBody(), SentAtUnixMilli: listed.GetSentAtUnixMilli(),
		})
	}
	return messages, nil
}

func (p *DaemonProxy) ClearRateLimitWarning(ctx context.Context, projectID string) error {
	_, err := p.messages.ClearRateLimitWarning(ctx, connect.NewRequest(&orchestratorv1.ClearRateLimitWarningRequest{Project: projectID}))
	return rpcerror.FromClient(err)
}

func (p *DaemonProxy) StreamOutput(ctx context.Context, agentID string, onOutput func([]byte)) error {
	stream, err := p.agents.StreamOutput(ctx, connect.NewRequest(&agentv1.StreamOutputRequest{AgentId: agentID}))
	if err != nil {
		return rpcerror.FromClient(err)
	}
	defer func() { _ = stream.Close() }()
	for stream.Receive() {
		onOutput(stream.Msg().GetData())
	}
	if ctx.Err() != nil {
		return nil
	}
	return rpcerror.FromClient(stream.Err())
}

func (p *DaemonProxy) SendInput(ctx context.Context, agentID string, data []byte) error {
	_, err := p.agents.SendInput(ctx, connect.NewRequest(&agentv1.SendInputRequest{AgentId: agentID, Data: data}))
	return rpcerror.FromClient(err)
}

func (p *DaemonProxy) ResizeAgent(ctx context.Context, agentID string, columns, rows int) error {
	_, err := p.agents.ResizeAgent(ctx, connect.NewRequest(&agentv1.ResizeAgentRequest{
		AgentId: agentID, Size: &agentv1.TerminalSize{Columns: uint32(columns), Rows: uint32(rows)},
	}))
	return rpcerror.FromClient(err)
}

// AnswerRemoval approves or refuses a worktree removal an agent asked for.
func (p *DaemonProxy) AnswerRemoval(ctx context.Context, requestID string, approved bool) error {
	_, err := p.worktrees.AnswerRemovalRequest(ctx, connect.NewRequest(&worktreev1.AnswerRemovalRequestRequest{RequestId: requestID, Approved: approved}))
	return rpcerror.FromClient(err)
}

// MergeWorktree merges a worktree into its base branch as one change and keeps the worktree. A conflict is an outcome,
// not an error: nothing was merged and the conflicting paths are listed.
func (p *DaemonProxy) MergeWorktree(ctx context.Context, worktreeID string) (window.MergeOutcomeDto, error) {
	response, err := p.worktrees.MergeWorktree(ctx, connect.NewRequest(&worktreev1.MergeWorktreeRequest{WorktreeId: worktreeID}))
	if err != nil {
		return window.MergeOutcomeDto{}, rpcerror.FromClient(err)
	}
	return window.MergeOutcomeDto{
		Merged:           response.Msg.GetOutcome() == worktreev1.MergeOutcome_MERGE_OUTCOME_MERGED,
		BaseBranch:       response.Msg.GetBaseBranch(),
		MergedCommit:     response.Msg.GetMergedCommit(),
		ConflictingPaths: response.Msg.GetConflictingPaths(),
	}, nil
}

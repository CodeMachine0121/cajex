package agentprogram

import (
	"context"
	"sync"
	"time"

	"golang.org/x/sync/singleflight"
)

// ReportPatience is how long one Agent Program may take to answer one question before it is given up on.
const ReportPatience = 10 * time.Second

// ProgramReportUseCase answers what the Agent Programs report about their models and their Allowance. It asks a program
// only when what it told is too old, and never the same question twice at once.
type ProgramReportUseCase struct {
	programs *AgentProgramUseCase
	proxies  map[AgentProgramKind]IProgramReportProxy
	versions IProgramVersionProxy
	now      func() time.Time
	patience time.Duration

	// questions shares one running question among everyone who asks it; asking ends every running one when the use
	// case stops.
	questions singleflight.Group
	asking    context.Context
	stop      context.CancelFunc

	mutex   sync.Mutex
	reports map[AgentProgramKind]ProgramReportDomain
}

// NewProgramReportUseCase creates the use case; proxies holds one report proxy per program, versions asks any of them
// for its version, and patience is how long one question may take.
func NewProgramReportUseCase(programs *AgentProgramUseCase, proxies map[AgentProgramKind]IProgramReportProxy, versions IProgramVersionProxy, now func() time.Time, patience time.Duration) *ProgramReportUseCase {
	reports := make(map[AgentProgramKind]ProgramReportDomain, len(AgentProgramKinds))
	for _, kind := range AgentProgramKinds {
		reports[kind] = NewProgramReportDomain(kind)
	}
	asking, stop := context.WithCancel(context.Background())
	return &ProgramReportUseCase{programs: programs, proxies: proxies, versions: versions, now: now, patience: patience, asking: asking, stop: stop, reports: reports}
}

// Stop gives up on every question still being asked, so that no report command outlives the Daemon.
func (u *ProgramReportUseCase) Stop() {
	u.stop()
}

// report is what is held of the program.
func (u *ProgramReportUseCase) report(kind AgentProgramKind) ProgramReportDomain {
	u.mutex.Lock()
	defer u.mutex.Unlock()
	return u.reports[kind]
}

// learn replaces what is held of the program with what change makes of it.
func (u *ProgramReportUseCase) learn(kind AgentProgramKind, change func(ProgramReportDomain) ProgramReportDomain) {
	u.mutex.Lock()
	defer u.mutex.Unlock()
	u.reports[kind] = change(u.reports[kind])
}

// askAndLearn puts one question to a program, or joins the one already being asked, and waits until what the program
// answered is held or the caller goes away. A question goes on when one of its callers goes away.
func (u *ProgramReportUseCase) askAndLearn(ctx context.Context, kind AgentProgramKind, subject string,
	answer func(ctx context.Context) func(ProgramReportDomain) ProgramReportDomain) {
	answered := u.questions.DoChan(string(kind)+" "+subject, func() (any, error) {
		bounded, cancel := context.WithTimeout(u.asking, u.patience)
		defer cancel()
		u.learn(kind, answer(bounded))
		return nil, nil // the answer is kept in the reports; the group only shares the wait
	})
	select {
	case <-answered:
	case <-ctx.Done():
	}
}

// askModels asks the program for its models and keeps the answer.
func (u *ProgramReportUseCase) askModels(ctx context.Context, kind AgentProgramKind, executable string) {
	u.askAndLearn(ctx, kind, "models", func(ctx context.Context) func(ProgramReportDomain) ProgramReportDomain {
		models, err := u.proxies[kind].Models(ctx, executable)
		return func(held ProgramReportDomain) ProgramReportDomain { return held.WithModels(models, err, u.now()) }
	})
}

// Look tells what every supported Agent Program reports, asking the installed programs whose answers are too old.
func (u *ProgramReportUseCase) Look(ctx context.Context) (ProgramReportsDto, error) {
	return u.lookAt(ctx, func(held ProgramReportDomain) (models, allowance bool) {
		now := u.now()
		return held.NeedsModels(now), held.NeedsAllowance(now)
	})
}

// LookAfresh tells what every supported Agent Program reports, asking every installed program again.
func (u *ProgramReportUseCase) LookAfresh(ctx context.Context) (ProgramReportsDto, error) {
	return u.lookAt(ctx, func(ProgramReportDomain) (models, allowance bool) { return true, true })
}

// lookAt asks the installed programs, all at the same time, for what needs tells of each from what is held of it; one
// that fails or does not answer in time hides no other. The versions are asked for on the side: nobody waits for them,
// and the next look knows them.
func (u *ProgramReportUseCase) lookAt(ctx context.Context, needs func(held ProgramReportDomain) (models, allowance bool)) (ProgramReportsDto, error) {
	listed := u.programs.List()
	asked := sync.WaitGroup{}
	for _, program := range listed.Programs {
		kind := program.ID
		executable, installed := u.programs.catalog.Executable(kind)
		if !installed {
			continue
		}
		held := u.report(kind)
		needsModels, needsAllowance := needs(held)
		// The Developer's Allowed Models are shown instead of the program's, so it need not be asked for them.
		if needsModels && len(u.programs.catalog.AllowedModels(kind)) == 0 {
			asked.Go(func() { u.askModels(ctx, kind, executable) })
		}
		if held.NeedsVersion(u.now()) {
			go u.askAndLearn(u.asking, kind, "version", func(ctx context.Context) func(ProgramReportDomain) ProgramReportDomain {
				// A program that does not tell counts as one that can be woken.
				text, err := u.versions.Version(ctx, executable)
				if err != nil {
					text = ""
				}
				return func(held ProgramReportDomain) ProgramReportDomain {
					return held.WithVersion(NewProgramVersionVo(text), u.now())
				}
			})
		}
		if needsAllowance {
			asked.Go(func() {
				u.askAndLearn(ctx, kind, "allowance", func(ctx context.Context) func(ProgramReportDomain) ProgramReportDomain {
					allowance, err := u.proxies[kind].Allowance(ctx, executable)
					return func(held ProgramReportDomain) ProgramReportDomain { return held.WithAllowance(allowance, err, u.now()) }
				})
			})
		}
	}
	asked.Wait()
	if err := ctx.Err(); err != nil {
		return ProgramReportsDto{}, err
	}
	reports := ProgramReportsDto{Programs: make([]ProgramReportDto, 0, len(listed.Programs)), HighestLevel: listed.HighestLevel}
	for _, program := range listed.Programs {
		reports.Programs = append(reports.Programs, u.report(program.ID).ToDto(program, u.programs.catalog.AllowedModels(program.ID), u.now()))
	}
	return reports, nil
}

// WakeOutlook tells whether agents on the program are woken when something arrives; it asks nothing, so a program whose
// version is not known yet counts as one whose agents are.
func (u *ProgramReportUseCase) WakeOutlook(kind AgentProgramKind) WakeOutlook {
	return u.report(kind).WakeOutlook()
}

// Reminders tells whoever starts an agent on the program, on the model named (empty for none), what may keep the agent
// from working. The Allowance held is used as it is; only for a model named is the program asked, when its list is not
// held. Not knowing gives no reminder.
func (u *ProgramReportUseCase) Reminders(ctx context.Context, kind AgentProgramKind, model string) []string {
	if executable, installed := u.programs.catalog.Executable(kind); model != "" && installed && u.report(kind).NeedsModels(u.now()) {
		u.askModels(ctx, kind, executable)
	}
	return u.report(kind).Reminders(model, u.now())
}

// RecordAllowance keeps an Allowance a running agent of the program told. It counts for every Project, so it is taken
// only for a program whose Allowance is learned that way; for any other nothing changes and ErrAllowanceNotFromAgents
// is returned.
func (u *ProgramReportUseCase) RecordAllowance(kind AgentProgramKind, allowance AllowanceVo) error {
	if !kind.Capabilities().LearnsAllowanceFromAgents {
		return ErrAllowanceNotFromAgents
	}
	u.learn(kind, func(held ProgramReportDomain) ProgramReportDomain { return held.WithAllowance(allowance, nil, u.now()) })
	return nil
}

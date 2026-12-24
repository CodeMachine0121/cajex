package agentprogram

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"
)

const (
	// modelsFreshFor is how long the models a program reported are reused before it is asked again.
	modelsFreshFor = time.Hour
	// versionFreshFor is how long a program's version is taken for the installed one before it is asked again.
	versionFreshFor = time.Hour
	// allowanceFreshFor is how long an Allowance a program reported is reused before it is asked again.
	allowanceFreshFor = time.Minute
)

// UsedUpUntil tells whether no group of limits is usable at the moment given, and the earliest moment one is again
// (zero when the program did not say). A group is usable while none of its limits is used up; a used-up limit counts
// until it resets.
func (a AllowanceVo) UsedUpUntil(now time.Time) (until time.Time, usedUp bool) {
	type groupState struct {
		blocked, unknown bool
		until            time.Time
	}
	groups := map[string]groupState{}
	for _, limit := range a.Limits {
		state := groups[limit.Group]
		switch {
		case limit.PercentLeft > 0:
		case limit.ResetsAt.IsZero():
			state.blocked, state.unknown = true, true
		case limit.ResetsAt.After(now):
			state.blocked = true
			if limit.ResetsAt.After(state.until) {
				state.until = limit.ResetsAt
			}
		}
		groups[limit.Group] = state
	}
	for _, state := range groups {
		if !state.blocked {
			return time.Time{}, false
		}
		if !state.unknown && (until.IsZero() || state.until.Before(until)) {
			until = state.until
		}
	}
	return until, len(groups) > 0
}

// ProgramReportDomain is what one Agent Program last told of its models and its Allowance, when, and what that means
// for an agent about to be started on it.
type ProgramReportDomain struct {
	kind AgentProgramKind

	models          []string
	modelsState     ModelsState
	modelsReason    string
	modelsLearnedAt time.Time

	allowance          AllowanceVo
	allowanceState     AllowanceState
	allowanceReason    string
	allowanceLearnedAt time.Time

	version          ProgramVersionVo
	versionLearnedAt time.Time
}

// NewProgramReportDomain is a program that has told nothing yet.
func NewProgramReportDomain(kind AgentProgramKind) ProgramReportDomain {
	return ProgramReportDomain{kind: kind, modelsState: ModelsStateNotListed, allowanceState: AllowanceStateUnknown}
}

// NeedsModels tells whether the program has to be asked for its models: nothing listed is held, or it is too old.
func (r ProgramReportDomain) NeedsModels(now time.Time) bool {
	return r.modelsState != ModelsStateListed || now.Sub(r.modelsLearnedAt) > modelsFreshFor
}

// NeedsAllowance tells whether the program has to be asked for its Allowance: none is held, or it is too old.
func (r ProgramReportDomain) NeedsAllowance(now time.Time) bool {
	return r.allowanceState != AllowanceStateKnown || now.Sub(r.allowanceLearnedAt) > allowanceFreshFor
}

// NeedsVersion tells whether the program has to be asked for its version: waking its agents depends on it, and it was not
// asked, or too long ago.
func (r ProgramReportDomain) NeedsVersion(now time.Time) bool {
	return r.kind.Capabilities().Wake.MinimumVersion != "" && (r.versionLearnedAt.IsZero() || now.Sub(r.versionLearnedAt) > versionFreshFor)
}

// WithVersion is the report after the program was asked for its version; one it did not tell is not known.
func (r ProgramReportDomain) WithVersion(version ProgramVersionVo, at time.Time) ProgramReportDomain {
	r.version, r.versionLearnedAt = version, at
	return r
}

// WakeOutlook tells whether agents on the program are woken, as far as its version is known.
func (r ProgramReportDomain) WakeOutlook() WakeOutlook {
	return r.kind.Capabilities().Wake.Outlook(r.version)
}

// WithModels is the report after the program answered with its models, or failed to.
func (r ProgramReportDomain) WithModels(models []string, failure error, at time.Time) ProgramReportDomain {
	r.models, r.modelsReason, r.modelsLearnedAt = slices.Clone(models), "", at
	switch {
	case errors.Is(failure, ErrNotReported):
		r.models, r.modelsState = nil, ModelsStateNotListed
	case failure != nil:
		r.models, r.modelsState, r.modelsReason = nil, ModelsStateFailed, r.reasonOf(failure)
	default:
		r.modelsState = ModelsStateListed
	}
	return r
}

// WithAllowance is the report after the program's Allowance was learned, or was asked for in vain. A program that has no
// command to tell keeps the figure learned another way, however old.
func (r ProgramReportDomain) WithAllowance(allowance AllowanceVo, failure error, at time.Time) ProgramReportDomain {
	switch {
	case errors.Is(failure, ErrNotReported):
		return r
	case failure != nil:
		r.allowance, r.allowanceState, r.allowanceReason = AllowanceVo{}, AllowanceStateFailed, r.reasonOf(failure)
	default:
		r.allowance, r.allowanceState, r.allowanceReason = allowance, AllowanceStateKnown, ""
	}
	r.allowanceLearnedAt = at
	return r
}

// reasonOf is a failure in the words the caller reads.
func (r ProgramReportDomain) reasonOf(failure error) string {
	if errors.Is(failure, context.DeadlineExceeded) {
		return r.kind.DisplayName() + " did not answer in time"
	}
	return failure.Error()
}

// Reminders is what whoever starts an agent on the program should know: that the program did not report the model
// named, and that its Allowance is used up. What is not known gives no reminder.
func (r ProgramReportDomain) Reminders(model string, now time.Time) []string {
	reminders := []string{}
	if model != "" && r.modelsState == ModelsStateListed && !slices.Contains(r.models, model) {
		reminders = append(reminders, fmt.Sprintf("%s did not report the model %s", r.kind.DisplayName(), model))
	}
	if until, usedUp := r.allowance.UsedUpUntil(now); usedUp {
		reminder := r.kind.DisplayName() + "'s allowance is used up"
		if !until.IsZero() {
			reminder += " until " + until.UTC().Format(time.RFC3339)
		}
		reminders = append(reminders, reminder)
	}
	return reminders
}

// ToDto shows the program with what it reported; the Developer's Allowed Models, when there are any, take the place of
// the models it reports.
func (r ProgramReportDomain) ToDto(program AgentProgramDto, allowedModels []string, now time.Time) ProgramReportDto {
	report := ProgramReportDto{
		AgentProgramDto: program,
		Models:          ModelsReportDto{State: r.modelsState, Reason: r.modelsReason, Names: slices.Clone(r.models)},
		Allowance:       AllowanceReportDto{State: r.allowanceState, Reason: r.allowanceReason, Limits: slices.Clone(r.allowance.Limits)},
	}
	report.Wake = r.WakeOutlook()
	if len(allowedModels) > 0 {
		report.Models = ModelsReportDto{State: ModelsStateLimited, Names: allowedModels}
	}
	if r.allowanceState == AllowanceStateKnown {
		report.Allowance.LearnedAgo = max(now.Sub(r.allowanceLearnedAt), 0)
	}
	return report
}

package agent

import (
	"slices"

	"github.com/CodeMachine0121/cajex/internal/authorization"
)

// RecordedAgentsDomain is a group of agents as they are recorded, in the order of their records.
type RecordedAgentsDomain struct {
	records []Agent
}

// NewRecordedAgentsDomain groups the records.
func NewRecordedAgentsDomain(records []Agent) RecordedAgentsDomain {
	return RecordedAgentsDomain{records: records}
}

// OnBoard are those on the Board, ended ones included.
func (r RecordedAgentsDomain) OnBoard(boardID string) RecordedAgentsDomain {
	members := []Agent{}
	for _, record := range r.records {
		if record.BoardID == boardID {
			members = append(members, record)
		}
	}
	return NewRecordedAgentsDomain(members)
}

// Below are those the given agent started, directly or through others.
func (r RecordedAgentsDomain) Below(agentID string) RecordedAgentsDomain {
	team := authorization.NewReachDomain(agentID, r.ToAgentNodes())
	below := []Agent{}
	for _, record := range r.records {
		if record.ID != agentID && team.IncludesAgent(record.ID) {
			below = append(below, record)
		}
	}
	return NewRecordedAgentsDomain(below)
}

// WorkingIn are those that start in the folder or in a folder inside it.
func (r RecordedAgentsDomain) WorkingIn(folder string) RecordedAgentsDomain {
	workers := []Agent{}
	for _, record := range r.records {
		if record.ToDomain().WorksIn(folder) {
			workers = append(workers, record)
		}
	}
	return NewRecordedAgentsDomain(workers)
}

// Unended are those that have not ended; waiting ones have not.
func (r RecordedAgentsDomain) Unended() RecordedAgentsDomain {
	unended := []Agent{}
	for _, record := range r.records {
		if record.ToDomain().IsActive() {
			unended = append(unended, record)
		}
	}
	return NewRecordedAgentsDomain(unended)
}

// Except are all but the given agent.
func (r RecordedAgentsDomain) Except(agentID string) RecordedAgentsDomain {
	others := slices.DeleteFunc(slices.Clone(r.records), func(record Agent) bool { return record.ID == agentID })
	return NewRecordedAgentsDomain(others)
}

// Includes reports whether the agent is one of them.
func (r RecordedAgentsDomain) Includes(agentID string) bool {
	return slices.ContainsFunc(r.records, func(record Agent) bool { return record.ID == agentID })
}

// AreWithin reports whether the reach covers every one of them. Nobody at all is covered only by a reach that covers
// everything, the Developer's.
func (r RecordedAgentsDomain) AreWithin(reach authorization.ReachDomain) bool {
	if len(r.records) == 0 {
		return reach.IncludesAgent("")
	}
	return !slices.ContainsFunc(r.records, func(record Agent) bool { return !reach.IncludesAgent(record.ID) })
}

// ToDtos turns them into the shape clients see.
func (r RecordedAgentsDomain) ToDtos() []AgentDto {
	dtos := make([]AgentDto, 0, len(r.records))
	for index := range r.records {
		dtos = append(dtos, r.records[index].ToDomain().ToDto())
	}
	return dtos
}

// ToAgentNodes turns them into the agent tree of the authorization guard.
func (r RecordedAgentsDomain) ToAgentNodes() []authorization.AgentNodeVo {
	nodes := make([]authorization.AgentNodeVo, 0, len(r.records))
	for index := range r.records {
		nodes = append(nodes, r.records[index].ToAgentNode())
	}
	return nodes
}

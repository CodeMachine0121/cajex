package agentprogram

import (
	"log/slog"
	"strings"
)

// AgentProgramUseCase answers which Agent Programs are installed and checks choices of program, model and Permission
// Level. Whether a program is installed is decided once, when it is created (the Daemon's start); it holds no other
// state, so it is safe to share.
type AgentProgramUseCase struct {
	catalog AgentProgramCatalogDomain
	locator IExecutableLocatorProxy
}

// NewAgentProgramUseCase finds each program: at the place the Developer gave, else under its usual names on PATH. A
// place with no program there leaves the program not installed and is warned about ("junie: no program at the place
// given"); every program not installed is logged.
func NewAgentProgramUseCase(settings AgentProgramSettingsDomain, locator IExecutableLocatorProxy) *AgentProgramUseCase {
	installed := map[AgentProgramKind]string{}
	for _, kind := range AgentProgramKinds {
		if place := settings.Place(kind); place != "" {
			if err := locator.Check(place); err != nil {
				slog.Warn(string(kind)+": no program at the place given", "place", place, "error", err)
				continue
			}
			installed[kind] = place
			continue
		}
		for _, name := range kind.Capabilities().UsualNames {
			if found, err := locator.Find(name); err == nil {
				installed[kind] = found
				break
			}
		}
		if _, found := installed[kind]; !found {
			slog.Info("agent program not installed", "program", kind)
		}
	}
	return &AgentProgramUseCase{catalog: NewAgentProgramCatalogDomain(settings, installed), locator: locator}
}

// Choose checks the choice (see AgentProgramCatalogDomain.Choose). A Root Agent's program named by its exact place is
// started from there when that place holds an executable program; a spawner may never name a place.
func (u *AgentProgramUseCase) Choose(dto ProgramChoiceDto) (ProgramLaunchVo, error) {
	named := strings.TrimSpace(dto.Program)
	if kind, found := NewAgentProgramKind(named); found && dto.Root && strings.ContainsRune(named, '/') {
		if err := u.locator.Check(named); err != nil {
			return ProgramLaunchVo{}, ErrProgramNotInstalled.Reworded(kind.DisplayName() + " is not installed at " + named)
		}
	}
	return u.catalog.Choose(dto)
}

// List is every supported Agent Program, in picker order, with whether it is installed.
func (u *AgentProgramUseCase) List() AgentProgramsDto {
	return u.catalog.Programs()
}

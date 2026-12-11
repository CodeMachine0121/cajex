package health

import "context"

// HealthUseCase answers health checks.
type HealthUseCase struct {
	version   string
	processID int
}

// NewHealthUseCase creates the use case reporting the program version and the Daemon's process.
func NewHealthUseCase(version string, processID int) *HealthUseCase {
	return &HealthUseCase{version: version, processID: processID}
}

// Check reports that the daemon is serving, with its version and process.
func (u *HealthUseCase) Check(_ context.Context) HealthDto {
	return HealthDto{Status: HealthStatusServing, Version: u.version, ProcessID: u.processID}
}

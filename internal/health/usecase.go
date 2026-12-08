package health

import "context"

// HealthUseCase answers health checks.
type HealthUseCase struct {
	version string
}

// NewHealthUseCase creates the use case reporting the given program version.
func NewHealthUseCase(version string) *HealthUseCase {
	return &HealthUseCase{version: version}
}

// Check reports that the daemon is serving, with its version.
func (u *HealthUseCase) Check(_ context.Context) HealthDto {
	return HealthDto{Status: HealthStatusServing, Version: u.version}
}

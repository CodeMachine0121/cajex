// Package health lets a client ask the daemon whether it is alive. It is the template every feature copies.
package health

// HealthStatus is the daemon's answer to "are you alive".
type HealthStatus string

// HealthStatusServing means the daemon is up and answering.
const HealthStatusServing HealthStatus = "serving"

// HealthDto is what the use case returns to the handler.
type HealthDto struct {
	Status  HealthStatus
	Version string
	// ProcessID is the answering Daemon's process.
	ProcessID int
}

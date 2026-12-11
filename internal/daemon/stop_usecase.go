package daemon

import "context"

// DaemonStopUseCase is the Daemon's side of a stop request: it begins the stop and answers at once.
type DaemonStopUseCase struct {
	requester IStopRequester
	processID int
}

// NewDaemonStopUseCase creates the use case for the Daemon running as processID.
func NewDaemonStopUseCase(requester IStopRequester, processID int) *DaemonStopUseCase {
	return &DaemonStopUseCase{requester: requester, processID: processID}
}

// Stop asks the Daemon to begin the same stop a terminate signal begins and returns its process id, so the caller can
// wait until it has ended.
func (u *DaemonStopUseCase) Stop(context.Context) DaemonStopDto {
	u.requester.RequestStop()
	return DaemonStopDto{ProcessID: u.processID}
}

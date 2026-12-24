package daemon

import (
	"context"
	"errors"
	"time"
)

// logRotateAtBytes is the size at which a start keeps the Daemon Log aside and begins a new one.
const logRotateAtBytes = 10 << 20

// DaemonControlUseCase starts and stops the Daemon of a Cajex Home from a client: the one way `cajex daemon start`,
// `cajex daemon stop` and `cajex tui` do it.
type DaemonControlUseCase struct {
	controlProxy IDaemonControlProxy
	processProxy IDetachedProcessProxy
	timing       ControlTimingVo
}

// NewDaemonControlUseCase creates the use case.
func NewDaemonControlUseCase(controlProxy IDaemonControlProxy, processProxy IDetachedProcessProxy, timing ControlTimingVo) *DaemonControlUseCase {
	return &DaemonControlUseCase{controlProxy: controlProxy, processProxy: processProxy, timing: timing}
}

// Start starts a Daemon in the background unless one already answers for the home, and returns once the new one
// answers a Health Check. A Daemon that ends first is a *DaemonExitedEarlyError; one that does not answer within the
// start limit is terminated (killed after the kill grace) and ErrDaemonStartTimedOut is returned. When another
// Daemon answers meanwhile (two starts at once), the started one is waited for until it ends (it lost the home) and
// the result is DaemonStartStatusAlreadyRunning.
func (u *DaemonControlUseCase) Start(ctx context.Context, request StartDaemonDto) (DaemonStartDto, error) {
	socketPath, logPath := request.Home.SocketPath(), request.Home.LogPath()
	_, err := u.controlProxy.Check(ctx, socketPath)
	if err == nil {
		return DaemonStartDto{Status: DaemonStartStatusAlreadyRunning, LogPath: logPath}, nil
	}
	if !errors.Is(err, ErrDaemonUnreachable) {
		return DaemonStartDto{}, err
	}
	started, err := u.processProxy.Start(DetachedLaunchVo{
		ProgramPath: request.ProgramPath, Arguments: request.Arguments, Environment: request.Environment,
		LogPath: logPath, RotatedLogPath: request.Home.RotatedLogPath(), RotateAtBytes: logRotateAtBytes,
	})
	if err != nil {
		return DaemonStartDto{}, err
	}
	startLimit := time.NewTimer(u.timing.StartLimit)
	defer startLimit.Stop()
	poll := time.NewTicker(u.timing.PollInterval)
	defer poll.Stop()
	alreadyRunning := DaemonStartDto{Status: DaemonStartStatusAlreadyRunning, LogPath: logPath}
	anotherAnswered := false
	for {
		answeringProcessID, err := u.controlProxy.Check(ctx, socketPath)
		if err == nil && answeringProcessID == started.ProcessID() {
			return DaemonStartDto{Status: DaemonStartStatusStarted, ProcessID: answeringProcessID, LogPath: logPath}, nil
		}
		anotherAnswered = anotherAnswered || err == nil
		select {
		case exitCode := <-started.Exited():
			if anotherAnswered {
				return alreadyRunning, nil
			}
			return DaemonStartDto{}, &DaemonExitedEarlyError{ExitCode: exitCode, Output: started.NewOutput()}
		case <-startLimit.C:
			started.Terminate()
			select {
			case <-started.Exited():
			case <-time.After(u.timing.KillGrace):
				started.Kill()
				<-started.Exited()
			}
			if anotherAnswered {
				return alreadyRunning, nil
			}
			return DaemonStartDto{}, ErrDaemonStartTimedOut
		case <-poll.C:
		}
	}
}

// Stop asks the home's Daemon to stop and returns once its process has ended. No Daemon answering is
// DaemonStopStatusNotRunning; a refusal and an answer that broke off pass through; a Daemon that does not end within the
// stop limit is ErrDaemonStopTimedOut, with its process id in the result.
func (u *DaemonControlUseCase) Stop(ctx context.Context, home HomeDomain) (DaemonStopResultDto, error) {
	processID, err := u.controlProxy.StopDaemon(ctx, home.SocketPath())
	if errors.Is(err, ErrDaemonUnreachable) {
		return DaemonStopResultDto{Status: DaemonStopStatusNotRunning}, nil
	}
	if err != nil {
		return DaemonStopResultDto{}, err
	}
	stopLimit := time.NewTimer(u.timing.StopLimit)
	defer stopLimit.Stop()
	poll := time.NewTicker(u.timing.PollInterval)
	defer poll.Stop()
	for u.processProxy.IsAlive(processID) {
		select {
		case <-stopLimit.C:
			return DaemonStopResultDto{ProcessID: processID}, ErrDaemonStopTimedOut
		case <-poll.C:
		}
	}
	return DaemonStopResultDto{Status: DaemonStopStatusStopped, ProcessID: processID}, nil
}

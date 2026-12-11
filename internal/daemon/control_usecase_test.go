package daemon

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/CodeMachine0121/cajex/internal/domainerror"
)

var testTiming = ControlTimingVo{StartLimit: 200 * time.Millisecond, StopLimit: 200 * time.Millisecond, KillGrace: 50 * time.Millisecond, PollInterval: 5 * time.Millisecond}

func exitedChannel(codes ...int) <-chan int {
	exited := make(chan int, len(codes))
	for _, code := range codes {
		exited <- code
	}
	return exited
}

func TestDaemonControlUseCase_Start(t *testing.T) {
	home := NewHomeDomain("/h", "", "")
	request := StartDaemonDto{Home: home, ProgramPath: "/bin/cajex", Arguments: []string{"daemon", "serve", "--home", "/h"}, Environment: []string{"A=1"}}
	expectedLaunch := DetachedLaunchVo{
		ProgramPath: "/bin/cajex", Arguments: []string{"daemon", "serve", "--home", "/h"}, Environment: []string{"A=1"},
		LogPath: "/h/daemon.log", RotatedLogPath: "/h/daemon.log.1", RotateAtBytes: 10 * 1024 * 1024,
	}
	refused := domainerror.New(domainerror.PermissionDenied, "refused")
	tests := []struct {
		name          string
		mockSetup     func(control *MockDaemonControlProxy, processes *MockDetachedProcessProxy, started *MockDetachedProcess)
		expected      DaemonStartDto
		expectedError error
		exitedEarly   *DaemonExitedEarlyError
	}{
		{
			name: "Success: a Daemon already answering is not started twice",
			mockSetup: func(control *MockDaemonControlProxy, _ *MockDetachedProcessProxy, _ *MockDetachedProcess) {
				control.On("Check", mock.Anything, "/h/cajex.sock").Return(nil).Once()
			},
			expected: DaemonStartDto{Status: DaemonStartStatusAlreadyRunning, LogPath: "/h/daemon.log"},
		},
		{
			name: "Success: a new Daemon is started detached and returned once it answers",
			mockSetup: func(control *MockDaemonControlProxy, processes *MockDetachedProcessProxy, started *MockDetachedProcess) {
				control.On("Check", mock.Anything, "/h/cajex.sock").Return(ErrDaemonUnreachable).Twice()
				control.On("Check", mock.Anything, "/h/cajex.sock").Return(nil).Once()
				processes.On("Start", expectedLaunch).Return(started, nil)
				started.On("Exited").Return(exitedChannel())
				started.On("ProcessID").Return(4242)
			},
			expected: DaemonStartDto{Status: DaemonStartStatusStarted, ProcessID: 4242, LogPath: "/h/daemon.log"},
		},
		{
			name: "Fail: a Daemon that ends before answering reports its exit code and its own output",
			mockSetup: func(control *MockDaemonControlProxy, processes *MockDetachedProcessProxy, started *MockDetachedProcess) {
				control.On("Check", mock.Anything, "/h/cajex.sock").Return(ErrDaemonUnreachable)
				processes.On("Start", expectedLaunch).Return(started, nil)
				started.On("Exited").Return(exitedChannel(1))
				started.On("NewOutput").Return("cajex daemon: open record store\n")
			},
			exitedEarly: &DaemonExitedEarlyError{ExitCode: 1, Output: "cajex daemon: open record store\n"},
		},
		{
			name: "Fail: a Daemon that does not answer in time is terminated",
			mockSetup: func(control *MockDaemonControlProxy, processes *MockDetachedProcessProxy, started *MockDetachedProcess) {
				control.On("Check", mock.Anything, "/h/cajex.sock").Return(ErrDaemonUnreachable)
				processes.On("Start", expectedLaunch).Return(started, nil)
				exited := make(chan int, 1)
				started.On("Exited").Return((<-chan int)(exited))
				started.On("Terminate").Run(func(mock.Arguments) { exited <- 143 }).Once()
			},
			expectedError: ErrDaemonStartTimedOut,
		},
		{
			name: "Fail: a Daemon that ignores the terminate is killed after the grace",
			mockSetup: func(control *MockDaemonControlProxy, processes *MockDetachedProcessProxy, started *MockDetachedProcess) {
				control.On("Check", mock.Anything, "/h/cajex.sock").Return(ErrDaemonUnreachable)
				processes.On("Start", expectedLaunch).Return(started, nil)
				exited := make(chan int, 1)
				started.On("Exited").Return((<-chan int)(exited))
				started.On("Terminate").Once()
				started.On("Kill").Run(func(mock.Arguments) { exited <- 137 }).Once()
			},
			expectedError: ErrDaemonStartTimedOut,
		},
		{
			name: "Fail: a program that cannot be started is reported",
			mockSetup: func(control *MockDaemonControlProxy, processes *MockDetachedProcessProxy, _ *MockDetachedProcess) {
				control.On("Check", mock.Anything, "/h/cajex.sock").Return(ErrDaemonUnreachable).Once()
				processes.On("Start", expectedLaunch).Return(nil, errors.New("cannot open the log"))
			},
			expectedError: errors.New("cannot open the log"),
		},
		{
			name: "Fail: an answer that is not a Health Check is reported, nothing is started",
			mockSetup: func(control *MockDaemonControlProxy, _ *MockDetachedProcessProxy, _ *MockDetachedProcess) {
				control.On("Check", mock.Anything, "/h/cajex.sock").Return(refused).Once()
			},
			expectedError: refused,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			control, processes, started := new(MockDaemonControlProxy), new(MockDetachedProcessProxy), new(MockDetachedProcess)
			tt.mockSetup(control, processes, started)
			useCase := NewDaemonControlUseCase(control, processes, testTiming)

			result, err := useCase.Start(context.Background(), request)

			switch {
			case tt.exitedEarly != nil:
				var exitedEarly *DaemonExitedEarlyError
				require.ErrorAs(t, err, &exitedEarly)
				assert.Equal(t, tt.exitedEarly, exitedEarly)
				assert.EqualError(t, err, "the daemon did not start (exit 1)")
			case tt.expectedError != nil:
				assert.EqualError(t, err, tt.expectedError.Error())
			default:
				require.NoError(t, err)
				assert.Equal(t, tt.expected, result)
			}
			control.AssertExpectations(t)
			processes.AssertExpectations(t)
			started.AssertExpectations(t)
		})
	}
}

func TestDaemonControlUseCase_Stop(t *testing.T) {
	home := NewHomeDomain("/h", "", "")
	refused := domainerror.New(domainerror.PermissionDenied, "this action is for the Developer only")
	tests := []struct {
		name          string
		mockSetup     func(control *MockDaemonControlProxy, processes *MockDetachedProcessProxy)
		expected      DaemonStopResultDto
		expectedError error
	}{
		{
			name: "Success: the Daemon is asked to stop and the stop returns once its process has ended",
			mockSetup: func(control *MockDaemonControlProxy, processes *MockDetachedProcessProxy) {
				control.On("StopDaemon", mock.Anything, "/h/cajex.sock").Return(4242, nil)
				processes.On("Alive", 4242).Return(true).Twice()
				processes.On("Alive", 4242).Return(false).Once()
			},
			expected: DaemonStopResultDto{Status: DaemonStopStatusStopped, ProcessID: 4242},
		},
		{
			name: "Success: no Daemon answering is not running",
			mockSetup: func(control *MockDaemonControlProxy, _ *MockDetachedProcessProxy) {
				control.On("StopDaemon", mock.Anything, "/h/cajex.sock").Return(0, ErrDaemonUnreachable)
			},
			expected: DaemonStopResultDto{Status: DaemonStopStatusNotRunning},
		},
		{
			name: "Fail: a refusal passes through",
			mockSetup: func(control *MockDaemonControlProxy, _ *MockDetachedProcessProxy) {
				control.On("StopDaemon", mock.Anything, "/h/cajex.sock").Return(0, refused)
			},
			expectedError: refused,
		},
		{
			name: "Fail: a Daemon that does not end in time is reported with its process id",
			mockSetup: func(control *MockDaemonControlProxy, processes *MockDetachedProcessProxy) {
				control.On("StopDaemon", mock.Anything, "/h/cajex.sock").Return(4242, nil)
				processes.On("Alive", 4242).Return(true)
			},
			expected:      DaemonStopResultDto{ProcessID: 4242},
			expectedError: ErrDaemonStopTimedOut,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			control, processes := new(MockDaemonControlProxy), new(MockDetachedProcessProxy)
			tt.mockSetup(control, processes)
			useCase := NewDaemonControlUseCase(control, processes, testTiming)

			result, err := useCase.Stop(context.Background(), home)

			if tt.expectedError != nil {
				assert.ErrorIs(t, err, tt.expectedError)
			} else {
				assert.NoError(t, err)
			}
			assert.Equal(t, tt.expected, result)
			control.AssertExpectations(t)
			processes.AssertExpectations(t)
		})
	}
}

package attach

import (
	"context"
	"errors"
	"io"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

var errBoom = errors.New("boom")

// session is one attach run's doubles. keys are the keystroke chunks the Developer types, after which typing blocks.
type session struct {
	terminal *MockTerminalProxy
	sessions *MockAgentSessionProxy
	stream   *MockOutputStream
	resizes  chan TerminalSizeVo
	restored atomic.Int32
	release  chan struct{}
}

func newSession(t *testing.T, keys ...string) *session {
	t.Helper()
	s := &session{
		terminal: new(MockTerminalProxy),
		sessions: new(MockAgentSessionProxy),
		stream:   new(MockOutputStream),
		resizes:  make(chan TerminalSizeVo, 4),
		release:  make(chan struct{}),
	}
	t.Cleanup(func() { close(s.release) })
	s.terminal.On("IsTerminal").Return(true)
	s.terminal.On("MakeRaw").Return(func() error { s.restored.Add(1); return nil }, nil)
	s.terminal.On("Size").Return(TerminalSizeVo{Columns: 100, Rows: 30}, nil)
	s.terminal.On("Resizes", mock.Anything).Return((<-chan TerminalSizeVo)(s.resizes))
	s.terminal.On("Write", mock.Anything).Return(0, nil).Maybe()
	for _, chunk := range keys {
		s.terminal.On("Read", mock.Anything).Run(func(args mock.Arguments) {
			copy(args.Get(0).([]byte), chunk)
		}).Return(len(chunk), nil).Once()
	}
	s.terminal.On("Read", mock.Anything).Run(func(mock.Arguments) { <-s.release }).Return(0, io.EOF).Maybe()
	s.sessions.On("Watch", mock.Anything, "agent-1").Return(s.stream, nil)
	s.stream.On("Close").Return(nil)
	return s
}

// outputBlocksUntilClosed makes the agent's output silent until attach closes the stream.
func (s *session) outputBlocksUntilClosed() {
	closed := make(chan struct{})
	s.stream.ExpectedCalls = nil
	s.stream.On("Receive").Run(func(mock.Arguments) { <-closed }).Return(nil, io.EOF).Maybe()
	s.stream.On("Close").Run(func(mock.Arguments) { close(closed) }).Return(nil)
}

func (s *session) attach(ctx context.Context) (AttachResultDto, error) {
	return NewAttachUseCase(s.terminal, s.sessions).Attach(ctx, AttachDto{AgentID: "agent-1"})
}

func running() AgentStateDto { return AgentStateDto{} }

func TestAttachUseCase_Refusals(t *testing.T) {
	t.Run("input that is not a terminal is refused before anything else", func(t *testing.T) {
		terminal, sessions := new(MockTerminalProxy), new(MockAgentSessionProxy)
		terminal.On("IsTerminal").Return(false)

		_, err := NewAttachUseCase(terminal, sessions).Attach(context.Background(), AttachDto{AgentID: "agent-1"})

		assert.ErrorIs(t, err, ErrNotATerminal)
		sessions.AssertNotCalled(t, "Describe", mock.Anything, mock.Anything)
	})
	for _, tt := range []struct {
		name string
		err  error
	}{
		{name: "an unknown agent is refused before raw mode", err: ErrAgentNotFound},
		{name: "an unreachable daemon is refused before raw mode", err: ErrDaemonUnreachable},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := newSession(t)
			s.sessions.On("Describe", mock.Anything, "agent-1").Return(nil, tt.err)

			_, err := s.attach(context.Background())

			assert.ErrorIs(t, err, tt.err)
			s.terminal.AssertNotCalled(t, "MakeRaw")
		})
	}
	t.Run("a terminal that cannot go raw is refused", func(t *testing.T) {
		s := newSession(t)
		s.terminal.ExpectedCalls = nil
		s.terminal.On("IsTerminal").Return(true)
		s.terminal.On("MakeRaw").Return(nil, errBoom)
		s.sessions.On("Describe", mock.Anything, "agent-1").Return(running(), nil)

		_, err := s.attach(context.Background())

		assert.ErrorIs(t, err, errBoom)
		s.sessions.AssertNotCalled(t, "Watch", mock.Anything, mock.Anything)
	})
	t.Run("a failing watch restores the terminal", func(t *testing.T) {
		s := newSession(t)
		s.sessions.ExpectedCalls = nil
		s.sessions.On("Describe", mock.Anything, "agent-1").Return(running(), nil)
		s.sessions.On("Watch", mock.Anything, "agent-1").Return(nil, ErrAgentNotFound)

		_, err := s.attach(context.Background())

		assert.ErrorIs(t, err, ErrAgentNotFound)
		assert.Equal(t, int32(1), s.restored.Load())
	})
	t.Run("a window of unknown size restores the terminal", func(t *testing.T) {
		s := newSession(t)
		s.terminal.ExpectedCalls = nil
		s.terminal.On("IsTerminal").Return(true)
		s.terminal.On("MakeRaw").Return(func() error { s.restored.Add(1); return nil }, nil)
		s.terminal.On("Size").Return(nil, errBoom)
		s.sessions.On("Describe", mock.Anything, "agent-1").Return(running(), nil)

		_, err := s.attach(context.Background())

		assert.ErrorIs(t, err, errBoom)
		assert.Equal(t, int32(1), s.restored.Load())
	})
	t.Run("a failing first resize restores the terminal", func(t *testing.T) {
		s := newSession(t)
		s.sessions.On("Describe", mock.Anything, "agent-1").Return(running(), nil)
		s.sessions.On("Resize", mock.Anything, "agent-1", TerminalSizeVo{Columns: 100, Rows: 30}).Return(errBoom)

		_, err := s.attach(context.Background())

		assert.ErrorIs(t, err, errBoom)
		assert.Equal(t, int32(1), s.restored.Load())
	})
}

func TestAttachUseCase_Detach(t *testing.T) {
	t.Run("ctrl+] ends attach, forwards what came before it and leaves the agent running", func(t *testing.T) {
		s := newSession(t, "hello\r", "ab\x1dcd")
		s.outputBlocksUntilClosed()
		s.sessions.On("Describe", mock.Anything, "agent-1").Return(running(), nil)
		s.sessions.On("Resize", mock.Anything, "agent-1", TerminalSizeVo{Columns: 100, Rows: 30}).Return(nil)
		s.sessions.On("SendInput", mock.Anything, "agent-1", []byte("hello\r")).Return(nil)
		s.sessions.On("SendInput", mock.Anything, "agent-1", []byte("ab")).Return(nil)

		result, err := s.attach(context.Background())

		require.NoError(t, err)
		assert.Equal(t, AttachResultDto{Ending: AttachEndingDetached}, result)
		assert.Equal(t, int32(1), s.restored.Load())
		s.sessions.AssertExpectations(t)
		s.sessions.AssertNotCalled(t, "SendInput", mock.Anything, "agent-1", []byte("cd"))
		s.stream.AssertCalled(t, "Close")
	})
	t.Run("ctrl+] in the kitty form arriving in two reads ends attach without reaching the agent", func(t *testing.T) {
		s := newSession(t, "\x1b[93;", "5u")
		s.outputBlocksUntilClosed()
		s.sessions.On("Describe", mock.Anything, "agent-1").Return(running(), nil)
		s.sessions.On("Resize", mock.Anything, "agent-1", mock.Anything).Return(nil)

		result, err := s.attach(context.Background())

		require.NoError(t, err)
		assert.Equal(t, AttachEndingDetached, result.Ending)
		s.sessions.AssertNotCalled(t, "SendInput", mock.Anything, mock.Anything, mock.Anything)
	})
	t.Run("keystrokes for an agent that just exited are dropped silently", func(t *testing.T) {
		s := newSession(t, "x", "\x1d")
		s.outputBlocksUntilClosed()
		s.sessions.On("Describe", mock.Anything, "agent-1").Return(running(), nil)
		s.sessions.On("Resize", mock.Anything, "agent-1", mock.Anything).Return(nil)
		s.sessions.On("SendInput", mock.Anything, "agent-1", []byte("x")).Return(ErrAgentNotRunning)

		result, err := s.attach(context.Background())

		require.NoError(t, err)
		assert.Equal(t, AttachEndingDetached, result.Ending)
	})
	t.Run("a resized window resizes the agent", func(t *testing.T) {
		s := newSession(t)
		s.outputBlocksUntilClosed()
		resized := make(chan struct{})
		s.sessions.On("Describe", mock.Anything, "agent-1").Return(running(), nil)
		s.sessions.On("Resize", mock.Anything, "agent-1", TerminalSizeVo{Columns: 100, Rows: 30}).Return(nil)
		s.sessions.On("Resize", mock.Anything, "agent-1", TerminalSizeVo{Columns: 120, Rows: 40}).Run(func(mock.Arguments) { close(resized) }).Return(nil)
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		go func() {
			s.resizes <- TerminalSizeVo{Columns: 120, Rows: 40}
			<-resized
			cancel()
		}()

		result, err := s.attach(ctx)

		require.NoError(t, err)
		assert.Equal(t, AttachEndingInterrupted, result.Ending)
		s.sessions.AssertCalled(t, "Resize", mock.Anything, "agent-1", TerminalSizeVo{Columns: 120, Rows: 40})
	})
	t.Run("a first resize for an agent that is no longer running is ignored", func(t *testing.T) {
		s := newSession(t, "\x1d")
		s.outputBlocksUntilClosed()
		s.sessions.On("Describe", mock.Anything, "agent-1").Return(running(), nil)
		s.sessions.On("Resize", mock.Anything, "agent-1", mock.Anything).Return(ErrAgentNotRunning)

		result, err := s.attach(context.Background())

		require.NoError(t, err)
		assert.Equal(t, AttachEndingDetached, result.Ending)
	})
}

func TestAttachUseCase_AgentOutput(t *testing.T) {
	exitCode := 3
	t.Run("the output is shown and an exit ends attach with the exit code", func(t *testing.T) {
		s := newSession(t)
		s.stream.On("Receive").Return([]byte("ready\r\n"), nil).Once()
		s.stream.On("Receive").Return(nil, io.EOF).Once()
		s.sessions.On("Describe", mock.Anything, "agent-1").Return(running(), nil).Once()
		s.sessions.On("Describe", mock.Anything, "agent-1").Return(AgentStateDto{Exited: true, ExitCode: &exitCode}, nil).Once()
		s.sessions.On("Resize", mock.Anything, "agent-1", mock.Anything).Return(nil)

		result, err := s.attach(context.Background())

		require.NoError(t, err)
		assert.Equal(t, AttachResultDto{Ending: AttachEndingAgentExited, ExitCode: &exitCode}, result)
		assert.Equal(t, int32(1), s.restored.Load())
		s.terminal.AssertCalled(t, "Write", []byte("ready\r\n"))
	})
	t.Run("an agent that exited earlier shows its output, is not resized and ends at once", func(t *testing.T) {
		s := newSession(t)
		s.stream.On("Receive").Return([]byte("bye"), nil).Once()
		s.stream.On("Receive").Return(nil, io.EOF).Once()
		s.sessions.On("Describe", mock.Anything, "agent-1").Return(AgentStateDto{Exited: true, ExitCode: &exitCode}, nil)

		result, err := s.attach(context.Background())

		require.NoError(t, err)
		assert.Equal(t, AttachEndingAgentExited, result.Ending)
		s.sessions.AssertNotCalled(t, "Resize", mock.Anything, mock.Anything, mock.Anything)
		s.terminal.AssertCalled(t, "Write", []byte("bye"))
	})
	t.Run("an exit without a known code ends without one", func(t *testing.T) {
		s := newSession(t)
		s.stream.On("Receive").Return(nil, io.EOF)
		s.sessions.On("Describe", mock.Anything, "agent-1").Return(AgentStateDto{Exited: true}, nil)

		result, err := s.attach(context.Background())

		require.NoError(t, err)
		assert.Equal(t, AttachResultDto{Ending: AttachEndingAgentExited}, result)
	})
	t.Run("a lost daemon ends attach with a lost connection and restores the terminal", func(t *testing.T) {
		s := newSession(t)
		s.stream.On("Receive").Return(nil, errBoom)
		s.sessions.On("Describe", mock.Anything, "agent-1").Return(running(), nil)
		s.sessions.On("Resize", mock.Anything, "agent-1", mock.Anything).Return(nil)

		_, err := s.attach(context.Background())

		assert.ErrorIs(t, err, ErrConnectionLost)
		assert.Equal(t, int32(1), s.restored.Load())
	})
	t.Run("a terminal that cannot show output ends attach with a local error, not a lost connection", func(t *testing.T) {
		s := newSession(t)
		s.terminal.ExpectedCalls = nil
		s.terminal.On("IsTerminal").Return(true)
		s.terminal.On("MakeRaw").Return(func() error { s.restored.Add(1); return nil }, nil)
		s.terminal.On("Size").Return(TerminalSizeVo{Columns: 1, Rows: 1}, nil)
		s.terminal.On("Resizes", mock.Anything).Return((<-chan TerminalSizeVo)(s.resizes))
		s.terminal.On("Read", mock.Anything).Run(func(mock.Arguments) { <-s.release }).Return(0, io.EOF).Maybe()
		s.terminal.On("Write", mock.Anything).Return(0, errBoom)
		s.stream.On("Receive").Return([]byte("x"), nil)
		s.sessions.On("Describe", mock.Anything, "agent-1").Return(running(), nil)
		s.sessions.On("Resize", mock.Anything, "agent-1", mock.Anything).Return(nil)

		_, err := s.attach(context.Background())

		assert.ErrorIs(t, err, ErrTerminalWriteFailed)
		assert.NotErrorIs(t, err, ErrConnectionLost)
	})
	t.Run("a failing look at the agent after its output ended is reported", func(t *testing.T) {
		s := newSession(t)
		s.stream.On("Receive").Return(nil, io.EOF)
		s.sessions.On("Describe", mock.Anything, "agent-1").Return(running(), nil).Once()
		s.sessions.On("Describe", mock.Anything, "agent-1").Return(nil, ErrDaemonUnreachable).Once()
		s.sessions.On("Resize", mock.Anything, "agent-1", mock.Anything).Return(nil)

		_, err := s.attach(context.Background())

		assert.ErrorIs(t, err, ErrDaemonUnreachable)
	})
}

func TestAttachUseCase_Interrupted(t *testing.T) {
	for _, tt := range []struct {
		name         string
		streamEndsAs error
	}{
		{name: "being told to quit leaves the agent running and restores the terminal", streamEndsAs: io.EOF},
		{name: "a stream that ends because attach was told to quit is not a lost connection", streamEndsAs: context.Canceled},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := newSession(t)
			started := make(chan struct{})
			var once sync.Once
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			s.stream.On("Receive").Run(func(mock.Arguments) {
				once.Do(func() { close(started) })
				<-ctx.Done()
			}).Return(nil, tt.streamEndsAs).Maybe()
			s.sessions.On("Describe", mock.Anything, "agent-1").Return(running(), nil)
			s.sessions.On("Resize", mock.Anything, "agent-1", mock.Anything).Return(nil)
			go func() { <-started; cancel() }()

			result, err := s.attach(ctx)

			require.NoError(t, err)
			assert.Equal(t, AttachResultDto{Ending: AttachEndingInterrupted}, result)
			assert.Equal(t, int32(1), s.restored.Load())
		})
	}
}

func TestAttachUseCase_DoesNotWaitForever(t *testing.T) {
	s := newSession(t, "\x1d")
	s.outputBlocksUntilClosed()
	s.sessions.On("Describe", mock.Anything, "agent-1").Return(running(), nil)
	s.sessions.On("Resize", mock.Anything, "agent-1", mock.Anything).Return(nil)
	finished := make(chan struct{})

	go func() { _, _ = s.attach(context.Background()); close(finished) }()

	select {
	case <-finished:
	case <-time.After(5 * time.Second):
		t.Fatal("attach did not end on the detach key")
	}
}

func TestAttachUseCase_QuitWhileTheStreamFails(t *testing.T) {
	// Being told to quit cancels the stream, which then fails; the select may see either first, so repeat.
	for range 50 {
		s := newSession(t)
		ctx, cancel := context.WithCancel(context.Background())
		s.stream.On("Receive").Run(func(mock.Arguments) { cancel() }).Return(nil, context.Canceled)
		s.sessions.On("Describe", mock.Anything, "agent-1").Return(running(), nil)
		s.sessions.On("Resize", mock.Anything, "agent-1", mock.Anything).Return(nil)

		result, err := s.attach(ctx)

		require.NoError(t, err)
		require.Equal(t, AttachEndingInterrupted, result.Ending)
	}
}

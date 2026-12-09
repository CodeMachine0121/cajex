package screen

import (
	"errors"
	"fmt"
	"io"
	"slices"
	"sync"
	"sync/atomic"

	tea "charm.land/bubbletea/v2"
)

const (
	inputReadSize = 4096
	// inputBatchLimit is the most input one call of the sink carries: input already waiting is sent together, so a
	// large paste costs a few calls instead of one per read.
	inputBatchLimit = 64 * 1024
	// inputPendingLimit is how much input may wait for a slow Daemon. The emulator's input pipe is synchronous and is
	// written from the window's update loop, so the reader never waits for the Daemon (that would freeze the window);
	// input past this much is not queued but counted as unsent and reported.
	inputPendingLimit = 16 * 1024 * 1024
)

// InputFailedMsg says that input typed into a screen did not reach its program: the sink refused it (the agent ended,
// the Daemon went away). Unsent counts the bytes of that input and of the input that was waiting behind it, which is
// dropped with it rather than sent after a gap.
type InputFailedMsg struct {
	Screen *TerminalScreenDomain
	Err    error
	Unsent int
}

// Text tells the Developer what was lost, naming the terminal.
func (m InputFailedMsg) Text(name string) string {
	unit := "bytes"
	if m.Unsent == 1 {
		unit = "byte"
	}
	return fmt.Sprintf("%s did not get %d %s of input: %v", name, m.Unsent, unit, m.Err)
}

// inputDelivery carries what the emulator says back (typed keys, pastes, answers to the program's terminal queries) to
// the sink, in order and from one goroutine, and remembers what failed until the page asks. The emulator's reader only
// ever appends to the pending input, so typing never waits for the Daemon.
type inputDelivery struct {
	sink atomic.Pointer[func([]byte) error]

	pendingLock sync.Mutex
	pending     []byte
	sourceDone  bool
	// overflowing is set once input did not fit: everything after it is counted too until the pending input drained,
	// so the program never gets later input after a gap (a paste's end without its middle).
	overflowing bool
	arrived     *sync.Cond

	failureLock sync.Mutex
	failure     *InputFailedMsg
	// failed is signalled when a failure is waiting; closed ends the wait for good.
	failed    chan struct{}
	closed    chan struct{}
	closeOnce sync.Once
}

// errInputOverflow is why input that did not fit behind a slow Daemon was not sent.
var errInputOverflow = errors.New("too much input is waiting for the daemon")

func newInputDelivery() *inputDelivery {
	delivery := &inputDelivery{failed: make(chan struct{}, 1), closed: make(chan struct{})}
	delivery.arrived = sync.NewCond(&delivery.pendingLock)
	return delivery
}

// start reads the emulator's input until it is closed and delivers it; owner is the screen failures are reported for.
func (d *inputDelivery) start(source io.Reader, owner *TerminalScreenDomain) {
	go func() {
		buffer := make([]byte, inputReadSize)
		for {
			count, err := source.Read(buffer)
			if count > 0 {
				d.enqueue(owner, buffer[:count])
			}
			if err != nil {
				d.pendingLock.Lock()
				d.sourceDone = true
				d.pendingLock.Unlock()
				d.arrived.Signal()
				return
			}
		}
	}()
	go d.deliver(owner)
}

// enqueue adds input behind what is waiting; input that does not fit, and all input after it until the pending input
// drained, is counted and reported instead.
func (d *inputDelivery) enqueue(owner *TerminalScreenDomain, data []byte) {
	d.pendingLock.Lock()
	if d.overflowing || len(d.pending)+len(data) > inputPendingLimit {
		d.overflowing = true
		d.pendingLock.Unlock()
		d.fail(owner, errInputOverflow, len(data))
		return
	}
	d.pending = append(d.pending, data...)
	d.pendingLock.Unlock()
	d.arrived.Signal()
}

// deliver sends the pending input in batches until the source is done; after a failure the input that was already
// waiting is dropped with it and counted, so the program never gets later input after a gap it does not know of.
func (d *inputDelivery) deliver(owner *TerminalScreenDomain) {
	for {
		batch, open := d.take()
		if !open {
			return
		}
		send := d.sink.Load()
		if send == nil {
			continue
		}
		if err := (*send)(batch); err != nil {
			d.fail(owner, err, len(batch)+d.drop())
		}
	}
}

// take waits for input and takes up to one batch of it; false once the source is done and nothing waits.
func (d *inputDelivery) take() ([]byte, bool) {
	d.pendingLock.Lock()
	defer d.pendingLock.Unlock()
	for len(d.pending) == 0 {
		d.overflowing = false
		if d.sourceDone {
			return nil, false
		}
		d.arrived.Wait()
	}
	size := min(len(d.pending), inputBatchLimit)
	batch := slices.Clone(d.pending[:size])
	d.pending = d.pending[size:]
	return batch, true
}

// drop discards the input that is waiting now and says how many bytes it was.
func (d *inputDelivery) drop() int {
	d.pendingLock.Lock()
	defer d.pendingLock.Unlock()
	dropped := len(d.pending)
	d.pending = nil
	d.overflowing = false
	return dropped
}

// fail records a failure, adding to one the page has not heard of yet.
func (d *inputDelivery) fail(owner *TerminalScreenDomain, err error, unsent int) {
	d.failureLock.Lock()
	if d.failure == nil {
		d.failure = &InputFailedMsg{Screen: owner, Err: err}
	}
	d.failure.Unsent += unsent
	d.failureLock.Unlock()
	select {
	case d.failed <- struct{}{}:
	default:
	}
}

// nextFailure waits for the next failure; nil once the screen is closed.
func (d *inputDelivery) nextFailure() tea.Msg {
	for {
		select {
		case <-d.failed:
		case <-d.closed:
			return nil
		}
		d.failureLock.Lock()
		failure := d.failure
		d.failure = nil
		d.failureLock.Unlock()
		if failure != nil {
			return *failure
		}
	}
}

func (d *inputDelivery) close() {
	d.closeOnce.Do(func() { close(d.closed) })
}

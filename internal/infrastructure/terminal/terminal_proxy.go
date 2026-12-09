// Package terminal reaches the Developer's own terminal through the process's standard input and output.
package terminal

import (
	"context"
	"os"
	"os/signal"
	"sync"
	"syscall"

	"golang.org/x/term"

	"github.com/CodeMachine0121/cajex/internal/attach"
)

// TerminalProxy implements attach.ITerminalProxy over an input and an output file.
type TerminalProxy struct {
	input  *os.File
	output *os.File
}

// NewTerminalProxy wraps the files the Developer types into and reads from.
func NewTerminalProxy(input, output *os.File) *TerminalProxy {
	return &TerminalProxy{input: input, output: output}
}

// IsTerminal reports whether the input is a terminal.
func (p *TerminalProxy) IsTerminal() bool {
	return term.IsTerminal(int(p.input.Fd()))
}

// keyboardModeReset pops every kitty keyboard protocol flag and turns xterm modifyOtherKeys off, so an agent that
// switched the terminal into an enhanced keyboard mode cannot leave it that way.
const keyboardModeReset = "\x1b[<99u\x1b[>4;0m"

// MakeRaw passes every key to the program untouched, ctrl+c included. The returned restore resets the terminal's
// keyboard mode and puts the terminal back exactly once, however often it is called.
func (p *TerminalProxy) MakeRaw() (func() error, error) {
	original, err := term.MakeRaw(int(p.input.Fd()))
	if err != nil {
		return nil, err
	}
	var once sync.Once
	var restoreErr error
	return func() error {
		once.Do(func() {
			_, _ = p.output.WriteString(keyboardModeReset)
			restoreErr = term.Restore(int(p.input.Fd()), original)
		})
		return restoreErr
	}, nil
}

// Size is the window size of the terminal.
func (p *TerminalProxy) Size() (attach.TerminalSizeVo, error) {
	columns, rows, err := term.GetSize(int(p.input.Fd()))
	if err != nil {
		return attach.TerminalSizeVo{}, err
	}
	return attach.TerminalSizeVo{Columns: uint16(columns), Rows: uint16(rows)}, nil
}

// Resizes sends the new size every time the window changes, until the context ends.
func (p *TerminalProxy) Resizes(ctx context.Context) <-chan attach.TerminalSizeVo {
	resizes := make(chan attach.TerminalSizeVo)
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, syscall.SIGWINCH)
	go func() {
		defer close(resizes)
		defer signal.Stop(signals)
		for {
			select {
			case <-ctx.Done():
				return
			case <-signals:
				size, err := p.Size()
				if err != nil {
					continue
				}
				select {
				case resizes <- size:
				case <-ctx.Done():
					return
				}
			}
		}
	}()
	return resizes
}

// Read reads what the Developer types.
func (p *TerminalProxy) Read(buffer []byte) (int, error) {
	return p.input.Read(buffer)
}

// Write shows output on the terminal.
func (p *TerminalProxy) Write(data []byte) (int, error) {
	return p.output.Write(data)
}

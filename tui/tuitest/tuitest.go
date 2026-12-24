// Package tuitest drives Bubble Tea models and pages in tests: keys as a terminal sends them, and the messages a
// command produces.
package tuitest

import (
	"reflect"
	"sync"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/CodeMachine0121/cajex/tui/canvas"
)

// patience is how long a command may take before MessagesOf looks whether it waits (a tick, an open stream) or works.
const patience = raceSlowdown * 100 * time.Millisecond

// hangLimit only guards against a command that neither answers nor waits.
const hangLimit = 2 * time.Minute

// MessagesOf runs a command and returns what it produced, flattening batches. Commands that wait (ticks, open streams)
// are dropped; one that works is waited for, however busy the machine is.
func MessagesOf(cmd tea.Cmd) []tea.Msg { return collect(cmd, nil) }

// MessagesNowOrLater is MessagesOf for a test that also wants what waiting commands produce: they keep running, and
// what they produce goes to late when they finish (dropped when late is full).
func MessagesNowOrLater(cmd tea.Cmd, late chan<- tea.Msg) []tea.Msg { return collect(cmd, late) }

func collect(cmd tea.Cmd, late chan<- tea.Msg) []tea.Msg {
	if cmd == nil {
		return nil
	}
	produced, started := make(chan tea.Msg, 1), make(chan goroutineVo, 1)
	go func() {
		started <- newGoroutineVo()
		produced <- cmd()
	}()
	worker, hangs := <-started, time.After(hangLimit)
	for {
		select {
		case msg := <-produced:
			return flatten(msg, late)
		case <-hangs:
			panic("a command neither answered nor waited for " + hangLimit.String())
		case <-time.After(patience):
		}
		if worker.IsWaiting() {
			break
		}
	}
	if late != nil {
		go func() {
			for _, msg := range flatten(<-produced, late) {
				select {
				case late <- msg:
				default:
				}
			}
		}()
	}
	return nil
}

// flatten runs the commands of a batch side by side and gathers what they produced; any other message is itself.
func flatten(msg tea.Msg, late chan<- tea.Msg) []tea.Msg {
	batch, isBatch := msg.(tea.BatchMsg)
	if !isBatch {
		if msg == nil {
			return nil
		}
		return []tea.Msg{msg}
	}
	var collected []tea.Msg
	var lock sync.Mutex
	var group sync.WaitGroup
	for _, inner := range batch {
		group.Add(1)
		go func() {
			defer group.Done()
			found := collect(inner, late)
			lock.Lock()
			collected = append(collected, found...)
			lock.Unlock()
		}()
	}
	group.Wait()
	return collected
}

// Key is the key press a terminal sends for a key name ("enter", "ctrl+k", "alt+1", …) or a single character.
func Key(name string) tea.KeyPressMsg {
	switch name {
	case "enter":
		return tea.KeyPressMsg{Code: tea.KeyEnter}
	case "space":
		return tea.KeyPressMsg{Code: tea.KeySpace, Text: " "}
	case "tab":
		return tea.KeyPressMsg{Code: tea.KeyTab}
	case "esc":
		return tea.KeyPressMsg{Code: tea.KeyEscape}
	case "up":
		return tea.KeyPressMsg{Code: tea.KeyUp}
	case "down":
		return tea.KeyPressMsg{Code: tea.KeyDown}
	case "left":
		return tea.KeyPressMsg{Code: tea.KeyLeft}
	case "right":
		return tea.KeyPressMsg{Code: tea.KeyRight}
	case "backspace":
		return tea.KeyPressMsg{Code: tea.KeyBackspace}
	case "ctrl+k":
		return tea.KeyPressMsg{Code: 'k', Mod: tea.ModCtrl}
	case "ctrl+p":
		return tea.KeyPressMsg{Code: 'p', Mod: tea.ModCtrl}
	case "ctrl+c":
		return tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl}
	case "ctrl+g":
		return tea.KeyPressMsg{Code: 'g', Mod: tea.ModCtrl}
	case "ctrl+]":
		return tea.KeyPressMsg{Code: ']', Mod: tea.ModCtrl}
	case "alt+0":
		return tea.KeyPressMsg{Code: '0', Mod: tea.ModAlt}
	case "alt+1":
		return tea.KeyPressMsg{Code: '1', Mod: tea.ModAlt}
	case "alt+2":
		return tea.KeyPressMsg{Code: '2', Mod: tea.ModAlt}
	case "alt+3":
		return tea.KeyPressMsg{Code: '3', Mod: tea.ModAlt}
	}
	return tea.KeyPressMsg{Code: rune(name[0]), Text: name}
}

// Typed is the key presses of typing text.
func Typed(text string) []tea.KeyPressMsg {
	keys := make([]tea.KeyPressMsg, 0, len(text))
	for _, character := range text {
		keys = append(keys, tea.KeyPressMsg{Code: character, Text: string(character)})
	}
	return keys
}

// ClipboardOf is the text the messages put on the clipboard, and whether any did.
func ClipboardOf(msgs []tea.Msg) (string, bool) {
	for _, msg := range msgs {
		if msg != nil && reflect.TypeOf(msg).String() == "tea.setClipboardMsg" {
			return reflect.ValueOf(msg).String(), true
		}
	}
	return "", false
}

// Cell is a cell of the window or of a page.
func Cell(column, row int) canvas.CursorPositionVo {
	return canvas.CursorPositionVo{Column: column, Row: row}
}

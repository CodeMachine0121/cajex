package tui

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/CodeMachine0121/cajex/tui/page"
	"github.com/CodeMachine0121/cajex/tui/window"
)

const removalQuestion = "Remove worktree?"

func removalOf(requestID string, lost ...string) window.RemovalRequestDto {
	return window.RemovalRequestDto{
		RequestID: requestID, AgentName: "lead", ProjectName: "alpha", Branch: "cajex/" + requestID, CheckoutPath: "/trees/" + requestID, LostFiles: lost,
	}
}

// newRemovalHarness is a harness whose clock the test moves on: read lets the question be on screen long enough.
func newRemovalHarness(t *testing.T) (h harness, read func()) {
	now := openedAt
	h = newHarness(t, func(cfg *Config) { cfg.Clock = func() time.Time { return now } })
	return h, func() { now = now.Add(page.KeyPauseLength) }
}

func alphaWaiting(requests ...window.RemovalRequestDto) window.WindowSnapshotDto {
	snapshot := alphaWith()
	snapshot.RemovalRequests = requests
	return snapshot
}

func TestRemovalPrompt(t *testing.T) {
	t.Run("The question says who asks, what goes and what is lost", func(t *testing.T) {
		h := newHarness(t)
		request := removalOf("r1", "a.go", "b\x1b[2J\u202eog.go", "c", "d", "e", "f", "g", "h")
		request.LosesUnmergedCommits = true

		h.show(alphaWaiting(request))

		for _, text := range []string{removalQuestion, "lead asks to remove a worktree", "Project: alpha", "cajex/r1", "/trees/r1",
			"commits that were never merged", "uncommitted changes in 8 files", "a.go", "and 2 more", "! 1 worktree removal waits"} {
			assert.Contains(t, h.screen(), text)
		}
		for _, line := range h.model.removals.Lines() {
			assert.NotContains(t, line.text, "\x1b")
			assert.NotContains(t, line.text, "\u202e")
		}
	})

	t.Run("One question never turns into another, and a y meant for the last one approves nothing", func(t *testing.T) {
		h, read := newRemovalHarness(t)
		h.show(alphaWaiting(removalOf("r1"), removalOf("r2")))
		read()

		h.show(alphaWaiting(removalOf("r2")))
		assert.NotContains(t, h.screen(), removalQuestion, "r1 ended: its question closes first")
		h.show(alphaWaiting(removalOf("r2")))
		require.Contains(t, h.screen(), "cajex/r2")
		h.press("y")

		h.daemon.AssertNotCalled(t, "AnswerRemoval", mock.Anything, mock.Anything, mock.Anything)
		h.daemon.On("AnswerRemoval", mock.Anything, "r2", true).Return(nil).Once()
		read()
		h.press("y")
		h.daemon.AssertCalled(t, "AnswerRemoval", mock.Anything, "r2", true)
	})

	t.Run("Long names never push what is lost off a small window", func(t *testing.T) {
		h, read := newRemovalHarness(t)
		h.resize(80, 24)
		request := removalOf(strings.Repeat("long", 60), "a.go", "b", "c", "d", "e", "f", "g")
		request.AgentName, request.LosesUnmergedCommits = strings.Repeat("name", 60), true

		h.show(alphaWaiting(request))

		for _, text := range []string{"commits that were never merged", "uncommitted changes in 7 files", "a.go", "and 1 more", "Branch:", "Folder:", "y approve · n refuse · esc not now"} {
			assert.Contains(t, h.screen(), text)
		}
		read()
		h.resize(80, 14)
		h.press("y")
		assert.Contains(t, h.screen(), "too small")
		h.daemon.AssertNotCalled(t, "AnswerRemoval", mock.Anything, mock.Anything, mock.Anything)
	})

	for key, approved := range map[string]bool{"y": true, "n": false} {
		t.Run(key+" answers, and an old snapshot does not ask again", func(t *testing.T) {
			h, read := newRemovalHarness(t)
			h.show(alphaWaiting(removalOf("r1")))
			read()
			h.daemon.On("AnswerRemoval", mock.Anything, "r1", approved).Return(nil).Once()

			h.press(key)

			h.daemon.AssertCalled(t, "AnswerRemoval", mock.Anything, "r1", approved)
			h.show(alphaWaiting(removalOf("r1")))
			assert.NotContains(t, h.screen(), removalQuestion)
		})
	}

	t.Run("One lost file is one file", func(t *testing.T) {
		h := newHarness(t)

		h.show(alphaWaiting(removalOf("r1", "a.go")))

		assert.Contains(t, h.screen(), "uncommitted changes in 1 file ")
	})

	t.Run("Enter and other keys are no answer", func(t *testing.T) {
		h := newHarness(t)
		h.show(alphaWaiting(removalOf("r1")))

		h.press("enter", "x", "q")

		assert.Contains(t, h.screen(), removalQuestion)
		h.daemon.AssertNotCalled(t, "AnswerRemoval", mock.Anything, mock.Anything, mock.Anything)
	})

	t.Run("Esc puts it off; the palette asks again", func(t *testing.T) {
		h := newHarness(t)
		h.show(alphaWaiting(removalOf("r1")))

		h.press("esc")
		h.show(alphaWaiting(removalOf("r1")))

		assert.NotContains(t, h.screen(), removalQuestion)
		assert.Contains(t, h.screen(), "! 1 worktree removal waits")
		settle(h.model, h.model.runAction(page.ActionAnswerRemoval))
		assert.Contains(t, h.screen(), removalQuestion)
	})

	t.Run("Another pop-up is not replaced; the question follows once it is closed", func(t *testing.T) {
		h := newHarness(t)
		h.show(alphaWaiting())
		h.press("ctrl+k")

		h.show(alphaWaiting(removalOf("r1"), removalOf("r2")))

		assert.NotContains(t, h.screen(), removalQuestion)
		assert.Contains(t, h.screen(), "! 2 worktree removals wait")
		h.press("esc")
		h.show(alphaWaiting(removalOf("r1"), removalOf("r2")))
		assert.Contains(t, h.screen(), "cajex/r1")
	})

	t.Run("A pop-up of the page itself is not covered", func(t *testing.T) {
		h := newHarness(t)
		h.show(alphaWaiting())
		h.press("alt+2", "ctrl+t")
		require.Contains(t, h.screen(), "New terminal")

		h.show(alphaWaiting(removalOf("r1")))

		assert.NotContains(t, h.screen(), removalQuestion)
		assert.Contains(t, h.screen(), "! 1 worktree removal waits")
	})

	t.Run("It opens while typing to an agent, no word answers it, and typing goes on after the answer", func(t *testing.T) {
		h, read := newRemovalHarness(t)
		h.show(team())
		h.press("enter")
		snapshot := team()
		snapshot.RemovalRequests = []window.RemovalRequestDto{removalOf("r1")}

		h.show(snapshot)
		require.Contains(t, h.screen(), removalQuestion)
		h.typeText("yn")
		h.press("esc")
		read()
		h.typeText("try")
		h.press("ctrl+c")
		h.typeText("n")

		assert.Contains(t, h.screen(), removalQuestion)
		assert.Contains(t, h.screen(), "stop typing for a second, then answer")
		h.daemon.AssertNotCalled(t, "AnswerRemoval", mock.Anything, mock.Anything, mock.Anything)

		read()
		h.daemon.On("AnswerRemoval", mock.Anything, "r1", true).Return(nil).Once()
		h.press("y")
		h.daemon.AssertCalled(t, "AnswerRemoval", mock.Anything, "r1", true)
		assert.NotContains(t, h.screen(), removalQuestion)
		h.typeText("go on")
		assert.Eventually(t, func() bool { return h.input.of("r") == "go on" }, 2*time.Second, 5*time.Millisecond)
	})

	t.Run("The question closes when the request no longer waits", func(t *testing.T) {
		h := newHarness(t)
		h.show(alphaWaiting(removalOf("r1")))

		h.show(alphaWaiting())

		assert.NotContains(t, h.screen(), removalQuestion)
		assert.NotContains(t, h.screen(), "removal waits")
		settle(h.model, h.model.runAction(page.ActionAnswerRemoval))
		assert.Contains(t, h.screen(), "no worktree removal waits")
	})
}

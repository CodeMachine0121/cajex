//go:build acceptance

package acceptance

// Agent Team Tools, US-08 (know who viewed a file), one subtest per scenario. lead marks files with its Agent Tools; the
// Developer uses the Review Page of the window.

import (
	"strings"
	"testing"

	"connectrpc.com/connect"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	changev1 "github.com/CodeMachine0121/cajex/gen/cajex/change/v1"
	"github.com/CodeMachine0121/cajex/gen/cajex/change/v1/changev1connect"
)

const byLead = "viewed by lead"

type viewedAnswer struct {
	Path   string `json:"path"`
	Viewed bool   `json:"viewed"`
}

func TestAgentTeam_US08_KnowWhoViewedAFile(t *testing.T) {
	t.Parallel()

	// changed is lead's tools and coder, whose worktree adds a.go (10 lines), b.go and c.go (1 line each).
	changed := func(t *testing.T) (*teamRig, teamTools, teamMember) {
		t.Helper()
		t.Parallel()
		r := newTeamRig(t, teamOptions{})
		lead, coder := r.leadAndCoder(t)
		chWriteFile(t, coder.Directory, "a.go", strings.Repeat("line\n", 10))
		chWriteFile(t, coder.Directory, "b.go", "line\n")
		chWriteFile(t, coder.Directory, "c.go", "line\n")
		return r, r.toolsFor(t, lead.Token), coder
	}
	leadMarks := func(t *testing.T, tools teamTools, coder teamMember, path string) {
		t.Helper()
		answer := ask[viewedAnswer](t, tools, "cajex_mark_viewed", map[string]any{"worktree_id": coder.WorktreeID, "path": path})
		require.Equal(t, viewedAnswer{Path: path, Viewed: true}, answer)
	}
	developerMarks := func(t *testing.T, r *teamRig, coder teamMember, path string) {
		t.Helper()
		_, err := NewClient(r.daemon, changev1connect.NewChangeServiceClient).MarkViewed(agentCtx(),
			connect.NewRequest(&changev1.MarkViewedRequest{Project: "shop", WorktreeId: coder.WorktreeID, Path: path}))
		require.NoError(t, err)
	}
	// reviewPage is the Review Page on coder's worktree with a.go, its first file, open.
	reviewPage := func(t *testing.T, r *teamRig) *window {
		t.Helper()
		w := openWindow(t, r.daemon)
		w.rvReview("coder")
		w.waitFor("a.go to open", func() bool { return strings.Contains(w.rvChanges(3), "a.go") })
		return w
	}
	marksByLead := func(w *window) int { return strings.Count(w.rvListText(), byLead) }

	t.Run("An agent marks a file", func(t *testing.T) {
		r, tools, coder := changed(t)
		leadMarks(t, tools, coder, "a.go")

		w := reviewPage(t, r)

		w.rvWaitList(byLead)
		assert.Equal(t, 1, marksByLead(w), "only a.go was marked")
		w.waitFor("the bar of a.go to name lead", func() bool { return strings.Contains(normalise(w.rvChanges(3)), byLead) })
		listed := RunCLI(t, developerEnv(r.daemon), "worktree", "changes", "shop", coder.WorktreeID)
		assert.NotEmpty(t, bdLineWith(listed.Stdout, "a.go", byLead), "the command line names lead: %s", listed.Stdout)
	})

	t.Run("An agent's mark is not the Developer's progress", func(t *testing.T) {
		r, tools, coder := changed(t)
		leadMarks(t, tools, coder, "a.go")

		w := reviewPage(t, r)

		w.rvWaitList(byLead)
		w.rvWaitTitle("0/3", 12)
	})

	t.Run("The content changed after an agent's mark", func(t *testing.T) {
		r, tools, coder := changed(t)
		leadMarks(t, tools, coder, "a.go")
		w := reviewPage(t, r)
		w.rvWaitList(byLead)

		chWriteFile(t, coder.Directory, "a.go", "something else\n")

		w.rvWaitListGone(byLead)
	})

	t.Run("The Developer's mark wins", func(t *testing.T) {
		r, tools, coder := changed(t)
		developerMarks(t, r, coder, "a.go")
		leadMarks(t, tools, coder, "a.go")
		leadMarks(t, tools, coder, "b.go")

		w := reviewPage(t, r)

		w.rvWaitList(byLead)
		assert.Equal(t, 1, marksByLead(w), "only b.go is viewed by lead: %s", w.rvListText())
		assert.NotContains(t, normalise(w.rvChanges(3)), byLead, "a.go is viewed by the Developer")
		w.rvWaitTitle("1/3", 2)
	})

	t.Run("The Developer takes over an agent's mark", func(t *testing.T) {
		r, tools, coder := changed(t)
		leadMarks(t, tools, coder, "a.go")
		w := reviewPage(t, r)
		w.rvWaitList(byLead)

		w.typeText("v")

		w.rvWaitListGone(byLead)
		w.rvWaitTitle("1/3", 2)
	})

	t.Run("An agent cannot withdraw the Developer's mark", func(t *testing.T) {
		r, tools, coder := changed(t)
		developerMarks(t, r, coder, "a.go")

		requireToolRefused(t, tools, "cajex_mark_viewed", map[string]any{"worktree_id": coder.WorktreeID, "path": "a.go", "viewed": false},
			"a.go was marked by the Developer")

		w := reviewPage(t, r)
		w.rvWaitTitle("1/3", 2)
	})
}

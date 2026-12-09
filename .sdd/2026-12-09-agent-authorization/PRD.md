# Product Requirements Document (PRD) — Agent Authorization

**Status:** Finalized (autonomous; owner away)
**Version:** v1.1 (2026-12-10: agents manage their own Agent Subtree — US-05; the Daemon stops on Ctrl-C — US-06)
**Owner:** CodeMachine0121
**Stakeholders:** Engineering, QA
**Brief:** [BRIEF.md](BRIEF.md)

---

## 1. Background & Goal (Why & Goal)

- **Problem Statement:** The Daemon checks who is calling only on the agent tools. Every Developer action — starting,
  stopping and typing into agents, watching their output, creating, merging and removing worktrees, registering,
  opening and closing projects, freezing and thawing, Terminals, Changes and the notes view — is accepted from anyone
  who reaches the Daemon, and every agent reaches it because agents run as the Developer. A misled agent can therefore
  skip the Max Spawn Depth, the Spawn Queue and the Message Rate Limit, touch other projects, and merge or remove other
  agents' worktrees. Separately, an Agent Token stays good for seven days after its agent ended, so a copied token or a
  left-over program keeps spawning Sub-agents and emptying inboxes.
- **Expected Outcome:**
  - Every Developer action requested from inside a live agent's work is refused and changes nothing — except the
    Subtree Actions on the agent's own Agent Subtree (US-05): an agent stops, watches and types into the agents it
    started (transitively) and merges, removes and reviews their Worktrees.
  - An Agent Token stops working the moment its agent has exited.
  - A Sub-agent cannot act with another agent's Agent Token.
  - The Terminal UI, `cajex attach` and every Developer command keep working unchanged from the Developer's terminal
    and from Terminals.
- **Out of Scope:** user-account or sandbox separation (a program built on purpose to leave its agent's work can still
  pass as the Developer — see §7); shortening the seven-day ceiling; rotating the Agent Token Secret; new screens.

---

## 2. User Personas

- **Developer:** drives Cajex from their own terminal (command line), the Terminal UI and Terminals inside Cajex.
- **Agent:** a coding agent started by Cajex (Root Agent or Sub-agent), plus everything it starts: the commands it runs,
  its Bridge and its Turn Reminder. It may have been misled by text it read (prompt injection).

---

## 3. User Stories & Acceptance Criteria

**Terms used in the scenarios**
- *Agent's work*: the agent program and everything it started, while the agent has not exited.
- *Daemon helper*: any program the Daemon itself runs (for example the version-control commands behind a spawn, a
  merge or the Changes view, and whatever those run in turn) — except a Terminal and what runs in it.
- *Agent's call*: a request made from inside an agent's work, or one that carries an Agent Token.
- *Developer's call*: any other request — never one made by a Daemon helper.
- *Agent tools*: spawn a Sub-agent, list the team, send a Message, read the Inbox, report a Result Report.
- *Developer action*: any request other than the agent tools and the Health Check.
- *Agent Subtree* of an agent: the agent itself and every agent it spawned, and every agent those spawned, and so on
  (following the Parent Agent links). A Worktree is in the Agent Subtree when it was cut for an agent of the subtree
  and no agent outside the subtree that has not exited works in it.
- *Subtree Actions*: the Developer actions an agent may do on its own Agent Subtree — stop an agent, see one agent or
  the list of agents, watch an agent's output, type into it, resize it; merge a Worktree (removing it or not), remove a
  Worktree (forced or not), look at a Worktree's changes (summary, Changes, file sections, unchanged lines) and tick or
  untick Viewed Marks.
- The refusals: **"for the Developer only"** (a Developer action, or a Subtree Action outside the caller's Agent
  Subtree — the full text then reads "this action is for the Developer only, or for an agent on itself and the agents
  it started") and **"agent token is missing or invalid"**.

### US-01 — Agents cannot use Developer actions [P0]
**As a** Developer, **I want** the Daemon to refuse Developer actions requested from inside an agent's work, **so
that** a misled agent cannot escape the guardrails or touch other agents' work.

```gherkin
Scenario: The Developer starts an agent from their own terminal
  Given project "shop" is open
  When the Developer starts an agent in "shop" from their own terminal
  Then the agent is running

Scenario: An agent's command cannot start an agent
  Given agent A of project "shop" is running
  When a command run by A starts an agent in "shop"
  Then the command is refused with "for the Developer only"
  And "shop" has no agent other than A

Scenario: An agent's command cannot merge and remove its sibling's worktree
  Given Root Agent R of project "shop" spawned Sub-agents H1 and H2, H2 in a new Worktree with saved work
  When a command run by H1 merges H2's Worktree and asks to remove it
  Then the command is refused with "for the Developer only"
  And H2's Worktree and branch still exist and the Base Branch is unchanged

Scenario: An agent's command cannot freeze a project
  Given agent A of project "shop" is running
  When a command run by A freezes "shop"
  Then the command is refused with "for the Developer only"
  And "shop" is not frozen

Scenario: An agent's command cannot read another project's agents
  Given agent A of project "shop" is running and project "blog" is registered
  When a command run by A lists the agents of "blog"
  Then the command is refused with "for the Developer only"

Scenario: A program started by an agent cannot register a project
  Given agent A of project "shop" is running
  And A started a program that is still running
  When that program registers another repository as a project
  Then the request is refused with "for the Developer only"
  And no new project is registered

Scenario: An agent's command may ask whether the Daemon is alive
  Given agent A of project "shop" is running
  When a command run by A asks for a Health Check
  Then the answer is "serving"

Scenario: The Developer merges a worktree from a Terminal
  Given project "shop" is open with a Terminal and a Worktree with saved work
  When the Developer merges that Worktree from the Terminal
  Then the Worktree's work is merged into its Base Branch

Scenario: The Developer keeps every Developer action from their own terminal
  Given agent A of project "shop" is running
  When the Developer lists the agents of "shop" from their own terminal
  Then A is listed as running
  When the Developer freezes "shop"
  Then A is frozen
  When the Developer thaws "shop"
  Then A is running
  When the Developer stops A
  Then A has exited

Scenario: A program the Daemon runs during an agent's spawn cannot register a project
  Given agent A of project "shop" is running
  And A placed a program in the repository that version control runs whenever a new worktree is checked out
  When A spawns a Sub-agent in a new Worktree with its own Agent Token
  And the placed program, run during that spawn, registers another repository as a project
  Then the placed program's request is refused with "for the Developer only"
  And no new project is registered

Scenario: Developer actions work again once the agent has exited
  Given agent A of project "shop" started a program and then exited
  When that program, still running, lists the projects
  Then the projects are listed
```

> The last scenario states the rule "once an agent has exited nothing it left behind is inside its work"; a left-over
> program without an Agent Token is then indistinguishable from the Developer (accepted limit, §7).

### US-02 — Agents keep their agent tools [P0]
**As an** agent, **I want** the agent tools to keep working with my own Agent Token, **so that** delegation and
messaging continue.

```gherkin
Scenario: A running agent spawns a Sub-agent with its own token
  Given agent A of project "shop" is running at Spawn Depth 0
  When A spawns a Sub-agent with its own Agent Token
  Then the Sub-agent is created at Spawn Depth 1

Scenario: A running agent reads its inbox with its own token
  Given agent A of project "shop" is running and has one unread Message
  When A reads its Inbox with its own Agent Token
  Then A receives that Message

Scenario: The Developer cannot use an agent tool without a token
  Given project "shop" is open
  When the Developer lists the team without an Agent Token
  Then the request is refused with "agent token is missing or invalid"
```

### US-03 — An Agent Token lives with its agent [P0]
**As a** Developer, **I want** an Agent Token to stop working once its agent has exited, **so that** a copied token
or a left-over program cannot keep acting.

```gherkin
Scenario: A running agent's token works
  Given agents A and B of project "shop" are running
  When A's Agent Token is used to send B a Message
  Then the Message is in B's Inbox

Scenario: A frozen agent's token still works
  Given agent A of project "shop" is frozen
  When A's Agent Token is used to list the team
  Then the team is listed

Scenario: A stopped agent's token is refused
  Given agent A of project "shop" was stopped by the Developer
  When A's Agent Token is used to spawn a Sub-agent
  Then the request is refused with "agent token is missing or invalid"
  And no Sub-agent is created

Scenario: The token of an agent that exited by itself is refused
  Given agent A of project "shop" exited by itself and has one unread Message
  When A's Agent Token is used to read A's Inbox
  Then the request is refused with "agent token is missing or invalid"
  And the Message is still unread

Scenario: A token is refused after the Daemon restarted
  Given agent A of project "shop" was running when the Daemon stopped
  And the Daemon has started again
  When A's Agent Token is used to list the team
  Then the request is refused with "agent token is missing or invalid"

Scenario: A token older than seven days is refused
  Given agent A of project "shop" is running and its Agent Token was issued more than seven days ago
  When that Agent Token is used to list the team
  Then the request is refused with "agent token is missing or invalid"
```

### US-04 — An Agent Token cannot be borrowed [P0]
**As a** Developer, **I want** an Agent Token to act only for its own agent, **so that** a Sub-agent cannot pose as its
parent to escape the Max Spawn Depth.

```gherkin
Scenario: A Sub-agent using its parent's token is refused
  Given Root Agent P of project "shop" is running and its Sub-agent H is running
  When a command run by H spawns a Sub-agent with P's Agent Token
  Then the request is refused with "agent token is missing or invalid"
  And no Sub-agent is created

Scenario: A token used from outside every agent's work acts as its agent
  Given agent A of project "shop" is running
  When A's Agent Token is used from the Developer's terminal to list the team
  Then the team of "shop" is listed

Scenario: A token does not unlock Developer actions
  Given agent A of project "shop" is running
  When A's Agent Token is sent from the Developer's terminal with a request to start an agent
  Then the request is refused with "for the Developer only"
```

### US-05 — An agent manages its own Agent Subtree [P0] *(2026-12-10, owner decision)*
**As a** Developer, **I want** an agent to stop, merge, remove and review the work of the agents it started, **so
that** a Root Agent can finish and clean up the work it delegated, while it still cannot touch its siblings', its
parent's or another project's work.

```gherkin
Scenario: A Root Agent stops its Sub-agent
  Given Root Agent R of project "shop" is running and has spawned Sub-agent H
  When a command run by R stops H
  Then H has exited

Scenario: A Root Agent stops a Sub-agent of its Sub-agent
  Given Root Agent R of project "shop" spawned Sub-agent H and H spawned Sub-agent G
  When a command run by R stops G
  Then G has exited

Scenario: A Root Agent merges and removes its Sub-agent's Worktree
  Given Root Agent R of project "shop" spawned Sub-agent H in a new Worktree
  And H saved work in it and has exited
  When a command run by R merges H's Worktree and asks to remove it
  Then H's work is in the Base Branch
  And H's Worktree and branch are gone

Scenario: A Root Agent cannot remove a Worktree its Sub-agent still works in
  Given Root Agent R of project "shop" spawned Sub-agent H in a new Worktree and H is running
  When a command run by R removes H's Worktree
  Then the command is refused because the Worktree is in use
  And H's Worktree still exists

Scenario: A Root Agent looks at its Sub-agent's changes
  Given Root Agent R of project "shop" spawned Sub-agent H in a new Worktree and H saved a file there
  When a command run by R lists the changes of H's Worktree
  Then that file is listed

Scenario: An agent sees only its Agent Subtree
  Given Root Agent R of project "shop" spawned Sub-agent H
  And Root Agent S of project "shop" is running
  When a command run by R lists the agents of "shop"
  Then R and H are listed
  And S is not listed

Scenario: A Sub-agent cannot stop its sibling
  Given Root Agent R of project "shop" spawned Sub-agents H1 and H2
  When a command run by H1 stops H2
  Then the command is refused with "for the Developer only"
  And H2 is running

Scenario: A Sub-agent cannot stop its Parent Agent
  Given Root Agent R of project "shop" spawned Sub-agent H
  When a command run by H stops R
  Then the command is refused with "for the Developer only"
  And R is running

Scenario: An agent cannot stop an agent of another project
  Given Root Agent R of project "shop" and Root Agent B of project "blog" are running
  When a command run by R stops B
  Then the command is refused with "for the Developer only"
  And B is running

Scenario: An agent cannot merge a Worktree shared with an agent outside its Agent Subtree
  Given Root Agent R of project "shop" spawned Sub-agent H in a new Worktree with saved work
  And Root Agent S of project "shop" spawned Sub-agent T sharing H's Worktree, and T is running
  When a command run by R merges H's Worktree
  Then the command is refused with "for the Developer only"
  And the Base Branch is unchanged

Scenario: A Root Agent merges a Sub-agent's work into the Worktree of that Sub-agent's parent
  Given Root Agent R of project "shop" spawned Sub-agent H in a new Worktree
  And H spawned Sub-agent G in a new Worktree cut from H's branch, and G saved work there
  When a command run by R merges G's Worktree
  Then G's work is in H's branch

Scenario: An agent cannot merge into the branch of a Worktree outside its Agent Subtree
  Given Root Agent R of project "shop" spawned Sub-agents H1 and H2 in new Worktrees
  And H1 spawned Sub-agent G in a new Worktree cut from H2's branch, and G saved work there
  When a command run by H1 merges G's Worktree
  Then the command is refused with "for the Developer only"
  And H2's branch is unchanged

Scenario: An agent cannot reach a sibling's branch by spelling it in other letters' case
  Given Root Agent R of project "shop" spawned Sub-agents H1 and H2 in new Worktrees
  When H1 spawns a Sub-agent in a new Worktree cut from H2's branch spelled in capital letters
  Then the spawn is refused because that base branch does not exist
  And H2's branch is unchanged

Scenario: An agent cannot merge a Worktree that was not cut for its Agent Subtree
  Given the Developer made a Worktree with saved work and started Root Agent R of project "shop" in it
  When a command run by R merges that Worktree
  Then the command is refused with "for the Developer only"
  And the Base Branch is unchanged

Scenario: A program the Daemon runs has no Agent Subtree
  Given Root Agent R of project "shop" is running
  And R placed a program in the repository that version control runs whenever a new worktree is checked out
  When R spawns a Sub-agent in a new Worktree with its own Agent Token
  And the placed program, run during that spawn, lists the agents of "shop"
  Then the placed program's request is refused with "for the Developer only"

Scenario: A token used from outside every agent's work manages its agent's Agent Subtree
  Given Root Agent R of project "shop" spawned Sub-agent H
  When R's Agent Token is sent from the Developer's terminal with a request to stop H
  Then H has exited

Scenario: A token used from outside every agent's work cannot reach outside its Agent Subtree
  Given Root Agent R of project "shop" and Root Agent S of project "shop" are running
  When R's Agent Token is sent from the Developer's terminal with a request to stop S
  Then the request is refused with "for the Developer only"
  And S is running
```

> Still Developer-only for agents (US-01): starting agents with the Developer's command line, project add / open /
> close / remove, freezing and thawing, Terminals, the notes view and its warnings, listing or creating Worktrees, and
> anything on another project.

### US-06 — The Daemon stops on Ctrl-C [P1] *(2026-12-10, review nit N-3)*
**As a** Developer, **I want** `cajex daemon` started in the foreground of a script to stop when I press Ctrl-C or ask
it to terminate, **so that** I do not have to hunt for it, while the programs the Daemon runs stay recognisable.

```gherkin
Scenario: The Daemon started from a script stops on Ctrl-C
  Given the Daemon was started in the foreground of a script run from a terminal
  When the Developer presses Ctrl-C in that terminal
  Then the Daemon stops cleanly
  And a new Daemon can start with the same Cajex Home

Scenario: The Daemon started from a script stops when asked to terminate
  Given the Daemon was started by a script
  When the Daemon command the script started is asked to terminate
  Then the Daemon stops cleanly
  And a new Daemon can start with the same Cajex Home

Scenario: The Daemon stops when the command that started it is killed
  Given the Daemon was started by a script
  When the Daemon command the script started is killed
  Then the Daemon stops
  And a new Daemon can start with the same Cajex Home

Scenario: A program the Daemon runs is not the Developer when the Daemon was started from a script
  Given the Daemon was started by a script and Root Agent R of project "shop" is running
  And R placed a program in the repository that version control runs whenever a new worktree is checked out
  When R spawns a Sub-agent in a new Worktree with its own Agent Token
  And the placed program, run during that spawn, registers another repository as a project
  Then the placed program's request is refused with "for the Developer only"
  And no new project is registered
```

---

## 4. Business Flow & Logic

- **Core Business Rules:**
  - **Caller.** Every request is either an agent's call or a Developer's call. An agent's call belongs to exactly one
    agent: the agent whose work it comes from, else the agent named by its Agent Token.
  - **Agent's work.** The agent program and everything started under it, while the agent has not exited. Terminals
    are never agents' work.
  - **Daemon helpers are never the Developer.** A request from any program the Daemon itself started (other than a
    Terminal and what runs in it) is an agent's call with no agent, because agents control the repository content and
    settings those programs execute. The Developer's actions never come from such a program.
  - **What each caller may do.** Developer's call: every Developer action and the Health Check; the agent tools are
    refused with "agent token is missing or invalid" (as today). Agent's call: the agent tools and the Health Check,
    plus the Subtree Actions on its own Agent Subtree when the call belongs to a known agent (US-05); every other
    Developer action, and every Subtree Action outside its Agent Subtree, is refused with "for the Developer only"
    before anything changes. New Developer actions added later are Developer-only without further work.
  - **Whose Agent Subtree.** A call from inside agent A's work acts for A; if it carries an Agent Token, the token must
    be A's (else "agent token is missing or invalid"). A call from outside every agent's work that carries a valid
    Agent Token acts for the token's agent. A call from a Daemon helper or of unknown origin belongs to no agent and has
    no Agent Subtree.
  - **Listing agents.** An agent listing agents sees only its Agent Subtree; listing another project is refused.
  - **A merge writes only inside the Agent Subtree.** A merge writes into its Base Branch, so an agent may merge a
    Worktree of its Agent Subtree only into a branch that is the branch of a Worktree of its Agent Subtree, or a branch
    no Worktree owns (the project folder's branch). Into a sibling's, a parent's (outside the subtree) or another
    agent's branch it is refused, even though spawning from that branch is allowed.
  - **Finding a Sub-agent's Worktree.** The team list of the agent tools (and the answer of a spawn) names the Worktree
    each agent works in, so an agent can merge, remove or review its Sub-agents' Worktrees without the Developer's
    Worktree list.
  - **Worktree in use.** Removing a Worktree an agent still works in is refused for agents exactly as for the
    Developer; the agent stops its Sub-agent first.
  - **Agent Token acceptance** (agent tools): well formed, signed by the Agent Token Secret, issued less than seven
    days ago, its agent has not exited (queued, starting, running and frozen count), and — when the call comes from
    inside an agent's work — that agent is the token's own agent. Any failure is the same refusal.
  - **Token alongside a Developer action.** A Developer action carrying any Agent Token is an agent's call (refused),
    even from the Developer's terminal.
- **Edge Cases:**
  - An agent asks about itself, the team or the Daemon through the command line → only the Health Check and the agent
    tools (e.g. `cajex inbox`) work; everything else is refused.
  - The Developer types into an agent asking it to merge → the agent's command is refused; the Developer merges from
    the Terminal UI or their own terminal.
  - Identifying the caller fails (the request's origin cannot be determined) → the call is treated as an agent's call
    with no agent (Developer actions refused, agent tools need a valid token): fail closed.
  - A token whose agent record is gone → refused.

---

## 5. UI/UX Design & Interaction

- No new screens. A refused command prints the refusal text and exits with a failure status, as other refusals do.

---

## 6. Non-Functional Requirements

- **Performance:** identifying the caller adds no perceptible delay (well under the 50 ms budget per request).
- **Security:** fail closed when the caller cannot be identified; refusals reveal nothing about why a token failed.
- **Platforms:** macOS first; Linux best-effort (same behaviour).

---

## 7. Dependencies & Risks

- **Accepted limit:** agents run as the same user as the Developer. A program written on purpose to leave its agent's
  work (start a new session and detach from it) and call without an Agent Token is treated as the Developer. This
  closes the ordinary routes — the command line, the Bridge, left-over and borrowed tokens — not a hostile program.
  The same holds for a program the Daemon runs for an agent (a version-control hook) that deliberately leaves the
  Daemon's process group and detaches (for example a hook that switches on job control and backgrounds a job): it is
  the same deliberate escape and is accepted. An ordinary hook, and its plain background jobs, are refused.
- **Branches outside Cajex's records:** a branch no Worktree owns — the project folder's branch, or a branch checked out
  in a folder the Developer made with git directly, outside Cajex — counts as owned by no Worktree, so an agent may
  merge its Agent Subtree's work into it (US-05). A branch must exist under its exact name to be a Base Branch: a name
  spelled in other letters' case is a different (usually missing) branch, even on a file system that ignores case.
  When deciding whose branch a merge writes into, names that differ only in letter case count as the same branch (fail
  closed: on a disk that tells case apart, merging into such a look-alike of an outsider's branch is refused too).
- **Same-user files:** the record store and the Agent Token Secret live in the Cajex Home, readable by agents (same
  user). An agent that edits the record store (for example a Parent Agent link) or signs its own tokens on purpose is
  the same deliberate escape and is accepted; the Daemon never takes a Parent Agent link from a client — only the
  agent tools set it, from a verified Agent Token.
- **Ctrl-C (US-06):** when the Daemon is not started as the leader of its own process group (a script's foreground
  command), a small foreground starter stays in the terminal's group and passes Ctrl-C and terminate requests to the
  Daemon, which leads its own group as before.
- **Risk:** existing acceptance tests that use an agent's token from the test process keep working (token from outside
  every agent's work is honoured while the agent lives).

# Product Requirements Document (PRD) — Agent Authorization

**Status:** Finalized (autonomous; owner away)
**Version:** v1.0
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
  - Every Developer action requested from inside a live agent's work is refused and changes nothing.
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
- The two refusals: **"for the Developer only"** and **"agent token is missing or invalid"**.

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

Scenario: An agent's command cannot merge and remove another agent's worktree
  Given agents A and B of project "shop" are running, B in its own Worktree
  When a command run by A merges B's Worktree and asks to remove it
  Then the command is refused with "for the Developer only"
  And B's Worktree and branch still exist and the Base Branch is unchanged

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
    refused with "agent token is missing or invalid" (as today). Agent's call: the agent tools and the Health Check;
    every Developer action is refused with "for the Developer only" before anything changes. New Developer actions
    added later are Developer-only without further work.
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
- **Risk:** existing acceptance tests that use an agent's token from the test process keep working (token from outside
  every agent's work is honoured while the agent lives).

# Product Requirements Document (PRD) — Orchestrator for Agents

**Status:** Finalized (autonomous run; see Assumptions in `BRIEF.md`)

> **Superseded in part (2026-12-10):** later changes: the spawner chooses the Agent Workspace and the spawn answer names `working_directory` instead of `worktree_path` — PR #17 (`docs/tech-stack.md` amendment 5); the task is passed after `--` — PR #20; an Agent Token is accepted only while its agent has not exited and only for its own agent, with 7 days as the outer limit — PR #21 (`.sdd/2026-12-09-agent-authorization/`); a `shared_worktree` spawn is refused once that worktree is gone — PR #23. Where this document and the code differ, the code and `docs/tech-stack.md` win.

**Version:** v1.0
**Owner:** CodeMachine0121
**Stakeholders:** Engineering (guardrails, merge and terminal UI features build on this)

---

## 1. Background & Goal (Why & Goal)

- **Problem Statement:** Agents run under the Daemon but cannot cooperate: an agent cannot ask for a helper, cannot
  talk to the other agents of its project, and nothing stops an agent from reaching another project. Agents can also be
  started for projects that are not registered.
- **Expected Outcome:**
  - A Claude Code agent started by the Daemon can spawn a Sub-agent in its own Worktree, list its project's agents,
    send messages, read its Inbox and report a result to its Parent Agent — all through the bridge it loads automatically.
  - Every bridge request is answered for the project inside the caller's Agent Token only; agents of two projects never
    see or reach each other.
  - Unread messages reach a Claude Code agent at every turn without it asking.
  - Agents belong to registered, open projects and remember their Parent Agent and Spawn Depth.
  - Everything can be tried by hand from the command line without running Claude Code.
- **Out of Scope:** max spawn depth, concurrency cap and Spawn Queue, message rate limit, kill switch (F6); merging,
  attach, terminal UI; worktree sync; auto-merge; terminal nudge; role templates (role is recorded only); removing a
  Sub-agent's Worktree when it ends; renewing an Agent Token.

---

## 2. User Personas

- **Primary Role(s):** an **Agent** (mostly Claude Code) acting through the bridge; the **Developer** who starts root
  agents, chooses spawn settings, and tries the bridge by hand.
- **Usage Context:** the Developer's own machine with the Daemon running; agents run inside the Daemon's terminals.

---

## 3. User Stories & Acceptance Criteria

Refusal messages are quoted exactly; "refused as not found / invalid / not allowed now / already existing / not
signed in" are the kinds of refusal a caller can tell apart.

### US-01 — Agents carry an Agent Token [P0]
**As the** Daemon's owner, **I want** every agent to carry a signed Agent Token for its project, **so that** the
bridge can serve it without trusting anything the agent claims.

```gherkin
Scenario: A started agent receives its Agent Token and the Cajex Home
  Given project "shop" is registered and open
  When the Developer starts an agent for "shop" running a program that prints its settings
  Then the program sees a non-empty Agent Token
  And the program sees the Daemon's Cajex Home folder

Scenario: Each agent receives its own Agent Token
  Given two agents of project "shop"
  Then their Agent Tokens differ

Scenario: A request without an Agent Token is refused
  When a bridge request arrives without an Agent Token
  Then it is refused as not signed in, with "agent token is missing or invalid"

Scenario: An altered Agent Token is refused
  Given the Agent Token of a running agent with one character changed
  When a bridge request arrives with it
  Then it is refused as not signed in, with "agent token is missing or invalid"

Scenario: An expired Agent Token is refused
  Given an Agent Token issued eight days ago
  When it is checked
  Then it is refused as not signed in

Scenario: An Agent Token six days old is still accepted
  Given an Agent Token issued six days ago
  When it is checked
  Then it is accepted with its project, agent and Spawn Depth
```

### US-02 — Agents belong to open projects [P0]
**As a** Developer, **I want** agents to be started only for registered, open projects, **so that** every agent has a
real Project Context.

```gherkin
Scenario: An agent is started for an open project named by its Display Name
  Given project "shop" is registered and open
  When the Developer starts an agent for "shop"
  Then the agent is recorded under the project identifier of "shop"
  And its Spawn Depth is 0 and it has no Parent Agent

Scenario: An agent for an unknown project is refused
  When the Developer starts an agent for "ghost"
  Then it is refused as not found, with "project not found"
  And no agent is recorded

Scenario: An agent for a closed project is refused
  Given project "shop" is registered but closed
  When the Developer starts an agent for "shop"
  Then it is refused as not allowed now, with "project is not open"
  And no agent is recorded
```

### US-03 — Spawn a Sub-agent [P0]
**As an** Agent, **I want** to spawn a Sub-agent with its own Worktree and task, **so that** work runs in parallel
without stepping on mine.

```gherkin
Scenario: A root agent spawns a Sub-agent from the current branch
  Given root agent "R1" of open project "shop" whose repository is on branch "main"
  When "R1" spawns "Worker Auth" with role "coder" and task "add login"
  Then a Worktree exists in the repository of "shop" on branch "cajex/worker-auth" made from "main"
  And a Sub-agent named "Worker Auth" with role "coder", Parent Agent "R1" and Spawn Depth 1 runs in that Worktree
  And the Sub-agent's program receives "add login" as its first message
  And the caller receives the Sub-agent's identity, branch and Worktree folder

Scenario: Without a Base Branch a Sub-agent's Sub-agent starts from its parent's branch
  Given Sub-agent "H1" with Spawn Depth 1 working on branch "cajex/worker-auth"
  When "H1" spawns "Tester" with role "tester" and task "write tests"
  Then the new Worktree is made from "cajex/worker-auth"
  And the new Sub-agent has Parent Agent "H1" and Spawn Depth 2

Scenario: A named Base Branch is used
  Given branch "develop" exists in the repository of "shop"
  When "R1" spawns "Worker Docs" with Base Branch "develop"
  Then the new Worktree is made from "develop"

Scenario: An unknown role is refused
  When "R1" spawns "Boss" with role "manager"
  Then it is refused as invalid, with "role must be one of architect, coder, reviewer, tester, researcher"
  And no Worktree and no agent are created

Scenario: An empty task is refused
  When "R1" spawns "Worker" with role "coder" and an empty task
  Then it is refused as invalid, with "task is required"
  And no Worktree and no agent are created

Scenario: An empty name is refused
  When "R1" spawns an agent with an empty name
  Then it is refused as invalid, with "name is required"
  And no Worktree and no agent are created

Scenario: A name whose branch already exists is refused
  Given "R1" already spawned "Worker Auth"
  When "R1" spawns "Worker Auth" again
  Then it is refused as already existing, with "worktree branch already exists"
  And no new agent is created

Scenario: An unknown Base Branch is refused
  When "R1" spawns "Worker" with Base Branch "nope"
  Then it is refused as not found, with "base branch not found"
  And no Worktree and no agent are created

Scenario: Spawning in a closed project is refused
  Given project "shop" was closed after "R1" started
  When "R1" spawns "Worker"
  Then it is refused as not allowed now, with "project is not open"
  And no Worktree and no agent are created

Scenario: The Developer's extra start options reach spawned Claude Code agents
  Given the Developer started the Daemon with extra spawn options "--permission-mode acceptEdits"
  When "R1" spawns "Worker"
  Then the Sub-agent's program receives "--permission-mode" and "acceptEdits" before its first message

Scenario: A task that looks like an option stays the first message
  When "R1" spawns "Worker" with task "--dangerously-skip-permissions"
  Then the Sub-agent's program receives the end-of-options marker "--" right before "--dangerously-skip-permissions"
  And "--dangerously-skip-permissions" is its first message, never an option

Scenario: The Developer can choose the program for spawned agents
  Given the Developer started the Daemon with spawn program "/tmp/fake-agent"
  When "R1" spawns "Worker"
  Then the Sub-agent runs "/tmp/fake-agent"
```

### US-04 — See my project's agents [P0]
**As an** Agent, **I want** to list the agents of my project, **so that** I know whom I can talk to.

```gherkin
Scenario: Listing shows the caller's project only
  Given root agent "R1" and its Sub-agent "H1" in project "shop"
  And root agent "B1" in project "blog"
  When "R1" lists agents
  Then it sees "R1" and "H1", oldest first, and not "B1"
  And "H1" is shown with role, state, Parent Agent "R1", Spawn Depth 1 and its branch
```

### US-05 — Send messages and read the Inbox [P0]
**As an** Agent, **I want** to send messages to agents of my project and read mine, **so that** we can coordinate.

```gherkin
Scenario: A message reaches the target's Inbox
  Given agents "R1" and "H1" of project "shop"
  When "R1" sends "use JWT" to "H1"
  And "H1" reads its Inbox
  Then "H1" receives one message "use JWT" from "R1"

Scenario: A read message is not handed out again
  Given "H1" already read the message "use JWT"
  When "H1" reads its Inbox again
  Then "H1" receives no message

Scenario: Messages arrive oldest first
  Given "R1" sent "a" and then "b" to "H1"
  When "H1" reads its Inbox
  Then "H1" receives "a" then "b"

Scenario: A message to another project's agent is refused as unknown
  Given root agent "B1" of project "blog"
  When "R1" of project "shop" sends "hello" to "B1"
  Then it is refused as not found, with "agent not found"
  And the Inbox of "B1" stays empty

Scenario: A message to an unknown agent is refused
  When "R1" sends "hello" to an unknown agent
  Then it is refused as not found, with "agent not found"

Scenario: An empty message is refused
  When "R1" sends an empty message to "H1"
  Then it is refused as invalid, with "message body is required"
```

### US-06 — Report a result [P0]
**As a** Sub-agent, **I want** to report my finished task to my Parent Agent with my change counts, **so that** the
parent can review and merge.

```gherkin
Scenario: A Sub-agent reports with its change counts
  Given Sub-agent "H1" of "R1" whose Worktree has one new file with 3 lines
  When "H1" reports "login done"
  Then the Inbox of "R1" holds a Result Report from "H1" containing "login done"
  And the report says 1 file changed, 3 lines added, 0 lines removed
  And "H1" receives the same counts

Scenario: A Sub-agent that changed nothing reports zero changes
  Given Sub-agent "H1" whose Worktree has no changes
  When "H1" reports "nothing to do"
  Then the Result Report says 0 files changed, 0 lines added, 0 lines removed

Scenario: A root agent cannot report
  When root agent "R1" reports "done"
  Then it is refused as not allowed now, with "agent has no parent to report to"
```

### US-07 — Claude Code agents are wired to the bridge [P0]
**As a** Developer, **I want** every Claude Code agent to load the bridge and see unread messages each turn,
**so that** orchestration works without extra set-up.

```gherkin
Scenario: A Claude Code agent is started with the bridge and the turn reminders
  Given project "shop" is registered and open
  When the Developer starts a Claude Code agent for "shop"
  Then the agent's program is told to load the bridge "cajex-orchestrator" run by this Cajex program
  And it is told to show unread messages when a turn begins and when it is about to stop

Scenario: A spawned Claude Code agent is wired the same way
  When "R1" spawns "Worker"
  Then the Sub-agent's program is told to load the bridge and the turn reminders

Scenario: A program that is not Claude Code only gets its Agent Token
  When the Developer starts "sh" for project "shop"
  Then the program receives its Agent Token
  And it is not told to load the bridge

Scenario: Unread messages are shown when a turn begins
  Given "H1" has one unread message "use JWT"
  When a turn of "H1" begins
  Then "use JWT" is shown to "H1"
  And the message is marked read

Scenario: Unread messages hold back an agent that is about to stop
  Given "H1" has one unread message "use JWT"
  When "H1" is about to stop
  Then "H1" is told to continue, with "use JWT" as the reason

Scenario: Nothing is shown when there is no unread message
  Given "H1" has no unread message
  When a turn of "H1" begins or "H1" is about to stop
  Then nothing is shown and "H1" is not held back
```

### US-08 — Try the bridge by hand [P1]
**As a** Developer, **I want** command-line commands that act with an Agent Token, **so that** I can try the
orchestrator without Claude Code.

```gherkin
Scenario: The bridge answers tool calls for the agent holding the Agent Token
  Given the Agent Token of root agent "R1"
  When the Developer runs the bridge command with that Agent Token and calls its tools
  Then the tools "cajex_spawn_agent", "cajex_list_agents", "cajex_send_message", "cajex_read_inbox" and "cajex_report_result" are offered
  And each answers for project "shop"

Scenario: The bridge command without an Agent Token stops at once
  When the Developer runs the bridge command without an Agent Token
  Then it ends unsuccessfully, saying the Agent Token is not set

Scenario: Commands spawn, list, send and report by hand
  Given the Agent Token of root agent "R1"
  When the Developer spawns "Worker", lists agents, and sends "hi" to "Worker" with the command line
  Then the spawn prints the new agent's identity and branch
  And the list shows "R1" and "Worker"
  And reading the Inbox of "Worker" with its Agent Token prints "hi"

Scenario: A command-line refusal ends unsuccessfully
  When the Developer sends an empty message with the command line
  Then the command ends unsuccessfully, printing "message body is required"
```

---

## 4. Business Flow & Logic

- **Core Business Rules:**
  - An Agent Token binds project, agent, Spawn Depth and expiry (seven days after issue), signed with a secret kept
    owner-only in the Cajex Home. It is issued every time an agent starts.
  - The project of every bridge request is the project inside the Agent Token. No request carries a project.
  - Spawn: validate name, role, task → the project must be open → the Worktree is made in the project's repository
    (Base Branch: given, else the caller's branch, else the repository's current branch) → the Sub-agent starts in it
    with Spawn Depth = caller's + 1 and Parent Agent = caller. If the Sub-agent cannot start, the new Worktree is
    removed again.
  - Spawned agents run the spawn program (default Claude Code) with: the
    bridge set-up (Claude Code only), then the Developer's extra spawn options, then the end-of-options marker `--`,
    then the task as first message. The marker means a task can never pass options (and so more privilege, such as
    `--dangerously-skip-permissions` or `--settings=<file>`) to the Sub-agent's program.
  - Inbox: unread messages for the reading agent within its project, oldest first; reading marks them read atomically.
  - Result Report: addressed to the Parent Agent, kind "result report", text includes the summary, the branch and the
    change counts (files changed, lines added, lines removed) of the Sub-agent's Worktree against the point where its
    branch left its Base Branch — committed, uncommitted and new files counted, ignored files not.
- **Edge Cases:** the Agent Token is not tied to the agent still running; messages to exited agents are kept; a
  Sub-agent whose program cannot start leaves no Worktree behind.

---

## 5. UI/UX Design & Interaction

- No screens. The bridge is a standard MCP tool server named `cajex-orchestrator`; the turn reminder shows text like:
  `[cajex] 1 unread message` followed by each message's sender, kind, time and text.

---

## 6. Non-Functional Requirements

- **Security:** project isolation is enforced by the Daemon from the Agent Token alone; the token secret and the
  per-agent set-up files are readable by the owner only; tokens are compared in constant time; a task prompt always
  reaches the spawned program as a positional argument after `--`, so a Sub-agent cannot raise its own privilege.
- **Performance:** a spawn finishes well under 2 seconds on a small repository; reading an Inbox under 50 ms.

---

## 7. Dependencies & Risks

- Depends on project-context (open projects), worktree-lifecycle (Worktrees, git) and agent-runtime (agents).
- Claude Code's hook and configuration options may change; covered by the Claude Code agent set-up only.
- Any program running as the owner can still reach the Daemon's other services directly; the Agent Token protects the
  bridge, not the whole socket (accepted for a single-user machine).

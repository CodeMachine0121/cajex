# ARCH — Hook-reported Program Sessions

Contract: `PRD.md` (US-01 … US-05). Decisions: `BRIEF.md` → Assumptions. Parent design:
`.sdd/2026-12-13-agent-session-resume/ARCH.md` (resume flow unchanged). Vocabulary: `.sdd/UL-MAP.md`
(Program Session, Resumable, Session Report — new).

## 1. Design goal

The Program Session stops being something Cajex fixes once or guesses: the program **reports** it from inside the
agent, through a hook Cajex installs with the agent's launch, as the agent (Agent Token). The Daemon keeps the newest
report per agent (a monotonic `seq`). One new RPC, one new CLI sub-command, one domain rule; every program-specific
detail (hook event, payload field, sub-agent filter, resume form) stays in that program's proxy and in the CLI's hook
protocol parser. Antigravity's session discovery (snapshot, `FindSession`, polling loop) is deleted.

## 2. Change scope

| Area | Change | Why (PRD) |
|---|---|---|
| `proto/cajex/orchestrator/v1/orchestrator.proto` | `rpc ReportProgramSession(ReportProgramSessionRequest{string program_session_id = 1; int64 seq = 2}) returns (ReportProgramSessionResponse{bool recorded = 1})`; `buf generate` | US-01…US-04 |
| `internal/orchestrator/delivery.go` | `Handler.ReportProgramSession`: `authenticate` (token → claims, as `ReportResult`), then `useCase.ReportProgramSession(ctx, claims, dto)` | US-04 token |
| `internal/orchestrator/usecase.go` | `ReportProgramSession(ctx, claims, ProgramSessionReportDto)` → `u.sessions.RecordProgramSession(ctx, agent.ProgramSessionReportDto{AgentID: claims.AgentID, ProgramSessionID, Seq})` | US-04 own only |
| `internal/orchestrator/repository.go` | new consumer interface `IProgramSessionRecorder { RecordProgramSession(ctx, agent.ProgramSessionReportDto) (bool, error) }` (implemented by `AgentUseCase`); mock in `repository_mock.go`; injected through `NewOrchestratorUseCase` or a `Use…` setter, as the composition root needs | — |
| `internal/agent/session_report_usecase.go` (new) | `AgentUseCase.RecordProgramSession` (§3.2) | US-01, US-04 |
| `internal/agent/dto.go` | `ProgramSessionReportDto{AgentID, ProgramSessionID string; Seq int64}` | — |
| `internal/agent/domain.go` | `ProgramSessionIDVo` check (§3.1); `AgentDomain.AcceptProgramSession(id string, seq int64) (changed bool, err error)`; `FixProgramSession` stays for the launch-fixed id; **remove** `NeedsSessionDiscovery` | US-01, US-04 |
| `internal/agent/usecase.go` | `runningAgent.lastReportSeq int64` (guarded by the mutex of `liveAgents`, zero at each launch); **remove** `discoverSession`, its goroutine, `cancelDiscovery`, the final `FindSession`, `sessionDiscoveryInterval/Timeout` and their options | US-02 removal |
| `internal/agent/repository.go`, `dto.go`, mocks | **remove** `IAgentLaunchPreparer.FindSession`, `SessionFindingVo`, `SessionDiscoveryStatus` | US-02 removal |
| `internal/agentprogram/domain.go` | **remove** `DiscoversSession`; `Resumable: true` for Codex; Junie stays false (amended: Junie true since the Junie session resume change, §5); comments on `Resumable` say "reports its session" | US-03 |
| `internal/orchestrator/launch.go`, `dto.go`, `repository.go` | **remove** `AgentLaunchPreparer.FindSession`, `IAgentProgramProxy.FindSession`, `ProgramSessionFindingVo/Status` | US-02 removal |
| `internal/infrastructure/agentprogram/launch/cajex_program.go` | `CajexProgram.SessionHookCommand(protocol)` → `'<cajex>' agent report-session --hook <protocol>` (same quoting as `HookCommand`) | all |
| `.../claudecode` | settings file gains `"SessionStart": [{hooks:[{type:command, command: SessionHookCommand("claude-code")}]}]` (no matcher: every source); `--session-id` at launch and `--resume <id>` unchanged; remove `FindSession` | US-01, US-05 |
| `.../codex` | add `-c hooks.SessionStart=[{hooks=[{type="command",command=<SessionHookCommand("codex")>}]}]`; resume: `resume` sub-command first, then the same framed options, then `<id>`, no task (§3.4); strip `resume`/`fork`-style session choices from the Developer's options (`--last`, `resume`, `fork` as first word); remove `FindSession` | US-03 |
| `.../antigravity` | the global `cajex` hooks entry gains `SessionStart: [session handler]` and `PreInvocation: [inbox handler, session handler]` (§3.5); **delete** `session_store.go`, the snapshot in `Prepare`, `FindSession`, `pending`, `claimed`, `pendingDiscovery`, `canonicalFolder`/`matchesWorkspace` if only discovery used them; resume `--conversation <id>` unchanged | US-02 |
| `.../opencode` | writes `cajex-session.js` (plugin, §3.6) in the agent files folder and names it in the agent's `opencode.json` `"plugin": ["file://<path>"]`; `--session` at launch unchanged; remove `FindSession` | US-01 |
| `cmd/cajex/agent.go` (+ new `cmd/cajex/report_session.go`) | `cajex agent report-session --hook <protocol>` (§3.3); dispatched before the Developer sub-commands, uses `newOrchestratorSession` + `authorize` like `cajex inbox` | all |
| `go.mod` | drop `github.com/glebarez/sqlite` only if nothing else uses it (the Daemon's own store does — keep) | — |
| `docs/`, `.sdd/UL-MAP.md`, `.sdd/REVIEW.md` | Program Session / Resumable rows rewritten; new term Session Report; CLI doc line; progress entry | — |

**Deliberately not touched:** `ResumeProject` and its order/queue rules; the Caller Guard lists (OrchestratorService
is already an agent service, so the new RPC is allowed to token callers and nothing else is widened); Junie's proxy
(amended: changed later, §5); the TUI (it reads `resumable` as before).

## 3. Components

### 3.1 Domain rule (`internal/agent/domain.go`)

```go
// ProgramSessionIDVo is a conversation id a program reported: 1–128 chars, [A-Za-z0-9] first, then [A-Za-z0-9._:-].
// NewProgramSessionIDVo returns ErrProgramSessionInvalid (domainerror invalid argument,
// "program session id is not valid") otherwise.
type ProgramSessionIDVo struct{ value string }

// ReportProgramSession takes a reported session when seq is newer than lastSeq (kept by the caller for the live
// agent). It returns changed=true only when the id differs from the current one; an older or equal seq is ignored
// (changed=false, no error). The unsupported-program and non-Resumable cases ignore the report.
func (a *AgentDomain) ReportProgramSession(id ProgramSessionIDVo, seq, lastSeq int64) (changed bool)
```

`IsResumable` is unchanged (needs a Program Session); Codex now passes the capability check.

### 3.2 `AgentUseCase.RecordProgramSession`

```go
// RecordProgramSession: validate the id (ErrProgramSessionInvalid); under the mutex of liveAgents find the live agent
// (missing → ErrAgentNotRunning "agent <id> is not running", failed precondition); seq <= live.lastReportSeq →
// recorded=false; else live.lastReportSeq = seq and domain.AcceptProgramSession; changed → stage the record;
// unlock; write the staged record (records.writeAll). Returns recorded (true when the seq was taken).
func (u *AgentUseCase) RecordProgramSession(ctx context.Context, dto ProgramSessionReportDto) (bool, error)
```

A frozen agent is live (in `liveAgents.running`) and may report. The Agent Token already binds `AgentID`; the RPC carries no
agent id, so "only its own" holds by construction.

### 3.3 `cajex agent report-session --hook <protocol>`

Reads the hook input JSON from stdin, extracts the session id per protocol, takes `seq = time.Now().UnixNano()` at
process start, calls `ReportProgramSession` with a 2 s timeout. Never fails the agent: exit 0, problems on stderr.

| Protocol | Session id | Skip when | stdout |
|---|---|---|---|
| `claude-code` | `session_id` | `agent_id` present and non-empty (a Claude Code sub-agent) | nothing |
| `codex` | `session_id` | env `CODEX_THREAD_ID` set and different from `session_id` (a nested Codex) | nothing |
| `antigravity` | `conversationId` | `hookEventName == "PreInvocation"` and `invocationNum > 0` (report once per turn) | always `{}` |
| `opencode` | `sessionID` (written by the plugin) | — (the plugin filters child sessions) | nothing |
| `junie` (added later) | `session_id` | — (the hook's `"when": {"scope": "top_level"}` keeps Junie's sub-agents out) | nothing |

No token, no id, or an unknown protocol → nothing reported (unknown protocol: usage, exit 2; Antigravity still `{}`).

### 3.4 Codex resume form

New launch: today's arguments + the SessionStart hook; no session is fixed (Codex chooses; `ProgramSessionID` empty).
Resume: `resume <the same -c overrides, --dangerously-bypass-hook-trust, trust, options, level, -m model> <id>`, no
`--` and no task. `ProgramLaunchAdditionsDto.ProgramSessionID` echoes the id on resume. Codex is not installed on the
author's machine (BRIEF Assumption 6): the form follows Codex's documented `codex resume [OPTIONS] [SESSION_ID]`.

### 3.5 Antigravity hooks

The global `cajex` entry becomes
`{"SessionStart":[S], "PreInvocation":[I, S], "Stop":[I]}` where `I` is the inbox handler (unchanged) and `S` is
`{type: command, command: SessionHookCommand("antigravity"), timeout: 30}`. `putEntry` is already idempotent; a
Developer's session without `CAJEX_AGENT_TOKEN` reports nothing and prints `{}`.

### 3.6 OpenCode plugin (`cajex-session.js`, owner-only, agent files folder)

An ES module exporting `CajexSessionPlugin = async () => ({ event, "chat.message" })`:
- tracks `parentID` of `session.created`/`session.updated` infos in a `Set` of child session ids;
- on `session.created` with no `parentID`, and on every `chat.message` whose `sessionID` is not a child, reports it
  once per change (remembers the last reported id);
- reports by spawning `[<cajex>, "agent", "report-session", "--hook", "opencode"]` (argv, no shell) with
  `{"sessionID": "<id>"}` on stdin, reports chained one after another; any error ignored.
The cajex path is embedded as a JSON string literal (`json.Marshal`), never concatenated raw.

### 3.7 Review round 1 amendments (R1-1, R1-2, R1-3, R1-5)

- **Report origin (R1-2, R1-5).** The report carries the hook protocol (`ReportProgramSessionRequest.hook_protocol`,
  field 3). The Daemon refuses (permission denied, `the report does not come from the agent's own program`) when
  (a) the protocol is not the agent's Agent Program, or (b) the agent's own program process (the pid the Daemon
  started) is not the **nearest ancestor of the calling process that runs the same executable** as that program
  process (a nested `agy` under an Antigravity agent, or any program under another agent, is nearer). The caller's
  ancestry comes from the existing `IProcessTreeProxy` (UDS peer pid → ancestors with their executable); the rule lives
  in the agent domain, the pid/executable lookup in infrastructure. Checked on this machine: `claude` and `agy` agents
  are single processes whose children are the hook/tool shells. `cajex inbox --hook antigravity` (ReadInbox from a hook)
  applies the same origin rule through an equivalent request field, so a nested `agy` cannot read the agent's inbox.
- **First report not lost (R1-1).** `cajex agent report-session` retries `Unauthenticated`, `NotFound` and
  `FailedPrecondition` answers every 200 ms for up to 5 s (inside every program's hook timeout), then gives up
  silently. The Daemon side stays: reports only for live agents.
- **Codex thread id (R1-3).** A Codex agent's environment never carries the Daemon's own `CODEX_THREAD_ID`; the codex
  proxy removes it, so the nesting skip in §3.3 depends only on Codex itself.

## 4. Depth check

- One RPC, one use-case method; the CLI hides every program's payload shape; the domain hides the seq/format rule.
- Removing discovery deletes a polling goroutine, a proxy method on five proxies, two DTOs and a SQLite reader.

## 5. Axis of change

Taken for Junie (branch `feat/junie-session-resume`): the junie proxy writes an owner-only `junie-config.json` whose
`SessionStart` hook (top-level scope only, timeout 30 s) runs `SessionHookCommand("junie")`, passes it with
`--config-location=<file>`, and resumes with `--session-id=<id> --resume` (no `--prompt`); session choices in the
Developer's options (`--session-id`, `--resume`, `--fork-session`) give way. Checked on Junie 26.12.1: the hook gets
`{"hook_event_name":"SessionStart","session_id":"session-…","source":"startup|resume|clear",…}` on stdin and runs
under `/bin/sh -c`. Junie's launcher stays a `bash` parent of the Junie binary, and on macOS a `/bin/sh` that does not
`exec` runs as `/bin/bash`, so the origin rule (§3.7) holds only because the hook is a single simple command, which
`/bin/sh -c` replaces itself with. `SessionHookCommand` must stay one simple command (the junie proxy test pins it).

1. **Junie** (or another program): add a hook in its proxy that runs `SessionHookCommand("<protocol>")`, a row in
   §3.3, `Resumable: true`, and its resume form. Nothing else changes.
2. **Show the session in the TUI**: `AgentDto` already carries the record; add a field.

## 6. Security notes

- `ReportProgramSession` sits in `OrchestratorService` (an agent service): token required, the agent id comes only
  from the token claims; a missing/invalid token → unauthenticated (as `ReadInbox`).
- The id check (§3.1) keeps a reported value from being an option on resume (`--resume <id>`, `--conversation <id>`,
  `--session <id>`, `codex resume … <id>`, Junie's `--session-id=<id> --resume`); it is still passed as its own argv
  element.
- A report only for a live agent; seq guards stale reports; same id → no write (no write amplification per turn).
- Hooks are written only where Cajex writes today: Claude Code's per-agent `--settings` file, Codex `-c` overrides for
  the run, the `cajex` entry of Antigravity's global hooks file (already Cajex's), OpenCode's per-agent config, Junie's
  per-agent `junie-config.json` (read through `--config-location`).

## 7. Traceability

| PRD scenario | Component(s) |
|---|---|
| US-01 Claude Code cleared → new session resumed | claudecode SessionStart hook; CLI `claude-code`; `RecordProgramSession`; resume `--resume <id>` |
| US-01 never reported → launch session | `FixProgramSession` at launch (unchanged) |
| US-01 OpenCode reported session | opencode plugin; CLI `opencode`; resume `--session <id>` |
| US-01 survives a Daemon that went away | record written on report (§3.2) |
| US-01 resumed agent keeps reporting | `lastReportSeq` reset at launch; hooks installed on every launch |
| US-02 Antigravity reported → resumed | antigravity hooks §3.5; CLI `antigravity`; `--conversation <id>` |
| US-02 two in one folder | token identifies the agent; discovery removed |
| US-02 never reported → not resumable | `IsResumable` (no session) |
| US-02 conversation list not used | `session_store.go` and `FindSession` deleted |
| US-02 hook prints `{}` | CLI `antigravity` stdout rule |
| US-03 Codex reported → resumed | codex SessionStart hook; `Resumable: true`; `codex resume … <id>` |
| US-03 Codex never reported | `IsResumable` |
| US-03 Junie (amended) | junie proxy: `junie-config.json` SessionStart hook via `--config-location`; CLI `junie`; `Resumable: true`; resume `--session-id=<id> --resume` |
| US-04 older seq ignored / same id no change | `RecordProgramSession` seq rule; `ReportProgramSession` changed flag |
| US-04 no token | `Handler.authenticate` |
| US-04 invalid id | `ProgramSessionIDVo` |
| US-04 ids of every program | `ProgramSessionIDVo` charset |
| US-04 ended agent | `ErrAgentNotRunning` |
| US-05 Daemon unreachable | CLI timeout, exit 0, stdout rule |
| US-05 Claude sub-agent / nested Codex ignored | CLI skip rules |
| US-05 only launch files | claudecode settings file |

## 8. Test notes

- Unit: `ProgramSessionIDVo` table; `AgentDomain.AcceptProgramSession` (newer/older/equal seq, same id); 
  `RecordProgramSession` (live/not live/invalid/stale/changed writes once); proxies' launch files and arguments
  (Claude Code settings has SessionStart; Codex hook override and resume form; Antigravity hooks entry; OpenCode
  plugin file and config `plugin`); CLI protocol table (`cmd/cajex`, with a stand-in Daemon as `orchestrator_test.go`
  does for `inbox --hook`).
- Acceptance (public entry points only): a real Daemon, agents started with `--program-path <program>=<script>`
  stand-ins whose script runs `cajex agent report-session --hook <protocol>` with a crafted payload on stdin (the
  stand-in inherits `CAJEX_AGENT_TOKEN`), then `cajex daemon stop`/kill + start on a file database, `cajex project
  resume`, and the stand-in's printed arguments show the resumed session. Reports without a token and with bad ids go
  through `OrchestratorService.ReportProgramSession` directly.

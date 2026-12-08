# Project Overview

**Project:** Cajex
**Bounded Context:** Local multi-project agent orchestration (control plane daemon + clients)
**Last Updated:** 2026-12-09
**Status:** Draft

> Drafted autonomously while the owner was away; every section is inferred from `docs/spec.html`,
> `docs/tech-stack.md`, `docs/mvp-plan.md` and `CLAUDE.md`. Items marked *(assumption)* need owner confirmation.

---

## 1. Vision & Mission

- **Problem Statement:** A developer running several AI coding agents across several repositories has no single place that keeps those projects isolated, gives each agent its own conflict-free checkout, lets agents of one project delegate to and talk with each other, and stops them when they run away.
- **Target Users:** A solo developer (the owner first) who drives multiple coding agents on a single macOS machine. *(assumption: single user, single machine)*
- **Success Metrics:**
  - Cajex is used to develop Cajex itself (MVP acceptance).
  - Two projects run agents at the same time with zero cross-project reads or messages.
  - A sub-agent's worktree is ready to use in under 1 second (spec target 300 ms once copy-on-write caching lands).
  - A runaway agent tree is frozen with one action.
- **Out of Scope (MVP):** Remote / multi-machine orchestration, multi-user collaboration, agents other than Claude Code, hosted services, the desktop app, automatic conflict resolution.

---

## 2. Core Tech Stack

| Layer | Technology | Version / Notes |
| :--- | :--- | :--- |
| Frontend | Bubble Tea v2 + Lip Gloss + Bubbles (TUI) | Desktop (Wails v3) deferred to Phase 4 |
| Backend | Go daemon, single binary `cajex` | Go 1.27 |
| API | Connect-RPC + protobuf over Unix Domain Socket | buf for codegen, pinned via `go.mod` tool directives |
| Database | SQLite via GORM + `github.com/glebarez/sqlite` | Pure Go, `AutoMigrate`; `file::memory:` in acceptance tests |
| Infrastructure | Local machine only | macOS first; Linux best-effort |
| Key Libraries | `modelcontextprotocol/go-sdk`, `creack/pty`, `charmbracelet/x/vt`, `stretchr/testify` | |
| External Services | `git` CLI; Claude Code CLI as the agent | |

---

## 3. Architecture Principles

- **Style:** Modular monolith: one daemon process; UIs and the MCP shim are thin clients.
- **Key Patterns:** Go package-by-feature, consumer-defined interfaces, Repository for SQLite, Proxy for every external process (`git`, PTY, file cloning), composition root in `cmd/cajex/main.go`.
- **Folder / Layer Structure:** `internal/<feature>/` (entity, domain, dto, repository interfaces, usecase, delivery); `internal/infrastructure/` implementations; `proto/` contracts; `tui/` client; `test/acceptance/`.
- **Data Flow:** Client → Connect-RPC (UDS) → delivery → UseCase → Domain Model → Repository / Proxy. Agents → `cajex mcp` stdio shim → daemon over UDS with the agent token → orchestrator UseCases. Project context is taken from the token only.

---

## 4. Development Conventions

- **Naming:** `.claude/rules/naming.md` with the overrides in `.claude/rules/architecture/go-package-by-feature.md`.
- **Branching Strategy:** Trunk-based. One short-lived `feat/<feature-slug>` branch per feature in its own git worktree; squash-merged via PR; branch and worktree deleted after merge.
- **Testing Requirements:** Unit tests next to code (testify, table-driven, mock only interfaces); acceptance tests in `test/acceptance/` behind the `acceptance` build tag, one test per PRD scenario, real daemon + in-memory SQLite + temp git repo.
- **Code Review Rules:** Every feature passes `/contract`, `/review` and the acceptance suite on the same HEAD before its PR merges (see `CLAUDE.md`). Max 3 fix rounds, then escalate.
- **Commits:** English Conventional Commits; author and committer `CodeMachine0121 <CodeMachine0121@gmail.com>`.

---

## 5. Non-Negotiables & Constraints

- **Performance SLAs:** Daemon API calls answer under 50 ms locally *(assumption)*; agent output reaches an attached client with no perceptible lag.
- **Security Requirements:**
  - Project isolation is enforced by the daemon, never by client cooperation: every agent request is routed by the project inside its signed token; no API accepts a target project from the caller.
  - The daemon listens only on a Unix Domain Socket with owner-only permissions; no TCP listener.
  - An agent's file operations stay inside its own worktree.
  - Guardrails: max spawn depth 2, 6 active agents per project, 20 messages per minute per project, global freeze.
- **Operational Constraints:** Runs on the developer's machine; no network services required beyond what the agents themselves use.
- **Known Technical Debt:** None yet (greenfield).

---

## 6. Glossary Reference

> Domain terms are maintained in `.sdd/UL-MAP.md`.

| Term | Short Definition |
| :--- | :--- |
| Project | A registered local git repository |
| Project Context | The isolated runtime space of one open project |
| Agent | One coding-agent process running in a PTY for a project |
| Sub-agent | An agent spawned by another agent of the same project |
| Spawn Depth | Distance from the root agent; capped at 2 |
| Worktree | The git worktree owned by exactly one agent |
| Agent Token | Signed credential binding an agent to its project |
| Message / Inbox | Same-project agent notes, pulled from the recipient's inbox |
| Result Report | A sub-agent's "task done" declaration to its parent |

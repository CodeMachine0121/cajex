# Terminal UI — Design

Source of truth for layout, keys, states and colours. `ARCH.md` implements this; `PRD.md` holds the acceptance criteria.

## 1. Research (Mobbin)

Mobbin MCP was available. Searches run (web platform; no terminal apps exist on Mobbin, so patterns were translated):
`developer tool workspace with sidebar, list and detail panes`, `command palette`,
`sidebar list of projects with status badges and counts`, `developer tool connection error state`,
flow `starting a new coding agent task`.

| Reference | What I took |
|---|---|
| [Devin — sessions sidebar + worklog + side panel](https://mobbin.com/screens/1a6ad6ee-a724-4fe4-bfb8-0fcb80f98aeb) | Three columns: narrow list of work items left, conversation/work in the middle, live artefact pane right. Each sidebar row carries a one-word status ("PR is ready") plus a small count. → rail rows: name + state word + count. |
| [Cursor — agent list + chat + terminal pane](https://mobbin.com/screens/9c12aefb-daa1-482a-bbe7-9eaff84f2967) | The live terminal sits in its own right-hand pane, plain monospaced, no chrome. → preview pane is raw text, only a one-line header (agent name · status). |
| [Braintrust — sidebar / list / detail](https://mobbin.com/screens/6c3302d5-0338-49d7-bb8c-66b76d1bfeef) | List-then-detail: selecting a row in the middle column fills the right column. → middle cursor drives the preview. |
| [Modal — app sidebar with live counts](https://mobbin.com/screens/3910777c-e414-4971-a4b9-06f67f18f02c) | "Containers: 0 live · Calls: 0 running" under each item: liveness as a small secondary line/count, green only when > 0. → live count is muted when 0, accent when > 0. |
| [Height / Juicebox — project lists with status pills](https://mobbin.com/screens/7165ecf3-4178-4687-9645-ef7e7b445ec9), [Juicebox](https://mobbin.com/screens/382ea057-f70d-4beb-92f7-49a46b6016ca) | Status is a short coloured pill next to the name, colour = state. Juicebox puts "Quick Find ⌘K" in the sidebar footer. → status badges `RUN` / `START` / `EXIT`, `●`/`○` for open/closed; the help bar always advertises `ctrl+k`. |
| [n8n — command palette grouped by section](https://mobbin.com/screens/28338d7a-25d5-4fd0-8357-9a770b30ac00), [Superhuman — command palette with shortcut hints](https://mobbin.com/screens/3b2b8c5d-bf68-4252-acca-d49b0395e56d), [Luma](https://mobbin.com/screens/a2868ad5-6a82-4c3a-9a1c-c1dd091d1018) | Centered overlay, input on top ("Type a command…"), results grouped (Project / Agent / Worktree / App), each row shows its shortcut on the right; first row pre-highlighted; Enter runs. → same, in a bordered overlay box. |
| [Steep — "Connection failed" card with the raw error and Retry](https://mobbin.com/screens/c70f80de-5c92-4044-b3b5-b44b819647b9), [Neon — inline error with raw message](https://mobbin.com/screens/c14da68e-2920-4a12-9e69-abe3bd9b7819) | Error states name what failed, show the exact technical detail in a monospaced block, and offer one obvious next step. → daemon-away screen: title, socket path in a code-ish line, the command to run, "retrying… · r retry · q quit". |
| [Claude Code / Codex — start a task flow](https://mobbin.com/flows/1d2f13eb-905c-45fb-8b10-350571a13397) | Starting work is one small form with sensible defaults pre-filled (repository, branch, model) and one primary action. → start-agent form pre-fills folder = project root and program = `claude`; Enter starts. |
| [Upwork / HubSpot — transient error toast](https://mobbin.com/screens/c747e972-d0ec-4830-aae0-3557d7837b04) | Action errors appear as a short-lived bar, not a modal. → status-bar message, rose for errors, cleared after 5 s or on the next action. |

## 2. Layout (≥ 80 × 24; panes scale with width)

```
┌ Projects ───────┐┌ Agents · alpha ─────────────┐┌ Preview · a1 · RUN ───────────────────┐
│● alpha       2  ││ RUN  architect              ││$ go test ./...                        │
│○ beta        0  ││  └ RUN  worker-auth         ││ok   internal/auth 0.04s               │
│● gamma       1  ││ EXIT tester           0     ││PASS                                   │
│                 ││                              ││                                       │
│                 ││ Worktrees                   ││                                       │
│                 ││ wt-1a2b3c4d cajex/feature-x ││                                       │
│                 ││                              ││                                       │
└─────────────────┘└──────────────────────────────┘└───────────────────────────────────────┘
 ● daemon online · 3 projects │ ✓ started agent a1          tab pane · s start · x stop · ctrl+k palette · q quit
```

- Column widths: rail 20 cols, middle 32 cols (min), preview takes the rest. Under 100 cols the middle shrinks to 28.
- Focused pane: amber rounded border + amber title; other panes slate border.
- Selected row: amber `▌` gutter + bold text in the focused pane; slate-highlighted (no gutter) in unfocused panes.
- Rail row: `●` open (cyan) / `○` closed (muted) · name · live count right-aligned (amber when > 0, muted when 0).
- Agent row: status badge (`RUN` emerald, `START` amber, `EXIT` muted; exit code shown, rose when non-zero) · name;
  children indented 2 per depth with `└ `.
- Worktree rows under a muted `Worktrees` heading: `wt-id` muted + branch.
- Preview header: agent name · status; body is the emulated screen (plain text, last rows that fit).
- Status bar: left = daemon state (`● daemon online · N projects` cyan / `○ daemon offline` rose); middle = last message
  (`✓` emerald success, `✗` rose error, cleared after 5 s); right = key hints for the focused pane.

### Overlays

```
        ╭ Cajex Everywhere ─────────────────────────────╮
        │ > stop█                                       │
        │ AGENT                                         │
        │ ▌Stop agent                               x   │
        │ ...                                           │
        ╰───────────────────────────────────────────────╯
```

- Palette: centered, 56 cols, amber border, input line `> `; rows grouped by `PROJECT` / `AGENT` / `WORKTREE` / `APP`
  headings; shortcut right-aligned muted; disabled actions muted with their reason shown in the status bar if chosen.
  Empty result: `No matching actions`.
- Forms (add project, start agent): centered box, labelled text inputs, `tab` next field, `enter` submit, `esc` cancel.

### Daemon-away screen (replaces everything)

```
                     ✗ Cannot reach the Cajex daemon

                     looked for: /Users/me/.cajex/cajex.sock
                     start it with:  cajex daemon

                     retrying every 2s · r retry now · q quit
```

## 3. Key bindings

| Key | Where | Action |
|---|---|---|
| `tab` / `shift+tab` | anywhere | switch focus between rail and middle (the preview is display-only) |
| `↑` `↓` / `k` `j` | rail, middle | move selection (middle moves across agents then worktrees) |
| `ctrl+k` | anywhere | open command palette |
| `a` | anywhere | add project (form) |
| `o` | anywhere | open / close selected project (toggle) |
| `s` | anywhere | start agent in selected project (form) |
| `x` | anywhere | stop selected agent |
| `enter` | middle on an agent | attach to agent |
| `m` | middle on a worktree | merge worktree |
| `r` | anywhere | refresh now (also: retry on daemon-away screen) |
| `q` / `ctrl+c` | anywhere (not in a form) | quit |
| `esc` | palette / form | close |

## 4. States

| State | Shown |
|---|---|
| Connecting (first load) | status bar `connecting…`, panes empty |
| Daemon away | daemon-away screen; retries every 2 s |
| No projects | rail: `No projects` / `press a to add one` |
| Project selected, no agents | middle: `No agents` / `press s to start one` (or `open the project to start agents` if closed) |
| No worktrees | `Worktrees` heading with `none` |
| No agent selected | preview: `Select an agent to preview its output` |
| Action error | status bar rose `✗ <daemon reason>` |
| Action unavailable | status bar amber `<reason>` (e.g. `open the project first`, `select an agent first`, `attach is not available yet`) |

## 5. Colours (from `docs/spec.html`)

| Token | Hex | Used for |
|---|---|---|
| amber | `#f59e0b` | focus border/title, selection gutter, palette border, live count > 0, `START`, warnings |
| cyan | `#38bdf8` | open marker, daemon online, info, preview header |
| emerald | `#10b981` | `RUN`, success `✓` |
| rose | `#f43f5e` | errors, daemon offline, non-zero exit |
| text | `#f1f5f9` | primary text |
| text-secondary | `#94a3b8` | secondary text, unfocused titles |
| text-muted | `#64748b` | muted, borders of unfocused panes, `EXIT`, hints |

No background colours are painted (the user's terminal background stays); Lip Gloss degrades colours automatically.

## 6. Guardrails additions (F6)

Spec section 06 asks for a "⌘ + ." emergency brake; terminals cannot send ⌘, so the kill switch is `F` (shift+f).

```
┌ Projects ───────┐┌ Agents · alpha ─────────────┐┌ Messages · alpha · 3 ────────────────┐
│● alpha   ‖ !  2 ││ FROZEN architect            ││12:01:07 architect → worker-auth       │
│○ beta        0  ││  └ FROZEN worker-auth       ││  use JWT                              │
│● gamma       1  ││  └ QUEUE  tester        #1  ││12:03:40 worker-auth → architect report│
│                 ││                              ││  login done · 1 file, +3 −0           │
└─────────────────┘└──────────────────────────────┘└───────────────────────────────────────┘
 ● daemon online · 3 projects │ ! rate limit hit in alpha (2 refused) · c clear   f freeze · F freeze all · v messages
```

- Agent badges: `QUEUE` amber with `#<position>` right-aligned muted (where the exit code goes); `FROZEN` cyan.
- Project Rail: before the live count, `‖` cyan when the project is frozen, `!` rose when it carries a rate-limit warning.
- Status bar: while any project carries a warning, a rose `! rate limit hit in <project> (<n> refused) · c clear`
  replaces the middle message area whenever no fresher action message is shown (it is not cleared after 5 s). With
  several flagged projects: `! rate limit hit in <first> and <k> more`.
- Right pane: `v` toggles **Preview ⇄ Messages** of the selected project. Title `Messages · <project> · <count>`.
  Each message: muted `HH:MM:SS` (local time), `sender → recipient`, a muted `report` tag for result reports, then the
  text indented two spaces (wrapped to the pane, all lines). Oldest at the top, scrolled so the newest is visible.
  Empty: `No messages`. Viewing never marks messages read.
- Keys added to §3: `f` freeze / thaw selected project, `F` freeze all projects, `v` messages view, `c` clear the
  selected project's rate-limit warning. Thaw all is in the palette ("Thaw all projects").
- Status messages: `✓ froze <name>` / `✓ thawed <name>` / `✓ froze all projects` / `✓ thawed all projects` /
  `✓ cleared warning of <name>`; a refusal is the usual rose `✗ <daemon reason>`.

# CLAUDE.md

本檔做兩件事：**告訴你什麼情境該讀 `.claude/rules/` 的哪份規範**，以及**定義 feature 的 SDD agent 團隊流程**。

產品知識不寫在這裡：

- 產品規格：[docs/spec.html](docs/spec.html)
- 技術選型、規格修正、里程碑：[docs/tech-stack.md](docs/tech-stack.md)
- 領域詞彙：`.sdd/UL-MAP.md`（由 `/ul-init` 建立）

## 動工前必讀

任何時候要寫或改程式碼，先讀這三份：

- [.claude/rules/architecture/go-package-by-feature.md](.claude/rules/architecture/go-package-by-feature.md) — 本專案採用的架構（共用原則見 [architecture.md](.claude/rules/architecture.md)）
- [.claude/rules/naming.md](.claude/rules/naming.md) — 東西該叫什麼名字
- [.claude/rules/code-style.md](.claude/rules/code-style.md) — 程式碼、註解與畫面文字怎麼寫

整理既有程式碼時，再讀 [.claude/rules/refactoring.md](.claude/rules/refactoring.md)。

**架構檔對共用規則的覆寫以架構檔為準**（見架構檔的「與共用規則的差異」表）。

## 情境對照表

| 我正在做的事 | 去讀 |
| :--- | :--- |
| 決定一段程式碼要放哪個 feature / 資料夾 | [architecture/go-package-by-feature.md](.claude/rules/architecture/go-package-by-feature.md) |
| 新增 entity、domain model、DTO、VO | 架構檔、[naming.md](.claude/rules/naming.md) |
| 想把業務邏輯寫進 entity | 架構檔（Entity 保持乾淨，行為放 Domain Model） |
| 出現 `private` helper 或只被一處使用的 method | [architecture.md](.claude/rules/architecture.md)（三步搬家 / inline 門檻） |
| function 太長、參數太多、兩處程式碼相同 | [architecture.md](.claude/rules/architecture.md)（最多五件事、相同的程式碼放哪裡） |
| 替 function、是非值取名 | [naming.md](.claude/rules/naming.md)（動詞、名詞與是非值） |
| 想在 model 上開工廠或 `fromXxx` 轉換 | [architecture.md](.claude/rules/architecture.md)（轉換寫在來源的 `ToXxx()`；Go 的 `NewXxx` 是建構子） |
| 想用 `interface` 描述一份資料 | [naming.md](.claude/rules/naming.md)（介面只抽象行為；資料一律 struct） |
| UseCase 要收一組參數 | [naming.md](.claude/rules/naming.md)（封裝成 DTO） |
| 想開 `XxxHelper`、`XxxUtils` | [code-style.md](.claude/rules/code-style.md)（原則禁止；不得已才放 `utilities/`） |
| 串接外部資源（含 `git` CLI、PTY、子程序） | [naming.md](.claude/rules/naming.md) + 架構檔差異表（一律 `Proxy`，介面以能力命名） |
| 定義介面 | 架構檔（放在消費它的 feature 的 `repository.go`） |
| 一個 feature 要用另一個 feature 的能力 | [naming.md](.claude/rules/naming.md)（跨 feature 的消費端介面：`Reader` / `Runner` / `Provisioner`…，禁 `Manager`） |
| 存取 SQLite、改資料表結構 | [persistence.md](.claude/rules/persistence.md)（Code First、GORM `AutoMigrate`、禁手寫 SQL） |
| 寫單元測試、需要 mock | [testing.md](.claude/rules/testing.md) → [testing/go-package-by-feature.md](.claude/rules/testing/go-package-by-feature.md) |
| 寫 AC 整合測試 | [testing/go-package-by-feature.md](.claude/rules/testing/go-package-by-feature.md)（`test/acceptance/`、build tag、in-memory SQLite） |
| 寫 daemon 的週期性工作（Worktree GC 等） | [background-jobs.md](.claude/rules/background-jobs.md) |
| 選型別、宣告變數、包錯誤 | [code-style.md](.claude/rules/code-style.md) |
| 寫註解、錯誤訊息、畫面或 CLI 的文字 | [code-style.md](.claude/rules/code-style.md)（註解、給人看的文字） |
| 重構、搬行為、改名字 | [refactoring.md](.claude/rules/refactoring.md)（行為不變、先搬再改名、對外名稱保留舊名） |
| 加 TUI 的頁面、彈窗或按鍵 | 架構檔（「TUI 的分工」） |

完整索引見 [.claude/rules/README.md](.claude/rules/README.md)。

## 不可妥協的幾條

只有架構檔在「與共用規則的差異」表裡**明確寫出**的才可以例外：

1. **依賴方向永遠指向業務核心**，核心不認識 Connect-RPC / MCP / ORM / 任何 SDK。
2. **Entity 是乾淨的 Data Model**，業務行為放 Domain Model（`Domain` 後綴）。
3. **行為住在它操作的資料旁邊**——沒有 static helper。
4. **model 內沒有 static 式工廠或轉換**：`a.ToB()`，不是 `NewBFromA(a)`。
5. **`interface` 只抽象行為，不抽象資料**；UseCase 的參數用 DTO。
6. **介面以「能力」命名，不以「供應商」命名。**
7. **一律 Code First**，schema 交給 GORM，不手寫 SQL / DDL。
8. **測試只驗業務行為**，mock 只用 testify/mock 對介面產生，內部邏輯用真實實例。
9. **一個 function 最多五件事，不留只用一次的 `private` method**；行為搬給擁有資料的物件，不是切碎。
10. **重構不改行為**，也不為了通過而改測試的預期值。

規則跟專案現實衝突時，**改規則、進 commit**，不要讓程式碼跟文件漂移。

---

## Feature workflow (SDD agent team)

Work runs as **Cajex agents**: a lead agent spawns its team with `cajex_spawn_agent` and hands off through files and
`cajex_send_message`. The step-by-step run book — spawning, waiting, merging — is [.sdd/PLAYBOOK.md](.sdd/PLAYBOOK.md).
Agents hand off through files, not through conversation context: pass a path, never paste a document.

### Process tiers

| Tier | When | Process |
|---|---|---|
| **1** | Bug fix or small change: < ~400 changed lines, no Sensitive path (`.sdd/REVIEW.md`), no proto change, no new feature | **One agent**: change + tests, update every SDD doc the change makes wrong, `/review` on the diff, ship per PLAYBOOK step 7. No new feature folder. |
| **2** | Cross-module feature, security or isolation boundary, protocol change (proto, MCP tool, hook) | **Full SDD** in `.sdd/{yyyy-MM-dd}-{feature-slug}/`: BRIEF → PRD → ARCH, independent AC tests, `/contract` + `/review` by a different model than the author, `/pr-prep`. |

When in doubt, it is Tier 2.

### Roles (Tier 2)

| Agent | Spawned as | Skills | Owns (writes) | Must not touch |
|---|---|---|---|---|
| main-agent | `new_worktree` from `main` | `/clarify` → `/prd` → `/architecture`, later `/pr-prep` and the merge | `BRIEF.md`, `PRD.md`, `ARCH.md`, `PR.md` | source code |
| imple-agent | `role: coder`, `shared_worktree` with main-agent | `/implement` (code-first) → `/improve-codebase`, `/commit` | production code, `*_test.go` and mocks inside `internal/`, `tui/`, `cmd/` | `test/acceptance/`, SDD docs |
| ac-agent | `role: tester`, `new_worktree` on `<feature branch>-ac` | `/ac-prep` (PREPARE), later `/ac-prep verify` | `test/acceptance/`, `AC-PLAN.md`, `AC-REPORT.md` | production code, unit tests |
| review-agent | `role: reviewer`, shared worktree, `model` ≠ the author's (fallback: a model-override sub-session) | `/contract` → `/review` | `CONTRACT.md`, `REVIEW-REPORT.md` | any code (read-only) |

The review must run on a **different model from the author** so it is not anchored on the author's reasoning: the
lead spawns review-agent with `cajex_spawn_agent`'s `program` set to another installed Agent Program (Claude Code,
Codex, OpenCode, Junie, Antigravity) and/or its `model` set to one other than the author's (`cajex_list_programs` shows
what each program reports; the Developer's Allowed Models, `--program-models`, limit the choice when set). When neither is possible, the
reviewer runs `/contract` and `/review` in a fresh sub-session with an explicit model override instead (see PLAYBOOK).

### Flow (Tier 2)

1. **main-agent** — `/clarify` → `BRIEF.md`, `/prd` → `PRD.md` (Gherkin AC), `/architecture` → `ARCH.md`.
   **Gate:** the owner approves `PRD.md` and `ARCH.md`; when the owner is away (autonomous run), main-agent approves
   them itself and records every judgement call under **Assumptions** in `BRIEF.md`.
2. **In parallel**, once the gate passes:
   - **imple-agent** — `/implement` in code-first mode, then `/improve-codebase` to refactor the slice. Unit tests stay green; commit per `/commit`.
   - **ac-agent** — `/ac-prep` in PREPARE mode: plans every AC scenario from `PRD.md` in `AC-PLAN.md` and writes acceptance tests against the public entry points named in `ARCH.md` (Connect-RPC services, MCP tools, CLI sub-commands). It writes from the spec only and does not read the implementation (black-box), so the tests stay an independent oracle. PREPARE ends when every test is red because the feature is missing, or its green is explained; none is broken. That needs a worktree without the implementation, hence the branch of its own.
3. Once both report done, main-agent brings the tests onto the feature branch and **ac-agent** runs `/ac-prep verify` there: the tests were not bent since PREPARE, and all are green. It writes `AC-REPORT.md` (scenario → pass/fail).
4. **review-agent** — `/contract` first (uses `PRD.md` and `AC-REPORT.md` as evidence), then `/review` (bug + security pass) in a fresh context.
5. **Fix loop** — any Important finding, contract violation, or failing AC goes back to imple-agent as a pointer to the report file. After the fix: ac-agent runs `/ac-prep verify` again, review-agent re-reviews only what changed. **Max 3 rounds**; still failing → stop and report `BLOCKED`.
6. **main-agent** — `/pr-prep` once contract, review and AC are all green on the same HEAD, then ships per PLAYBOOK step 7:
   rebase on `origin/main`, PR with `gh pr create`, CI green, fast-forward `main` to the branch **keeping every
   commit** (never squash), delete the branch. **Never `gh pr merge`.**

### Waiting and hand-off

Nothing is typed into an agent's terminal, but an idle agent is woken when a request, a reply to its request, a result
report or a quiet notice arrives (Agent Wake). A reply to a reply wakes nobody: send new work as a request, not with `reply_to`. So an agent that waits for a teammate **ends its turn** when
`cajex_list_agents` shows its own `wake` as `woken`; otherwise (`not_woken`, `cannot_be_woken`, or a Daemon that shows no
`wake`) it runs a **background** loop polling `cajex inbox` (PLAYBOOK, "Waiting for teammates") and never ends its turn
without that loop or `cajex_report_result`. An agent may stop the agents it spawned
(its Agent Subtree, PR #25) and ask to remove an idle worktree of its Project, which waits for the Developer's answer in
the TUI; every other Developer action (projects, freeze, Terminals, other teams) is refused with
"this action is for the Developer only".

### Escalation rules

- A failing AC test is a code bug by default. If imple-agent believes the **test or the spec** is wrong, it does not edit the test: it raises it to main-agent, who either fixes `PRD.md` (and ac-agent updates the test) or confirms the test.
- Any spec ambiguity found mid-implementation goes to main-agent, not guessed in code. Wording and terminology are decided by the agents and recorded in `.sdd/UL-MAP.md`.

### Test commands

```bash
go build ./... && go vet ./...                   # always
golangci-lint run                                # lint, same config as CI (.golangci.yml)
go run ./tools/singleuse                         # private functions used in one place only (.claude/rules/architecture.md)
go test ./...                                    # unit tests (imple-agent)
go run ./tools/testshards -tags acceptance ./test/acceptance   # all acceptance tests, six processes at a time (ac-agent)
```

Acceptance tests start a real daemon against an in-memory SQLite (`file::memory:`) and a throwaway git repo in `t.TempDir()`;
everything is torn down in `t.Cleanup`. CI (`.github/workflows/ci.yml`) runs all of these, plus `-race` and govulncheck, on Linux as parallel jobs; macOS is checked locally before shipping (PLAYBOOK step 7). Details: [testing/go-package-by-feature.md](.claude/rules/testing/go-package-by-feature.md).

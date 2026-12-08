# CLAUDE.md

本檔做兩件事：**告訴你什麼情境該讀 `.claude/rules/` 的哪份規範**，以及**定義 feature 的 SDD agent 團隊流程**。

產品知識不寫在這裡：

- 產品規格：[docs/spec.html](docs/spec.html)
- 技術選型、規格修正、里程碑：[docs/tech-stack.md](docs/tech-stack.md)
- 領域詞彙：`.sdd/UL-MAP.md`（由 `/ul-init` 建立）

## 動工前必讀

任何時候要寫或改程式碼，先讀這兩份：

- [.claude/rules/architecture/go-package-by-feature.md](.claude/rules/architecture/go-package-by-feature.md) — 本專案採用的架構（共用原則見 [architecture.md](.claude/rules/architecture.md)）
- [.claude/rules/naming.md](.claude/rules/naming.md) — 東西該叫什麼名字

**架構檔對共用規則的覆寫以架構檔為準**（見架構檔的「與共用規則的差異」表）。

## 情境對照表

| 我正在做的事 | 去讀 |
| :--- | :--- |
| 決定一段程式碼要放哪個 feature / 資料夾 | [architecture/go-package-by-feature.md](.claude/rules/architecture/go-package-by-feature.md) |
| 新增 entity、domain model、DTO、VO | 架構檔、[naming.md](.claude/rules/naming.md) |
| 想把業務邏輯寫進 entity | 架構檔（Entity 保持乾淨，行為放 Domain Model） |
| 出現 `private` helper 或只被一處使用的 method | [architecture.md](.claude/rules/architecture.md)（三步搬家 / inline 門檻） |
| 想在 model 上開工廠或 `fromXxx` 轉換 | [architecture.md](.claude/rules/architecture.md)（轉換寫在來源的 `ToXxx()`；Go 的 `NewXxx` 是建構子） |
| 想用 `interface` 描述一份資料 | [naming.md](.claude/rules/naming.md)（介面只抽象行為；資料一律 struct） |
| UseCase 要收一組參數 | [naming.md](.claude/rules/naming.md)（封裝成 DTO） |
| 想開 `XxxHelper`、`XxxUtils` | [code-style.md](.claude/rules/code-style.md)（原則禁止；不得已才放 `utilities/`） |
| 串接外部資源（含 `git` CLI、PTY、子程序） | [naming.md](.claude/rules/naming.md) + 架構檔差異表（一律 `Proxy`，介面以能力命名） |
| 定義介面 | 架構檔（放在消費它的 feature 的 `repository.go`） |
| 存取 SQLite、改資料表結構 | [persistence.md](.claude/rules/persistence.md)（Code First、GORM `AutoMigrate`、禁手寫 SQL） |
| 寫單元測試、需要 mock | [testing.md](.claude/rules/testing.md) → [testing/go-package-by-feature.md](.claude/rules/testing/go-package-by-feature.md) |
| 寫 AC 整合測試 | [testing/go-package-by-feature.md](.claude/rules/testing/go-package-by-feature.md)（`test/acceptance/`、build tag、in-memory SQLite） |
| 寫 daemon 的週期性工作（Worktree GC 等） | [background-jobs.md](.claude/rules/background-jobs.md) |
| 選型別、宣告變數、包錯誤 | [code-style.md](.claude/rules/code-style.md) |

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

規則跟專案現實衝突時，**改規則、進 commit**，不要讓程式碼跟文件漂移。

---

## Feature workflow (SDD agent team)

Each feature gets its own agent team. All SDD artifacts live in `.sdd/{yyyy-MM-dd}-{feature-slug}/`.
Agents hand off through these files, not through conversation context: pass a path, never paste a document.

### Roles

| Agent | Model | Skills | Owns (writes) | Must not touch |
|---|---|---|---|---|
| main-agent | opus | `/clarify` → `/prd` → `/architecture`, later `/pr-prep` | `BRIEF.md`, `PRD.md`, `ARCH.md`, `PR.md` | source code |
| imple-agent | sonnet | `/implement` (code-first) → `/improve-codebase`, `/commit` | production code, `*_test.go` and mocks inside `internal/` | `test/acceptance/`, SDD docs |
| ac-agent | sonnet | — | `test/acceptance/`, `AC-REPORT.md` | production code, unit tests |
| review-agent | opus | `/contract` → `/review` | `CONTRACT.md`, `REVIEW-REPORT.md` | any code (read-only) |

Model rationale: opus where ambiguity or judgment decides the outcome (requirements, design, independent review);
sonnet where the spec already pins the work down (coding, turning Gherkin into tests). review-agent deliberately
runs on a different model from imple-agent so the review is not anchored on the author's reasoning.

### Flow

1. **main-agent** — `/clarify` → `BRIEF.md`, `/prd` → `PRD.md` (Gherkin AC), `/architecture` → `ARCH.md`.
   **Gate:** the user approves `PRD.md` and `ARCH.md` before anything else starts.
2. **In parallel**, once the gate passes:
   - **imple-agent** — `/implement` in code-first mode, then `/improve-codebase` to refactor the slice. Unit tests stay green; commit per `/commit`.
   - **ac-agent** — extracts every AC scenario from `PRD.md` (fallback `BRIEF.md`) and writes acceptance tests against the public entry points named in `ARCH.md` (Connect-RPC services, MCP tools, CLI sub-commands). It writes from the spec only and does not read the implementation (black-box), so the tests stay an independent oracle. Tests are expected to fail until implementation lands.
3. **ac-agent** runs the acceptance suite once imple-agent reports done, and writes `AC-REPORT.md` (scenario → pass/fail).
4. **review-agent** — `/contract` first (uses `PRD.md` and `AC-REPORT.md` as evidence), then `/review` (bug + security pass) in a fresh context.
5. **Fix loop** — any Important finding, contract violation, or failing AC goes back to imple-agent as a pointer to the report file. After the fix: ac-agent re-runs the suite, review-agent re-reviews only what changed. **Max 3 rounds**; still failing → stop and escalate to the user.
6. **main-agent** — `/pr-prep` once contract, review and AC are all green on the same HEAD.

### Escalation rules

- A failing AC test is a code bug by default. If imple-agent believes the **test or the spec** is wrong, it does not edit the test: it raises it to main-agent, who either fixes `PRD.md` (and ac-agent updates the test) or confirms the test.
- Any spec ambiguity found mid-implementation goes to main-agent, not guessed in code.

### Test commands

```bash
go test ./...                                    # unit tests (imple-agent)
go test -tags acceptance ./test/acceptance/...   # acceptance tests (ac-agent)
```

Acceptance tests start a real daemon against an in-memory SQLite (`file::memory:`) and a throwaway git repo in `t.TempDir()`;
everything is torn down in `t.Cleanup`. Details: [testing/go-package-by-feature.md](.claude/rules/testing/go-package-by-feature.md).

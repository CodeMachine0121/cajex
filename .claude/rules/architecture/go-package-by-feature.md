# Architecture — Go Package-by-Feature（業務領域分層）

> 先讀 [../architecture.md](../architecture.md) 的共用原則（依賴方向、禁 static、三步搬家）。本檔只寫這個架構特有的部分。

適用：產品 / 平台等級的 Go 專案。本專案（Cajex）是本地 daemon + CLI + TUI，入口不是 HTTP，而是 Connect-RPC（UDS）與 MCP tool。

**同一個業務模組的資料模型、商業邏輯、介面定義與測試集中在同一個資料夾**。高內聚、低耦合，不用跨資料夾跳轉，也避免循環依賴。

## 目錄結構

```text
cajex/
├── proto/cajex/<feature>/v1/  # Connect-RPC 規格（buf + protobuf），一個 feature 一個 proto package
├── gen/                       # buf 產生的程式碼，不手改
├── cmd/
│   └── cajex/
│       ├── main.go            # 單一 binary 的子指令分派：daemon / tui / attach / mcp / inbox / project / worktree / agent …
│       ├── daemon.go          # 組裝根：registerFeatures() 由下往上組一次 Repository / Proxy → UseCase → Handler
│       ├── daemon_*.go        # Daemon 的啟動設定（daemon_settings.go）與所在位置（daemon_place.go）
│       └── running_daemon.go  # 啟動背景 job 與遠端存取、對外服務、依序停止
├── internal/                  # 私有程式碼（編譯器保護，外部不可 import）
│   ├── project/               # 【業務領域模組】範例：Project、Project Context、隔離邊界
│   │   ├── entity.go          # 乾淨的資料模型：只有欄位與 ORM tag
│   │   ├── domain.go          # Domain Model（ProjectDomain）：業務行為住這裡
│   │   ├── dto.go             # 進出的資料物件（XxxDto）
│   │   ├── repository.go      # 消費端介面（Repository / Proxy / 跨 feature 介面）
│   │   ├── repository_mock.go # 介面的 mock（testify/mock）
│   │   ├── usecase.go         # 商業邏輯（struct + method）
│   │   ├── usecase_test.go    # UseCase 測試
│   │   └── delivery.go        # Connect-RPC Handler 與 Register(mux, Deps)
│   ├── agent/                 # Agent 生命週期、PTY 輸出、Spawn Queue、凍結
│   ├── agentprogram/          # 支援的 Agent Program、設定、模型與 Allowance 回報
│   ├── attach/                # cajex attach（raw 終端接上 agent）
│   ├── authorization/         # Caller 判定（Developer / Agent）與 Caller Guard
│   ├── change/                # Worktree 的逐行 Changes 與 Viewed Mark
│   ├── daemon/                # Cajex Home、Guardrail 設定
│   ├── health/                # Health Check
│   ├── job/                   # 背景 job 與 JobScheduler
│   ├── orchestrator/          # Bridge（MCP agent tools）、Agent Token、Message / Inbox、喚醒閒置 agent、Result Report
│   ├── shell/                 # Developer 的 Terminal
│   ├── worktree/              # Worktree 建立 / 合併 / 移除 / GC
│   ├── domainerror/           # 跨 feature 的領域錯誤種類（對映 Connect code）
│   ├── utilities/             # 不得已的純技術工具：rpcerror（錯誤攔截）、terminaltext（終端控制字元過濾）、shellwords（像 shell 一樣切字）、orderedjson（保留成員順序與原文的 JSON 物件編輯）、keyedmutex（依鍵上鎖）、identifier（帶前綴的隨機識別碼）、plural（數量與單複數）
│   └── infrastructure/        # 基礎設施實作
│       ├── sqlite/            # GORM + 純 Go SQLite 的 Repository 實作
│       ├── git/               # 呼叫 git CLI 的 Proxy 實作
│       ├── pty/               # PTY / process group 的 Proxy 實作
│       ├── process/           # 連線對端的 process 與其祖先（macOS / Linux）
│       ├── uds/               # 只給擁有者的 Unix Domain Socket、單一實例鎖
│       ├── filesystem/        # 只給擁有者讀寫的檔案
│       ├── terminal/          # 使用者自己的終端（raw mode、視窗大小）；agent 畫面的終端模擬（ScreenProxy）
│       ├── agentwake/         # 各 Agent Program 喚醒閒置 agent 的 Proxy（waitingline / antigravity / codex）
│       ├── claudecode/        # Claude Code 自己的設定檔（資料夾信任）的 Proxy
│       └── daemonclient/      # CLI / attach 連 daemon 的 Proxy
├── tui/                       # Bubble Tea 前端，是 daemon 的 client：根套件是外框，頁面各一個子套件，client/ 是唯一的 Daemon Proxy
├── test/
│   └── acceptance/            # AC 整合測試（build tag: acceptance）
├── tools/
│   ├── singleuse/             # CI 檢查：只被一處使用的 private function / method
│   └── testshards/            # 把一個 package 的測試分給幾個程序同時跑，CI 與本機共用
├── docs/                      # 產品規格、技術選型、進度
├── go.mod
└── go.sum
```

## 角色

| 檔案 | 角色 | 規則 |
| :--- | :--- | :--- |
| `entity.go` | Entity（資料模型） | **只有欄位與 ORM tag**，不放業務邏輯。可帶 `ToDomain()` / `ToDto()` 這類形狀轉換 |
| `domain.go` | Domain Model | `XxxDomain` 後綴。**所有計算、驗證、狀態轉換都放這裡**。用 `NewXxxDomain(...)` 建立，正規化 / clamp 寫在裡面。不為它定介面 |
| `dto.go` | 進出形狀 | 資料，加上只讀自身欄位的查詢（例：從一組成員挑出某些成員）；業務規則仍屬 Domain Model。命名照 [../naming.md](../naming.md)（`Request` / `Dto`） |
| `repository.go` | 消費端介面 | 由**消費端（UseCase）**定義：Repository、Proxy、跨 feature 介面（命名見 [../naming.md](../naming.md)「跨 feature 的消費端介面」） |
| `usecase.go` | 商業邏輯 | **struct + method**，用 `NewXxxUseCase(...)` 注入依賴與設定 |
| `delivery.go` | 對外入口（Connect-RPC / MCP tool） | **struct + method**。只做 DTO 綁定 / 驗證、把業務錯誤轉成 Connect error code / MCP tool error。每個 feature 自帶 `Register(mux, Deps)`，組裝根一行呼叫一個 |
| `cmd/cajex/daemon.go` | 組裝根 | 啟動時由下往上組一次：`Repository / Proxy → UseCase → Handler`，最後由 Caller Guard 包住整個 mux |

- **一個角色檔混了幾種職責時，依職責拆成 `<職責>_<角色>.go`**（例：`spawn_queue_domain.go`、`stop_usecase.go`、
  `garbage_collection_usecase.go`），測試檔跟著拆（`<職責>_<角色>_test.go`）。依職責拆，不依行數拆；同一個 struct 的
  method 可以分在同 feature 的幾個檔案裡。
- **Handler 內嚴禁直接 `new` UseCase 或 DB 連線。** 一律從建構子注入。
- UseCase 的呼叫鏈：

```
UseCase → repository 介面拿到 entity → entity.ToDomain() → 執行業務行為
        → domain.ToEntity() 存回 / domain.ToDto() 回傳
```

- **entity 與 domain model 不直接回給 Handler**，一律先轉成 DTO。
- `internal/infrastructure/` 實作 feature 定義的介面；依賴方向是 infrastructure → feature，不能反過來。

## 介面：什麼要抽，什麼不抽

遵循 Go 的 **"Accept interfaces, return structs"**，不過度設計。

| 東西 | 抽介面？ | 怎麼注入 |
| :--- | :--- | :--- |
| 碰外部的元件（Repository、Proxy） | **要**，定義在消費端 | 實作由組裝根注入；測試注入 mock |
| 另一個 feature 的能力（例：orchestrator 用 agent、worktree） | **要**，定義在消費端，小而專 | 提供端的 UseCase 由組裝根注入；測試注入 mock |
| 內部純業務邏輯（演算法、計算元件） | **不要** | 直接注入**真實實例** |

被注入的內部元件**必須無狀態（stateless）**，避免並發請求時 data race。

## TUI 的分工

`tui/` 是 Daemon 的 client，不含業務規則。加畫面或按鍵時照這個分工：

| 東西 | 責任 |
| :--- | :--- |
| `Model`（`tui/frame.go`） | 外框：把按鍵、滑鼠與更新交給頁面或彈窗。`Update` 是分派表，不在裡面寫某一頁或某個彈窗的規則 |
| `KeyScopeDomain` | 唯一決定「焦點在這裡時，這個鍵屬於誰」的地方 |
| 頁面（`IPage`，`tui/agents`、`tui/terminals`、`tui/review`） | 協調自己的 `XxxDomain`，不直接認識其他頁面；要換頁就送 `page.PageSwitchMsg` |
| 彈窗（`IPopUp`，一個彈窗一個型別） | 自己的狀態、按鍵、提示與畫面。要做的事在建立時以 function 傳入，不認識 `Model`。其他能力用可選的小介面（`IPopUpPaste`、`IPopUpFollower`…） |
| `XxxDomain` | 狀態與規則：顯示哪些 agent、版面怎麼排、焦點在哪。不需要終端機就能測 |
| `XxxVo` + `View` | 給資料就畫出來，不改狀態 |
| `tui/canvas` | 顏色與無狀態的繪圖；顏色只從這裡拿 |
| `tui/client` | 唯一呼叫 Daemon 的地方，回傳 `tui/window` 的 DTO |

- 一個動作只有一個 id（`tui/page/action.go`）。按鍵與 Command Palette 都走 `runAction`，不各寫一份。
- 新的鍵要同時出現在提示與按鍵清單（`?`）；拿掉的鍵也要從兩處拿掉。
- 畫面改動用 `tui/testdata/*.golden` 驗證；更新後要逐一看過差異。

## 與共用規則的差異（本架構覆寫）

採用本架構時，以下以本檔為準：

| 共用規則（[../naming.md](../naming.md) 等） | 本架構改成 |
| :--- | :--- |
| 介面集中在 `domain/interface/`、一介面一檔 | 介面放在**消費它的 feature 資料夾**的 `repository.go` |
| `Application` / `Controller` 後綴 | `UseCase` / `Handler`（檔名 `usecase.go` / `delivery.go`） |
| 檔名對齊主型別 | feature 內用角色當檔名（`entity.go`、`domain.go`、`usecase.go`…） |
| `Request` 是 HTTP endpoint 的 body | `Request` 是 Connect-RPC / MCP tool 的輸入；proto 產生的型別只留在 `delivery.go`，進 UseCase 前先轉成 `Dto` |
| 外部資源指外部 API | 本機外部程序也算外部資源，一律走 `Proxy`：`git` CLI（`IWorktreeProxy`）、PTY / 子程序（`IProcessProxy`）、process 樹（`IProcessTreeProxy`）、只給擁有者的檔案（`IPrivateFileProxy`）；日後的依賴快取 CoW 用 `IFileCloneProxy` |
| `XxxHelper` 不得已才放 `utilities/` | `tui/canvas`（顏色、格線幾何、無狀態的繪製函式）是 TUI 專屬的繪圖層，留在 `tui/` 內；`tui/` 的分層與套件見 `.sdd/2026-12-09-tui/ARCH.md` §11 |

沒列在表上的共用規則（禁 static、`toXxx()` 轉換、Proxy 命名、Code First…）照常適用。

## 測試

見 [../testing/go-package-by-feature.md](../testing/go-package-by-feature.md)。

# Testing — Go Package-by-Feature

> 先讀 [../testing.md](../testing.md) 的共用原則。本檔只寫這個架構特有的部分。
> 架構本身見 [../architecture/go-package-by-feature.md](../architecture/go-package-by-feature.md)。

## 測試重心

- **重兵部署在 `UseCase` 層**：正常流程（happy path）與邊界錯誤（edge cases）都要測。
- **Domain Model（`domain.go`）直接單元測試**：不需要 mock，給輸入、驗結果。
- 顆粒度是**元件級（component-level）**：
  - 對外依賴（`Repository` / `Proxy`）→ **mock**，模擬各種回應與錯誤。
  - 內部無狀態業務元件 → **真實實例**直接注入。

## 工具

- 斷言：`github.com/stretchr/testify` 的 `assert` / `require`。
- Mock：`testify/mock`。
- 寫法：**Table-Driven Tests** + `t.Run()` 子測試。每個子測試自己 new 一份 mock。

## 檔案擺放

| 檔案 | 位置 | 說明 |
| :--- | :--- | :--- |
| 單元測試 `*_test.go` | 同 feature 資料夾，**同一個 package** | 例：`internal/project/usecase_test.go` |
| Mock `*_mock.go` | 同 feature 資料夾 | 例：`internal/project/repository_mock.go`。獨立成檔，給多個測試共用 |
| AC 整合測試 | `test/acceptance/`，檔首 `//go:build acceptance` | 由 ac-agent 擁有。一個 Gherkin scenario 對應一個子測試，以 scenario 命名 |

## 兩套測試分開跑

```bash
go test ./...                                         # 單元測試（不含 acceptance tag，要快）
go test -tags acceptance -run 'TestWorkspace_US08' ./test/acceptance/   # AC 整合測試：開發中只跑相關的
go run ./tools/testshards -tags acceptance ./test/acceptance            # AC 整合測試：全部，分成 6 個程序同時跑
```

- **開發中只跑相關的測試**；全部的一輪在交出去之前跑一次，CI 會再跑一次。
- 全部的一輪一律用 `tools/testshards`，不用單一個 `go test`：多數測試是一個接一個等，分開跑快好幾倍。每個測試仍然剛好跑一次。
- 一台機器一次只跑一輪 AC 測試，且測試之間不得共用狀態（每個測試有自己的 daemon、home 與 repo）。

AC 測試的規則：

- **從外部驅動**：在測試內啟動真的 daemon（UDS 開在 `t.TempDir()`），透過 Connect-RPC client / MCP shim 呼叫，不直接呼叫 `internal/` 的 UseCase。
- **DB 用 in-memory SQLite**（`file::memory:`），每次測試啟動時由 ORM `AutoMigrate` 建 schema，測試結束即關閉。這是真的 DB 引擎，不是手寫 Fake，不違反 mocking 規則。
- **Git 用真的**：在 `t.TempDir()` 內 `git init` 一個暫存 repo 來測 worktree。
- 不 mock 自家程式碼；只有真正的第三方外部服務可以用 mock 介面替身。
- 啟動的子程序（daemon、agent）一律在 `t.Cleanup` 收掉，不留殘留程序或 worktree。
- 替身程式每輪只寫一次，各測試用 `writeStandIn` 取得：macOS 會在每個新程式檔第一次啟動時逐一檢查，全機排隊，每個測試各寫一份會等到逾時。

## 與共用規則的差異（本架構覆寫）

| 共用規則 | 本架構改成 |
| :--- | :--- |
| 整合 / E2E 測試放 `test/` | AC 整合測試放 `test/acceptance/` 並用 build tag 隔離，與單元測試分開執行 |
| 測試用外部 `<pkg>_test` package（黑箱） | 測試與原始碼**同一個 package**，方便直接取用同目錄的 mock |
| mock 由工具產生 | 可手動建立，但**必須嵌入 `mock.Mock`**、方法內只呼叫 `m.Called(...)`，不准寫任何自訂邏輯（那就是 Fake 了） |

同 package 只是為了方便取用，**仍然只呼叫公開 method、只驗業務結果**，不碰私有欄位。

## 範本

以 `internal/project` 的「登記 Project」為例（節錄，實際程式碼見該資料夾）。

### `internal/project/repository_mock.go`

```go
package project

import (
	"context"

	"github.com/stretchr/testify/mock"
)

type MockProjectRepository struct {
	mock.Mock
}

func (m *MockProjectRepository) FindByRootPath(ctx context.Context, rootPath string) (*Project, error) {
	args := m.Called(ctx, rootPath)
	record, _ := args.Get(0).(*Project)
	return record, args.Error(1)
}
```

### `internal/project/usecase_test.go`

```go
package project

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
)

func TestProjectUseCase_Register(t *testing.T) {
	tests := []struct {
		name          string
		inputPath     string
		mockSetup     func(repository *MockProjectRepository, proxy *MockRepositoryProxy)
		expectedError error
	}{
		{
			name:      "Success: register a new repository",
			inputPath: "/work/shop",
			mockSetup: func(repository *MockProjectRepository, proxy *MockRepositoryProxy) {
				proxy.On("TopLevel", mock.Anything, "/work/shop").Return("/work/shop", nil)
				repository.On("FindByRootPath", mock.Anything, "/work/shop").Return(nil, ErrProjectNotFound)
				repository.On("FindByName", mock.Anything, "shop").Return(nil, ErrProjectNotFound)
				repository.On("Create", mock.Anything, mock.Anything).Return(nil)
				proxy.On("CurrentBranch", mock.Anything, "/work/shop").Return("main", nil)
			},
			expectedError: nil,
		},
		{
			name:      "Fail: repository already registered",
			inputPath: "/work/shop/src",
			mockSetup: func(repository *MockProjectRepository, proxy *MockRepositoryProxy) {
				proxy.On("TopLevel", mock.Anything, "/work/shop/src").Return("/work/shop", nil)
				repository.On("FindByRootPath", mock.Anything, "/work/shop").Return(&Project{RootPath: "/work/shop"}, nil)
			},
			expectedError: ErrProjectAlreadyRegistered,
		},
		{
			name:          "Fail: folder is not absolute",
			inputPath:     "shop",
			mockSetup:     func(*MockProjectRepository, *MockRepositoryProxy) {},
			expectedError: ErrFolderNotAbsolute,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// 1. 每個子測試自己 new mock，並設定預期行為
			repository, proxy := new(MockProjectRepository), new(MockRepositoryProxy)
			tt.mockSetup(repository, proxy)

			// 2. 初始化 UseCase（外部依賴用 mock，內部純邏輯元件傳真實實例）
			useCase := NewProjectUseCase(repository, proxy, NewProjectContextRegistry())

			// 3. 執行
			_, err := useCase.Register(context.Background(), RegisterProjectDto{Path: tt.inputPath})

			// 4. 驗證業務結果與 mock 呼叫
			if tt.expectedError != nil {
				assert.ErrorIs(t, err, tt.expectedError)
			} else {
				assert.NoError(t, err)
			}
			repository.AssertExpectations(t)
			proxy.AssertExpectations(t)
		})
	}
}
```

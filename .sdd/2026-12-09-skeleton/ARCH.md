# Skeleton — Architecture Design

**Status:** Confirmed (autonomous run)
**Source PRD:** `.sdd/2026-12-09-skeleton/PRD.md`
**Tech context:** Go 1.27 single binary · Go package-by-feature · Connect-RPC over UDS · GORM + `github.com/glebarez/sqlite`

---

## 1. Design Goal & Guiding Principle

- **In one sentence:** a `cajex` binary whose `daemon` sub-command owns a Cajex home directory, takes an exclusive
  lock on it, listens on an owner-only Unix Domain Socket, opens a GORM SQLite store, and serves Connect-RPC
  handlers that features register; plus an acceptance harness that drives that binary as a black box.
- **Guiding principle:** **every later feature is add-only.** A feature adds its own proto package, its own
  `internal/<feature>/` folder, its own acceptance test file and **one** `Register` line in `cmd/cajex/daemon.go`.
  Nothing shared has to be edited, so the three parallel Wave-1 worktrees cannot conflict except on that one line each.

---

## 2. Change Scope

| Area | Action | What / Why |
| :--- | :--- | :--- |
| `go.mod`, `go.sum` | **Add** | Module `github.com/CodeMachine0121/cajex`, `go 1.27`; `tool` directives for `github.com/bufbuild/buf/cmd/buf`, `google.golang.org/protobuf/cmd/protoc-gen-go`, `connectrpc.com/connect/cmd/protoc-gen-connect-go` |
| `buf.yaml`, `buf.gen.yaml`, `generate.go` | **Add** | Codegen via `go generate ./...` only (no make, no global installs) |
| `proto/cajex/health/v1/health.proto` | **Add** | First proto package; sets the per-feature layout |
| `gen/` | **Add (generated, committed)** | `protoc-gen-go` + `protoc-gen-connect-go` output; committed so `go build` needs no codegen |
| `cmd/cajex/` | **Add** | Composition root + sub-command dispatch |
| `internal/daemon/` | **Add** | `HomeDomain`: Cajex home resolution and the paths derived from it |
| `internal/health/` | **Add** | Health feature; the template every feature copies |
| `internal/domainerror/` | **Add** | Shared error kinds every feature's sentinel errors use (no dependencies) |
| `internal/utilities/rpcerror/` | **Add** | Connect interceptor mapping domain error kinds → Connect codes (framework glue) |
| `internal/infrastructure/uds/` | **Add** | Home lock, socket listener, h2c HTTP serving with graceful shutdown |
| `internal/infrastructure/sqlite/` | **Add** | `Open(dsn)` for the GORM store |
| `test/acceptance/` | **Add** | Harness + F0 scenarios (owned by ac-agent) |
| `.gitignore` | **Add** | Ignore the built `/cajex` binary |
| `.sdd/UL-MAP.md` | **Modify** | Add *Cajex Home*, *Health Check* |
| `tui/`, MCP SDK, PTY, git proxy | **Not touched** | Later features; `tui`/`attach`/`mcp` are stubs only |
| Any entity / table | **Not touched** | F0 has no records of its own; it only proves the store opens and the migrate convention |

---

## 3. New Classes / Modules

### 3.1 Files

```text
cajex/
├── generate.go                         # package cajex; //go:generate go tool buf lint
│                                       #                //go:generate go tool buf generate
├── buf.yaml  buf.gen.yaml
├── proto/cajex/health/v1/health.proto
├── gen/cajex/health/v1/health.pb.go                 # package healthv1
├── gen/cajex/health/v1/healthv1connect/health.connect.go
├── cmd/cajex/
│   ├── main.go          # version var, sub-command dispatch, exit codes
│   └── daemon.go        # runDaemon: wiring; registerFeatures(): one line per feature
├── internal/
│   ├── daemon/domain.go (+ domain_test.go)          # HomeDomain
│   ├── domainerror/domainerror.go (+ _test)          # Kind, Error, New
│   ├── health/{dto,usecase,usecase_test,delivery}.go
│   ├── utilities/rpcerror/interceptor.go (+ _test)  # ErrorMappingInterceptor
│   └── infrastructure/
│       ├── uds/{listener,server}.go (+ _test)
│       └── sqlite/store.go (+ _test)
└── test/acceptance/{harness.go,main_test.go,skeleton_test.go}
```

### 3.2 Units

| Name | Kind | Responsibility (purpose) | Collaborators | Satisfies |
| :--- | :--- | :--- | :--- | :--- |
| `main` (`cmd/cajex/main.go`) | Composition root | Dispatch `daemon`/`tui`/`attach`/`mcp`/`version`; stubs print `cajex <cmd>: not implemented yet` to stderr, exit 1; no / unknown command prints usage (listing all commands) to stderr, exit 2 | `runDaemon` | US-01 |
| `runDaemon` (`cmd/cajex/daemon.go`) | Composition root | Parse `--home`, `--database`; build `HomeDomain`; create home `0700`; `uds.Listen`; `sqlite.Open`; `registerFeatures`; `uds.Serve` until SIGINT/SIGTERM; close store; exit 0 | all below | US-02…07 |
| `registerFeatures(mux, store, version)` | Composition root | The **only** place features are wired. One statement per feature | feature `Register`s | all |
| `daemon.HomeDomain` | Domain Model | `NewHomeDomain(chosen, environment, userHome string)`: precedence chosen > environment > `<userHome>/.cajex`; methods `Directory()`, `SocketPath()` (`<home>/cajex.sock`), `LockPath()` (`<home>/cajex.lock`), `DatabaseSource(chosen, environment string)` (chosen > env > `<home>/cajex.db`). Pure; also used later by clients (tui, attach, mcp) to find the socket | — | US-02, US-07 |
| `uds.Listen(socketPath, lockPath string) (*Listener, error)` | Infrastructure | Take a non-blocking `flock` on `cajex.lock` (fail → `uds.ErrAlreadyRunning`); only then remove a stale socket file, `net.Listen("unix")`, `chmod 0600`. Rejects socket paths ≥ 104 bytes with a clear error. `Listener.Close()` closes, removes the socket file, releases the lock | OS | US-04, US-05, US-06 |
| `uds.Serve(ctx, net.Listener, http.Handler) error` | Infrastructure | `http.Server` with `Protocols` HTTP/1 + unencrypted HTTP/2 (h2c); on `ctx.Done()` graceful `Shutdown` (5 s) | — | US-03, US-06 |
| `sqlite.Open(dsn string) (*gorm.DB, error)` | Infrastructure | Open via `glebarez/sqlite`, `SetMaxOpenConns(1)` (required for `file::memory:`; harmless for files), ping so the file exists on return. Closing: caller closes `db.DB()` | GORM | US-07 |
| `domainerror.Kind`, `domainerror.Error`, `domainerror.New(kind, message)` | Shared kernel | Business-neutral error categories; features declare sentinels with them; `errors.Is` works on the sentinel | — | convention |
| `rpcerror.NewErrorMappingInterceptor()` | Utility (framework glue) | Unary + streaming interceptor: `*connect.Error` passes through; `domainerror.Error` → mapped code with its message; anything else → `CodeInternal` with message `internal error` (real error logged via `slog`) | Connect | convention |
| `health.HealthUseCase` | UseCase | `Check(ctx) HealthDto` → `{Status: serving, Version}` | — | US-03 |
| `health.Handler` + `health.Register(mux, Deps)` | Delivery | Implements `healthv1connect.HealthServiceHandler`, converts `HealthDto` → proto | `HealthUseCase`, `rpcerror` | US-03 |
| acceptance harness | Test kit | See §6.4 | built binary | US-08 + every later feature |

---

## 4. Modified Components

None — greenfield. (`.sdd/UL-MAP.md` gains two rows.)

---

## 5. Component Relationships

```mermaid
flowchart TD
    CLI[cmd/cajex main] -->|daemon| Run[runDaemon]
    Run --> Home[daemon.HomeDomain]
    Run --> L[uds.Listen: flock + socket 0600]
    Run --> DB[sqlite.Open]
    Run --> Reg[registerFeatures]
    Reg --> H[health.Register]
    H --> UC[HealthUseCase]
    H --> I[rpcerror interceptor]
    Run --> S[uds.Serve h2c]
    T[test/acceptance harness] -->|go build + exec| CLI
    T -->|Connect client over UDS| S
```

---

## 6. Cross-Feature Conventions (binding for F1–F9)

### 6.1 Proto layout

- One package per feature: `proto/cajex/<feature>/v1/<feature>.proto`, `package cajex.<feature>.v1;`.
  Never import another feature's proto; never add messages to a shared file.
- Service name `<Feature>Service` (e.g. `ProjectService`); RPC `Verb` + noun; `<Rpc>Request` / `<Rpc>Response`
  messages; enums prefixed with the enum name and a zero `_UNSPECIFIED` value (`buf lint` STANDARD enforces it).
- `go_package` is set by buf managed mode (prefix `github.com/CodeMachine0121/cajex/gen`); don't write it in `.proto`.
- Generated code lands in `gen/cajex/<feature>/v1/` (`<feature>v1`) and `.../<feature>v1connect/`; it is committed.
- Regenerate with **`go generate ./...`** (runs `go tool buf lint` then `go tool buf generate`). `buf.gen.yaml`
  (v2) uses `local: ["go", "tool", "protoc-gen-go"]` / `["go", "tool", "protoc-gen-connect-go"]`, `opt: paths=source_relative`, `out: gen`.
- Proto types stay inside `delivery.go`; UseCases take and return `Dto`s.

Health contract:

```proto
syntax = "proto3";
package cajex.health.v1;

service HealthService {
  rpc Check(CheckRequest) returns (CheckResponse);
}
message CheckRequest {}
message CheckResponse {
  ServingStatus status = 1;
  string version = 2;
}
enum ServingStatus {
  SERVING_STATUS_UNSPECIFIED = 0;
  SERVING_STATUS_SERVING = 1;
}
```

### 6.2 Feature registration

Every feature exposes, in its `delivery.go`:

```go
type Deps struct { /* interfaces from this feature's repository.go + plain config values */ }

func Register(mux *http.ServeMux, deps Deps) {
    useCase := NewXxxUseCase(deps.XxxRepository /* ... */)
    path, handler := xxxv1connect.NewXxxServiceHandler(NewHandler(useCase),
        connect.WithInterceptors(rpcerror.NewErrorMappingInterceptor()))
    mux.Handle(path, handler)
}
```

- `Deps` holds **interfaces** (declared in the feature's own `repository.go`) and values; a feature package never
  imports `internal/infrastructure/...`.
- Concrete repositories / proxies are built **in `registerFeatures`** in `cmd/cajex/daemon.go`, one statement per feature:
  ```go
  health.Register(mux, health.Deps{Version: version})
  // F1: project.Register(mux, project.Deps{ProjectRepository: mustBuild(sqlite.NewProjectRepository(store))})
  ```
  Failing constructors return an error that `registerFeatures` propagates (daemon exits 1); use a small local helper
  in `daemon.go` if that keeps each feature on one line.
- Features never call each other's UseCases through Go imports of their internals; cross-feature needs go through a
  consumer-defined interface satisfied in `registerFeatures`.

### 6.3 Persistence

- `sqlite.Open(dsn)` once in `runDaemon`; the `*gorm.DB` is passed to repository constructors.
- **Each SQLite repository constructor AutoMigrates its own entity**:
  `func NewProjectRepository(db *gorm.DB) (*ProjectRepository, error) { if err := db.AutoMigrate(&project.Project{}); ... }`.
  No central model list exists, so parallel features never edit a shared file.
- DSN: `--database` flag > `CAJEX_DATABASE` env > `<home>/cajex.db`. Acceptance tests pass `file::memory:`.

### 6.4 Domain error → Connect code mapping

Features declare sentinels in their `domain.go`:
`var ErrProjectNotFound = domainerror.New(domainerror.NotFound, "project not found")`, and UseCases return them
(optionally wrapped with `fmt.Errorf("...: %w", ErrProjectNotFound)`). Handlers return errors unchanged; the
interceptor maps them:

| `domainerror.Kind` | Connect code | Use for |
| :--- | :--- | :--- |
| `InvalidArgument` | `invalid_argument` | Malformed input |
| `NotFound` | `not_found` | Unknown id |
| `AlreadyExists` | `already_exists` | Uniqueness violation |
| `FailedPrecondition` | `failed_precondition` | Valid input, wrong state (e.g. project closed) |
| `PermissionDenied` | `permission_denied` | Cross-project access, worktree escape |
| `Unauthenticated` | `unauthenticated` | Missing / bad agent token |
| `ResourceExhausted` | `resource_exhausted` | Depth limit, rate limit, concurrency cap |
| anything else | `internal` (message `internal error`) | Bugs, I/O; real error logged, never leaked |

The domain error message becomes the Connect error message. MCP tools (F5) map the same `Kind` to tool errors.

### 6.5 Acceptance harness API (`test/acceptance`, package `acceptance`, `//go:build acceptance`)

Owned by ac-agent; written black-box from this section. Files: `harness.go` (helpers), `main_test.go` (`TestMain`),
one `<feature>_test.go` per feature, one `t.Run` per PRD scenario named after the scenario.

```go
// TestMain builds ./cmd/cajex once into a temp dir (BinaryPath) and removes it after m.Run().
var BinaryPath string

type DaemonOption func(*daemonConfig)
func WithHome(dir string) DaemonOption          // default: fresh short temp dir
func WithFileDatabase() DaemonOption            // default is --database file::memory:
func WithEnv(kv ...string) DaemonOption         // extra env, e.g. "CAJEX_HOME=/x", "HOME=/y"
func WithArgs(args ...string) DaemonOption      // replace the default daemon args entirely

type Daemon struct {
    Home       string        // Cajex home directory
    SocketPath string        // <Home>/cajex.sock
    PID        int
    HTTPClient *http.Client  // dials SocketPath (h2c-capable transport)
    BaseURL    string        // "http://cajex"
}
func StartDaemon(t *testing.T, opts ...DaemonOption) *Daemon // waits until Health.Check answers (≤ 5 s), else t.Fatal
func (d *Daemon) Stop(t *testing.T) (exitCode int)           // SIGTERM, wait ≤ 5 s
func (d *Daemon) Kill(t *testing.T)                          // SIGKILL (crash simulation)
func (d *Daemon) Stderr() string                             // captured output

func NewClient[C any](d *Daemon,
    newClient func(connect.HTTPClient, string, ...connect.ClientOption) C) C
// e.g. health := NewClient(d, healthv1connect.NewHealthServiceClient)

type CLIResult struct { ExitCode int; Stdout, Stderr string }
func RunCLI(t *testing.T, env []string, args ...string) CLIResult // runs BinaryPath to completion (10 s timeout)
func StartCLI(t *testing.T, env []string, args ...string) *exec.Cmd // started, killed in t.Cleanup

func NewGitRepo(t *testing.T) string // git init -b main, local user config, one empty commit "initial"
```

Rules:
- Temp homes come from `os.MkdirTemp("", "cajex-")`, **not** `t.TempDir()` — macOS test temp paths can push the
  socket path past the 104-byte UDS limit. Every temp dir is removed in `t.Cleanup`.
- Every started process is stopped in `t.Cleanup` (SIGTERM, then SIGKILL after 5 s). Tests may run `t.Parallel()`.
- Readiness = a successful `HealthService.Check`, never a sleep.
- Helpers import only `gen/...` packages, `connectrpc.com/connect` and the standard library — never `internal/`.

---

## 7. Behavior Details

- **Exit codes:** `0` success; `1` runtime failure (already running, not implemented, home/DB/listen error);
  `2` usage error (no / unknown sub-command, bad flags).
- **Messages (stderr, one line):** `cajex tui: not implemented yet` (likewise `attach`, `mcp`);
  `cajex daemon: a cajex daemon is already running (home <dir>)`. Usage text lists `daemon`, `tui`, `attach`, `mcp`, `version`.
- **`cajex version`** prints `cajex <version>` to stdout; `version` is stamped with `-ldflags "-X main.version=..."`;
  unstamped, it is the module version Go recorded in the binary, else `dev` (see `cmd/cajex/version.go`,
  `docs/development.md`). Health returns the same string.
- **Ready line:** after listening, the daemon logs `cajex daemon listening on <socket>` (slog → stderr).
- **Home:** `--home` > `CAJEX_HOME` > `$HOME/.cajex` (via `os.UserHomeDir`). `os.MkdirAll(home, 0700)` then `chmod 0700`.
- **Startup order:** home → `uds.Listen` (lock first) → `sqlite.Open` → `registerFeatures` → serve. Any failure after
  listening closes the listener (socket removed) before exiting 1.
- **Shutdown:** `signal.NotifyContext(SIGINT, SIGTERM)` → `Serve` returns after graceful shutdown → close DB → `Listener.Close`
  (socket removed, lock released; the lock file itself stays) → exit 0.
  `http.Server` is given the **inner** `net.Listener`, never `*uds.Listener`, because `net/http` closes served listeners
  at the start of `Shutdown`; the lock and the socket file are released only by the explicit `Listener.Close()`.
  `Close` removes the socket only if it is still the file this listener created (`os.SameFile`).
- **No TCP:** the only listener is the UDS.

---

## 8. Extensibility & Handoff Notes

- **Most likely next requirement:** F1–F4 each add a service + persistence/proxy.
- **Where it lands:** new `proto/cajex/<f>/v1`, new `internal/<f>/`, new `internal/infrastructure/...` implementation,
  new `test/acceptance/<f>_test.go`, and one line in `registerFeatures`.
- **How to add it:** copy `internal/health` as the template (dto → usecase → delivery + `Register`); declare
  sentinels with `domainerror`; repository constructor AutoMigrates its entity.
- **Clients (F8 tui, F9 attach, F5 mcp):** resolve the socket with `daemon.NewHomeDomain(...).SocketPath()`, same
  precedence as the daemon, and dial with an h2c transport (copy the harness dialer or add `uds.NewHTTPClient` then).
- **Patterns:** composition root, consumer-defined interfaces, interceptor for cross-cutting error mapping.
- **Do not hardcode:** socket / lock / DB names outside `HomeDomain`; Connect codes outside `rpcerror`.
- **Known debt / deferred:** no daemon auto-start, no stop command, no structured config file, no auth on the socket
  beyond file permissions (agent tokens arrive in F4). Revisit when a client needs to start the daemon itself.

---

## 9. Traceability

| PRD Scenario | Fulfilled by | Verified by |
| :--- | :--- | :--- |
| The terminal UI command is not available yet | `main` dispatch | AC `RunCLI(tui)`: exit≠0, stderr contains `tui: not implemented yet` |
| The attach command is not available yet | `main` dispatch | AC, `attach: not implemented yet` |
| The agent bridge command is not available yet | `main` dispatch | AC, `mcp: not implemented yet` |
| An unknown command shows the command list | `main` usage | AC: exit≠0, stderr names daemon/tui/attach/mcp |
| No command shows the command list | `main` usage | AC, as above |
| The default home folder is the hidden Cajex folder… | `HomeDomain` | AC: `HOME=<tmp>`, no `CAJEX_HOME`, no `--home` → `<tmp>/.cajex/cajex.sock` exists and health answers; unit test |
| The environment chooses the home folder | `HomeDomain` | AC `CAJEX_HOME=A` → `A/cajex.sock`; unit test |
| A start-up choice wins over the environment | `HomeDomain` | AC `CAJEX_HOME=A --home B` → socket in B, A absent; unit test |
| A missing home folder is created for the owner only | `runDaemon` | AC: home mode `0700` |
| A running Daemon answers that it is serving | `health` | AC: `Check` → `SERVING_STATUS_SERVING`, version == `cajex version` output |
| No Daemon, no answer | `uds` (no listener) | AC: `Check` on a socket path with no daemon → Connect `unavailable` / dial error |
| The private address is owner-only | `uds.Listen` | AC: socket mode `0600`, is a socket |
| The Daemon opens no network address | `uds` only listener | AC: `lsof -a -p <PID> -i` lists nothing |
| A second Daemon on the same home folder is refused | `uds.Listen` flock | AC: second `RunCLI daemon` exit 1, stderr `already running`; first still serves |
| A leftover address from a crashed Daemon does not block a start | `uds.Listen` | AC: `Kill` → socket file remains → new daemon serves |
| Daemons on different home folders run side by side | `uds`, `HomeDomain` | AC: two `StartDaemon` both serve |
| A Daemon that is still stopping keeps its home folder | `uds.Listener` (lock held until explicit `Close` after store close; `http.Server` gets the inner listener) | AC: hold a partial HTTP request open on the socket, SIGTERM A, start B → exit 1 `already running`; after A exits, a fresh daemon on A serves |
| Asked to stop, the Daemon exits successfully and removes its address | `runDaemon`, `uds` | AC: `Stop` exit 0, socket gone |
| Records survive a clean restart | `sqlite.Open` file DSN | AC `WithFileDatabase`: `cajex.db` exists; same inode/size not reset after restart; serves |
| A fresh home folder gets a record store | `sqlite.Open` | AC `WithFileDatabase`: `<home>/cajex.db` exists |
| A throwaway Daemon keeps records only in memory | `--database file::memory:` | AC default: serves, no `cajex.db` in home |
| Two throwaway Daemons in parallel tests reach only themselves | harness | AC: two parallel subtests, different `Home`, both serving |
| A throwaway repository is ready to use | `NewGitRepo` | AC: `git rev-list --count HEAD` = 1 on `main` |

---

## 10. Risks & Open Decisions

- **`go tool buf` pulls many modules into `go.mod`.** Accepted: pinned, reproducible codegen with no global installs.
- **UDS path limit (104 bytes on macOS).** `uds.Listen` rejects long paths explicitly; harness uses short temp dirs.
- **`file::memory:` with a pool loses tables across connections.** `SetMaxOpenConns(1)` in `sqlite.Open` for every DSN.
- **flock semantics** are advisory and per open file description; the lock fd is held for the daemon's lifetime.
- **Open for `/implement`:** exact usage text; whether `uds` exposes an `http.Client` constructor now (only if `main` needs one — it does not in F0).

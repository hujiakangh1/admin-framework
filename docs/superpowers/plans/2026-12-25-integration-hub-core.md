# 阶段 0B：流程任务通用层 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 新流程只需写“怎么拉取”和“每一步做什么”，去重、重试、暂停和崩溃恢复由通用层负责。

**Architecture:** 每个业务对象在每个流程只有一行任务，存数据库。后端每分钟触发一次，每个流程一个协程，先拉取再逐个执行任务。任务用带到期时间的凭证领取，进程崩溃后凭证到期即可重新执行。

**Tech Stack:** Go、GORM（正式环境 MySQL，测试用 SQLite 文件库）、robfig/cron、testify

**Spec:** `docs/superpowers/specs/2026-12-25-integration-hub-phase0-design.md` 第 4、6、8、9 节

**前提：** 0A（PR 82）已合并到 `dev`。

## Global Constraints

- 不改 `kdlx_*` 表和现有金蝶 ↔ 领星同步的行为；现有测试的断言不修改。
- 只新增 5 张表：`hub_flows`、`hub_tasks`、`hub_task_logs`、`hub_doc_links`、`hub_api_usage`。都不用软删除。
- 流程清单 `hub.Flows()` 为空；为空时每分钟的触发不访问数据库和外部系统。流程默认关闭。
- `hub` 可以引用 `integration` 包，反过来不行。
- 写入和比较时间一律先转 UTC；调用量的日期按北京时间。
- 调用外部系统时不开数据库事务。
- 来源数据只以密文入库，不出现在日志、错误文字和查询结果里。
- 条件更新用 `RowsAffected` 判断是否成功时，更新内容必须一定有变化。MySQL 对内容没有变化的更新返回 0。
- 固定值：凭证 10 分钟；单步最长 5 分钟；一个流程一轮最长 10 分钟；连接问题暂停 5 分钟；同一步失败 5 次转人工；重试间隔用 `integration.NextRetryAt`（5、15、30、60 分钟）；拉取起点提前 5 分钟；日志保留 180 天。
- 不做：接口、菜单、页面、前端表单（0C），外部推送，外部通知。
- Go 命令加 `-mod=mod`；运行后用 `git checkout -- server/go.mod` 还原，不提交 `go.mod`。
- 仓库公开，测试只用虚构数据。提交格式 `[File Name]: Info about commit.`，每个提交只含一件事，提交前运行 `gofmt -l`。

## Review Focus

- 两个业务键只差大小写或末尾空格 → 是两个任务，不能互相覆盖；MySQL 默认的比较规则会当成同一个（Task 2、4）。
- 领取后在同一毫秒内续期，MySQL 返回 0 行 → 不能误判为凭证丢失（Task 4）。
- 步骤报错的文字里带有来源数据或 SQL → 不能存进任务表和日志表（Task 5）。
- 来源的时钟比本机快 → 拉取进度不能走到将来，否则之后的变更会漏掉（Task 6）。
- 发布新版本后，任务停在一个已改名或删除的步骤 → 从第一步重来，不能卡住（Task 4）。

## 文件

| 文件（相对 `server/`） | 职责 |
|---|---|
| `model/integration/hub_flow.go`、`hub_task.go`、`hub_doc_link.go`、`hub_api_usage.go`、`hub_constants.go` | 表和常量（`hub_task.go` 含任务和日志） |
| `service/integration/api_usage.go` | 统计金蝶调用量。放在上级包，因为领星同步也要用 |
| `service/integration/hub/flow.go` | 流程、步骤的定义和校验 |
| `service/integration/hub/queue.go` | 入队、领取、续期、结束 |
| `service/integration/hub/exec.go` | 步骤能用的方法、`Manual` 错误、错误归类 |
| `service/integration/hub/connections.go` | 按需创建并缓存金蝶客户端 |
| `service/integration/hub/runner.go` | 每分钟调度、执行任务 |
| `service/integration/hub/poll.go` | 拉取、暂停、流程开关状态 |
| `service/integration/hub/admin.go`、`alerts.go` | 总览、列表、详情、人工操作；提醒 |
| `initialize/hub_timer.go` | 注册和停止 |

---

### Task 1: 金蝶客户端排队时可以取消

0A 的客户端用互斥锁排队，等待时不响应取消，会拖过停止服务的 10 秒上限。

**Files:**
- Modify: `service/integration/connectors/kingdee/client.go`、`session.go`
- Test: `service/integration/connectors/kingdee/session_test.go`

**Interfaces:**
- Produces: 公开方法的签名都不变。等待时 context 结束，返回 `request_canceled: <operation> canceled` 或 `network_timeout: <operation> timed out`，类别为 `transient`，因为请求还没有发出；写操作也一样。

- [ ] **Step 1: 写失败的测试** `TestWaitingCallStopsWhenCanceled`：第一个请求卡在服务端；第二个对 `Save` 的 `invoke` 在 50 毫秒后取消 → 1 秒内返回，类别 `transient`，服务端没有收到第二个请求。再加一例：context 超时，文字为 `network_timeout`。

- [ ] **Step 2: 确认失败**

Run: `cd server && go test -mod=mod ./service/integration/connectors/kingdee/ -run WaitingCall`
Expected: FAIL，1 秒内没有返回

- [ ] **Step 3: 实现** 把 `sync.Mutex` 换成容量为 1 的 channel，加锁时用 `select` 同时等 `ctx.Done()`。`LoginCount` 改用独立的原子计数，不再等锁。

- [ ] **Step 4: 确认通过**

Run: `go test -mod=mod ./service/integration/... && CGO_ENABLED=1 go test -mod=mod -race ./service/integration/connectors/kingdee/`
Expected: 全部 `ok`，没有 `DATA RACE`

- [ ] **Step 5: 提交** `[server/service/integration/connectors/kingdee/client.go]: Let queued calls be canceled`

---

### Task 2: 数据表

**Files:**
- Create: 上表中的 5 个 `model/integration/hub_*.go`
- Modify: `initialize/gorm_biz.go`、`task/clearTable.go`
- Test: `model/integration/hub_test.go`、`task/clearTable_test.go`、`initialize/auto_upgrade_schema_test.go`（只新增断言）

**Interfaces:**
- Produces: `HubFlow`、`HubTask`、`HubTaskLog`、`HubDocLink`、`HubAPIUsage`，字段见设计 4.3。以下几处以本计划为准：

| 表 | 内容 |
|---|---|
| `hub_tasks` | `key_hash` 长度 64，唯一；`flow`、`biz_key` 只是普通字段。索引 `flow, status, next_run_at` |
| `hub_doc_links` | `key_hash` 唯一；增加带索引的 `task_id`，供详情页列出任务对应的单据 |
| `hub_flows` | 增加 `poll_ok_at`：最近一次拉取成功的时间，开启流程时重置为当时 |
| `hub_task_logs` | 索引 `task_id`、`created_at` |
| `hub_api_usage` | 唯一索引 `config_id, day`；`day` 为 `2006-01-02`；`calls` 为 `int64` |

```go
// 精确区分大小写和空格，不受数据库比较规则影响。
func HubKeyHash(parts ...string) string // 各部分以 \x00 连接后的 SHA-256，十六进制

const (
	HubStatusPending  = "pending"
	HubStatusRunning  = "running"
	HubStatusSuccess  = "success"
	HubStatusRetrying = "retrying"
	HubStatusManual   = "manual"
	HubStatusIgnored  = "ignored"
)
// hub_task_logs.result
const (
	HubResultSuccess  = "success"  // 一步完成
	HubResultRetry    = "retry"    // 失败，稍后重试
	HubResultManual   = "manual"   // 转人工
	HubResultHeld     = "held"     // 连接问题，流程暂停
	HubResultReleased = "released" // 中断：服务停止或流程关闭
	HubResultRestart  = "restart"  // 执行期间来源有变化，从头再来
	HubResultOperator = "operator" // 人工操作，message 为动作和原因
)
```

`payload_encrypted` 不写长度（MySQL 建成 longtext）；它和 `payload_hash`、`lease_token`、`key_hash` 的 JSON 标签都是 `-`。

- [ ] **Step 1: 写失败的测试**
  - `TestHubKeyHashIsExact`：`("f","E1")` 与 `("f","e1")`、`("f","E1 ")`、`("fE","1")` 互不相同。
  - `TestHubTaskJSONHidesPayload`：四个字段都填值后转 JSON，结果不含这些值。
  - `TestUpgradeSchemaCreatesMissingTables` 增加断言：5 张表都在 `CreatedTables` 中。
  - `TestClearTableDropsOldHubLogs`：181 天前的任务日志被删除，179 天前的保留，`hub_doc_links` 不变。

- [ ] **Step 2: 确认失败**

Run: `go test -mod=mod ./model/integration/ ./task/ ./initialize/`
Expected: 编译失败，`undefined: HubKeyHash`

- [ ] **Step 3: 实现** 模型加进 `bizModels()`。清理规则加在 `ClearTable` 列表末尾：`hub_task_logs`、`created_at`、`4320h`。

- [ ] **Step 4: 确认通过**：同 Step 2 的命令。Expected: 全部 `ok`

- [ ] **Step 5: 提交** `[server/model/integration]: Add integration hub tables`

---

### Task 3: 金蝶调用量

**Files:**
- Create: `service/integration/api_usage.go`、`api_usage_test.go`
- Modify: `service/integration/kingdee_client.go`、`kingdee_lingxing_runtime.go`、`connectors/transport/config.go`
- Test: `connectors/transport/config_test.go`

**Interfaces:**
- Consumes: `HubAPIUsage`
- Produces:

```go
// 返回的客户端每发出一个请求就给 configID 当天加 1，超时与默认客户端同为 30 秒。
func CountingHTTPClient(db *gorm.DB, configID uint) *http.Client
func APIUsage(db *gorm.DB, configID uint, now time.Time) (int64, error) // 当天调用量，没有记录为 0

// transport.AuthOptions
DailyCallLimit int `json:"dailyCallLimit,omitempty"`
func (o AuthOptions) EffectiveDailyCallLimit() int // 未填为 100000
```

- [ ] **Step 1: 写失败的测试**
  - `TestCountingClientCountsEveryRequest`：3 个成功请求加 1 个 HTTP 500 → 4；两个连接各自计数。
  - `TestUsageDayIsChinaTime`：UTC 16:30 记到北京时间的第二天。
  - `TestCountingClientConcurrent`：20 个协程同时请求 → 20，只有一行。
  - `TestCountingFailureDoesNotBreakCall`：表不存在时请求照常成功。
  - `TestLingxingSyncCountsKingdeeCalls`：`NewDefaultRuntime` 的工厂创建的金蝶客户端登录一次 → 计 1。
  - `TestDailyCallLimitOption`：未填为 100000；`-1` 报错；领星连接填写时报错。

- [ ] **Step 2: 确认失败**

Run: `go test -mod=mod ./service/integration/ ./service/integration/connectors/transport/`
Expected: 编译失败，`undefined: CountingHTTPClient`

- [ ] **Step 3: 实现** 用包了一层的 `http.RoundTripper`。加 1 的写法是：先 `UPDATE calls = calls + 1`；影响 0 行时插入一行（已存在则忽略）；插入也没成功就再更新一次。不用数据库专有的“存在则更新”语句，因为各数据库对 `calls + 1` 的写法不同。计数不使用请求的 context，失败只记日志。连接配置页的“测试连接”不计数；联调工具 `kingdee-smoke` 用 `NewKingdeeClient`，会计数。

- [ ] **Step 4: 确认通过**

Run: `go test -mod=mod ./service/integration/... ./cmd/...`
Expected: 全部 `ok`

- [ ] **Step 5: 提交** `[server/service/integration/api_usage.go]: Count daily Kingdee calls`

---

### Task 4: 流程定义与任务队列

**Files:**
- Create: `service/integration/hub/flow.go`、`queue.go`、`queue_test.go`、`helpers_test.go`
- Modify: `service/integration/kingdee_lingxing_runtime.go`（`newRuntimeCodec` 改名为公开的 `NewRuntimeCodec`）

**Interfaces:**
- Consumes: Task 2 的模型和常量；`integration.SecretCodec`
- Produces:

```go
type Flow struct {
	Name, Title string
	Interval    time.Duration // 有 Poll 时必须是 5、10、30、60、1440 分钟之一
	Poll        PollFunc      // 可为空
	Steps       []Step
}
type Step struct {
	Name, Title string
	Run         func(ctx context.Context, x *Exec) error
}
// 本任务只声明类型和公开字段，方法在 Task 5、6 添加。
type Exec struct { BizKey string; Version int64 }
type PollRun struct { Since time.Time }
type PollFunc func(ctx context.Context, p *PollRun) error

func Flows() []Flow                 // 阶段 0 返回 nil
func validateFlows(flows []Flow) error

type Change struct {
	BizKey  string // 1 到 128 个字符，原样使用
	Version int64  // 来源修改时间（毫秒）或版本号
	Payload any    // 能转成 JSON；不要包含每次都变的字段
}

type Queue struct { /* db、codec、now func() time.Time */ }
func NewQueue(db *gorm.DB, codec *integration.SecretCodec, now func() time.Time) *Queue
// 一页变更和进度在同一个事务里写入；cursor 为零值时不更新进度。返回被接受的条数。
func (q *Queue) Enqueue(flow Flow, changes []Change, cursor time.Time) (int, error)

type claim struct { task integrationModel.HubTask; token string; payload []byte; payloadErr error }
func (q *Queue) claimNext(flow Flow) (*claim, error) // 没有到期任务返回 nil
func (q *Queue) renew(c *claim) error                // 凭证已失效返回 errLeaseLost
func (q *Queue) advance(c *claim, next string, entry logEntry) error
func (q *Queue) finish(c *claim, end outcome, entry logEntry) error

type outcome struct { status, step string; attempts int; nextRunAt time.Time; code, message string }
type logEntry struct { step, result, code, message string; took time.Duration }
```

- [ ] **Step 1: 写测试用的公共函数** `newHubTestDB(t)`：用 SQLite 文件库，连接串为 `<TempDir>/hub.db?_txlock=immediate&_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)`（已验证 20 个并发事务不丢更新；`:memory:` 在多个连接下会各开一个空库）。测试结束时关闭连接。设置了环境变量 `HUB_TEST_MYSQL_DSN` 时改用该 MySQL 库，每个测试先清空 5 张表。

- [ ] **Step 2: 写失败的测试**

流程：
- `TestValidateFlows`：流程名重复、步骤名重复、没有步骤、间隔不在允许值内，各报错；`validateFlows(Flows())` 通过。

入队，每行对应设计 4.4 的一种情况：

| 测试 | 断言 |
|---|---|
| `TestEnqueueCreatesTask` | `pending`，在第一步，立即到期；数据库中的数据以 `v1:` 开头，不含原文 |
| `TestEnqueueDropsOlderAndSame` | 旧版本、同版本同内容都返回 0，行不变 |
| `TestEnqueueReplacesNewer` | 新版本，或同版本不同内容：数据更新，回到第一步，失败次数和错误清空。原状态为 `retrying`、`manual`、`success`、`ignored` 各一例 |
| `TestEnqueueMarksRunningDirty` | 状态和凭证不变，`dirty=true`，版本和数据已更新 |
| `TestEnqueueKeepsKeysExact` | `E1`、`e1`、`E1 ` 是 3 行 |
| `TestEnqueueIsAtomic` | 第 2 条的业务键为空 → 报错，第 1 条没有入库，进度不变 |

领取和结束：
- `TestClaimOnce`：10 个协程同时领取 1 个任务，只有 1 个成功。
- `TestClaimSkipsNotDue`：没到重试时间、凭证未到期、其他流程的任务都不领取。
- `TestClaimAfterLeaseExpires`：凭证过期后可以重新领取，仍在原来的步骤。
- `TestClaimDirtyRestarts`：凭证过期且 `dirty=true` → 从第一步开始，`dirty` 清除，失败次数清零。
- `TestClaimUnknownStepRestarts`：当前步骤名不在流程中 → 从第一步开始。
- `TestOldLeaseCannotWrite`：任务被别人重新领取后，旧凭证的 `renew`、`advance`、`finish` 都返回 `errLeaseLost`，行不变，也不写日志。
- `TestRenewWithoutChange`：时钟固定，连续续期两次都成功。
- `TestFinishSuccessClearsPayload`：`success` 后数据为空，摘要保留。
- `TestFinishDirtyRestarts`：`dirty=true` 时，以成功、重试、人工结束，都变成 `pending`、第一步、失败次数 0、立即到期，数据保留，日志结果为 `restart`。
- `TestUnreadablePayload`：用另一个密钥领取 → `payloadErr` 不为空，文字不含密文。

- [ ] **Step 3: 确认失败**

Run: `go test -mod=mod ./service/integration/hub/`
Expected: 编译失败，`undefined: Flow`

- [ ] **Step 4: 实现**
  - `Enqueue` 按 `key_hash` 查现有行并加行锁；不存在就插入，遇到已存在则重新读取。进度只前进不后退。
  - `claimNext` 先查出最早到期的一条，再用设计 4.5 的条件更新领取，两者之间没抢到就查下一条。**更新、读取数据、处理 `dirty` 和未知步骤要在同一个事务里**，否则新数据可能接着跑旧步骤。
  - `renew` 影响 0 行时，再按 `id + lease_token` 查一次，查到就算成功。
  - `finish` 先按 `dirty=false` 更新；影响 0 行再按 `dirty=true` 更新为重来；仍为 0 行返回 `errLeaseLost`。状态和日志在同一个事务里。

- [ ] **Step 5: 确认通过**

Run: `go test -mod=mod ./service/integration/... && CGO_ENABLED=1 go test -mod=mod -race ./service/integration/hub/`
Expected: 全部 `ok`，没有 `DATA RACE`

- [ ] **Step 6: 提交** `[server/service/integration/hub/queue.go]: Add hub task queue`

---

### Task 5: 执行任务

**Files:**
- Create: `service/integration/hub/exec.go`、`connections.go`、`runner.go`、`runner_test.go`

**Interfaces:**
- Consumes: Task 4 的队列；`transport.ClassOf`、`CodeOf`；`integration.NewKingdeeClient`；`KingdeeLingxingMappingService.FindRequiredMapping`
- Produces:

```go
func (x *Exec) Decode(v any) error // 数据不符合时返回 Manual("payload_invalid", …)
func (x *Exec) Kingdee() (*kingdee.HTTPClient, error)
// 没有映射时返回 Manual("mapping_missing", "缺少映射：<类型> <来源编码>")
func (x *Exec) Mapping(mappingType, sourceSystem, sourceCode, targetSystem string) (string, error)
func (x *Exec) Link(sourceNo, targetType string) (*integrationModel.HubDocLink, error) // 没有返回 nil
func (x *Exec) SaveLink(sourceNo, targetSystem, targetType string, ref kingdee.Ref) error

func Manual(code, message string) error // 直接转人工

type Runner struct{ /* … */ }
func NewRunner(db *gorm.DB, flows []Flow, logger *zap.Logger) *Runner
func (r *Runner) runTasks(flow Flow) // 处理到没有到期任务，或满 10 分钟
func (r *Runner) hold(flow, reason string) error // 写 hold_until、hold_reason
func ensureFlow(db *gorm.DB, flow Flow) (integrationModel.HubFlow, error) // 没有就创建，默认关闭
```

时钟、密钥来源、金蝶客户端来源和各项时限是 `Runner` 的内部字段，默认为正式值，测试可以改。

错误归类，存进任务和日志的内容：

| 步骤返回 | 错误码 | 说明 | 处理 |
|---|---|---|---|
| `Manual(code, message)` | `code` | `message` | 转人工，不重试 |
| `transient`、`unknown` | 类别名；有金蝶错误码时为 `<类别>:<错误码>` | 错误文字 | 重试，第 5 次转人工 |
| `rejected` | 同上 | 错误文字 | 转人工 |
| `connection` | 同上 | 错误文字 | 任务回到 `pending`，不计次数；流程暂停 5 分钟，本轮结束 |
| 没有类别的错误、panic | `internal_error` | 固定为“步骤执行出错，详情请查看服务日志” | 重试，第 5 次转人工 |

- [ ] **Step 1: 写失败的测试**（用假流程）
  - `TestRunnerRunsStepsInOrder`：3 步都成功 → `success`，日志 3 条，数据已清空。
  - `TestRunnerResumesFailedStep`：第 2 步第一次返回 transient → `retrying`，5 分钟后到期；再次运行时第 1 步不重复执行。
  - `TestRunnerGoesManualAfterFiveFailures`：间隔依次为 5、15、30、60 分钟，第 5 次为 `manual`，`manual_since` 已写入。
  - `TestAttemptsResetPerStep`：第 1 步失败 3 次后成功 → 第 2 步从 0 次开始。
  - `TestRunnerErrorTable`：上表每行一例，断言状态、错误码、文字。
  - `TestConnectionErrorHoldsFlow`：两个到期任务，第一个返回 connection → 第二个没有执行，`hold_until` 为 5 分钟后，两个任务失败次数都是 0。
  - `TestInternalErrorTextStaysPrivate`：步骤返回含 `secret-payload` 的普通错误 → 任务表、日志表都不含该文字，服务日志中有原始错误。
  - `TestPanicIsRecovered`：步骤 panic → 按上表处理，同一流程的下一个任务照常执行。
  - `TestChangeDuringRunRunsAgain`：第 1 步执行中入队新版本 → 本轮用旧数据跑完，然后用新数据从第一步再跑一次，最后 `success`。
  - `TestStopReleasesTask`：执行中停止 → `pending`，不计次数，仍在当前步骤。
  - `TestDisabledBetweenStepsReleases`：第 1 步执行时流程被关闭 → 第 2 步不执行，任务为 `pending`、停在第 2 步。
  - `TestStepTimeout`：单步时限设为 50 毫秒，步骤等待 context → 算一次失败。
  - `TestUnreadablePayloadGoesManual`：错误码 `payload_unreadable`。
  - `TestLinksAreExact`：同一来源单号重复保存只有一行且为最新；`e1` 查不到 `E1`。
  - `TestKingdeeClientIsReused`：两个任务共用一个客户端；连接配置修改后换新客户端；没有配置连接时类别为 connection。

- [ ] **Step 2: 确认失败**

Run: `go test -mod=mod ./service/integration/hub/`
Expected: 编译失败，`undefined: NewRunner`

- [ ] **Step 3: 实现**
  - 每一步开始前：续期，并重新读取流程的开关和暂停状态。
  - 服务停止与步骤超时要区分：先看 `Runner` 自己的 context，已取消就按中断处理，不看步骤返回了什么错误。步骤已经成功的，先记录成功再停。
  - 写任务状态时不使用已取消的 context。
  - 客户端按“连接 ID + 更新时间”缓存。`NewKingdeeClient` 返回的错误都归为 `connection`。
  - 转人工和流程暂停时各写一条警告日志，只含流程名、任务 ID、错误码。

- [ ] **Step 4: 确认通过**

Run: `go test -mod=mod ./service/integration/... && CGO_ENABLED=1 go test -mod=mod -race ./service/integration/hub/`
Expected: 全部 `ok`，没有 `DATA RACE`

- [ ] **Step 5: 提交** `[server/service/integration/hub/runner.go]: Run hub tasks step by step`

---

### Task 6: 拉取与每分钟调度

**Files:**
- Create: `service/integration/hub/poll.go`、`poll_test.go`
- Modify: `service/integration/hub/runner.go`

**Interfaces:**
- Consumes: `Queue.Enqueue`、`Runner`
- Produces:

```go
// PollRun.Since 是进度减 5 分钟；第一次拉取为零值。
func (p *PollRun) Kingdee() (*kingdee.HTTPClient, error)
// 每页调用一次。cursor 之前的变更必须都已交出；来源不按时间排序时，
// 前面各页传零值，最后一页再传进度。
func (p *PollRun) Emit(changes []Change, cursor time.Time) error

func (r *Runner) Tick(now time.Time) int // 返回启动了几个流程；每个流程一个协程，上一轮没结束则跳过
func (r *Runner) Wait()
func (r *Runner) Stop()                  // 取消正在执行的，不等待

type FlowSettings struct { Flow string; Enabled bool; IntervalMinutes int; OperatorID uint }
var ErrInvalidFlow = errors.New("invalid flow")
func UpdateFlow(db *gorm.DB, flows []Flow, in FlowSettings, now time.Time) (integrationModel.HubFlow, error)
func RequestPoll(db *gorm.DB, flows []Flow, name string, now time.Time) error // 一分钟内开始拉取
```

- [ ] **Step 1: 写失败的测试**
  - `TestTickWithoutFlows`：清单为空，数据库连接已关闭 → 返回 0，不报错。
  - `TestTickCreatesFlowsDisabled`：首次触发创建流程行，默认关闭，不拉取、不执行。
  - `TestPollThenRun`：到期的流程先拉取再执行，同一次触发内任务完成；`next_poll_at` 从本分钟开始算。
  - `TestPollStartsFiveMinutesEarly`：第二次拉取的 `Since` 比进度早 5 分钟；重叠的变更不产生新任务。
  - `TestPollFailureKeepsCursor`：第 1 页成功、第 2 页报错 → 进度停在第 1 页，`failed_polls` 加 1；下次成功后归零，`poll_ok_at` 更新。
  - `TestCursorNeverInFuture`：来源给出的时间比现在晚 1 小时 → 进度等于现在。
  - `TestPollConnectionErrorHolds`：流程暂停 5 分钟，期间不拉取也不执行。
  - `TestPollErrorTextStaysPrivate`：没有类别的错误，`last_poll_message` 用固定文字。
  - `TestTickSkipsBusyFlow`：上一轮没结束时再次触发返回 0；另一个流程不受影响。
  - `TestStopDuringPoll`：不计失败次数，`Wait` 及时返回。
  - `TestUpdateFlow`：开启后立即到期，`poll_ok_at` 为当时，暂停被清除；关闭后不再执行但任务保留；改频率不会推迟下次拉取；未知流程和不允许的间隔返回 `ErrInvalidFlow`。
  - `TestRequestPoll`：流程关闭、流程没有 `Poll` → `ErrInvalidFlow`；开启 → 下次触发时拉取。

- [ ] **Step 2: 确认失败**

Run: `go test -mod=mod ./service/integration/hub/ -run 'Poll|Tick|Flow|Cursor|Stop'`
Expected: 编译失败，`undefined: PollRun`

- [ ] **Step 3: 实现**
  - 拉取的领取方式照 `KingdeeLingxingScheduleService.ClaimDue`，下次时间用同样的“从本分钟开始算”。
  - `last_poll_status` 只有 `success` 和 `failed`。
  - 拉取最长 10 分钟。拉取失败后，已有的任务仍照常执行；连接问题除外。
  - 部署密钥缺失或长度不对时，流程按连接问题暂停，原因为 `NewRuntimeCodec` 的错误文字。
  - `NewRunner` 发现清单不合法时，记一条错误日志，`Tick` 一律返回 0。

- [ ] **Step 4: 确认通过**

Run: `go test -mod=mod ./service/integration/... && CGO_ENABLED=1 go test -mod=mod -race ./service/integration/hub/`
Expected: 全部 `ok`，没有 `DATA RACE`

- [ ] **Step 5: 提交** `[server/service/integration/hub/poll.go]: Poll sources and schedule flows`

---

### Task 7: 总览、人工操作、提醒

供 0C 的接口调用，本任务不加接口。

**Files:**
- Create: `service/integration/hub/admin.go`、`alerts.go`、`admin_test.go`
- Modify: `service/integration/hub/runner.go`

**Interfaces:**
- Consumes: Task 2 的模型；`integration.APIUsage`；`EffectiveDailyCallLimit`
- Produces:

```go
type Admin struct{ /* db、flows */ }
func NewAdmin(db *gorm.DB, flows []Flow) *Admin
func (a *Admin) Overview(now time.Time) (Overview, error)
func (a *Admin) ListTasks(filter TaskFilter) (list []integrationModel.HubTask, total int64, err error)
func (a *Admin) Task(id uint) (TaskDetail, error)
func (a *Admin) Act(in Action, now time.Time) (ActionResult, error)

type Overview struct { Flows []FlowView; Usage *UsageView } // 没有默认金蝶连接时 Usage 为 nil
type FlowView struct {
	integrationModel.HubFlow
	Title  string
	Polls  bool
	Counts map[string]int64 // 各状态数量，没有的为 0
	Alerts []Alert
}
type Alert struct{ Code, Message string } // manual_overdue、poll_failing、poll_stale、held
type UsageView struct { Calls, Limit int64; Warning bool }
type TaskFilter struct { Flow, Status, BizKey, ErrorCode string; Page, PageSize int } // BizKey 按开头匹配
type TaskDetail struct {
	Task  integrationModel.HubTask
	Steps []StepView // Name、Title，按顺序
	Logs  []integrationModel.HubTaskLog // 最新 100 条
	Links []integrationModel.HubDocLink
}
type Action struct { Name string; IDs []uint; Reason string; OperatorID uint } // retry、restart、ignore
type ActionResult struct { Done int; Skipped []SkippedTask }
type SkippedTask struct { ID uint; Reason string }
var ErrInvalidAction = errors.New("invalid action")
```

- [ ] **Step 1: 写失败的测试**
  - `TestOverviewCounts`：两个流程各状态的数量正确；流程表还没有行时也能返回，显示为关闭。
  - `TestAlerts`：`manual_since` 在 4 小时 1 分前有提醒，3 小时 59 分前没有；`failed_polls` 为 5 有提醒，4 没有；`poll_ok_at` 超过 2 个间隔有提醒；暂停中有提醒，文字含原因和恢复时间；流程关闭时只保留 `manual_overdue`。
  - `TestUsageWarning`：上限 100 时，70 次有提醒，69 次没有。
  - `TestListTasksFilters`：各条件单独和组合；业务键含 `%`、`_` 时按普通字符处理；按更新时间倒序；每页最多 100 条。
  - `TestTaskDetail`：步骤顺序、日志倒序、单据都正确；查询结果的 `PayloadEncrypted` 为空。
  - `TestActRetry`：待人工 → `pending`，步骤不变，失败次数 0，`manual_since` 清空，日志记录操作人。
  - `TestActRestart`：同上，但回到第一步。
  - `TestActIgnore`：没有原因 → `ErrInvalidAction`；有原因 → `ignored`，数据清空，原因写入日志。
  - `TestActSkipsOthers`：3 个 ID 中，一个待人工、一个已成功、一个不存在 → `Done=1`，另外两个有原因。
  - `TestActLimits`：0 个、101 个、未知动作 → `ErrInvalidAction`；重复的 ID 只处理一次。
  - `TestAlertsAreLoggedHourly`：整点触发时每条提醒写一条警告日志，其他分钟不写。

- [ ] **Step 2: 确认失败**

Run: `go test -mod=mod ./service/integration/hub/ -run 'Overview|Alert|Usage|List|Detail|Act'`
Expected: 编译失败，`undefined: NewAdmin`

- [ ] **Step 3: 实现** 每个任务的更新带 `status='manual'` 条件，和日志在同一个事务里；一个失败不影响其他。调用量提醒和流程提醒一起在整点写日志。

- [ ] **Step 4: 确认通过**

Run: `go test -mod=mod ./service/integration/...`
Expected: 全部 `ok`

- [ ] **Step 5: 提交** `[server/service/integration/hub/admin.go]: Add hub overview and manual actions`

---

### Task 8: 接入启动流程、崩溃演示、文档

**Files:**
- Create: `initialize/hub_timer.go`、`hub_timer_test.go`、`service/integration/hub/crash_test.go`、`aiDoc/modules/integration-hub.md`
- Modify: `initialize/timer.go`、`docs/integration-connections.md`、`aiDoc/memory/business/2026-12-25-integration-hub-phase0.md`、`demand-index.md`

**Interfaces:**
- Consumes: `hub.Flows`、`hub.NewRunner`、`Tick`、`Wait`、`Stop`
- Produces: 定时任务名 `IntegrationHub`，每分钟一次；包内变量 `hubFlows = hub.Flows` 供测试替换

- [ ] **Step 1: 写失败的测试**
  - `TestHubTimerRegistersBeforeDatabaseExists`：没有数据库时也能注册；数据库出现后，下一次触发使用它。
  - `TestHubTimerRegistersOnce`：连续注册两次只有一个定时任务，旧的 `Runner` 已停止。
  - `TestStopTimersWaitsForHub`：执行中调用 `StopTimers`，返回时任务已是 `pending`；领星同步和通用层共用 10 秒上限，不是各 10 秒。
  - `TestKilledProcessCreatesOneDocument`（设计第 9 节第 2 条）：测试程序用 `os/exec` 再启动自己，作为执行流程的子进程；父进程运行一个会记住单据的模拟金蝶。模拟金蝶保存单据后、返回之前，父进程强制结束子进程。然后父进程用时钟快 11 分钟的 `Runner` 继续 → 任务 `success`，`Save` 共收到 1 次，单据 1 张，`hub_doc_links` 指向它。

- [ ] **Step 2: 确认失败**

Run: `go test -mod=mod ./initialize/ ./service/integration/hub/ -run 'Hub|StopTimers|Killed'`
Expected: `initialize` 编译失败；`TestKilledProcess…` 如果直接通过，要临时去掉回查，确认它会因为出现 2 张单据而失败

- [ ] **Step 3: 实现** 写法照 `registerIntegrationScheduler`、`integrationTick`。`StopTimers` 先让两个调度器都停止，再一起等待。

- [ ] **Step 4: 确认通过**：同 Step 2 的命令。Expected: 全部 `ok`

- [ ] **Step 5: 写文档**
  - `aiDoc/modules/integration-hub.md`：表的用途、状态流转、怎样新增一个流程（附一个 20 行以内的例子），以及步骤必须遵守的约定：可以重复执行；新增单据用 `kingdee.Create`；要人处理的问题用 `hub.Manual`；`Manual` 的文字会保存并显示，不要放敏感数据；来源数据里不放每次都变的字段。
  - `docs/integration-connections.md`：`dailyCallLimit` 的含义。写明在 0C 之前，连接配置页没有这一项，在页面保存连接会把它清掉。
  - 更新需求记录：0B 已实现，流程清单为空，还没有实际流程。

- [ ] **Step 6: 提交**，分两个：`[server/initialize/hub_timer.go]: Run the integration hub every minute`、`[aiDoc/modules/integration-hub.md]: Document how to add a flow`

---

### Task 9: 收尾检查

- [ ] **Step 1: 全量检查**（几条命令互不依赖，可同时运行）

Run: `cd server && gofmt -l service cmd model initialize task; go vet -mod=mod ./service/integration/... ./initialize/... ./task/... ./cmd/...; go test -mod=mod ./...; CGO_ENABLED=1 go test -mod=mod -race ./service/integration/...; git checkout -- go.mod`
Expected: `gofmt` 不列出本次改动的文件；测试只有 `utils/ast` 失败（登记在 `deploy/ci/test-exclusions.txt` 的旧问题）；没有 `DATA RACE`

- [ ] **Step 2: 核对 MySQL**：测试用的是 SQLite。如果能用 Docker 启动临时的 MySQL 8，设置 `HUB_TEST_MYSQL_DSN`，把 `hub` 包的测试再跑一遍，重点看续期、大小写和行锁。启动不了就在 PR 中写明没有验证，不要说成通过。

- [ ] **Step 3: 核对范围**

Run: `git diff --stat origin/dev...HEAD && git diff origin/dev...HEAD -- '*_test.go' | grep '^-.*require\.'`
Expected: 第二条没有输出；没有 `web/`、`api/`、`router/` 的改动

- [ ] **Step 4: 推送并开草稿 PR**，写明：流程清单为空，合并后不会访问外部系统；新增 5 张表；是否在 MySQL 上验证过。

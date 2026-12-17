# 金蝶 ↔ 领星定时自动同步 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 销售订单、仓库、物料、失败重试四项可在“同步中心”开关并选频率，由每分钟一次的派发任务按计划自动运行。

**Architecture:** 计划存在新表 `kdlx_schedules`。`KingdeeLingxingScheduleService` 负责读写和原子认领到期项；`KingdeeLingxingScheduler` 每分钟认领到期项，各自在 goroutine 里调用现有的 `KingdeeLingxingRuntime.Run` / `Retry`，并写回结果。前端在同步中心加一个“自动同步”面板。

**Tech Stack:** Go 1.x、Gin、GORM、robfig/cron v3、testify、sqlite 测试库；Vue 3、TypeScript、Element Plus、vitest。

**Spec:** `docs/superpowers/specs/2026-12-16-kingdee-lingxing-scheduled-sync-design.md`

## Global Constraints

- 所有计划项默认 `enabled=false`；部署后不得自动运行任何同步。
- 频率只允许 `5, 10, 30, 60, 1440` 分钟；默认值：销售订单 10、仓库 30、物料 60、失败重试 5。
- 计划类型：三种现有同步类型常量，加新常量 `ScheduleTypeRetry = "retry"`。
- `last_status` 只取：`success`、`partial`、`failed`、`skipped_running`、`skipped_not_configured`、`nothing_to_retry`。
- 每次自动运行超时 30 分钟。
- 派发任务：cron 名 `KingdeeLingxingScheduler`，spec `0 * * * * *`，注册前先 `Clear`。
- `last_message` 不超过 255 个字符（用 `transport.Truncate`）。
- 跳过“未配置”时不写运行日志。
- 后端命令在 `server/` 下运行；`go test -mod=mod` 会改 `go.mod`，每次跑完执行 `git checkout -- go.mod`，不要提交它。Vite 会改 `web/src/pathInfo.json`，同样还原。
- 提交信息格式 `[File Name]: Info about commit.`，结尾带会话要求的两行署名。

## Review Focus

1. 派发任务被重复注册（`Reload()`）或同一分钟触发两次：同一计划项只能运行一次 → Task 1 `TestClaimDueClaimsEachScheduleOnce`。
2. 计划表还不存在时（`Timer()` 比 `RegisterTables()` 先执行）就触发了派发：只记错误日志，不 panic → Task 2 `TestTickWithoutScheduleTableDoesNotPanic`。
3. 手动同步正在运行时到点：记 `skipped_running`，下次照常到期 → Task 2 `TestTickRecordsSkippedRunningWhenLocked`。
4. 开启后改频率：不能把下次运行推得比原来更晚 → Task 1 `TestUpdateIntervalNeverDelaysNextRun`。
5. 连续多次未配置：Warn 日志只写一次，配置好后恢复正常 → Task 2 `TestTickWarnsOncePerNotConfiguredStreak`。

---

### Task 1: 计划模型与计划服务

**Files:**
- Create: `server/model/integration/kingdee_lingxing_schedule.go`
- Modify: `server/model/integration/kingdee_lingxing_constants.go`
- Modify: `server/initialize/gorm_biz.go`（加入 `integration.KingdeeLingxingSchedule{}`）
- Modify: `server/service/integration/kingdee_lingxing_state_test.go`（`migrateIntegrationModels` 加入新模型）
- Create: `server/service/integration/kingdee_lingxing_schedule.go`
- Test: `server/service/integration/kingdee_lingxing_schedule_test.go`

**Interfaces:**
- Produces:
  - `model.KingdeeLingxingSchedule{ID uint; ScheduleType string (size 64, uniqueIndex); Enabled bool; IntervalMinutes int; NextRunAt, LastRunAt *time.Time; LastStatus string (size 32); LastMessage string (size 255); LastRunID string (size 64); UpdatedBy uint; CreatedAt, UpdatedAt time.Time}`，`TableName() = "kdlx_schedules"`，JSON 字段用 camelCase。
  - 常量：`ScheduleTypeRetry`；`ScheduleStatusSuccess/Partial/Failed/SkippedRunning/SkippedNotConfigured/NothingToRetry`；`var ScheduleIntervals = []int{5, 10, 30, 60, 1440}`；`var DefaultScheduleIntervals = map[string]int{...}`；`var ScheduleTypes = []string{销售订单, 仓库, 物料, retry}`（这个顺序即页面顺序）。
  - `var ErrInvalidSchedule = errors.New("invalid schedule")`
  - `NewKingdeeLingxingScheduleService(db *gorm.DB) *KingdeeLingxingScheduleService`
  - `List() ([]model.KingdeeLingxingSchedule, error)`：补齐缺的行（按 `ScheduleTypes` 顺序返回）。
  - `Update(in UpdateScheduleInput, now time.Time) (model.KingdeeLingxingSchedule, error)`，`UpdateScheduleInput{ScheduleType string; Enabled bool; IntervalMinutes int; OperatorID uint}`。
  - `ClaimDue(now time.Time) ([]model.KingdeeLingxingSchedule, error)`
  - `RecordResult(scheduleType, status, message, runID string, at time.Time) (previousStatus string, err error)`

- [ ] **Step 1: 写失败的测试**

```go
func TestListSeedsDisabledDefaults(t *testing.T)            // 4 行、顺序 = ScheduleTypes、全部 Enabled=false、NextRunAt=nil、频率 10/30/60/5；再 List 一次仍是 4 行
func TestUpdateRejectsUnknownTypeAndInterval(t *testing.T)  // ScheduleType "x" 和 IntervalMinutes 15 都返回 errors.Is(err, ErrInvalidSchedule)
func TestUpdateEnableSetsNextRunNow(t *testing.T)           // 关→开：NextRunAt == now；UpdatedBy == OperatorID
func TestUpdateIntervalNeverDelaysNextRun(t *testing.T)     // 开着、NextRunAt=now+50m，改成 10 分钟 → now+10m；再改成 60 分钟 → 仍是 now+10m
func TestUpdateDisableClearsNextRun(t *testing.T)           // 开→关：NextRunAt == nil，LastStatus 保留
func TestClaimDueClaimsEachScheduleOnce(t *testing.T)       // 两项到期、一项未到期、一项关闭：第一次 ClaimDue 返回 2 项且 NextRunAt 被推到 now+频率；同一 now 再 ClaimDue 返回 0 项
func TestRecordResultReturnsPreviousStatus(t *testing.T)    // 先写 skipped_not_configured，再写 success：第二次返回 "skipped_not_configured"；LastMessage 超长时被截到 ≤255 字符
```

- [ ] **Step 2: 运行，确认失败**

Run: `go test -mod=mod ./service/integration/ -run 'Schedule|ClaimDue|RecordResult' -count=1`
Expected: 编译失败，`NewKingdeeLingxingScheduleService` 未定义。

- [ ] **Step 3: 实现模型、常量和服务**

`ClaimDue`：先查 `enabled = true AND next_run_at <= now`；对每行执行 `UPDATE ... SET next_run_at = now+频率 WHERE id = ? AND next_run_at = 原值`，`RowsAffected == 1` 的才放进返回值（返回值里的 `NextRunAt` 为新值）。`List` 用 `FirstOrCreate` 按类型补行。

- [ ] **Step 4: 运行，确认通过**

Run: `go test -mod=mod ./service/integration/ -count=1 && git checkout -- go.mod`
Expected: PASS

- [ ] **Step 5: 提交**

`server/service/integration/kingdee_lingxing_schedule.go: Add schedule model and service.`

---

### Task 2: 调度器与定时器接入

**Files:**
- Create: `server/service/integration/kingdee_lingxing_scheduler.go`
- Create: `server/service/integration/kingdee_lingxing_sync_message.go`（把 API 里的 `syncErrorMessage` 移到这里，改名导出）
- Modify: `server/api/v1/integration/kingdee_lingxing.go`（改为调用 `integrationService.SyncErrorMessage`，删掉本地函数）
- Modify: `server/initialize/timer.go`
- Modify: `server/main.go`（`core.RunServer()` 返回后调用 `initialize.StopTimers()`）
- Test: `server/service/integration/kingdee_lingxing_scheduler_test.go`

**Interfaces:**
- Consumes: Task 1 的 `KingdeeLingxingScheduleService`、各常量；现有 `KingdeeLingxingRuntime.Run/Retry`、`ErrRuntimeNotConfigured`、`ErrSyncAlreadyRunning`、`ErrNothingToRetry`。
- Produces:
  - `func SyncErrorMessage(err error) string`：文字与原 `syncErrorMessage` 完全一致。
  - `type ScheduleRunner interface { Run(ctx context.Context, in ManualSyncInput) (model.KingdeeLingxingRunLog, error); Retry(ctx context.Context, req integrationReq.RetrySyncReq, now time.Time) ([]model.KingdeeLingxingRunLog, error) }`（`*KingdeeLingxingRuntime` 已满足）
  - `NewKingdeeLingxingScheduler(db *gorm.DB, provider func() (ScheduleRunner, error), logger *zap.Logger) *KingdeeLingxingScheduler`
  - `(*KingdeeLingxingScheduler).Tick(now time.Time) int`：返回本次派发数；停止后返回 0。
  - `(*KingdeeLingxingScheduler).Wait()`：等待已派发的运行结束（测试和停止时用）。
  - `(*KingdeeLingxingScheduler).Stop()`：取消根 context，之后 `Tick` 不再派发。
  - `initialize.StopTimers()`：停止调度器并 `global.GVA_Timer.Close()`。

- [ ] **Step 1: 写失败的测试**（假 runner 记录调用，可按类型返回指定结果）

```go
func TestTickRunsOnlyDueSchedules(t *testing.T)              // 仅销售订单开启且到期：Run 被调用 1 次，in.SyncType=销售订单、in.TriggerType="scheduled"；Tick 返回 1
func TestTickMapsRunOutcomes(t *testing.T)                   // 表驱动：RunStatusSuccess→success（LastRunID=该 runId）；partial_failed→partial；返回带 RunID 的 run + err→failed、LastMessage==SyncErrorMessage(err)
func TestTickRecordsSkippedRunningWhenLocked(t *testing.T)   // Run 返回 ErrSyncAlreadyRunning → skipped_running，NextRunAt=now+频率
func TestTickRetryUsesDueRetry(t *testing.T)                 // retry 项：Retry 收到空 RetrySyncReq；ErrNothingToRetry→nothing_to_retry；两批（success, partial_failed）→partial、LastRunID==""、LastMessage=="重试 2 批"
func TestTickWarnsOncePerNotConfiguredStreak(t *testing.T)   // provider 返回 error 连续 Tick 3 次（每次推进 now 到到期）：状态都是 skipped_not_configured，observer 日志里 Warn 只有 1 条，运行日志表 0 行；provider 恢复后状态 success；再次失效又 Warn 1 条
func TestTickWithoutScheduleTableDoesNotPanic(t *testing.T)  // 空库（不建表）：Tick 返回 0，记 1 条 Error 日志
func TestStopPreventsDispatchAndCancelsRuns(t *testing.T)    // 假 Run 阻塞到 ctx.Done()；Tick 后 Stop()+Wait() 能返回且 ctx.Err()!=nil；Stop 后再 Tick 返回 0
```

日志断言用 `go.uber.org/zap/zaptest/observer`。

- [ ] **Step 2: 运行，确认失败**

Run: `go test -mod=mod ./service/integration/ -run 'Tick|Stop' -count=1`
Expected: 编译失败，`NewKingdeeLingxingScheduler` 未定义。

- [ ] **Step 3: 实现调度器**

每个认领到的计划项用 `context.WithTimeout(root, 30*time.Minute)` 起一个 goroutine，由 `sync.WaitGroup` 计数。provider 每次派发时调用一次（runtime 每次重建，配置改动立即生效）。provider 出错或返回 `ErrRuntimeNotConfigured` 时记 `skipped_not_configured`；`RecordResult` 返回的上一状态不是它时才写 Warn。失败重试的多批结果取最差：failed > partial > success。

- [ ] **Step 4: 接入定时器**

`initialize/timer.go`：删除 4 个 `KingdeeLingxing*` 只写日志的任务；新增包级变量保存调度器（provider 为 `func() (ScheduleRunner, error) { return integrationService.NewDefaultRuntime(global.GVA_DB) }`）；`Clear("KingdeeLingxingScheduler")` 后注册每分钟任务，任务体在 `global.GVA_DB == nil` 时直接返回，否则 `Tick(time.Now())`。重新调用 `Timer()` 时先 `Stop()` 旧调度器。新增 `StopTimers()`，并在 `main.go` 中 `core.RunServer()` 之后调用。

- [ ] **Step 5: 运行后端全量测试**

Run: `go test -mod=mod ./... -count=1 2>&1 | grep -v '^ok' ; gofmt -l . ; go vet ./service/integration/... ./initialize/ ./api/v1/integration/ ; git checkout -- go.mod`
Expected: 只有已登记的 `utils/ast TestPluginGenModel_Injection` 失败；gofmt 无输出；vet 无报错。

- [ ] **Step 6: 提交**

`server/service/integration/kingdee_lingxing_scheduler.go: Dispatch due schedules every minute.`

---

### Task 3: 计划接口、权限登记与 Swagger

**Files:**
- Modify: `server/model/integration/request/kingdee_lingxing.go`（`UpdateScheduleReq{ScheduleType string; Enabled bool; IntervalMinutes int}`，JSON camelCase）
- Modify: `server/model/integration/response/`（`ScheduleListResponse{List []model.KingdeeLingxingSchedule; Intervals []int}`）
- Modify: `server/api/v1/integration/kingdee_lingxing.go`（`GetScheduleList`、`UpdateSchedule`）
- Modify: `server/router/integration/kingdee_lingxing.go`
- Modify: `server/service/integration/provision.go`
- Test: `server/api/v1/integration/kingdee_lingxing_sync_test.go`、`server/service/integration/provision_test.go`
- Regenerate: `server/docs/`

**Interfaces:**
- Consumes: Task 1 的服务和 `ErrInvalidSchedule`。
- Produces:
  - `GET /integration/kingdeeLingxing/sync/scheduleList`，返回 `{list, intervals}`，挂 `withoutRecord`；provision 描述“获取自动同步计划”。
  - `PUT /integration/kingdeeLingxing/sync/schedule`，挂 `private`（记操作日志），返回更新后的计划；provision 描述“修改自动同步计划”。
  - 错误文字：`ErrInvalidSchedule` → `"自动同步参数错误：" + err.Error()`；其他错误 → `"保存自动同步计划失败"`。

- [ ] **Step 1: 写失败的测试**

```go
func TestGetScheduleListReturnsDefaults(t *testing.T)   // code 0；list 长度 4；intervals == [5,10,30,60,1440]
func TestUpdateScheduleEnablesAndRecordsOperator(t *testing.T) // PUT {scheduleType:"warehouse_kingdee_to_lingxing", enabled:true, intervalMinutes:30}；返回 enabled=true、nextRunAt 非空；库里 UpdatedBy == 请求里的用户 ID
func TestUpdateScheduleRejectsBadInterval(t *testing.T) // intervalMinutes 7 → code 7，msg 以 "自动同步参数错误" 开头
```

provision 测试：在现有“API 列表完整”的断言里加这两条路径。

- [ ] **Step 2: 运行，确认失败**

Run: `go test -mod=mod ./api/v1/integration/ ./service/integration/ -run 'Schedule|Provision' -count=1`
Expected: FAIL（接口 404 或未定义）。

- [ ] **Step 3: 实现接口、路由、provision，并补 Swagger 注释**

操作人 ID 用 `utils.GetUserID(c)`。

- [ ] **Step 4: 运行测试并重新生成 Swagger**

Run: `go test -mod=mod ./api/v1/integration/ ./service/integration/ ./router/... -count=1 && go run -mod=mod github.com/swaggo/swag/cmd/swag@v1.16.4 init && git checkout -- go.mod`
Expected: PASS；`git diff --stat docs/` 只涉及新增的两个接口和新类型。

- [ ] **Step 5: 提交**

`server/api/v1/integration: Add schedule list and update endpoints.`

---

### Task 4: 同步中心“自动同步”面板

**Files:**
- Modify: `web/src/types/integration.ts`（`ScheduleType`、`Schedule`、`UpdateSchedulePayload`）
- Modify: `web/src/api/integration.ts`（`getScheduleList()`、`updateSchedule(data)`）
- Modify: `web/src/view/integration/labels.ts`（`scheduleTypeLabel`、`scheduleStatusTag`、`intervalLabel`）
- Create: `web/src/view/integration/sync/AutoSyncPanel.vue`
- Create: `web/src/view/integration/sync/autoSync.ts`（纯函数：`needsConfirm(type, enabled)`）
- Modify: `web/src/view/integration/sync/index.vue`（在手动卡片上方放面板；面板抛出 `show-logs` 事件，页面切到运行日志标签并设置筛选）
- Test: `web/src/view/integration/labels.test.ts`、`web/src/view/integration/sync/autoSync.test.ts`

**Interfaces:**
- Consumes: Task 3 的两个接口和字段名。
- Produces: `AutoSyncPanel` 事件 `show-logs: { syncType?: SyncType; triggerType: 'scheduled' | 'retry' }`。retry 项传 `{ triggerType: 'retry' }`，其他项传 `{ syncType, triggerType: 'scheduled' }`。

固定文字（照抄）：
- 标题“自动同步”，右侧提示“所有自动同步默认关闭”。
- 项目名：销售订单、仓库、物料、失败重试。
- 频率：`5→每 5 分钟`、`10→每 10 分钟`、`30→每 30 分钟`、`60→每小时`、`1440→每天`。
- 状态：`success→成功(success)`、`partial→部分失败(warning)`、`failed→失败(danger)`、`skipped_running→跳过：同类同步正在运行(info)`、`skipped_not_configured→跳过：未配置连接(warning)`、`nothing_to_retry→无到期失败记录(info)`。
- 确认框（仅打开销售订单）：标题“开启销售订单自动同步”，正文“开启后系统会按频率自动在金蝶创建销售订单（只保存、不审核）。请确认已完成联调和映射配置。”

- [ ] **Step 1: 写失败的测试**

```ts
it('labels intervals', () => { expect(intervalLabel(60)).toBe('每小时'); expect(intervalLabel(1440)).toBe('每天'); expect(intervalLabel(7)).toBe('7 分钟') })
it('tags schedule statuses', () => { expect(scheduleStatusTag('skipped_not_configured')).toEqual({ label: '跳过：未配置连接', type: 'warning' }) })
it('confirms only when enabling sales orders', () => {
  expect(needsConfirm('sales_order_lingxing_to_kingdee', true)).toBe(true)
  expect(needsConfirm('sales_order_lingxing_to_kingdee', false)).toBe(false)
  expect(needsConfirm('warehouse_kingdee_to_lingxing', true)).toBe(false)
})
```

- [ ] **Step 2: 运行，确认失败**

Run（在 `web/`）：`npx vitest run src/view/integration`
Expected: FAIL，函数未导出。

- [ ] **Step 3: 实现类型、接口、标签和面板**

开关或频率变动立即调用 `updateSchedule`；失败则恢复原值并用 `ElMessage.error` 显示后端 msg。确认框取消时开关恢复。挂载时加载并每 60 秒刷新，`onBeforeUnmount` 清除定时器。“上次运行”列显示时间 + 状态标签 + `lastMessage`（有内容时）+“查看日志”链接；没运行过显示“—”。

- [ ] **Step 4: 前端检查**

Run（在 `web/`）：`npx vitest run && npm run typecheck && npm run lint && npm run build; git checkout -- src/pathInfo.json`
Expected: 测试全过；typecheck 0；lint 0 错误（警告数不多于现有 17 条）；build 成功。

- [ ] **Step 5: 截图检查**

用临时页面加模拟数据渲染面板（开启、关闭、跳过三种状态各一行），1440 宽截图自查排版；检查完删除临时文件，确认 `git status` 里没有残留。

- [ ] **Step 6: 提交**

`web/src/view/integration/sync: Add auto sync schedule panel.`

---

### Task 5: 文档与需求记录

**Files:**
- Modify: `docs/integration-connections.md`（新增“自动同步”一节：默认关闭；开启前检查项——默认连接已测试通过、映射已配置、金蝶单号字段已配置、已在测试账套联调；六种状态的含义；权限需重新执行 `go run ./cmd/integration-provision --provision --authority=888 --apply`）
- Modify: `aiDoc/modules/kingdee-lingxing-sync.md`、`aiDoc/frontend-backend/kingdee-lingxing-sync-contract.md`（新接口、新表、调度规则）
- Create: `aiDoc/memory/business/2026-12-16-kingdee-lingxing-scheduled-sync.md`
- Modify: `aiDoc/memory/business/demand-index.md`
- Modify: `docs/superpowers/specs/2026-12-16-kingdee-lingxing-scheduled-sync-design.md` §5.4（停止调度器的位置改为 `main.go` 中 `core.RunServer()` 返回之后）

- [ ] **Step 1: 更新文档**
- [ ] **Step 2: 检查 diff 无敏感信息**：`git diff --cached` 中没有真实地址、账号、密钥。
- [ ] **Step 3: 提交**：`docs/integration-connections.md: Document scheduled sync.`

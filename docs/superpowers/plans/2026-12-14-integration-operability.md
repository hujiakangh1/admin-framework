# Integration Operability Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 让金蝶 ↔ 领星同步的手动触发、重试、日志与记录查询真实可用，并提供权限登记和三个管理页面。

**Architecture:** service 层新增运行时装配、重试、查询与登记；API 层只做绑定与响应；连接器未实现的方法返回哨兵错误 `transport.ErrNotImplemented`。前端新增 `integration` API 封装、标签常量与三个视图。

**Tech Stack:** Go 1.24 / Gin / GORM / testify / SQLite 内存库；Vue 3 + TS + Element Plus + Vitest。

**Spec:** `docs/superpowers/specs/2026-12-14-integration-operability-design.md`

## Global Constraints

- 分层 `Router -> API -> Service -> Model`，service 不依赖 `gin.Context`。
- 统一响应 `{ code, data, msg }`，分页 `{ page, pageSize, total, list }`，默认 pageSize 10，上限 100。
- 凭据明文不得出现在响应、日志、审计、前端。
- 已有部署的权限/菜单只能通过显式 `--apply` 命令写入。
- 前端：2 空格、无分号、单引号、80 列。
- 提交信息格式 `[File Name]: Info about commit.`

## Review Focus

- 默认配置存在但未启用，或只配置了一侧系统 → 同步返回“请先为金蝶/领星设置启用的默认连接”，不创建运行日志。
- 连续两次点击同一同步 → 第二次立即返回“同类同步正在运行”，不并发执行。
- 对 `success` 记录调用按记录重试 → 返回“没有可重试的失败记录”，记录不变。
- 非 RFC3339 的 `startTime`、`startTime > endTime` → 校验失败，不创建运行日志。
- 编辑连接时修改地址却仍勾选保留凭据 → 前端阻止提交并提示需重填凭据（后端已拒绝）。

---

### Task 1: 连接器未就绪哨兵错误与游标保持

**Files:**
- Modify: `server/service/integration/connectors/transport/http.go`（或 config.go）新增 `var ErrNotImplemented = errors.New("connector_not_ready")`
- Modify: `server/service/integration/connectors/kingdee/client.go`、`lingxing/client.go`：未实现方法返回 `fmt.Errorf("%w: kingdee warehouse list API is not implemented", transport.ErrNotImplemented)` 等
- Modify: `kingdee_lingxing_sales_order.go`、`_warehouse.go`、`_material.go`：冲突且 `record.Status != success` 时 `holdCursor = true`，推进条件改为 `failed == 0 && !holdCursor`
- Test: 三个服务的 `_test.go`、`connectors/authentication_test.go`

- [ ] 测试 `TestSalesOrderSyncHoldsCursorWhenFailedRecordNotDue`：先让一条订单失败（next_retry_at 在未来），再运行只返回该订单与一条新订单（更新时间更晚）→ 游标 `CursorTime` 不变。仓库、物料各一条同名测试。
- [ ] 测试 `TestHTTPClientUnimplementedMethodsReturnNotImplemented`：两个客户端所有业务方法 `errors.Is(err, transport.ErrNotImplemented)`。
- [ ] 运行确认失败，实现，运行 `go test ./service/integration/... -count=1` 通过，提交。

### Task 2: 运行时装配与手动同步

**Files:**
- Modify: `server/service/integration/kingdee_lingxing_runtime.go`
- Modify: `server/service/integration/kingdee_lingxing_connection.go`（抽出 `decryptCredentials(codec, config) (transport.Credentials, error)`）
- Test: `server/service/integration/kingdee_lingxing_runtime_test.go`

**Interfaces:**
- Produces:
  - `type ManualSyncInput struct { SyncType, TriggerType string; StartTime, EndTime *time.Time; FullSync bool }`
  - `func ParseManualSyncInput(syncType string, req integrationReq.ManualSyncReq) (ManualSyncInput, error)`
  - `type ClientFactory func(kd, lx integrationModel.KingdeeLingxingConfig) (kingdee.Client, lingxing.Client, error)`
  - `func NewKingdeeLingxingRuntime(db *gorm.DB, factory ClientFactory) *KingdeeLingxingRuntime`；`func NewDefaultRuntime(db *gorm.DB) (*KingdeeLingxingRuntime, error)`（读取密钥并用 HTTP 客户端工厂）
  - `func (r *KingdeeLingxingRuntime) Run(ctx context.Context, input ManualSyncInput) (integrationModel.KingdeeLingxingRunLog, error)`
  - 错误：`ErrRuntimeNotConfigured`、`ErrSyncAlreadyRunning`、`ErrInvalidSyncRequest`（用 `%w` 包装具体原因）
  - 进程级 `sync.Mutex` 按 syncType（包级 map），`TryLock` 失败返回 `ErrSyncAlreadyRunning`

- [ ] 测试：`TestParseManualSyncInputRejectsBadTime`、`...RejectsStartAfterEnd`、`...RejectsFullSyncForSalesOrder`、`...RejectsUnknownSyncType`；`TestRuntimeRequiresActiveDefaultConfigs`（只有金蝶默认 → `ErrRuntimeNotConfigured`，`kdlx_run_logs` 计数 0）；`TestRuntimeRejectsConcurrentRunOfSameType`（工厂返回阻塞的假客户端）；`TestRuntimeRunRecordsNotReadyFailure`（假客户端返回 `ErrNotImplemented` → 返回运行日志 `status=failed`，`errors.Is` 成立）。
- [ ] 实现并通过，提交。

### Task 3: 重试与查询服务

**Files:**
- Create: `server/service/integration/kingdee_lingxing_query.go`
- Modify: `server/service/integration/kingdee_lingxing_retry.go`、`kingdee_lingxing_state.go`
- Modify: `server/model/integration/request/kingdee_lingxing.go`（`SyncRecordListReq` 增 `RunID`）
- Test: `kingdee_lingxing_query_test.go`、`kingdee_lingxing_retry_test.go`

**Interfaces:**
- Produces:
  - `func (s *KingdeeLingxingStateService) MarkRecordsDue(ids []uint, now time.Time) (int64, error)`（仅 failed/retrying）
  - `func (r *KingdeeLingxingRuntime) Retry(ctx context.Context, req integrationReq.RetrySyncReq, now time.Time) ([]integrationModel.KingdeeLingxingRunLog, error)`；无可重试记录返回 `ErrNothingToRetry`
  - `NewKingdeeLingxingQueryService(db)`：`ListRunLogs(req) ([]RunLog, int64, error)`、`ListRecords(req) ([]Record, int64, error)`、`GetRecord(id uint) (Record, error)`；不存在返回 `ErrStateNotFound`
- [ ] 测试：`TestRetryByRecordMarksDueAndRunsItsType`、`TestRetryRejectsSuccessfulRecord`、`TestRetryByRunIDOnlyTouchesFailedRecords`、`TestRetryWithoutTargetRunsTypesWithDueRecords`；`TestListRecordsFiltersAndOrdersDesc`（状态、模糊单号、runId）、`TestListRunLogsPaginationBounds`（pageSize 500 → 100）、`TestGetRecordNotFound`。
- [ ] 实现并通过，提交。

### Task 4: API 接线与 Swagger

**Files:**
- Modify: `server/api/v1/integration/kingdee_lingxing.go`、`server/model/integration/response/kingdee_lingxing.go`
- Test: `server/api/v1/integration/kingdee_lingxing_sync_test.go`

**Interfaces:**
- Produces: `SyncRunResponse{RunID, SyncType, Status, TotalCount, SuccessCount, FailedCount, SkippedCount, Summary}`；`func SyncRunResponseFromModel(run) SyncRunResponse`；重试响应 `data.runs []SyncRunResponse`
- 消息：未配置 → “请先为金蝶和领星设置启用的默认连接”；并发 → “同类同步正在运行，请稍后再试”；未就绪 → “连接器未就绪：<原因>，本次运行已记录为失败”；部分/全部失败 → “同步完成但有失败记录” + data；成功 → “同步完成”；无重试 → “没有可重试的失败记录”。
- API 通过包级变量 `runtimeProvider func() (*KingdeeLingxingRuntime, error)` 获取运行时，测试可替换。
- [ ] 测试：`TestRunWarehouseSyncReportsNotReady`（code≠0、data.status=failed）、`TestRunSalesOrderSyncRejectsBadTime`、`TestGetSyncRecordListReturnsRows`、`TestGetSyncRecordMissingID`。
- [ ] 实现；更新 Swagger 注释；可运行则 `swag init`；`go test ./api/v1/integration ./router/integration` 通过；提交。

### Task 5: 权限与菜单登记

**Files:**
- Create: `server/service/integration/provision.go`、`provision_test.go`
- Create: `server/cmd/integration-provision/main.go`、`main_test.go`
- Modify: `server/source/system/api.go`、`menu.go`、`casbin.go`、`authorities_menus.go`（如博客）

**Interfaces:**
- Produces: `IntegrationAPIs []system.SysApi`（13 条，`ApiGroup: "系统集成"`）、`IntegrationMenus`（`integration`/`integrationConnections`/`integrationMappings`/`integrationSync`，组件 `view/routerHolder.vue`、`view/integration/connections/index.vue`、`view/integration/mappings/index.vue`、`view/integration/sync/index.vue`）、`IntegrationPolicies(authorityID uint)`、`NewProvisioner(db, authorityID)`、`Apply(ctx)`
- [ ] 测试：`TestIntegrationAPIsMatchRegisteredRoutes`（与路由表一致）、`TestProvisionerApplyIsIdempotent`（两次后计数不变）、CLI 无 `--apply` 时不写库。
- [ ] 实现并通过，提交。

### Task 6: 前端 API 与标签

**Files:**
- Create: `web/src/api/integration.ts`、`web/src/view/integration/labels.ts`、`web/src/view/integration/labels.test.ts`
- Produces: `getConfigList / saveConfig / setDefaultConfig / testConnection / getMappingList / saveMapping / runSync(type, data) / retrySync / getSyncLogList / getSyncRecordList / getSyncRecord`；`syncTypeLabel`、`syncStatusTag(status) => { label, type }`、`runStatusTag`、`mappingTypeOptions`、`errorCodeLabel`
- [ ] 测试未知值回退原值；`npm run test:unit` 通过；提交。

### Task 7: 前端三个页面

**Files:** `web/src/view/integration/connections/index.vue`、`mappings/index.vue`、`sync/index.vue`（可拆 `components/`）
- [ ] 按 spec §6 实现；`npm run typecheck`、`npm run lint`、`npm run build` 通过；浏览器截图核对（接口可 mock）；提交。

### Task 8: 文档与记忆

- [ ] 更新契约、模块文档、`docs/integration-connections.md`，新增业务记忆并更新索引；提交。

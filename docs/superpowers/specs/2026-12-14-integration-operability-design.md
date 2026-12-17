# 系统集成可用性完善设计（金蝶 ↔ 领星）

## 背景与目的

用户希望“完善系统集成方便对接的能力”，并确认方向：先让已有的金蝶 ↔ 领星链路**真实可用、问题可见**，实施人员在后台页面上即可完成连接配置、映射维护、触发同步、查看结果与处理失败，而不需要直接调用接口。

现状（2026-12-14）：

- 连接配置的保存、默认、真实认证测试已经可用。
- 手动同步（销售订单/仓库/物料）与重试接口是占位实现：不做任何事却返回“触发成功”。
- 同步日志、同步记录列表与详情接口永远返回空。
- 三个同步服务（含幂等、游标、失败记录、退避）已实现并有测试，但未接到接口上。
- 连接器业务方法（拉单/写单/拉仓库/拉物料/推送领星）仍返回“未配置”错误。
- 集成接口没有写入 `sys_apis`、Casbin 与菜单，已有部署中的管理员会被权限拦截，前端没有任何集成页面。
- 游标缺陷：某条记录失败后在退避期内被再次拉到时，`MarkRecordProcessing` 冲突被计为“跳过”，若本批无其它失败，游标会越过这条失败记录，之后增量拉取永远拿不到它。

## 目标

1. 手动同步与重试接口接到真实服务；连接器尚未实现时明确失败并说明原因，不再假装成功。
2. 运行日志、同步记录列表与详情返回真实数据，支持筛选。
3. 修复游标越过未成功记录的问题。
4. 提供集成接口、菜单与角色权限的登记：新装自动种子，已有部署用一次性命令。
5. 前端新增“系统集成”菜单与三个页面：连接配置、基础资料映射、同步中心。
6. 文档与契约同步更新。

## 非目标

- 不实现金蝶/领星业务接口（拉单、写单、主数据推送）的真实请求与签名。
- 不做定时调度与自动重试派发（cron）。
- 不做字段映射设计器、多配置组合并行、GVA 插件化。
- 不新增映射删除接口（用“启用”开关停用）。

## 反目标（即使能跑也算失败）

- 任何接口在未完成实际工作时返回成功。
- 凭据明文出现在响应、日志、操作审计或前端。
- 已有部署被自动改写权限/菜单（必须显式执行命令）。

## 方案选择

| 方案 | 说明 | 取舍 |
| --- | --- | --- |
| A. 后端接线 + 管理页面 + 权限登记（**选定**） | 接口接真实服务、查询真实数据、补齐菜单权限、做三个页面 | 一次交付“可操作、可观察”；连接器业务方法就绪后无需再改接口与页面 |
| B. 只做后端接线 | 修掉假成功与空查询 | 仍需调接口，实施人员不便 |
| C. 先实现连接器业务方法 | 直接打通真实单据 | 没有真实账套无法联调，风险高；用户已确认延后 |

用户在对话中确认采用 A。

## 设计

### 1. 运行时装配（service 层）

新增 `KingdeeLingxingRuntime`（`server/service/integration/kingdee_lingxing_runtime.go`）：

- 依据 `INTEGRATION_SECRET_KEY` 构造密钥编解码器（沿用现有 `NewRuntimeConfigService` 的校验）。
- 读取金蝶、领星各自“启用且默认”的配置；缺失时返回 `ErrRuntimeNotConfigured`，提示“请先为金蝶/领星设置启用的默认连接”。
- 解密凭据（复用连接测试的解密逻辑，抽成共享函数），构造 `kingdee.HTTPClient`、`lingxing.HTTPClient`。
- 组装 state、mapping、三个同步服务，提供 `RunSalesOrder / RunWarehouse / RunMaterial(ctx, ManualSyncInput)`。
- 同一同步类型进程内互斥（`TryLock`），已有运行时返回 `ErrSyncAlreadyRunning`（“同类同步正在运行，请稍后再试”）。

连接器“未就绪”：在 `transport` 包定义哨兵错误 `ErrNotImplemented`（文本 `connector_not_ready`），金蝶/领星客户端尚未实现的业务方法用 `%w` 包装它并说明是哪个接口。同步服务照常把该次运行记为失败（运行日志可见原因），接口层识别后提示“连接器未就绪：<接口> 尚未实现，本次运行已记录为失败”。连接器实现后无需改接口或页面。

手动同步参数 `ManualSyncReq`：

- `startTime`/`endTime`：RFC3339，可选，仅销售订单使用；格式错误返回校验失败。
- `fullSync`：仓库、物料支持，忽略游标；销售订单传 `fullSync=true` 返回校验失败（服务不支持）。

接口响应 `SyncRunResponse` 扩展为：`runId, syncType, status, totalCount, successCount, failedCount, skippedCount, summary`。运行失败（含未就绪、部分失败）返回业务失败码并在 `data` 中携带上述运行结果，前端据此展示；运行未能开始（未配置、并发）时 `data` 为空。

### 2. 重试

`POST /sync/retry`，`{ recordId?, runId? }`：

- 给 `recordId`：记录须为 `failed`/`retrying`，将 `next_retry_at` 置为当前时间（不改 `retry_count`），以 `retry` 触发类型运行该记录的同步类型。
- 给 `runId`：该批次所有 `failed`/`retrying` 记录同样置为到期，运行该批次的同步类型。
- 都不给：按 `ListDueRetryRecords` 汇总出有到期记录的同步类型，逐个运行。
- 无可重试记录时返回失败提示“没有可重试的失败记录”。

这依赖第 3 点的游标修复：失败记录一直留在游标之后，重新运行即可再次拉取并处理。

### 3. 游标修复

三个同步服务在 `MarkRecordProcessing` 返回冲突时，若记录当前状态不是 `success`（即仍为 failed/retrying/processing），设置 `holdCursor`，本批结束不推进游标；计数仍记为跳过。补充对应单测。

### 4. 查询

新增 `KingdeeLingxingQueryService`：

- 运行日志：按 `syncType/triggerType/status` 筛选，`id desc` 分页。
- 同步记录：按 `syncType/status/sourceBizNo(模糊)/targetBizNo(模糊)/lastErrorCode/runId` 筛选，`id desc` 分页。
- 记录详情：按 `id` 查询，不存在返回失败“同步记录不存在”。
- 分页沿用 `defaultPageResult` 的边界（默认 10，上限 100）。

### 5. 权限与菜单登记

照博客模块的 `provision.go` 模式新增 `server/service/integration/provision.go`：

- `IntegrationAPIs`：本模块全部 13 个接口，分组“系统集成”。
- `IntegrationMenus`：父菜单 `integration`（系统集成，`view/routerHolder.vue`），子菜单 `connections`（连接配置）、`mappings`（基础资料映射）、`sync`（同步中心）。
- `IntegrationPolicies(authorityID)`。
- `Provisioner.Apply` 幂等写入 API、菜单、角色菜单、Casbin 规则，变更后刷新 Casbin。
- 新增 `server/cmd/integration-provision`（`--provision --authority=888 --apply`），参数与行为对齐 `blog-provision`，缺 `--apply` 时只打印将执行的操作。
- 新装：在 `source/system` 的 api/menu/casbin/角色菜单种子中追加，与博客一致。

### 6. 前端

- `web/src/api/integration.ts`：全部接口的类型化封装。
- `web/src/view/integration/connections/index.vue`：按系统类型分页签；列表展示名称、地址、账套、启用、默认、掩码凭据；新建/编辑对话框（金蝶显示认证方式与 LCID）；编辑时默认勾选“保留已保存的凭据”并禁用凭据输入，修改地址时强制取消勾选并提示需重填；设为默认；测试连接以 `data.ok` 与 `data.message` 显示结果。
- `web/src/view/integration/mappings/index.vue`：按映射类型/来源/目标筛选列表，新建/编辑对话框。
- `web/src/view/integration/sync/index.vue`：顶部三张同步卡片（销售订单可选时间范围，仓库/物料可选全量），点击后显示运行结果；下方页签“同步记录”（状态、类型、单号筛选，失败行可重试，可打开详情抽屉看错误码、错误信息、重试次数、下次重试时间、请求摘要）与“运行日志”（含“重试本批失败记录”）。
- 状态、类型等中文标签集中在一个常量文件，附单元测试。
- 页面遵循 `web/.prettierrc` 与现有 Element Plus 用法。

### 7. 文档

- 更新 `aiDoc/frontend-backend/kingdee-lingxing-sync-contract.md`、`aiDoc/modules/kingdee-lingxing-sync.md`、`docs/integration-connections.md`（新增登记命令、页面与重试说明）。
- 新增业务记忆 `aiDoc/memory/business/2026-12-14-integration-operability.md` 并更新需求索引。
- Swagger 注释随接口行为更新，能运行 `swag init` 则重新生成。

## 验证

- 后端：`go test ./service/integration/... ./api/v1/integration ./router/integration ./cmd/integration-provision`，以及 `go test ./...`（已知 AST fixture 失败另行说明）；gofmt。
- 前端：`npm run test:unit`、`npm run typecheck`、`npm run lint`、`npm run build`；用浏览器对三个页面截图检查。

## 留给实现者

- 具体组件拆分、表格列宽、图标选择。
- 运行时装配的内部函数划分，只要 service 不依赖 `gin.Context`。

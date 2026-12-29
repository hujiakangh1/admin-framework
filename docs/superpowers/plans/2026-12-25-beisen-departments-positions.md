# 阶段 1B：部门和岗位同步 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 北森的部门和岗位每 30 分钟自动同步到金蝶；北森数据异常时不会误停一大批；第一次开启前，能把人事确认过的北森 ID 写到金蝶已有资料上。

**Architecture:** 通用层增加“等待”“快照”“批量保护”三项能力，不含任何人事概念。新包 `service/integration/hr` 放字段对应、取数和两个流程的步骤。新包 `service/integration/flows` 汇总所有流程，避免 `hub` 反过来依赖业务包。

**Tech Stack:** Go、GORM、testify、httptest；Vue 3、TypeScript、Element Plus、vitest

**Spec:** `docs/superpowers/specs/2026-12-25-beisen-hr-sync-design.md` 第 4–8 节

## 分两个 PR

| PR | 任务 | 能否现在开始 |
|---|---|---|
| **1B-1** 通用层和金蝶接口 | Task 1–4 | 能。只用模拟服务，不依赖测试环境的结论 |
| **1B-2** 对照写入、部门和岗位流程 | Task 5–9 | **要等下表的结论** |

1B-1 合并后没有新流程，金蝶和领星的现有功能不变。

> **进度（2026-12-25）：** 用户决定不等结论，先按“暂定”开发部门流程，即 Task 5 的部门部分和 Task 6。岗位（`Position`、`UsedPositions` 和 JSON 的 `position`）留给 Task 7。有结论后先修正暂定值，再开启流程。
>
> 随后用户决定岗位流程（Task 7）也先按暂定值开发，包括前提 H。H 不成立时，两个流程的取数方式都要改。Task 8、9 仍等结论。
>
> **进度（2026-12-29）：** 用户要求先做 Task 8，已完成，并增加任岗对照（`assignments.csv`）和写入后重新读取核对。

### 1B-2 动工前必须有的结论

由 IT 按 `docs/integration-joint-test.md` 第 9 步和 BOS 设计器核对。下表的“暂定”来自公开资料，没有核对过。

| # | 要确认什么 | 暂定 | 用在哪里 |
|---|---|---|---|
| A | 部门 `BD_Department` 的内码、编码、名称、上级、创建组织、使用组织、单据状态、禁用状态字段 | 见 Task 5 的 JSON | Task 5、6 |
| B | 岗位 `HR_ORG_HRPOST` 的同类字段，以及所属部门字段；编码是否自动生成 | 同上 | Task 5、7 |
| C | 任岗 `BD_NEWSTAFF` 的部门、岗位、禁用状态字段 | 同上 | Task 6、7 |
| D | 新增部门、岗位时除上述字段外还有哪些必填 | 无 | Task 5 `createDefaults` |
| E | 四种表单都加了“北森 ID”文本字段，**四个表单用同一个标识**，查询能按它过滤 | 标识由 IT 定 | Task 4 |
| F | 禁用、反禁用的操作编码 | `Forbid`、`Enable` | Task 3 |
| G | 已审核的部门能否直接改名、改上级 | 两种情况都支持，见 Task 6 | Task 6、8 |
| H | 北森 `isGetLatestRecord` = false 返回当前部门（设计第 9 节问题 3） | 是 | Task 7 |
| I | 哪些组织大类是机构 | `1` | Task 5 |

A–D、I 与暂定不同，只改 JSON；F 改一个常量；**H 如果不成立，停下来改设计**，不要继续 Task 7。

## Global Constraints

- **不因为“查不到”停用任何资料。** 北森没有返回的部门转人工；只有北森明确标为停用才禁用。
- **按内码提交、审核、反审核、禁用、反禁用。** 不同组织可以有相同编码。
- 新增前必须按北森 ID 查找；金蝶已有相同资料但没有北森 ID 时转人工，不新建。
- 每个步骤都可以重复执行。写金蝶前先读当前值，相同就不写：没有变化时不调用任何写入接口。
- 部门、岗位流程不处理员工，不写姓名、工号。任务日志只写编码和北森 ID。
- 批量保护：停用和缺失合计**多于 3 个，并且超过在册数量的 5%**，整批不处理。确认只放行一次。拉取失败不能用确认跳过。
- 流程默认关闭，默认频率 30 分钟。
- 不加依赖（`golang.org/x/text` 已在 `go.mod` 中）。新增 1 张表 `hub_source_items`，其余只加列。
- 现有测试的断言不修改，两处例外：`provision_test.go` 的接口数量 6 → 7；`cmd/hr-check` 中因移动代码而改的包名、因新增“确认”列而改的表头。
- Go 命令在 `server/` 下运行并加 `-mod=mod`，运行后 `git checkout -- go.mod`。`pnpm run build` 会改写 `web/src/pathInfo.json`，构建后还原。
- 仓库公开，测试只用虚构数据。提交格式 `[File Name]: Info about commit.`，每个提交只含一件事。

## Review Focus

- 两个金蝶组织有相同的部门编码 → 审核、禁用只影响北森 ID 对应的那一个（Task 3、6）。
- 确认“7 个停用”之后，下一次拉取变成 9 个 → 不放行，重新等待确认（Task 2）。
- 金蝶拒绝直接修改，反审核后修改又失败 → 部门要恢复成已审核，不能停在未审核（Task 6）。
- 人事用中文版 Excel 打开 CSV 再保存 → 编码可能变成 GBK、没有 BOM、`="00123"` 变成 `00123`、末尾多出空行，都要能读（Task 8）。
- 部门和它的上级在同一次拉取里都是新的，或者同时停用 → 按顺序完成，不转人工（Task 6）。

## 对设计的补充

- **“北森 ID”字段的标识放在金蝶连接配置里**（`beisenIdField`）。测试和正式账套的自定义字段标识可能不同，不能写死在程序里。
- **等待超过 24 小时会在卡片上提醒。** 等待不计失败次数，也就不会转人工；没有提醒的话，卡住了没有人知道。
- **同一个等待原因只记一次日志**，否则每个任务每天会多 144 条。
- **确认 1 小时内有效。** 防止确认后北森刚好出故障，几天后放行了另一批停用。
- **先直接修改，被拒绝才反审核。** 这样结论 G 是哪一种都能用，也不会无故改动已审核资料的状态。
- **没人使用的岗位不动它。** 只有北森停用了职位或所在部门，才禁用金蝶岗位。
- **部门换到另一家公司时转人工。** 金蝶部门属于固定的组织，不能靠改上级搬过去。
- **CSV 增加“确认”列。** 人事填“是”的行才会写入，避免漏删一行就写错。
- **`--stamp` 不反审核。** 它一次可能涉及上千名员工。金蝶拒绝时停下来，由 IT 用金蝶自带的批量修改或引入功能填写。

## 文件

| 文件 | 职责 |
|---|---|
| `server/service/integration/hub/wait.go` | `Wait` 错误和等待提醒 |
| `server/service/integration/hub/snapshot.go` | 快照、来源清单、批量保护、确认 |
| `server/model/integration/hub_source_item.go` | `hub_source_items` 表 |
| `server/service/integration/connectors/kingdee/document_status.go` | 按内码操作、禁用、反禁用 |
| `server/service/integration/flows/flows.go` | 所有流程的清单 |
| `server/service/integration/hr/fields.go`、`kingdee-fields.json` | 金蝶字段对应和读取（从 `cmd/hr-check` 移来） |
| `server/service/integration/hr/source.go` | 从北森快照算出部门和岗位 |
| `server/service/integration/hr/write.go` | 部门、岗位共用的查找、修改、审核 |
| `server/service/integration/hr/department.go`、`position.go` | 两个流程 |
| `server/cmd/hr-check/stamp.go`、`compare.go` | 写北森 ID；对照岗位 |
| `web/src/view/integration/hub/*`、`connections/*` | 确认按钮、“北森 ID 字段” |

---

# PR 1B-1

### Task 1: 等待

**Files:**
- Create: `server/service/integration/hub/wait.go`
- Modify: `hub/exec.go`、`runner.go`、`queue.go`、`alerts.go`；`server/model/integration/hub_task.go`、`hub_constants.go`；`web/src/view/integration/hub/hubView.ts`
- Test: `hub/runner_test.go`、`admin_test.go`、`queue_test.go`；`hubView.test.ts`

**Interfaces:**
- Produces: `hub.Wait(reason string) error`。文字会保存和显示，只能含编码。
- Produces: `HubTask.WaitingSince *time.Time`（`waiting_since`）；错误码 `waiting`；日志结果 `HubResultWaiting = "waiting"`；提醒代码 `AlertWaitingLong = "waiting_long"`。

- [ ] **Step 1: 写测试**

```go
func TestWaitDoesNotCountAsFailure(t *testing.T) {
	// 步骤返回 Wait("上级部门 D1 还没有同步")；每次推进时钟 10 分钟再执行，共 7 次
	// 每次之后：Status retrying、Attempts 0、LastErrorCode "waiting"、NextRunAt = 当时 + 10 分钟
	// WaitingSince 一直是第一次的时间；日志只有 1 条 "one:waiting"
}
func TestWaitLogsANewReason(t *testing.T)   // 原因 A、A、B → 2 条日志；WaitingSince 不变
func TestWaitEnds(t *testing.T)             // 等待后成功 → Status success，WaitingSince 为空，错误清空
func TestWaitForgetsEarlierFailures(t *testing.T) // 先失败 2 次再等待再失败 → Attempts 1，WaitingSince 不变
func TestWaitingTaskRestartsOnNewData(t *testing.T)   // 等待中 Enqueue 新内容 → pending、第一步、WaitingSince 为空
func TestOverviewWarnsAboutLongWaits(t *testing.T)    // 等待 23 小时没有提醒；25 小时有 "1 个任务等待超过 24 小时"；流程关闭时没有
```

前端：`hubResultLabel('waiting')` 为 `等待`，`hubErrorLabel('waiting')` 为 `等待前置数据`。

- [ ] **Step 2: 运行，确认失败**

Run: `go test -mod=mod ./service/integration/hub/ -run 'Wait|LongWaits'`
Expected: `undefined: Wait`

- [ ] **Step 3: 实现**

- `failureKind` 增加 `failureWait`，`classify` 用 `errors.As` 识别。`Runner.fail` 对它把次数清零，状态用 `retrying`，`nextRunAt` = 现在 + `waitDelay`（10 分钟）。
- `finish` 在错误码为 `waiting` 时写入 `waiting_since`；失败、暂停或中断时保留，成功和转人工时清空；`advance`、`restartUpdates` 也清空。
- 上次错误码是 `waiting` 且原因相同时，`finish` 不写日志。

- [ ] **Step 4: 运行，确认通过，再运行整个包**

Run: `go test -mod=mod -race ./service/integration/hub/`；`pnpm run test:unit`
Expected: 全部通过，现有断言不变

- [ ] **Step 5: 提交** `[server/service/integration/hub/wait.go]: Let steps wait without failing`

---

### Task 2: 快照和批量保护

**Files:**
- Create: `server/model/integration/hub_source_item.go`、`server/service/integration/hub/snapshot.go`、`snapshot_test.go`
- Modify: `server/model/integration/hub_flow.go`、`server/initialize/gorm_biz.go`、`hub/poll.go`、`queue.go`、`alerts.go`、`connections.go`、`helpers_test.go`

**Interfaces:**

```go
type SourceState string
const (
	SourceActive   SourceState = "active"
	SourceInactive SourceState = "inactive" // 来源明确停用
	SourceMissing  SourceState = "missing"  // 来源不再返回
)
type SnapshotItem struct {
	BizKey  string
	State   SourceState
	Payload any
}
// Known 返回上次为 active 的业务键。
func (p *PollRun) Known() ([]string, error)
// EmitSnapshot 保存一次完整快照。没有提到的来源保持原样，也不计入停用。
func (p *PollRun) EmitSnapshot(items []SnapshotItem) error
// Beisen 每次返回新的客户端：滚动查询不能和别的流程交错。
func (p *PollRun) Beisen() (*beisen.HTTPClient, error)
// ApproveRemovals 放行下一次快照中当前待确认的这些对象；count 必须等于待确认数量。
func ApproveRemovals(db *gorm.DB, flows []Flow, name string, count int, operatorID uint, now time.Time) error
```

- 表 `hub_source_items`：`HubModel`、`key_hash`（唯一，`HubKeyHash(flow, bizKey)`）、`flow`（索引）、`biz_key`、`state`、`missing_since`。不存姓名和内容。
- `hub_flows` 新增：`pending_removals`（`pendingRemovals`）、`pending_items`（待确认的业务键和状态，接口输出前 20 个 `pendingItems`）、`approved_until`（不输出）、`approved_by`（不输出）。
- 提醒代码 `AlertRemovalsPending = "removals_pending"`，文字 `有 7 个停用或缺失等待确认，这批数据还没有处理`。

- [ ] **Step 1: 写测试**

```go
func TestSnapshotOnlyEnqueuesChanges(t *testing.T)   // 同一快照两次 → 第二次没有任务变化；改一个内容 → 只有它变成 pending，SourceVersion 仍为 1
func TestSnapshotLeavesUnmentionedItems(t *testing.T) // 第二次少给一个 → 清单中仍为 active，不算停用
func TestSnapshotRemovalLimit(t *testing.T)
// 表格：在册数、停用数 → 是否处理
// 100, 3 → 处理；100, 5 → 处理；100, 6 → 等待；10, 3 → 处理；10, 4 → 等待；首次快照全部停用 → 处理（没有可比的基数）
// inactive 和 missing 合计；已经是 inactive、missing 的不重复计算
func TestPendingSnapshotChangesNothing(t *testing.T)  // 等待时：同批的新增也不产生任务，清单不变，PendingRemovals 正确，LastPollStatus success，有提醒
func TestApprovalAllowsOneSnapshot(t *testing.T)      // 等待 7 → 确认 7 → 下次 7 个放行，待确认和有效期清空；再来 7 个 → 重新等待
func TestApprovalDoesNotCoverMore(t *testing.T)       // 确认 7，下次 9 → 等待，PendingRemovals 9，确认作废
func TestApprovalExpires(t *testing.T)                // 确认后 61 分钟才拉取 → 等待
func TestApprovalMustMatchThePage(t *testing.T)       // 待确认 9，提交 7 → ErrInvalidFlow；流程关闭 → 拒绝；待确认 0 → 拒绝
func TestFailedPollKeepsPendingState(t *testing.T)    // Poll 返回错误 → 不产生任务，PendingRemovals、清单不变
func TestSmallerSnapshotClearsPending(t *testing.T)   // 等待后北森恢复正常 → 正常处理，PendingRemovals 0
func TestSnapshotRollsBackTogether(t *testing.T)      // 一条业务键超长 → 任务、清单都没有保存
func TestReappearedItemIsActive(t *testing.T)         // missing → active：MissingSince 清空，任务重新执行
```

在 `server/initialize/auto_upgrade_schema_test.go` 的 `TestUpgradeSchemaCreatesMissingTables` 表名列表中加入 `hub_source_items`；`helpers_test.go` 的建表清单加入 `HubSourceItem`。

- [ ] **Step 2: 运行，确认失败**

Run: `go test -mod=mod ./service/integration/hub/ -run 'Snapshot|Approval|Pending|Reappeared'`
Expected: `undefined: SnapshotItem`

- [ ] **Step 3: 实现**

- 任务版本固定为 1。先用一次查询取出流程全部 `key_hash → payload_hash`，只对内容不同的调用 `put`，避免每次锁住上千行。
- 判断、入队、更新清单、更新 `hub_flows` 在同一个事务里，沿用 `Enqueue` 的重试。先锁 `hub_flows` 行，和 `ApproveRemovals` 互斥。
- 判断：`removals > 3 && removals*100 > active*5`；有未过期的确认，并且每个对象和状态都在 `pending_items` 中时放行。上次缺失、这次停用的也计入。开关流程会清空确认和待确认；流程已关闭时快照不保存。每次成功的快照都清空确认。
- `ApproveRemovals` 同时把 `next_poll_at` 设为现在。

- [ ] **Step 4: 运行，确认通过；有 MySQL 时再用 `HUB_TEST_MYSQL_DSN` 跑一遍（只能连空的测试库）**

Run: `go test -mod=mod -race ./service/integration/hub/ ./initialize/`

- [ ] **Step 5: 提交** `[server/service/integration/hub/snapshot.go]: Compare snapshots and hold mass removals`

---

### Task 3: 金蝶按内码操作、禁用和反禁用

**Files:**
- Modify: `server/service/integration/connectors/kingdee/document_status.go`
- Test: `document_status_test.go`

**Interfaces:**

```go
func (c *HTTPClient) SubmitIDs(ctx context.Context, form Form, ids []string) error
func (c *HTTPClient) AuditIDs(ctx context.Context, form Form, ids []string) error
func (c *HTTPClient) UnAuditIDs(ctx context.Context, form Form, ids []string) error
func (c *HTTPClient) Forbid(ctx context.Context, form Form, ids []string) error
func (c *HTTPClient) Enable(ctx context.Context, form Form, ids []string) error
```

现有的 `Submit`、`Audit`、`UnAudit`（按编码）行为和请求内容不变。

- [ ] **Step 1: 写测试**

```go
func TestAuditIDsSendsIDs(t *testing.T)  // 请求 data 为 {"Ids":"101,102"}，没有 Numbers
func TestForbidUsesExecuteOperation(t *testing.T)
// 路径以 DynamicFormService.ExecuteOperation.common.kdsvc 结尾；formid、opNumber "Forbid"、data {"Ids":"101"}；Enable 的 opNumber 为 "Enable"
func TestOperationIsDoneWhenAlreadyInState(t *testing.T)
// 金蝶拒绝，但按内码查询 FForbidStatus 已是 B → Forbid 成功；仍为 A → 返回原错误。AuditIDs 查 FDocumentStatus
func TestOperationIDsAreChecked(t *testing.T) // 空、"0"、"1,2"、"1' OR"、超过 100 个 → 拒绝且不发请求
func TestOperationQueriesByKeyField(t *testing.T) // 过滤条件是 FDEPTID IN (...)，不是 FNumber
```

- [ ] **Step 2: 运行，确认失败** — Run: `go test -mod=mod ./service/integration/connectors/kingdee/ -run Operation\|IDs\|Forbid`，Expected: 方法未定义
- [ ] **Step 3: 实现**：把 `operate` 的对象抽成“按哪个字段、哪些值”；状态字段作为参数（`FDocumentStatus` 或 `FForbidStatus`，A 启用、B 禁用）。内码只允许字母、数字、连字符，最多 100 个。
- [ ] **Step 4: 运行整个包，确认通过** — Run: `go test -mod=mod -race ./service/integration/connectors/kingdee/`
- [ ] **Step 5: 提交** `[server/service/integration/connectors/kingdee/document_status.go]: Forbid and enable by ID`

---

### Task 4: 流程清单、确认接口和页面

**Files:**
- Create: `server/service/integration/flows/flows.go`
- Modify: `hub/flow.go`（删除 `Flows`）、`server/initialize/hub_timer.go`、`server/api/v1/integration/hub.go`、`server/router/integration/hub.go`、`server/model/integration/request/hub.go`、`server/service/integration/provision.go`、Swagger
- Modify: `connectors/transport/config.go`、`connectors/kingdee/session.go`
- Modify: `web/src/api/integrationHub.ts`、`types/integrationHub.ts`、`view/integration/hub/FlowCards.vue`、`hubView.ts`、`view/integration/connections/connectionForm.ts`、`ConnectionDialog.vue`
- Modify: `aiDoc/modules/integration-hub.md`、`aiDoc/frontend-backend/integration-hub-contract.md`、`kingdee-lingxing-sync-contract.md`、`docs/integration-connections.md`
- Test: `hub_test.go`（api）、`provision_test.go`、`config_test.go`、`session_test.go`、`hubView.test.ts`、`connectionForm.test.ts`

**Interfaces:**
- Produces: `flows.All() []hub.Flow`，本 PR 返回空。
- Produces: `POST /integration/hub/flow/approve`，请求 `{ flow, count }`，`count` 为页面显示的数量；成功提示 `已确认，1 分钟内开始处理`。记入操作日志。
- Produces: `AuthOptions.BeisenIDField string`（`beisenIdField`，仅金蝶，`ValidFieldKey`）；`(*kingdee.HTTPClient).BeisenIDField() (string, error)`，没有填写时返回 `ClassConnection` 错误，文字 `金蝶连接没有填写“北森 ID 字段”`。

- [ ] **Step 1: 写测试**

```go
func TestApproveHubFlow(t *testing.T)     // 数量一致 → code 0；不一致 → "流程参数错误：待确认数量已变成 9，请刷新后重新核对"；缺 count → 参数格式错误
func TestParseOptionsBeisenIDField(t *testing.T) // "F_ABC_BeisenId" 通过；"abc"、"F;" 拒绝；北森、领星连接带这个字段 → 拒绝
func TestBeisenIDFieldIsRequired(t *testing.T)   // 未填 → ClassOf 为 connection
```

- `provision_test.go`：接口和策略数量由 6 改为 7。
- 前端：`approvalText({ title, pendingRemovals: 7 })` 为 `“北森部门同步”有 7 个停用或缺失。确认后会在金蝶停用北森已停用的资料；北森查不到的不会停用，会转人工处理。`；`connectionForm` 新建、编辑、保存都保留 `beisenIdField`，只对金蝶显示。

- [ ] **Step 2: 运行，确认失败**
- [ ] **Step 3: 实现**
  - `api` 和 `initialize` 的 `hubFlows` 改为 `flows.All`。
  - 卡片在 `pendingRemovals > 0` 时显示“确认处理”按钮；点击后弹出确认框，显示 `approvalText`，建议先在北森核对。提交走现有的 `change()`，失败也会刷新。
  - `swag init` 重新生成 Swagger。
- [ ] **Step 4: 检查**

Run: `go test -mod=mod ./...`（只允许 `utils/ast` 的 `TestPluginGenModel_Injection` 失败）；`pnpm run lint && pnpm run typecheck && pnpm run test:unit && pnpm run build`；用虚构数据在浏览器里核对“确认处理”：正常确认、取消、数量已变。

- [ ] **Step 5: 分两次提交**：`[server/api/v1/integration/hub.go]: Approve held removals`、`[web/src/view/integration/hub/FlowCards.vue]: Confirm held removals`；文档单独提交。

**1B-1 收尾：** 独立审查一次，修正后推送，开草稿 PR 到 `dev`。

---

# PR 1B-2

### Task 5: 字段对应和北森快照

**Files:**
- Create: `server/service/integration/hr/fields.go`、`source.go`、`source_test.go`
- Move: `server/cmd/hr-check/kingdee.go` 的字段部分、`kingdee-fields.json` 和对应测试 → `server/service/integration/hr/`
- Modify: `server/cmd/hr-check/*.go`（改用新包）

**Interfaces:**

```go
type FieldMap struct {
	CompanyTypes []string
	Department, Position, Employee, Assignment FormFields
}
type FormFields struct { // 在 1A 的字段上增加
	CreateOrgField      string         // "FCreateOrgId.FNumber"
	DocumentStatusField string         // "FDocumentStatus"
	DepartmentField     string         // 岗位、任岗
	PositionField       string         // 任岗
	CreateDefaults      map[string]any // 新增时固定带上的必填字段
}
func DefaultFields() FieldMap
func ReadFields(path string) (FieldMap, error)
type Item struct {
	ID, Number, StaffNumber, Name, ParentNumber, DepartmentNumber, PositionNumber, Org, SourceID string
	Audited, Disabled bool
}
func Load(ctx context.Context, client Querier, fields FormFields, filter string) ([]Item, error)

type Department struct { // 任务内容，字段顺序和 JSON 名固定
	OID       int64    `json:"oid"`
	Code      string   `json:"code"`
	Name      string   `json:"name"`
	ParentOID int64    `json:"parentOid"` // 最近的非虚拟上级部门，0 表示直接属于机构
	Companies []string `json:"companies"` // 机构编码，从最近的开始
	Active    bool     `json:"active"`
	Problem   string   `json:"problem,omitempty"`
}
type Position struct {
	DepartmentOID int64  `json:"departmentOid"`
	PositionOID   string `json:"positionOid"`
	Name          string `json:"name"`
	Active        bool   `json:"active"`
	Problem       string `json:"problem,omitempty"`
}
func Departments(organizations []beisen.Organization, companyTypes []string) []Department // 上级在前
func UsedPositions(departments []Department, organizations []beisen.Organization, employees []beisen.Employee, companyTypes []string) []Position // 去重，没有名称
```

- [ ] **Step 1: 写测试**

```go
func TestDepartments(t *testing.T)
// 机构和虚拟组织不出现；虚拟上级的下级挂到更上一层；三级部门的顺序是上级在前，即使输入是乱序
// 机构下的机构：Companies = ["SZ", "ROOT"]；机构没有编码时跳过它
// 上级不在返回结果里或形成环 → Problem "parent_missing"，不死循环
// 停用部门 Active false，仍然出现
func TestUsedPositions(t *testing.T)
// 两人同部门同职位 → 一条；部门是虚拟组织 → 归到非虚拟上级；没有职位、没有部门、直接挂在机构下的人不产生岗位
func TestPayloadsHoldNoPersonalData(t *testing.T) // 部门和岗位的 JSON 里没有姓名、工号、UserID
func TestLoadReadsStatusAndRelations(t *testing.T) // 单据状态 C → Audited；禁用状态 B → Disabled；没有配置的字段不查询
```

1A 的字段文件测试随代码移动，断言不变；新增：岗位缺 `departmentField`、任岗缺 `departmentField` 或 `positionField` → 报错。

- [ ] **Step 2: 运行，确认失败**
- [ ] **Step 3: 实现。** JSON 新增两段，部门补两个字段，**数值以“动工前的结论”为准**：

```json
"position": {
  "form": "HR_ORG_HRPOST", "keyField": "FPOSTID", "numberField": "FNumber", "nameField": "FName",
  "departmentField": "FDept.FNumber", "createOrgField": "FCreateOrgId.FNumber", "orgField": "FUseOrgId.FNumber",
  "documentStatusField": "FDocumentStatus", "statusField": "FForbidStatus", "sourceField": "", "createDefaults": {}
},
"assignment": {
  "form": "BD_NEWSTAFF", "keyField": "FSTAFFID", "numberField": "FNumber", "nameField": "FName",
  "departmentField": "FDept.FNumber", "positionField": "FPosition.FNumber", "orgField": "FUseOrgId.FNumber",
  "statusField": "FForbidStatus", "sourceField": ""
}
```

`sourceField` 为空时用连接的 `beisenIdField`。`hr-check --compare` 也这样，不必再单独写字段文件。

- [ ] **Step 4: 运行** — `go test -mod=mod ./service/integration/hr/ ./cmd/hr-check/`，Expected: 通过
- [ ] **Step 5: 提交** `[server/service/integration/hr/source.go]: Derive departments and positions`（移动代码单独先提交一次）

---

### Task 6: 部门流程

**Files:**
- Create: `server/service/integration/hr/write.go`、`department.go`、`department_test.go`、`fake_test.go`
- Modify: `flows/flows.go`、`hub/exec.go`（测试 `runner_test.go`）

**Interfaces:**
- Produces: `(*hub.Exec).FirstMapping(mappingType, sourceSystem string, sourceCodes []string, targetSystem string) (string, error)`：按顺序返回第一个有映射的结果；都没有时返回 `Manual("mapping_missing", …)`，文字用第一个编码；数据库错误原样返回。
- Produces: `hr.Flows() []hub.Flow`；`flows.All()` 返回它。
- 流程 `hr_department`，标题 `北森部门同步`，步骤 `save` 保存、`audit` 审核、`status` 启用或停用。业务键是部门 OId。
- `write.go` 供 Task 7 使用：

```go
type kingdeeClient interface { /* Query、Create、Update、SubmitIDs、AuditIDs、UnAuditIDs、Forbid、Enable */ }
func findBySource(ctx, client, fields, sourceID string) (*Item, error)       // 逐字相同；多条 → Manual("target_repeated")
func change(ctx, client, fields, item Item, values map[string]string) error // 键是字段标识，可带点号
func audit(ctx, client, fields, sourceID string) error
func setStatus(ctx, client, fields, item Item, active bool) error
```

**规则**

| 步骤 | 情况 | 处理 |
|---|---|---|
| 拉取 | 上次为 active，这次不在 `Departments` 结果里 | `missing`，内容 `{oid, problem:"missing"}` |
| 保存 | `Problem` 不为空 | `Manual`：`source_missing` 北森查不到这个部门，或它已改成虚拟组织、机构；金蝶没有停用 / `parent_missing` 北森没有返回上级部门 |
| 保存 | 停用 | 不新增、不修改，直接到下一步 |
| 保存 | `FirstMapping` 按 `Companies` 查“组织”映射，都没有 | `Manual("mapping_missing")` |
| 保存 | 上级在金蝶里不存在、未审核或已禁用 | `Wait("上级部门 <OId> 还没有同步完成")` |
| 保存 | 金蝶没有；同组织已有相同编码 | `Manual("target_exists")`，提示先运行 `hr-check --compare` |
| 保存 | 金蝶没有 | `Create`，编码为北森编码，为空时用 `BS` + OId；保存 `SaveLink` |
| 保存 | 金蝶有 | 也保存 `SaveLink`，任务详情里能看到对应的金蝶编码 |
| 保存 | 金蝶有，组织不同 | `Manual("organization_changed")` |
| 保存 | 金蝶有，名称或上级不同 | 已禁用先 `Enable`，再 `change`。编码不同不处理 |
| 审核 | 未审核 | `SubmitIDs` 后 `AuditIDs`；停用且未审核的不处理 |
| 状态 | 启用 | 已禁用则 `Enable` |
| 状态 | 停用，金蝶没有或已禁用 | 完成 |
| 状态 | 停用，还有启用的下级部门或任岗 | `Wait("还有 2 个下级部门、3 条任岗没有停用")` |

`change`：先 `Update`。被拒绝（`ClassRejected`）且资料已审核时，`UnAuditIDs` 后再 `Update`。反审核被拒绝 → `Manual("target_in_use")`。第二次 `Update` 失败 → 重新提交、审核，再返回第二次的错误。

- [ ] **Step 1: 写有状态的模拟金蝶 `fake_test.go`**：内存中按表单存记录，支持本任务用到的查询条件、保存、提交、审核、反审核、禁用、反禁用，并记录每次写入；可以设置“拒绝修改已审核资料”“保存成功但断开连接”。
- [ ] **Step 2: 写测试**，都通过 `hub.Runner` 和两个 httptest 服务执行。包外不能改运行时钟，等待和重试到期用直接修改 `next_run_at`、`next_poll_at` 模拟：

```go
func TestNewDepartmentTree(t *testing.T)       // 三级新部门 → 一轮内全部成功、已审核，上级正确，没有任务等待
func TestSecondPollWritesNothing(t *testing.T) // 不变的快照 → 金蝶写入次数不增加
func TestRenameAndMove(t *testing.T)           // 改名、换上级 → 只更新这两个字段；编码不变
func TestAuditedDepartmentRefusesUpdate(t *testing.T) // 反审核 → 修改 → 重新审核
func TestFailedUpdateRestoresAudit(t *testing.T)      // 反审核后仍被拒绝 → 任务转人工，金蝶里仍为已审核、原名称
func TestChildWaitsForItsParent(t *testing.T)  // 上级缺映射转人工 → 下级等待、不转人工；补映射并重试后全部成功
func TestDisabledDepartment(t *testing.T)      // 有启用的任岗 → 等待；任岗禁用后 → 部门禁用。上下级同时停用 → 都禁用
func TestDisabledDepartmentUnknownToKingdee(t *testing.T) // 不新建，任务成功
func TestMissingDepartmentIsNotDisabled(t *testing.T)     // 转人工，金蝶仍启用；重新出现后恢复正常
func TestSameNumberInAnotherOrganization(t *testing.T)    // 另一组织的同编码部门没有任何变化
func TestExistingDepartmentWithoutSourceID(t *testing.T)  // 转人工，不新建、不修改
func TestLostReplyCreatesOneDepartment(t *testing.T)      // 保存成功但断开 → 只有一个部门
func TestHalfOfTheDepartmentsDisabled(t *testing.T)       // 20 个停用 10 个 → 金蝶没有写入；ApproveRemovals(10) 后全部禁用
func TestMissingSourceFieldHoldsTheFlow(t *testing.T)     // 连接没填北森 ID 字段 → 流程暂停，没有调用金蝶
```

- [ ] **Step 3: 运行，确认失败** — Run: `go test -mod=mod ./service/integration/hr/ -run Department`，Expected: `undefined: Flows`
- [ ] **Step 4: 实现，运行到通过** — Run: `go test -mod=mod -race ./service/integration/hr/ ./service/integration/hub/ ./initialize/ ./api/v1/integration/`
- [ ] **Step 5: 提交** `[server/service/integration/hr/department.go]: Sync Beisen departments`

---

### Task 7: 岗位流程

**Files:**
- Create: `server/service/integration/hr/position.go`、`position_test.go`

**Interfaces:** 流程 `hr_position`，标题 `北森岗位同步`，步骤同部门。业务键和“北森 ID”是 `部门OId:职位OId`。

**规则**

- 拉取：`Organizations`、`Employees(latest=false)`、`UsedPositions`，再用 `Positions` 查名称；查询范围包括 `Known()` 中的职位。
- 正在使用的岗位一律 `active`。使用中但北森查不到职位 → `problem: "position_missing"`，转人工。
- 没人使用的已知岗位：职位或部门在北森已停用 → `inactive`；其余不提交，保持原样。
- 保存：所在部门在金蝶里不存在、未审核或已禁用 → `Wait`。组织取自金蝶部门，不查映射。同部门已有同名岗位但没有北森 ID → `Manual("target_exists")`。
- 停用：还有启用的任岗 → `Wait`。
- 审核、修改、停用使用 `write.go`。

- [ ] **Step 1: 写测试**

```go
func TestPositionsFollowTheirDepartment(t *testing.T) // 部门还没有 → 等待；部门同步后成功，组织与部门相同
func TestSamePositionInTwoDepartments(t *testing.T)   // 两个金蝶岗位，北森 ID 不同
func TestPositionRename(t *testing.T)
func TestUnusedPositionIsLeftAlone(t *testing.T)      // 最后一个人离开 → 金蝶没有写入
func TestClosedPositionIsDisabled(t *testing.T)       // 没人使用且北森停用 → 禁用；还有启用的任岗 → 等待
func TestPositionInAClosedDepartment(t *testing.T)    // 部门停用且没人使用 → 岗位先禁用
func TestExistingPositionWithoutSourceID(t *testing.T)
func TestPositionUnknownToBeisen(t *testing.T)        // 转人工，不新建
func TestEmptyRosterCreatesNoTasks(t *testing.T)      // 北森返回 0 人 → 拉取失败，没有任务
func TestPositionTasksHoldNoNames(t *testing.T)       // 任务、日志、清单中没有员工姓名和工号
```

- [ ] **Step 2: 运行，确认失败**
- [ ] **Step 3: 实现，运行到通过** — Run: `go test -mod=mod -race ./service/integration/hr/`
- [ ] **Step 4: 提交** `[server/service/integration/hr/position.go]: Sync Beisen positions`

---

### Task 8: `hr-check`：对照岗位、写北森 ID

**Files:**
- Create: `server/cmd/hr-check/stamp.go`、`stamp_test.go`
- Modify: `main.go`、`compare.go`、`report.go` 和对应测试

**Interfaces:**
- `--compare` 多输出 `positions.csv`；`departments.csv`、`positions.csv`、`employees.csv` 末尾增加空的“确认”列。
- `--stamp <文件> --confirm-account <账套 ID>`，可加 `--kingdee`、`--kingdee-fields`。不连北森。
- `comparePositions(source []hr.Position, target, departments []hr.Item) []row`；`readReport(path string) (kind string, rows []stampRow, err error)`。

**规则**

- 岗位对照：北森 ID 相同 → 已对应。金蝶岗位所在部门的北森 ID 与来源部门相同，且名称相同、两边都唯一 → 建议对应。部门还没有北森 ID → 仅北森，备注 `部门还没有对应，请先写入部门的北森 ID 再对照`。
- 读文件：按表头判断是哪一种。UTF-8（有无 BOM）和 GB18030 都能读；还原 `excelCell` 的写法；忽略空行。只取“确认”为 `是` 的行，没有任何一行时报错。
- **写之前先检查整个文件，有一处不对就全部不写**：账套 ID 与连接一致；两边 ID 都有且不重复；金蝶内码只有一个（`7、8` 要求只留一个）；内码在金蝶存在，编码和名称与文件一致；没有别的北森 ID；北森 ID 没有被其他资料使用。错误按行号列出，不显示姓名。
- 写入：每条只 `Update` “北森 ID”一个字段；已经相同的跳过；不反审核。被拒绝的记下内码并继续；其他错误停止。重复运行是安全的。
- 屏幕只显示数量、内码和错误类别。

- [ ] **Step 1: 写测试**

```go
func TestStampWritesOnlyTheSourceField(t *testing.T) // NeedUpDateFields 只有 F_…；没有提交、审核、反审核
func TestStampTakesConfirmedRowsOnly(t *testing.T)
func TestStampChecksEverythingFirst(t *testing.T)    // 第 3 行内码不存在 → 一次写入都没有，提示第 3 行；上面每条检查各一例
func TestStampRefusesAnotherAccount(t *testing.T)    // 账套不一致 → 没有任何金蝶请求
func TestStampContinuesAfterARefusal(t *testing.T)   // 一条被拒绝 → 其余写入，返回失败，显示内码
func TestStampCanRunAgain(t *testing.T)              // 第二次没有写入
func TestReadReportSavedByExcel(t *testing.T)        // GB18030、无 BOM、="00123" 与 00123、末尾空行、CRLF → 结果相同
func TestReportRoundTrip(t *testing.T)               // writeReport 写出的每种内容都能原样读回
func TestComparePositions(t *testing.T)              // 上面每条规则各一例；同部门两个同名岗位 → 不建议
```

- [ ] **Step 2: 运行，确认失败**
- [ ] **Step 3: 实现，运行到通过；Windows 编译** — Run: `go test -mod=mod -race ./cmd/hr-check/`；`GOOS=windows GOARCH=amd64 go build -mod=mod -o /dev/null ./cmd/hr-check`
- [ ] **Step 4: 分两次提交**：`[server/cmd/hr-check/compare.go]: Compare positions`、`[server/cmd/hr-check/stamp.go]: Write confirmed Beisen IDs`

---

### Task 9: 文档、全量检查和审查

**Files:**
- Modify: `docs/integration-joint-test.md`、`docs/integration-connections.md`、`aiDoc/modules/beisen-hr-sync.md`、`aiDoc/modules/integration-hub.md`、`aiDoc/memory/business/2026-12-25-beisen-hr-sync.md`、`demand-index.md`

- [ ] **Step 1: 联调文档增加第 10 步**：填“北森 ID 字段”和组织映射 → 对照部门 → 确认并写入 → 再对照岗位 → 写入 → 没有“建议对应”和“冲突”后开启部门流程 → 部门全部成功后开启岗位流程。验收：新增、改名、换上级、停用各一例；让测试租户停用多于 5% 的部门，确认会等待；没有变化时，金蝶的上机操作日志里没有新的保存记录。
- [ ] **Step 2: 写明上线影响**：开启部门流程后，名称和上级以北森为准，金蝶里的手工修改会在北森下次变化时被覆盖。
- [ ] **Step 3: 全量检查**：`gofmt -l cmd model service`、`go vet`、`go test -mod=mod ./...`、前端四项、`git diff origin/dev...HEAD -- '*_test.go' | grep '^-.*require\.'` 只有 Global Constraints 列出的例外。
- [ ] **Step 4: 用故意改错的代码检查测试**：去掉批量保护、去掉按内码过滤、去掉“上级未完成就等待”、去掉“先检查整个文件”，每处至少让一个测试失败。
- [ ] **Step 5: 独立审查一次，修正后推送，开草稿 PR 到 `dev`。**

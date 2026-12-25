# 阶段 0C：“流程任务”接口与页面 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 运维人员在“系统集成 → 流程任务”页面能看到每张单据卡在哪一步，并重试、从头重做或忽略。

**Architecture:** 后端只加一层很薄的接口，直接调用 0B 的 `hub.Admin`、`hub.UpdateFlow`、`hub.RequestPoll`。权限和菜单登记在现有的 `IntegrationAPIs`、`IntegrationMenus`，升级时自动补齐。前端把判断规则放在可以单独测试的 `hubView.ts`，页面只负责显示。

**Tech Stack:** Go、Gin、GORM、testify；Vue 3、TypeScript、Element Plus、vitest

**Spec:** `docs/superpowers/specs/2026-12-25-integration-hub-phase0-design.md` 第 5、6 节

**前提：** 0B（PR 85）已合并到 `dev`。

## Global Constraints

- 接口前缀 `/integration/hub`，共 6 个：`GET /flowList`、`PUT /flow`、`POST /flow/run`、`GET /taskList`、`GET /task`、`POST /task/action`。
- 写操作用 `middleware.OperationRecord()` 记入操作日志；查询不记。
- 所有响应都不含来源数据。
- 频率只能是 5 / 10 / 30 / 60 / 1440 分钟；人工操作一次最多 100 个任务；忽略必须填原因。
- 页面看到的错误文字一律是中文。数据库报错只写服务日志，接口返回固定提示。
- 不新增表、不加依赖，不改 `kdlx_*` 和现有领星同步的行为；现有测试的断言不修改。
- `hub.Flows()` 仍为空，合并后不会访问外部系统。
- 不做：外部推送入口、外部通知、批量“从头重做”、修改来源数据。
- Go 命令在 `server/` 下运行并加 `-mod=mod`，运行后 `git checkout -- go.mod`。前端用 `pnpm install --frozen-lockfile` 安装依赖；用 npm 安装会让类型检查误报。
- 前端格式按 `web/.prettierrc`：2 空格、无分号、单引号、80 列。
- 仓库公开，测试和截图只用虚构数据。提交格式 `[File Name]: Info about commit.`，每个提交只含一件事。

## Review Focus

- 请求里漏了 `enabled` → 必须拒绝，不能当成“关闭流程”（Task 2）。
- 对已关闭的流程点“重试” → 任务会变成待处理但不会执行，页面要说明“开启流程后才会执行”（Task 4、6）。
- 批量操作中有的任务已被别人处理 → 说清楚哪几个业务键没有处理、为什么，不能只显示“成功”（Task 4、6）。
- 流程或步骤在新版本中已删除，但任务还在 → 列表和详情仍能打开，不报错、不空白（Task 4、5）。
- 正在勾选任务时，页面自动刷新 → 勾选不能丢（Task 6）。

## 对设计的补充

- `GET /flowList` 多返回 `intervals`（可选频率），和现有自动同步接口一致，前端不用再写一份；每个流程多返回 `steps`（步骤代码和名称），列表才能显示“保存任岗”，而不是代码。
- `GET /task` 多返回 `operators`（操作人 ID → 昵称）。日志里只有 ID，运维人员看不懂。

## 文件

| 文件 | 职责 |
|---|---|
| `server/service/integration/hub/admin.go`、`poll.go` | 补 `Intervals`、`Steps`、`Operators`；错误文字改为中文 |
| `server/model/integration/request/hub.go` | 接口参数 |
| `server/api/v1/integration/hub.go`、`server/router/integration/hub.go` | 接口和路由 |
| `server/service/integration/provision.go` | 接口、菜单、权限清单 |
| `web/src/types/integrationHub.ts`、`web/src/api/integrationHub.ts` | 类型和请求 |
| `web/src/view/integration/hub/hubView.ts` | 显示文字和判断规则，不依赖 Vue |
| `web/src/view/integration/hub/index.vue`、`FlowCards.vue`、`TaskDrawer.vue` | 列表与操作、流程卡片、任务详情 |
| `web/src/view/integration/connections/connectionForm.ts`、`ConnectionDialog.vue` | 增加“每日调用上限” |

---

### Task 1: 通用层补齐页面需要的数据

**Files:**
- Modify: `server/service/integration/hub/admin.go`、`poll.go`
- Test: `server/service/integration/hub/admin_test.go`、`poll_test.go`、`helpers_test.go`

**Interfaces:**
- Produces:
  - `Overview` 增加 `Intervals []int`，JSON 名 `intervals`，值为 `integrationModel.ScheduleIntervals`
  - `FlowView` 增加 `Steps []StepView`，JSON 名 `steps`，顺序和流程定义一致
  - `TaskDetail` 增加 `Operators map[uint]string`，JSON 名 `operators`，不为 nil
  - `ErrInvalidFlow`、`ErrInvalidAction` 的完整错误文字为中文，可以直接显示

- [ ] **Step 1: 写失败的测试**（`helpers_test.go` 的建表清单加上 `system.SysUser`）

```go
func TestOverviewListsIntervals(t *testing.T) {
	require.Equal(t, []int{5, 10, 30, 60, 1440}, newAdminFixture(t).overview().Intervals)
}

func TestOverviewNamesSteps(t *testing.T) {
	f := newAdminFixture(t)
	want := make([]StepView, 0, len(f.flow.Steps))
	for _, step := range f.flow.Steps {
		want = append(want, StepView{Name: step.Name, Title: step.Title})
	}
	require.Equal(t, want, f.overview().Flows[0].Steps)
}

// A person who has left is still named in old logs.
func TestTaskNamesOperators(t *testing.T) {
	f := newAdminFixture(t)
	user := system.SysUser{NickName: "测试员"}
	user.ID = 7
	require.NoError(t, f.db.Create(&user).Error)
	require.NoError(t, f.db.Delete(&user).Error)
	id := f.manual("E1")
	f.act(ActionRetry, "", id)
	detail, err := f.admin.Task(id)
	require.NoError(t, err)
	require.Equal(t, map[uint]string{7: "测试员"}, detail.Operators)
}
```

错误文字各加一例，用 `require.EqualError`：

| 情况 | 文字 |
|---|---|
| 流程 `x` 不存在 | `流程参数错误：流程“x”不存在` |
| 频率 7 分钟 | `流程参数错误：频率只能是 5、10、30、60、1440 分钟` |
| 对已关闭的流程 `f` 立即拉取 | `流程参数错误：流程“f”已关闭，请先开启` |
| 对不拉取的流程 `g` 立即拉取 | `流程参数错误：流程“g”不需要拉取` |
| 未知操作 | `操作参数错误：不支持的操作` |
| 0 个或 101 个任务 | `操作参数错误：一次只能处理 1 到 100 个任务` |
| 忽略时没有原因 | `操作参数错误：请填写忽略原因` |

- [ ] **Step 2: 确认失败**

Run: `cd server && go test -mod=mod ./service/integration/hub/ -run 'Overview|Task|Act|Flow|Poll'`
Expected: 编译失败，提示 `Intervals`、`Steps`、`Operators` 未定义

- [ ] **Step 3: 实现** `Task` 收集日志中不为 0 的 `OperatorID`，有才查 `sys_users`，并用 `Unscoped()`，这样已删除的用户也有名字。

- [ ] **Step 4: 确认通过**：同 Step 2 的命令，去掉 `-run`。Expected: `ok`，原有断言没有修改

- [ ] **Step 5: 提交** `[server/service/integration/hub/admin.go]: Add intervals, step titles and operator names`、`[server/service/integration/hub/poll.go]: Explain rejected requests in Chinese`

---

### Task 2: 六个接口

**Files:**
- Create: `server/model/integration/request/hub.go`、`server/api/v1/integration/hub.go`、`server/api/v1/integration/export_test.go`、`server/api/v1/integration/hub_test.go`、`server/router/integration/hub.go`
- Modify: `server/api/v1/integration/enter.go`、`server/router/integration/enter.go`、`server/initialize/router_biz.go`

**Interfaces:**
- Consumes: `hub.NewAdmin(db, flows)` 的 `Overview(now)`、`ListTasks(TaskFilter)`、`Task(id)`、`Act(Action, now)`；`hub.UpdateFlow(db, flows, FlowSettings, now)`；`hub.RequestPoll(db, flows, name, now)`
- Produces:
  - `HubApi`、`HubRouter.InitHubRouter(*gin.RouterGroup)`，分别嵌入现有的 `ApiGroup`、`RouterGroup`
  - 包内变量 `hubFlows = hub.Flows`；`export_test.go` 提供 `SetHubFlows(flows []hub.Flow) (restore func())`，因为接口测试在包外
  - 请求参数：

```go
type HubFlowReq struct {
	Flow            string `json:"flow" binding:"required"`
	Enabled         *bool  `json:"enabled" binding:"required"`
	IntervalMinutes int    `json:"intervalMinutes"`
}

type HubRunReq struct {
	Flow string `json:"flow" binding:"required"`
}

type HubTaskListReq struct {
	Flow      string `form:"flow"`
	Status    string `form:"status"`
	BizKey    string `form:"bizKey"`
	ErrorCode string `form:"errorCode"`
	commonReq.PageInfo
}

type HubActionReq struct {
	Action string `json:"action"`
	IDs    []uint `json:"ids"`
	Reason string `json:"reason"`
}
```

  - 响应的 `data`：`flowList` → `hub.Overview`；`flow` → `HubFlow`；`flow/run` → 无；`taskList` → 现有分页格式；`task` → `hub.TaskDetail`；`task/action` → `hub.ActionResult`

- [ ] **Step 1: 写失败的测试**。`hubRouter(t)` 沿用 `scheduleRouter` 的写法：内存 SQLite、操作人 42；流程用两个假流程，`f` 会拉取，`g` 不会。

| 测试 | 断言 |
|---|---|
| `TestHubFlowList` | `code` 为 0，2 个流程，`intervals` 有 5 项，没有默认金蝶连接时 `usage` 为 `null` |
| `TestHubFlowListWithoutFlows` | 流程清单为空时 `flows` 是 `[]`，不是 `null` |
| `TestHubUpdateFlow` | 开启 `f`、30 分钟 → 库中 `updated_by` 为 42 |
| `TestHubUpdateFlowNeedsEnabled` | 先开启 `f`，再发不含 `enabled` 的请求 → `code` 7，提示 `流程参数格式错误`，库中仍为开启 |
| `TestHubRunFlow` | 流程关闭 → `code` 7，提示含 `已关闭，请先开启`；开启后 → `code` 0 |
| `TestHubTaskList` | 各筛选条件生效；`page=2&pageSize=1` 时 `total` 不变，返回第 2 条 |
| `TestHubTask` | 返回步骤、日志、单据、操作人；ID 为 0、不存在 → `任务不存在`；ID 不是数字 → `任务ID格式错误` |
| `TestHubTaskAction` | 1 个待人工 + 1 个已成功 → `done` 1、`skipped` 1，日志的操作人为 42；忽略时没有原因 → `code` 7 |
| `TestHubNeverReturnsSourceData` | 任务的来源数据含 `secret-marker`，6 个接口的响应和操作日志都不含它，也不含 `payload` |
| `TestHubWritesAreRecorded` | 3 个写接口各产生 1 条操作日志，查询不产生 |
| `TestHubHidesDatabaseErrors` | 删掉 `hub_tasks` 表后查询 → 提示 `获取失败`，不含 `no such table` |

- [ ] **Step 2: 确认失败**

Run: `cd server && go test -mod=mod ./api/v1/integration/ -run Hub`
Expected: 编译失败，提示 `SetHubFlows` 等未定义

- [ ] **Step 3: 实现** 错误处理三个分支，照 `UpdateSchedule`：`ErrInvalidFlow` / `ErrInvalidAction` 返回错误原文；`gorm.ErrRecordNotFound` 返回 `任务不存在`；其他写日志，返回 `获取失败` 或 `保存失败`。数据库未初始化时返回 `数据库未初始化`。每个接口写 Swagger 注释。

- [ ] **Step 4: 确认通过**

Run: `go test -mod=mod ./api/v1/integration/ ./router/... ./initialize/`
Expected: 全部 `ok`

- [ ] **Step 5: 提交** `[server/api/v1/integration/hub.go]: Add integration hub endpoints`

---

### Task 3: 权限、菜单、Swagger

**Files:**
- Modify: `server/service/integration/provision.go`、`server/docs/docs.go`、`swagger.json`、`swagger.yaml`
- Test: `server/service/integration/provision_routes_test.go`、`provision_test.go`

**Interfaces:**
- Consumes: Task 2 的 `HubRouter`
- Produces: 菜单 `integrationHub`，路径 `hub`，组件 `view/integration/hub/index.vue`，标题“流程任务”，图标 `tickets`，排序 4

- [ ] **Step 1: 写失败的测试**
  - `TestIntegrationAPIsMatchRegisteredRoutes`：同时注册 `HubRouter`，断言不变。
  - `TestUpgradeAddsHubAccess`：先登记好不含 `/integration/hub` 的旧清单，再执行 `Apply` → 新增 6 个接口、6 条权限和“流程任务”菜单，菜单的上级是“系统集成”，其他角色的权限不变。

- [ ] **Step 2: 确认失败**

Run: `cd server && go test -mod=mod ./service/integration/ -run 'IntegrationAPIs|Upgrade|Provisioner'`
Expected: 两个测试都 FAIL，缺少 6 个接口

- [ ] **Step 3: 实现**，接口说明依次为：`获取集成流程列表`、`修改集成流程开关和频率`、`立即拉取集成流程`、`获取流程任务列表`、`获取流程任务详情`、`重试或忽略流程任务`

- [ ] **Step 4: 确认通过**：同 Step 2 的命令，再加 `./initialize/`。Expected: `ok`

- [ ] **Step 5: 重新生成 Swagger**

Run: `go run -mod=mod github.com/swaggo/swag/cmd/swag@v1.16.4 init && git checkout -- go.mod && git diff --stat -- docs && git diff -- docs/swagger.json | grep '^-[^-]'`
Expected: 只有 3 个文件变化，且几乎只有新增。写计划时已验证，用这个版本在当前代码上重新生成，内容没有变化

- [ ] **Step 6: 提交**，分两个：`[server/service/integration/provision.go]: Provision the hub menu and access`、`[server/docs]: Regenerate swagger for hub endpoints`

---

### Task 4: 前端类型、请求和判断规则

**Files:**
- Create: `web/src/types/integrationHub.ts`、`web/src/api/integrationHub.ts`、`web/src/view/integration/hub/hubView.ts`、`hubView.test.ts`

**Interfaces:**
- Consumes: Task 1、2 的 JSON。注意通用层的时间字段是 `createdAt`、`updatedAt`，主键是 `ID`，和领星记录的 `CreatedAt` 不同。
- Produces:
  - 类型 `HubOverview`、`HubFlow`、`HubTask`、`HubTaskDetail`、`HubTaskLog`、`HubDocLink`、`HubActionResult`、`HubTaskParams`、`HubAction = 'retry' | 'restart' | 'ignore'`
  - 请求 `getHubFlows()`、`updateHubFlow(data)`、`runHubFlow(flow)`、`getHubTasks(params)`、`getHubTask(id)`、`actOnHubTasks(data)`
  - 规则：

```ts
export const hubStatusTag: (code: string) => StatusTag
export const hubStatusOptions: { value: string; label: string }[]
export const hubResultLabel: (code: string) => string
export const hubErrorLabel: (code: string) => string
export const operatorName: (detail: HubTaskDetail, id: number) => string
export const stepStates: (
  detail: HubTaskDetail
) => { title: string; status: 'success' | 'process' | 'error' | 'wait' }[]
export const stepTitle: (flows: HubFlow[], task: HubTask) => string
export const retryNote: (tasks: HubTask[], flows: HubFlow[]) => string
export const skippedLines: (
  result: HubActionResult,
  tasks: HubTask[]
) => string[]
export const usageText: (usage: HubOverview['usage']) => string
```

- [ ] **Step 1: 写失败的测试**

| 规则 | 断言 |
|---|---|
| 状态 | 待处理、执行中、待重试、待人工、成功、已忽略；待人工为 `danger`，待重试为 `warning`；未知值原样显示 |
| 日志结果 | 成功、将重试、转人工、连接暂停、已中断、来源有变化、人工操作 |
| 错误码 | `transient` 暂时失败、`unknown` 结果不明、`rejected` 对方拒绝、`connection` 连接问题、`internal_error` 内部错误、`mapping_missing` 缺少映射、`payload_invalid` 来源数据无效；`rejected:11` → `对方拒绝（11）`；未知值原样显示；空值为空 |
| `operatorName` | 有昵称时用昵称；没有时 `用户 #7`；ID 为 0 时为空 |
| `stepStates`，三个步骤，当前是第 2 步 | 待人工、已忽略 → `success, error, wait`；待处理、执行中、待重试 → `success, process, wait`；成功 → 全部 `success`；当前步骤不在清单中 → 全部 `wait`；清单为空 → `[]` |
| `stepTitle` | 返回步骤名称；流程或步骤已删除时返回步骤代码 |
| `retryNote` | 涉及的流程有关闭的 → `流程“甲”已关闭，开启后才会执行`，多个流程合并为一句；都开启 → 空 |
| `skippedLines` | `E1：任务不是待人工状态`；任务不在当前页 → `任务 #9：任务不存在` |
| `usageText` | `{calls: 12480, limit: 100000}` → `今日金蝶调用 12,480 / 100,000`；`null` → 空 |

- [ ] **Step 2: 确认失败**

Run: `cd web && pnpm run test:unit src/view/integration/hub`
Expected: FAIL，找不到 `./hubView`

- [ ] **Step 3: 实现** 状态标签复用 `../labels` 的 `StatusTag`；请求写法照 `web/src/api/integration.ts`。

- [ ] **Step 4: 确认通过**

Run: `pnpm run test:unit src/view/integration && pnpm run typecheck`
Expected: 全部通过

- [ ] **Step 5: 提交** `[web/src/view/integration/hub/hubView.ts]: Add hub API client and display rules`

---

### Task 5: 流程卡片和任务详情

**Files:**
- Create: `web/src/view/integration/hub/FlowCards.vue`、`TaskDrawer.vue`
- Modify: `web/src/view/integration/integration.scss`（只在现有样式不够时补充）

**Interfaces:**
- Consumes: Task 4 的全部导出；`../sync/autoSync` 的 `startAutoRefresh`
- Produces:
  - `FlowCards`：对外提供 `load(): Promise<boolean>`；事件 `loaded: [overview: HubOverview]`、`filter: [flow: string, status: string]`
  - `TaskDrawer`：`v-model` 控制开关，参数 `taskId?: number`、`busy: boolean`；事件 `action: [name: HubAction, task: HubTask]`；对外提供 `load()`

- [ ] **Step 1: 实现 `FlowCards.vue`**
  - 每个流程一张卡片：名称、开关、频率、上次拉取时间和结果、待处理 / 待重试 / 待人工数量、提醒、“立即拉取”按钮。不拉取的流程不显示频率、上次拉取和按钮；流程关闭时按钮不可用。
  - 开启前先确认：`开启后系统会自动处理任务，可能在金蝶新增或修改单据。请确认已完成联调和映射配置。` 关闭不用确认。开关只有在保存成功后才变化，写法照 `AutoSyncPanel.vue`。
  - 点数量，发出 `filter` 事件。
  - 右上角显示 `usageText`，`usage.warning` 时用警告色。
  - 流程清单为空时显示 `还没有可用的流程`。
  - 首次加载成功后每 60 秒刷新一次；加载失败时停止刷新，并显示可以点击重试的提示。

- [ ] **Step 2: 实现 `TaskDrawer.vue`**
  - 用 `el-steps` 显示 `stepStates`；步骤清单为空时显示 `流程已不存在，停在步骤：<步骤名>`。
  - 显示业务键、状态、已失败次数、下次执行时间、错误类型和说明、对应单据、最近 100 条日志（时间、步骤、结果、说明、耗时、操作人）。
  - 只有待人工时显示三个按钮：`重试`（从当前步骤继续）、`从头重做`、`忽略`。
  - 连续打开两个任务时，只采用最后一次请求的结果。

- [ ] **Step 3: 检查**

Run: `pnpm run typecheck && pnpm run lint`
Expected: 类型检查通过；lint 0 个错误，警告不多于现有的 17 个

- [ ] **Step 4: 提交** `[web/src/view/integration/hub/FlowCards.vue]: Show flows and task details`

---

### Task 6: 任务列表页面

**Files:**
- Create: `web/src/view/integration/hub/index.vue`

**Interfaces:**
- Consumes: `FlowCards`、`TaskDrawer`、`usePagedList<HubTask, HubTaskParams>`、`hubView.ts`
- Produces: 组件名 `IntegrationHub`

- [ ] **Step 1: 实现**
  - 顶部标题“流程任务”和一句说明，下面依次是 `FlowCards`、筛选、列表。流程清单为空时列表仍显示，因为已删除流程的任务需要在这里忽略。
  - 筛选：流程、状态（默认“待人工”）、业务键（占位文字 `输入开头几位`）、错误码。
  - 列：勾选、业务键、流程、当前步骤、状态、错误、更新时间、详情。只有待人工的行可以勾选。当前步骤用 `stepTitle` 显示。
  - 自动刷新只刷新流程卡片，不刷新列表，所以勾选不会丢。
  - 批量按钮：`重试`、`忽略`，未勾选时不可用。忽略用 `ElMessageBox.prompt`，原因必填、最多 200 字。`从头重做` 要先确认：`会从第一步重新执行。已经新增的单据不会重复新增，但可能再次修改。`
  - 操作完成后：全部成功 → `已处理 N 个任务`，重试再加 `，约 1 分钟内执行`；`retryNote` 不为空时改为显示它；有未处理的 → 弹窗列出 `skippedLines`。然后刷新卡片、列表和打开着的详情。
  - 请求进行中，所有操作按钮不可用，防止重复提交。

- [ ] **Step 2: 检查**

Run: `pnpm run typecheck & pnpm run lint & pnpm run test:unit & wait; pnpm run build`
Expected: 全部通过

- [ ] **Step 3: 在浏览器中核对**。在暂存目录写一个临时的 Playwright 脚本，不提交；用拦截请求的方式返回虚构数据，写法参考 `web/tests/blog-browser.cjs`。逐项核对并截图：
  1. 两个流程，其中一个有提醒；调用量超过 70%。
  2. 勾选 2 个任务后等卡片刷新一次，勾选还在。
  3. 批量重试，返回 1 个成功、1 个未处理，弹窗写明业务键和原因。
  4. 忽略时不填原因，不能提交。
  5. 详情显示失败的步骤；已删除的流程也能打开详情。
  6. 流程清单为空；流程列表加载失败。
  7. 宽度 1440 和 768 时没有遮挡和横向溢出。

Expected: 7 项都符合，浏览器控制台没有报错

- [ ] **Step 4: 提交** `[web/src/view/integration/hub/index.vue]: Add the flow task page`

---

### Task 7: 连接配置增加“每日调用上限”

现在在页面保存金蝶连接，会清掉手工填写的 `dailyCallLimit`。

**Files:**
- Modify: `web/src/view/integration/connections/connectionForm.ts`、`ConnectionDialog.vue`
- Test: `web/src/view/integration/connections/connectionForm.test.ts`

**Interfaces:**
- Produces: `ConnectionForm.dailyCallLimit?: number`

- [ ] **Step 1: 写失败的测试**
  - 打开 `extraConfigJson` 为 `{"authMode":"app","dailyCallLimit":500}` 的连接，不改动直接保存 → `extraConfigJson` 里仍有 `"dailyCallLimit":500`。
  - 留空 → 不写入这个字段。
  - 0、-1、1.5 → `每日调用上限须为大于 0 的整数`。
  - 领星连接的内容里没有这个字段。

- [ ] **Step 2: 确认失败**

Run: `cd web && pnpm run test:unit src/view/integration/connections`
Expected: 第 1、3 例 FAIL

- [ ] **Step 3: 实现** 放在金蝶的“基础资料”之后，新分组“接口调用”，占位文字 `默认 100000`，说明 `达到 70% 时在“流程任务”页面提醒，不会停止调用。`

- [ ] **Step 4: 确认通过**：同 Step 2 的命令。Expected: 全部通过

- [ ] **Step 5: 提交** `[web/src/view/integration/connections/connectionForm.ts]: Keep the daily call limit`

---

### Task 8: 文档和收尾检查

**Files:**
- Create: `aiDoc/frontend-backend/integration-hub-contract.md`
- Modify: `aiDoc/modules/integration-hub.md`、`docs/integration-connections.md`、`aiDoc/memory/business/2026-12-25-integration-hub-phase0.md`、`demand-index.md`

- [ ] **Step 1: 写文档**
  - 接口约定：6 个接口的参数、响应、错误提示。
  - `integration-hub.md`：页面怎么用；重试和从头重做的区别；流程关闭时重试不会执行。
  - `integration-connections.md`：去掉“页面会清掉 `dailyCallLimit`”的说明；写明升级后只有超级管理员自动获得菜单，其他角色要在“角色管理”中授权。
  - 需求记录：0C 已实现，流程清单仍为空。

- [ ] **Step 2: 全量检查**（两组互不依赖，可同时运行）

Run: `cd server && gofmt -l api model router service initialize; go vet -mod=mod ./api/... ./router/... ./service/integration/... ./initialize/...; go test -mod=mod ./...; git checkout -- go.mod`
Expected: `gofmt` 不列出本次改动的文件；测试只有 `utils/ast` 失败（登记在 `deploy/ci/test-exclusions.txt` 的旧问题）

Run: `cd web && pnpm run lint && pnpm run typecheck && pnpm run test:unit && pnpm run build`
Expected: 全部通过；`git status` 中没有 `dist`、`node_modules` 或锁文件

- [ ] **Step 3: 核对 MySQL**：能启动临时的 MySQL 8 时，设置 `HUB_TEST_MYSQL_DSN` 再跑一遍 `hub` 包的测试。启动不了就在 PR 中写明没有验证。

- [ ] **Step 4: 核对范围**

Run: `git diff origin/dev...HEAD -- '*_test.go' '*.test.ts' | grep -E '^-.*(require\.|expect\()'`
Expected: 没有输出

- [ ] **Step 5: 提交文档并开草稿 PR**，附 Task 6 的截图（虚构数据），写明：流程清单为空，页面目前显示“还没有可用的流程”；其他角色需要手工授权；没有连过真实金蝶账套。

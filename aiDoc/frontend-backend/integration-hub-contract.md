# 流程任务接口约定

前缀 `/integration/hub`，供“系统集成 → 流程任务”页面使用。后端在 `server/api/v1/integration/hub.go`，前端类型在 `web/src/types/integrationHub.ts`。

响应沿用 `{ code, data, msg }`，`code` 为 0 表示成功。前端请求层会自动弹出非零的 `msg`，页面不要重复提示。

所有响应都不含来源数据。行数据用 `ID`、`createdAt`、`updatedAt`，和旧的集成接口（`CreatedAt`）不同。

## 接口

| 接口 | 参数 | `data` |
|---|---|---|
| `GET /flowList` | 无 | `{ flows, intervals, usage }` |
| `PUT /flow` | `{ flow, enabled, intervalMinutes, wasEnabled }` | 保存后的流程行 |
| `POST /flow/run` | `{ flow }` | 无；1 分钟内开始拉取，不等结果 |
| `POST /flow/approve` | `{ flow, count }` | 无；1 分钟内重新拉取并处理 |
| `GET /taskList` | `page, pageSize, flow, status, bizKey, errorCode` | `{ list, total, page, pageSize }`，最近更新的在前 |
| `GET /task` | `id` | `{ task, steps, logs, links, operators }` |
| `POST /task/action` | `{ action, ids, reason }` | `{ done, skipped: [{ id, reason }] }` |

四个写接口记入操作日志，查询不记。

## 说明

- **`flows[]`**：流程行加 `title`、`polls`（`false` 表示由来源推送）、`steps`（步骤代码和名称）、`counts`（各状态的任务数，没有任务的状态为 0）、`alerts`。
- **`flows[].pendingRemovals`**：等待确认的停用和缺失数量，0 表示没有。大于 0 时，最近一次拉取的数据都没有处理。
- **`flows[].pendingItems`**：其中的前 20 个 `{ bizKey, state }`，`state` 为 `inactive`（来源已停用）或 `missing`（来源查不到）；没有时为空数组。
- **`count`**：必须等于当前的 `pendingRemovals`，否则拒绝，防止确认了没有看到的数量。
- **`intervals`**：可选频率 `[5, 10, 30, 60, 1440]`，单位分钟。
- **`usage`**：今天（北京时间）默认金蝶连接的调用次数 `{ calls, limit, warning }`；没有默认连接时为 `null`。
- **`enabled`、`wasEnabled` 必填**：漏传会报错，不会当成关闭流程。`wasEnabled` 是页面上显示的开关状态，和当前不一致时拒绝修改，防止在旧页面上改频率时把别人刚关掉的流程重新打开。由来源推送的流程不检查频率。
- **`bizKey` 按开头匹配**，其他筛选条件完全匹配。状态见 `aiDoc/modules/integration-hub.md`。
- **`steps`**：流程已删除时为空数组，任务仍可查看和忽略。
- **`operators`**：操作人 ID → 昵称，包括已删除的用户。
- **`action`**：`retry` 从当前步骤继续，`restart` 从第一步重来，`ignore` 放弃并必须填 `reason`。一次 1 到 100 个任务，只处理待人工的任务；`ignore` 也接受正在等待前置数据的任务（`retrying` 且 `waitingSince` 不为空）。
- **有任务没处理时 `code` 仍为 0**，必须检查 `skipped`，不能只显示成功。

## 错误提示

| 情况 | `msg` |
|---|---|
| 请求格式不对 | `流程参数格式错误`、`查询参数格式错误`、`任务ID格式错误`、`操作参数格式错误` |
| 流程请求被拒绝 | `流程参数错误：` 加原因，如频率不对、流程不存在、流程已关闭、开关刚被别人修改、待确认数量已变化 |
| 人工操作被拒绝 | `操作参数错误：` 加原因，如数量超限、没有填写忽略原因 |
| 任务不存在 | `任务不存在` |
| 数据库出错 | `获取失败` 或 `保存失败`，原文只写服务日志 |

`skipped[].reason`：`任务不存在`、`任务不是待人工状态`、`流程已不存在，只能忽略`、`保存失败，请稍后重试`。

## 群提醒

前缀 `/integration/alert`，后端在 `server/api/v1/integration/alert.go`，前端类型在 `web/src/types/integrationAlert.ts`。

| 接口 | 参数 | `data` |
|---|---|---|
| `GET /setting` | 无 | `{ enabled, hasWebhook, hasSecret, pageUrl, lastSentAt, lastError, lastErrorAt }` |
| `PUT /setting` | `{ enabled, webhook, secret, pageUrl }` | 保存后的设置，格式同上 |
| `POST /test` | 同 `PUT /setting` | 无；只发测试消息，不保存 |

- **不返回机器人地址和密钥**，只返回有没有填写。两个写接口的操作日志不含请求正文。
- **`webhook` 为空**：保留原来的地址，`secret` 为空时也保留原来的密钥。
- **`webhook` 不为空**：密钥一起更换，`secret` 为空表示新机器人没有签名校验。
- `enabled` 必填。没有地址时不能开启。
- 被拒绝时 `msg` 为 `群提醒设置错误：` 或 `发送失败：` 加原因。

## 每日对账

前缀 `/integration/reconcile`，后端在 `server/api/v1/integration/reconcile.go`，前端类型在 `web/src/types/integrationReconcile.ts`。

| 接口 | 参数 | `data` |
|---|---|---|
| `GET /overview` | 无 | `{ enabled, runAt, nextRunAt, lastRunAt, running, checks }` |
| `PUT /setting` | `{ enabled, runAt }`，`runAt` 如 `06:30`，北京时间 | 无 |
| `POST /run` | 无 | 无；1 分钟内开始，完成前 `running` 为 `true` |
| `GET /itemList` | `check`、`status`（`open`、`ignored`）、`kind`、`bizKey`（开头几位）、`page`、`pageSize` | 分页的差异 |
| `POST /item/action` | `{ action, ids, reason }`，`action` 为 `ignore` 或 `restore`，每次 1 到 100 条 | 处理的数量 |

- `checks[].active` 为 `false`：对应的流程或自动同步没有开启，不对账。
- `checks[].status`：空（还没有对账）、`success`、`failed`（原因在 `message`，差异是上次完成时的）、`skipped`。
- 被拒绝时 `msg` 为 `对账参数错误：` 加原因。

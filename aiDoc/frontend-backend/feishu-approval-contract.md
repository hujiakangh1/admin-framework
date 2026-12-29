# 飞书审批表单接口约定

前缀 `/integration/approval`，供“系统集成 → 审批表单”页面使用。后端在 `server/api/v1/integration/approval.go`，前端类型在 `web/src/types/integrationApproval.ts`。

响应沿用 `{ code, data, msg }`，`code` 为 0 表示成功。前端请求层会自动弹出非零的 `msg`，页面不要重复提示。

## 接口

| 接口 | 参数 | `data` |
|---|---|---|
| `GET /formList` | 无 | `{ list, documents, widgetTypes }` |
| `POST /form` | `{ ID?, purpose, approvalCode, name, config }` | 保存后的表单 |
| `POST /form/enabled` | `{ id, enabled, startAt? }` | 修改后的表单 |
| `GET /definition` | `approvalCode` | `{ name, active, fields }` |
| `GET /recent` | `approvalCode` | `[{ instanceCode, serialNumber, endedAt }]` |
| `POST /trial` | `{ approvalCode, instanceCode, config }` | `{ serialNumber, lines, problems }` |

`definition`、`recent`、`trial` 会访问飞书，`trial` 还会查询金蝶，都用启用的默认连接。所有接口都不写入飞书和金蝶；启用表单后，由流程任务生成金蝶单据。

只有 `POST /form` 和 `POST /form/enabled` 记入操作日志。**`trial` 返回表单内容，不保存，也不能加操作日志**；它是单独的接口权限。

## 说明

- **表单的 `enabled`、`startAt`**：`startAt` 为 `null` 表示从来没有启用过。只能用 `POST /form/enabled` 修改，`POST /form` 会忽略它们。
- **`POST /form/enabled`**：启用时 `startAt` 不传就沿用原来的，从来没有启用过时用现在；停用时忽略 `startAt`。必填字段没有配置完时拒绝启用。启用中的表单可以再次启用，用来改起始时间。
- **`documents[]`**：每种用途的预设 `{ purpose, title, form, entryKey, fields }`。`purpose` 为 `expense`、`payment` 或 `contract`。
- **`widgetTypes`**：字段类型 → 能用的飞书栏位类型。前端用它筛选下拉框。每种字段类型能选的来源不下发，前端 `approvalForm.ts` 的 `sources` 要和后端 `kindRules` 一致。
- **`config`**：`{ entryKey, detailWidget, totalWidget, detailAmount, widgetNames, fields }`。`detailWidget` 为空表示没有明细表，用主表生成一行。`totalWidget` 和 `detailAmount` 都有值才核对合计。明细里有 `kind` 为 `price` 的字段时，`detailWidget` 和 `totalWidget` 必填，按“数量 × 含税单价”核对。
- **`config.fields[]`**：`{ key, title, kind, entry, required, source, value }`。`source` 为空表示不填；`value` 是飞书栏位 ID 或固定值。
- **`config.widgetNames`**：保存时所用栏位的名称，没有读取表单时用来显示。
- **`POST /form` 有 `ID` 时整体替换**，页面在编辑时不让改用途。启用过的表单不能改用途和审批定义代码。必填字段没有配置也能保存，启用中的表单除外；标识、来源、取值不合规则，或审批定义代码已配置过时拒绝。
- **`definition.fields[]`**：`{ id, name, type, required, children? }`，明细表的列在 `children` 中。
- **`recent`**：最近 90 天内发起并已通过的审批，按通过时间从新到旧，最多 10 张。`endedAt` 可能为 `null`。
- **`trial` 用提交的 `config` 和 `approvalCode`**，不用先保存，所以能试算飞书应用读得到的任何一张审批，不限于已保存的表单。`lines[].row` 为 0 表示表头，明细从 1 开始；`lines[].from` 是基础资料在飞书的名称。
- **`trial` 有问题时 `code` 仍为 0**，必须检查 `problems`。问题代码见 `aiDoc/modules/feishu-approval.md`。

## 错误提示

| 情况 | `msg` |
|---|---|
| 请求格式不对 | `参数格式错误` |
| 配置不合规则 | `审批表单不正确：` 加原因 |
| 表单不存在 | `审批表单不存在` |
| 没有默认连接，或连接不能用 | `飞书连接不可用，请检查“连接配置”：`、`金蝶连接不可用，请检查“连接配置”：` 加原因 |
| 飞书、金蝶返回错误 | `读取飞书失败：`、`查询金蝶失败：` 加原因 |
| 审批不能试算 | `请选择一张审批`、`这张审批不属于所选表单`、`只能用已通过的审批试算`、`这张审批是撤销申请，或修改了另一张审批，不会自动生成单据，请换一张` |
| 数据库出错 | `获取失败`、`保存失败` 或 `试算失败`，原文只写服务日志 |

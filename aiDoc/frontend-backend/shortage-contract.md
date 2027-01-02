# 缺料分析接口约定

前缀 `/shortage`，供“生产计划 → 缺料分析”页面和 MCP 使用。后端在 `server/api/v1/shortage/api.go`，前端类型在 `web/src/types/shortage.ts`。

响应沿用 `{ code, data, msg }`，`code` 为 0 表示成功；提问接口例外，见下文。全部接口只读取数据，不修改金蝶。

| 接口 | 参数 | `data` |
|---|---|---|
| `GET /list` | `days` 或 `from, to`；`order, material, reason, page, pageSize` | 汇总、`byOrder`、`byReason`、`lines`、`note`、数据来源和 `model` |
| `GET /detail` | `order, list, line` | 一条缺料，含 `allocations` |
| `GET /supply` | `material` | 库存、采购、计划订单和各订单的需求 |
| `GET /changes` | `number, product, material` 至少一个 | `{ changes, truncated, note }` |
| `GET /material` | `material` | 提前期、到货记录和结论 |
| `GET /asks` | `conversation, page, pageSize` | `{ list, total }`，只有自己的，最新的在前 |
| `POST /refresh` | 无 | 重新读取数据；失败时保留原来的数据 |
| `POST /ask` | `{ question, conversation }` | 事件流 |

## 说明

- **`days`**：从基准日起算，含当天，并包括已逾期的需求；不能和 `from`、`to` 一起用。
- **`material`**：编码或名称，物料和产品都可以。
- **`reason`**：只影响 `lines` 和 `total`，不影响 `summary`、`overdue`、`byOrder`、`byReason`。
- **`note`**：没有结果时说明原因，例如订单不存在、已结案、不缺料。
- **`lines[].reasons`**：第一个是主要原因。原因编码：`engineering_change`、`stock_unavailable`、`purchase_late`、`not_purchased`、`stock_taken`、`lead_time`、`unknown`。
- **`lines[].allocations`**：清单里不返回，要用 `/detail` 取。
- **`evidence[].number`**：可能没有。这时显示 `warehouse`、`lot` 和“无单据号”。
- **`model`**：`available` 为 `false` 时，`problem` 说明原因；仍可提问。

## 提问的事件流

- `event: call`：每次工具调用一个，包括工具、参数、条数、单据号和错误。
- `event: answer`：最后一个，包括 `status`、`text`、`note`、`calls`、`lines`、`conversation`。
- `event: error`：`{ message }`，开始后出错时才有。
- 以 `:` 开头的行是保持连接用的，忽略即可。
- 开始前出错时返回普通 JSON，所以要先看 `Content-Type`。

`status`：`answered` 是大模型的回答，已核对；`fallback` 是系统生成的回答，原因在 `note`；`canceled` 是用户中途离开。

限制：问题最多 500 字；每人同时只能问一个问题；每次提问最多调用 8 次工具、最长 120 秒。

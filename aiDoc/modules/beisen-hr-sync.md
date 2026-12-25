# 北森组织和人员同步

设计：`docs/superpowers/specs/2026-12-25-beisen-hr-sync-design.md`。目前只完成 1A：北森连接器、连接配置和只读对照工具。**还没有任何同步流程**，保存北森连接不会触发数据交换。

## 连接器

`server/service/integration/connectors/beisen/`，只调用查询接口。用 `integration.NewBeisenClient(db, configID)` 创建，0 表示启用的默认连接。

| 方法 | 返回 |
|---|---|
| `TestConnection` | 取令牌并读取根组织 |
| `Organizations(day)` | 根组织及全部下级，含停用和虚拟组织 |
| `Employees(day, latest)` | 当天在职的人，每人一条主职。`latest=false` 取当天生效的任职，`true` 取最新任职（可能未来才生效） |
| `AllEmployees(day)` | 同上，但不限雇佣类型，只给 `--probe` 找出连接配置漏掉的类型 |
| `Employments(userIDs, latestOnly)` | 按 UserID 查任职，离职的人也能查到；查不到的人不在结果里 |
| `Positions(oids)` | 按 ID 查职位 |

规则：

- **每个请求都指定 `columns`，数据结构也只定义需要的字段。** 北森默认返回证件号、住址等，新增字段前先看设计 3.2。
- **`Employees` 和 `Organizations` 要么返回全部，要么报错**：行数与 `total` 不符、有人重复、中途出现空页、根组织缺失、一个人都没有，都算失败。调用方不能把错误当成“没有数据”。
- 令牌只在内存里，到期前 5 分钟更新；收到 401 时更新一次并重发当前请求。
- 同一客户端一次只发一个请求。滚动查询两页之间不能超过 10 秒，所以不要共用一个客户端做别的事。
- 错误带类别（`transport.ClassOf`）：连接问题、暂时性、对方拒绝。

令牌接口的参数来自第三方文章，还没有在真实环境验证。

## 对照工具 `hr-check`

`server/cmd/hr-check/`，不写北森和金蝶，不在发布包里。操作步骤见 `docs/integration-joint-test.md` 第 9 步。

- `--probe`：核对北森接口的真实行为，只显示数量和代码。
- `--compare <目录>`：对照部门和员工，输出 CSV。规则在 `compare.go` 的 `match`，不访问网络。
- 金蝶同一个部门在每个组织各有一条，不同部门也可能在不同组织用同一编码。编码、名称、上级和北森 ID 都相同才合并成一行，其余各占一行，不会从结果里消失。
- **1B 读取 CSV 前要还原单元格**：`report.go` 的 `excelCell` 会把数字、日期和公式样式的内容写成 `="…"`，超过 255 字的前面加 `'`。
- 金蝶的表单和字段标识在 `kingdee-fields.json`，来自公开资料，未在 9.1 核对；可用 `--kingdee-fields` 替换，不必重新编译。

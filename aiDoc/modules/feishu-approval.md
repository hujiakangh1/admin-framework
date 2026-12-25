# 飞书审批生成金蝶单据

设计：`docs/superpowers/specs/2026-12-25-feishu-approval-kingdee-design.md`，分三部分：

| 部分 | 内容 | 状态 |
|---|---|---|
| 1 | 飞书连接器、连接配置支持飞书 | 已完成 |
| 2 | 审批表单页面、字段换算、基础资料对应、试算 | 未开发 |
| 3 | 两个流程、撤销检查、金蝶连接的“飞书审批编号字段”、联调文档 | 未开发 |

**连接器只用模拟的飞书测过，还没有连过真实飞书。** 目前没有任何流程使用它。

## 连接器

`server/service/integration/connectors/feishu/`，只读。用 `integration.NewFeishuClient(db, configID)` 创建，0 表示启用的默认连接。飞书后台要做的准备见 `docs/integration-connections.md`“飞书”一节。

| 方法 | 返回 |
|---|---|
| `TestConnection` | 只取一次令牌，证明 App ID 和 App Secret 正确，不检查权限 |
| `ApprovedInstances(approvalCode, from, to)` | 在这段时间**发起**、已通过的审批。自动分成不超过 30 天的几段 |
| `Instance(code)` | 一张审批的内容、发起人、是否已撤销 |
| `Definition(approvalCode)` | 审批表单现在的栏位。明细表的列在文档里有 `value` 和 `children` 两种写法，都能读；真实返回是哪一种还没有核对 |
| `EmployeeNumber(openID)` | 工号。没有填写，或应用没有工号权限时，返回空 |
| `DepartmentName(departmentID)` | 部门名称，参数是 `open_department_id`。没有名称说明缺少 `contact:department.base:readonly` 权限，按连接问题报错 |

规则：

- **数据结构只定义需要的字段。** 用户接口还会返回手机号、邮箱等，不要读取。
- **`ApprovedInstances` 要么返回全部，要么报错。** 飞书会把已撤销的审批从结果中去掉，所以某一页可能是空的，要以 `has_more` 判断是否读完。翻页标记可能一直不变，所以按“连续 10 页没有新审批”判断异常，不能按标记是否重复判断。
- 查询结果不含已撤销的审批，而且可能有延迟，所以混进来的非“已通过”的行直接跳过。查不到不等于已撤销，要用 `Instance` 的 `Reverted` 确认。
- `Approval.EndedAt` 可能为零值（飞书没有给完成时间），第 3 部分用它做任务版本前要先判断。
- `Widget.Value` 是原始 JSON，由调用方按 `Type` 解读；明细表的值可以解成 `[][]Widget`。
- 令牌只在内存里，到期前 5 分钟更换；飞书提示令牌无效时更换一次并重发。同一客户端一次只发一个请求。
- 令牌用的是旧接口 `auth/v3/tenant_access_token/internal`。飞书已把它标为历史版本，但没有写停用时间，官方 Go SDK v3.15.0 仍默认使用。以后要换，只改 `renewToken`。

## 错误分类

飞书几乎所有错误都返回 HTTP 400，所以按正文里的 `code` 分类，顺序如下（`session.go` 的 `replyError`）：

| 条件 | 类别 | 流程中的结果 |
|---|---|---|
| HTTP 5xx，或正文里没有错误码 | 沿用传输层 | 重试或暂停 |
| `99991663`、`99991665`（令牌无效） | 更换令牌后仍失败才是 `connection` | 流程暂停 |
| HTTP 408、429；`99991400`、`1000004`、`1000005`（限流）；`2200`、`5000`、`1395001`、`40003`（飞书内部错误） | `transient` | 重试 |
| HTTP 401，或其他 `99991xxx`（缺权限、应用停用、IP 白名单、额度用完） | `connection` | 流程暂停 |
| 其他，如 `1390002`（没有这个审批定义）、`41050`（员工不在通讯录权限范围） | `rejected` | 转人工 |

错误文字保留飞书的说明，因为里面有缺少的权限名；其中的链接会去掉，App ID 换成 `****`。令牌接口的错误只显示错误码。

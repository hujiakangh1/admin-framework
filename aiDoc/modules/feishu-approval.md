# 飞书审批生成金蝶单据

设计：`docs/superpowers/specs/2026-12-25-feishu-approval-kingdee-design.md`，分三部分：

| 部分 | 内容 | 状态 |
|---|---|---|
| 1 | 飞书连接器、连接配置支持飞书 | 已完成 |
| 2 | 审批表单页面、字段换算、基础资料对应、试算 | 已完成 |
| 3 | 两个流程、启用开关和起始时间、撤销检查、金蝶连接的“飞书审批编号字段”、联调文档 | 未开发 |

**只用模拟的飞书和金蝶测过，还没有连过真实系统。** 现在只能配置和试算，不会写入金蝶。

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

## 审批表单和试算

`server/service/integration/approval/`，页面在 `web/src/view/integration/approvals/`，接口见 `aiDoc/frontend-backend/feishu-approval-contract.md`。

| 文件 | 职责 |
|---|---|
| `documents.go` | 两种单据的字段预设、每种字段类型能用的来源和飞书栏位 `WidgetTypes` |
| `form.go` | 配置结构、校验、保存（表 `hub_approval_forms`，一个审批定义代码只能有一条） |
| `widgets.go` | 读取飞书栏位的值 |
| `convert.go` | `Convert`：审批内容 → 金蝶单据内容、供人核对的明细、问题清单 |
| `basedata.go` | 员工、部门、费用项目、供应商的编码 |
| `trial.go` | 读取表单、最近的审批、试算 |

**第 3 部分必须调用同一个 `Convert`**，这样试算结果和正式生成的内容才一致。`Result.Model` 只在没有问题时才有值，里面没有外部单号，由流程加上。

规则：

- **预设的金蝶标识和必填项都是暂定值**，没有找到官方资料。页面上都能改，核对后再改 `documents.go`。预设只用于新建的表单，已保存的表单不会跟着变。
- **一次报告全部问题**，不是遇到第一个就停。网络或连接出错返回 `error`，不能当成“没有问题”或“缺少映射”。
- **问题说明里不能有姓名、金额、银行账号。** 可以有栏位名称、员工编号、资料编码、选项文字、供应商和部门名称、飞书用户 ID。
- 金额四舍五入到分，用整数相加；飞书的金额是浮点数，可能写成 `1.0E7`。
- 只处理人民币：“金额”栏位依次读 `currency`、`ext.currency`；“数字”“计算公式”栏位没有币种，视为人民币。
- 带点号的标识表示基础资料，`FExpID.FNumber` 写成 `{"FExpID": {"FNumber": "…"}}`。
- 找编码的顺序：先查“基础资料映射”，再按名称在金蝶找（完全相同、已审核、未禁用）。部门先按飞书部门 ID 查映射，再按名称。
- 明细某一行没有某个栏位，当作没填；所有行都没有才算“栏位已删除”。

问题代码：

| 代码 | 含义 |
|---|---|
| `not_configured` | 必填字段没有配置 |
| `field_changed` | 飞书栏位已删除，或类型不再合适 |
| `value_missing` | 必填内容是空的 |
| `value_invalid` | 内容读不懂，如日期、金额格式不对，或联系人不是恰好一个 |
| `currency` | 不是人民币，或读不出币种 |
| `total_mismatch` | 总金额不等于明细合计 |
| `employee_missing` | 读不到员工工号 |
| `department_missing` | 金蝶任岗查不到部门，或有多个 |
| `mapping_missing` | 没有映射，金蝶里也没有同名资料 |
| `target_repeated` | 金蝶里有多个同名资料 |

**怎样加一种飞书栏位类型：** 在 `documents.go` 的 `kindRules` 里把它加到能用的字段类型；在 `widgets.go` 里读出它的值；在 `form_test.go`、`convert_test.go` 加例子。前端的规则由接口下发，不用改。“收款账户”栏位（`account`）现在不支持：飞书文档没有写格式。文本字段可以选到它，试算时会报问题并显示它的结构（只有键名，没有内容），核对后再加。

第 3 部分要接着做：

- 表单的启用开关和起始时间。只处理启用之后通过的审批，否则财务已经手工录过的会再生成一遍。
- 任务版本要用 `Approval.EndedAt` 时，先处理零值。
- 从表单里删掉的栏位会报 `field_changed`。按条件隐藏的栏位，飞书是否还返回，要用真实审批核对（设计第 10 节第 9 项）。

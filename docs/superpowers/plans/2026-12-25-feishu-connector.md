# 飞书审批第 1 部分：飞书连接器与连接配置 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 能在“连接配置”页面保存并测试飞书连接；后端能只读地查询已通过的审批、审批内容、表单栏位、员工工号和部门名称，供第 2、3 部分使用。

**Architecture:** 新增 `connectors/feishu`，写法与 `connectors/beisen` 一致，复用 `transport` 的请求、错误分类和大小限制。连接沿用 `kdlx_configs` 表，只增加系统类型 `feishu`，不改表。

**Tech Stack:** Go、GORM、testify、httptest；Vue 3、TypeScript、Element Plus、vitest

**Spec:** `docs/superpowers/specs/2026-12-25-feishu-approval-kingdee-design.md` 第 4、6.1、7、8 节

## Global Constraints

- **只读。** 飞书只调用设计第 4 节的 6 个接口，不引入飞书 SDK，不加依赖。
- 不新增表、菜单、接口和流程。审批表单页面、试算、映射类型属于第 2 部分；两个流程、撤销检查和金蝶连接的“飞书审批编号字段”属于第 3 部分，这里都不做。
- 令牌只放内存。令牌、App Secret、App ID、表单内容、姓名不进入错误文字和日志。
- 用户接口会返回手机号、邮箱等，**数据结构只定义 `employee_no`**。
- 飞书的时间是毫秒时间戳字符串；`0` 和空字符串表示没有。
- 现有测试的断言不修改；金蝶、领星、北森的请求内容和错误分类不变。
- Go 命令在 `server/` 下运行并加 `-mod=mod`，运行后 `git checkout -- go.mod`。前端用 `pnpm install --frozen-lockfile` 安装；`pnpm run build` 会改写 `web/src/pathInfo.json`，构建后还原。
- 仓库公开，测试只用虚构数据。提交格式 `[File Name]: Info about commit.`，每个提交只含一件事。

## Review Focus

- 查询结果某一页是空的，但 `has_more` 为 true（飞书会过滤已撤销的审批）→ 继续读下一页，不能当成读完（Task 3）。
- `has_more` 为 true，但 `page_token` 为空或与上一页相同 → 报错，不能死循环，也不能返回部分名单（Task 3）。
- 限流时返回的是 HTTP 400 而不是 429 → 按可重试处理，不能转人工（Task 2）。
- 缺少权限时，飞书的提示里带有含 App ID 的链接 → 保留缺少的权限名，去掉链接和 App ID（Task 2）。
- 用户把接口地址填成 `https://open.feishu.cn/open-apis` → 保存前提示，不要等到测试时才看到 404（Task 5）。

## 对设计的补充

- **传输层要能保留被拒绝请求的正文。** 飞书把错误码放在 HTTP 400、403、429 的正文里，现在的 `transport.Do` 会丢掉。增加一个默认关闭的选项，只有飞书使用。
- **错误分类规则**，按顺序判断：

| 条件 | 分类 | 结果 |
|---|---|---|
| HTTP 5xx，或正文里没有错误码 | 沿用传输层的分类 | 重试或暂停 |
| `99991663`、`99991665`（令牌无效） | 更换令牌重发一次，仍失败为 `connection` | 流程暂停 |
| `99991400`（限流）、`1395001`、`40003`（飞书内部错误） | `transient` | 重试 |
| HTTP 401，或其他 `99991xxx`（缺权限、应用停用、IP 白名单、额度用完） | `connection` | 流程暂停 |
| 其他（如 `1390002`、`1390003`、`1390009`、`40004`、`41050`） | `rejected` | 转人工 |

- `ApprovedInstances` 自己把时间范围切成不超过 30 天的几段，调用方只给起止时间。
- **令牌继续用设计第 4 节的接口。** 飞书文档已把它标为“历史版本”，新版在另一个域名（`accounts.feishu.cn/oauth/v3/token`）。文档没有写停用时间，官方 Go SDK 当前最新版 v3.15.0 对自建应用也仍默认用旧接口。用旧接口只需一个接口地址，服务器也只需放行一个域名。令牌请求集中在一个函数里，以后要换只改这一处。
- **金蝶连接的“飞书审批编号字段”放到第 3 部分。** 设计 6.1 把它写在连接配置里，但只有生成单据时才用到；现在加上，填了也没有作用。
- **“基础资料映射”页会先出现来源系统“飞书”**，因为它和连接配置共用同一份系统名单。费用项目、供应商、部门这些映射类型仍在第 2 部分加。

## 实施时的调整

以代码和 `aiDoc/modules/feishu-approval.md` 为准：

- **翻页标记与上一页相同不报错。** 飞书文档的示例标记是 Elasticsearch 的滚动标记，翻页时可能不变。改为连续 10 页没有新审批才报错；`has_more` 为 true 但没有标记时仍立即报错。
- **查询结果里状态不是“已通过”的行跳过**，不再让整个查询失败，否则一张异常的审批会一直卡住这张表单。没有实例代码的行仍然报错。
- **限流多认几种**：HTTP 429、408，以及错误码 `1000004`、`1000005`、`2200`、`5000`，都按可重试处理。
- **部门没有名称时按缺少权限报错**，流程暂停并提示权限名，不当作临时故障重试。
- **令牌接口返回 404 等状态时显示 HTTP 状态**，不提示检查密钥。
- 明细表的列同时支持 `value` 和 `children` 两种写法。

## 文件

| 文件 | 职责 |
|---|---|
| `server/service/integration/connectors/transport/http.go` | 可选保留被拒绝请求的正文 |
| `server/service/integration/connectors/feishu/session.go` | 令牌、请求、错误分类、测试连接 |
| `server/service/integration/connectors/feishu/types.go`、`query.go` | 数据结构和五个查询 |
| `server/model/integration/kingdee_lingxing_constants.go` | `SystemTypeFeishu` |
| `server/service/integration/kingdee_lingxing_config.go`、`kingdee_lingxing_connection.go`、`saved_connection.go` | 保存、测试、读取飞书连接 |
| `web/src/types/integration.ts`、`web/src/view/integration/labels.ts`、`connections/*` | 页面支持飞书 |
| `docs/integration-connections.md`、`aiDoc/modules/feishu-approval.md` 等 | 文档 |

---

### Task 1: 传输层保留被拒绝请求的正文

**Files:**
- Modify: `server/service/integration/connectors/transport/http.go`
- Test: `server/service/integration/connectors/transport/http_test.go`

**Interfaces:**
- Produces: `transport.Request.ErrorBody bool`。为 true 且 HTTP 状态不是 2xx 时，`Do` 返回 `Response{Body: 正文}` 和原来的错误；为 false 时行为不变，返回空 `Response`。

- [ ] **Step 1: 写测试**

```go
func TestDoKeepsTheBodyOfARefusedRequest(t *testing.T) {
	// 服务器返回 HTTP 403，正文 {"code":1,"msg":"private"}
	// ErrorBody: true  → resp.Body 等于正文；err.Error() 是 "remote_error: x endpoint returned HTTP 403"，
	//                    StatusOf 403，ClassOf connection，错误文字不含 "private"
	// ErrorBody: false → resp.Body 为空，错误相同
}
func TestDoDropsAnOversizedErrorBody(t *testing.T) // ErrorBody: true、MaxBytes: 4、正文 5 字节 → resp.Body 为空，错误仍是 HTTP 403 那一个
```

- [ ] **Step 2: 运行，确认失败**

Run: `go test -mod=mod ./service/integration/connectors/transport/`
Expected: 编译失败，`unknown field ErrorBody`

- [ ] **Step 3: 实现 `ErrorBody`**，读取仍受 `MaxBytes` 限制；读取失败或超限时正文留空，不改变原来的错误。

- [ ] **Step 4: 运行，确认通过**

Run: `go test -mod=mod ./service/integration/...`
Expected: 全部 ok

- [ ] **Step 5: 提交**

`[server/service/integration/connectors/transport/http.go]: Optionally keep the body of a refused request`

---

### Task 2: 飞书会话和错误分类

**Files:**
- Modify: `server/model/integration/kingdee_lingxing_constants.go`
- Create: `server/service/integration/connectors/feishu/session.go`
- Test: `server/service/integration/connectors/feishu/fake_test.go`、`session_test.go`

**Interfaces:**
- Consumes: `transport.Request.ErrorBody`
- Produces:

```go
const SystemTypeFeishu = "feishu" // package integration (model)

func NewHTTPClient(config integrationModel.KingdeeLingxingConfig, httpClient *http.Client, credentials transport.Credentials) *HTTPClient
func (c *HTTPClient) TestConnection(ctx context.Context) error // 只取一次令牌

// 供 Task 3 使用
type request struct {
	method, endpoint, operation string // endpoint 从 "open-apis/" 之后写起
	query                       url.Values
	body                        any // nil 表示没有正文
}
func (c *HTTPClient) call(ctx context.Context, r request, data any) error // 把返回的 data 解到 data
```

`config.AppKey` 是 App ID，`credentials.AppSecret` 是 App Secret。令牌接口 `POST open-apis/auth/v3/tenant_access_token/internal`，正文 `{"app_id","app_secret"}`，返回 `{"code":0,"msg":"ok","tenant_access_token":"t-…","expire":7200}`，令牌在最外层，不在 `data` 里。用 `transport.Do` 加 `ErrorBody` 发送，这样被拒绝时能读到错误码。令牌提前 5 分钟更换；`expire` 缺失时按 2 小时。业务接口返回 `{"code":0,"msg":"success","data":{…}}`。排队方式照 `beisen.HTTPClient.turn`，一次只发一个请求。

- [ ] **Step 1: 写模拟服务** `fake_test.go`，仿照 `beisen/fake_test.go`：记录令牌请求、`Authorization`、每个接口的查询参数和正文；回复以 `HTTP 403 <正文>` 开头时按该状态返回。App ID 用 `cli_test_app`，密钥用 `private-secret`。

- [ ] **Step 2: 写测试**

```go
func TestTokenIsReusedUntilItExpires(t *testing.T) // 1 小时后仍是 1 次令牌请求；1 小时 56 分后变成 2 次
func TestTokenRequestBody(t *testing.T)            // 正好是 {"app_id":"cli_test_app","app_secret":"private-secret"}
func TestInvalidTokenIsRenewedOnce(t *testing.T) {
	// 99991663 和 99991665 各测一次，HTTP 400：第一次失败、第二次成功 → 无错误，令牌请求 2 次，两次正文相同
	// 一直失败 → "auth_failed: feishu rejected the access token"，ClassConnection，业务请求正好 2 次
}
func TestQueuedCallCanBeCanceled(t *testing.T) // 照 beisen 的同名测试

func TestResponseCodes(t *testing.T) {
	for _, tc := range []struct {
		reply string
		class transport.Class
		code  int
		text  string
	}{
		{reply: `{"code":0,"msg":"success","data":{}}`},
		{`HTTP 429 {"code":99991400,"msg":"limit"}`, transport.ClassTransient, 99991400, "remote_error: feishu test failed (code 99991400)"},
		{`HTTP 400 {"code":99991400,"msg":"limit"}`, transport.ClassTransient, 99991400, "remote_error: feishu test failed (code 99991400)"},
		{`HTTP 400 {"code":1395001,"msg":"x"}`, transport.ClassTransient, 1395001, "remote_error: feishu test failed (code 1395001)"},
		{`HTTP 400 {"code":40003,"msg":"x"}`, transport.ClassTransient, 40003, "remote_error: feishu test failed (code 40003)"},
		{`HTTP 403 {"code":99991672,"msg":"Access denied. [approval:approval:readonly] https://open.feishu.cn/app/cli_test_app/auth?q=x cli_test_app"}`, transport.ClassConnection, 99991672, "remote_error: feishu test denied (code 99991672): Access denied. [approval:approval:readonly] ****"},
		{`HTTP 401 {"code":42008,"msg":"tenant id is invalid"}`, transport.ClassConnection, 42008, "remote_error: feishu test denied (code 42008): tenant id is invalid"},
		{`HTTP 400 {"code":1390003,"msg":"instance code\nnot found"}`, transport.ClassRejected, 1390003, "remote_error: feishu test rejected (code 1390003): instance code not found"},
		{`HTTP 403 {"code":1390009,"msg":"no operation permission"}`, transport.ClassRejected, 1390009, "remote_error: feishu test rejected (code 1390009): no operation permission"},
		{`{"code":1390001,"msg":"param is invalid"}`, transport.ClassRejected, 1390001, "remote_error: feishu test rejected (code 1390001): param is invalid"},
		{`HTTP 502 {"code":1390001,"msg":"x"}`, transport.ClassTransient, 0, "remote_error: feishu test endpoint returned HTTP 502"},
		{`HTTP 403 <html>`, transport.ClassConnection, 0, "remote_error: feishu test endpoint returned HTTP 403"},
		{`{"data":{}}`, transport.ClassTransient, 0, "invalid_response: feishu test returned an unexpected response"},
		{`<html>`, transport.ClassTransient, 0, "invalid_response: feishu test returned an unexpected response"},
	} { /* 与 beisen 的同名测试相同的断言 */ }
}

func TestRefusedCredentials(t *testing.T) {
	// {"code":10014,"msg":"private-secret"}、HTTP 400 {"code":99991401,"msg":"private-secret"}
	//   → "auth_failed: feishu rejected the app (code 10014); check the App ID, App Secret and app settings"（第二个是 99991401），ClassConnection
	// HTTP 400 private-secret、{"code":0}（没有令牌）→ 同一句话，但没有 "(code …)"
	// HTTP 503 private-secret、HTTP 400 {"code":99991400,"msg":"private-secret"} → ClassTransient，文字不含 "private"
	// 以上都不发业务请求
}
func TestMissingCredentials(t *testing.T) // App ID 为空白、App Secret 为空 → "configuration_error: feishu App ID and App Secret are required"，ClassConnection，不发请求
```

- [ ] **Step 3: 运行，确认失败**

Run: `go test -mod=mod ./service/integration/connectors/feishu/`
Expected: 编译失败，`undefined: NewHTTPClient`

- [ ] **Step 4: 实现 `session.go`**，分类按“对设计的补充”的表。`msg` 先去掉 `https?://\S+`，再把 App ID 换成 `****`，最后 `transport.Truncate(msg, 200)`。令牌接口只显示错误码，不显示 `msg`。

- [ ] **Step 5: 运行，确认通过**

Run: `go test -mod=mod -race ./service/integration/connectors/feishu/`
Expected: ok

- [ ] **Step 6: 提交**

`[server/service/integration/connectors/feishu/session.go]: Add the Feishu session`

---

### Task 3: 飞书查询

**Files:**
- Create: `server/service/integration/connectors/feishu/types.go`、`query.go`
- Test: `server/service/integration/connectors/feishu/query_test.go`

**Interfaces:**
- Consumes: Task 2 的 `call`、`request`
- Produces:

```go
type Approval struct { // 已通过的一张审批
	InstanceCode, SerialNumber string
	EndedAt                    time.Time
}
type Instance struct {
	Code, ApprovalCode, ApprovalName, SerialNumber string
	Status                                         string // 飞书原值，如 APPROVED
	Reverted                                       bool
	ApplicantOpenID, DepartmentID                  string
	EndedAt                                        time.Time
	Widgets                                        []Widget
}
type Widget struct { // 表单里的一个栏位，取值由调用方按 Type 解读
	ID, Name, Type string
	Value, Ext     json.RawMessage
	OpenIDs        []string // 只有联系人栏位有
}
type Definition struct {
	Name   string
	Active bool
	Fields []Field
}
type Field struct {
	ID, Name, Type string
	Required       bool
	Children       []Field // 只有明细表有
}

func (c *HTTPClient) ApprovedInstances(ctx context.Context, approvalCode string, from, to time.Time) ([]Approval, error)
func (c *HTTPClient) Instance(ctx context.Context, code string) (Instance, error)
func (c *HTTPClient) Definition(ctx context.Context, approvalCode string) (Definition, error)
func (c *HTTPClient) EmployeeNumber(ctx context.Context, openID string) (string, error)       // 没有工号时返回 ""
func (c *HTTPClient) DepartmentName(ctx context.Context, departmentID string) (string, error) // open_department_id
```

接口（都在 `open-apis/` 下）：

| 方法 | 请求 | 查询参数 / 正文 |
|---|---|---|
| `ApprovedInstances` | `POST approval/v4/instances/query` | `page_size=200`、`page_token`；正文 `approval_code`、`instance_status:"APPROVED"`、`instance_start_time_from`、`instance_start_time_to`（毫秒字符串） |
| `Instance` | `GET approval/v4/instances/{code}` | `user_id_type=open_id` |
| `Definition` | `GET approval/v4/approvals/{code}` | 无 |
| `EmployeeNumber` | `GET contact/v3/users/{id}` | `user_id_type=open_id`，返回 `data.user.employee_no` |
| `DepartmentName` | `GET contact/v3/departments/{id}` | `department_id_type=open_department_id`，返回 `data.department.name` |

返回字段（都在 `data` 下）：

| 方法 | 字段 |
|---|---|
| `ApprovedInstances` | `instance_list[].instance` 的 `code`、`serial_id`、`end_time`、`status`；`has_more`、`page_token` |
| `Instance` | `instance_code`、`approval_code`、`approval_name`、`serial_number`、`status`、`reverted`、`open_id`、`department_id`、`end_time`；`form` 是 JSON 字符串，内容为 `[{"id","name","type","value","ext","open_ids"}]` |
| `Definition` | `approval_name`、`status`；`form` 是 JSON 字符串，内容为 `[{"id","name","type","required","children"}]` |

- [ ] **Step 1: 写测试**

```go
func TestApprovedInstancesSplitsTheRange(t *testing.T) {
	// from = 2026-01-01T00:00Z，to = from + 90 天 - 1 毫秒 → 正好 3 次请求；
	// 每段 to - from == 30*24h - 1ms，下一段的 from == 上一段的 to + 1；第一段的 from 和最后一段的 to 等于传入值
	// 每次正文含 approval_code、instance_status "APPROVED"，查询参数 page_size=200
}
func TestApprovedInstancesReadsEveryPage(t *testing.T) {
	// 第 1 页 1 张、has_more、token "a"；第 2 页空列表、has_more、token "b"；第 3 页 1 张、无更多
	// → 2 张，请求带的 page_token 依次为 ""、"a"、"b"；InstanceCode、SerialNumber、EndedAt（毫秒）正确
}
func TestApprovedInstancesRefusesAnEndlessList(t *testing.T) // has_more 但 token 为空；has_more 且 token 与上一页相同 → 返回 nil 和 "invalid_response: feishu approval query did not return the next page"，ClassTransient
func TestApprovedInstancesKeepsOnlyApproved(t *testing.T)    // status "approved"、"APPROVED" 保留；"rejected"、没有 code 的一行 → "invalid_response: feishu approval query returned an unexpected response"
func TestApprovedInstancesListsAnInstanceOnce(t *testing.T)  // 两页重复同一个 code → 只有 1 张
func TestInvalidArguments(t *testing.T)                      // 空的审批代码、实例代码、用户、部门，to 早于 from → "configuration_error: " 开头，ClassRejected，不发请求

func TestInstance(t *testing.T) {
	// data 照飞书文档示例：serial_number、status、reverted、open_id、department_id、end_time、approval_code、instance_code
	// form 是 JSON 字符串，含 amount（数字）、radioV2（文本）、contact（open_ids）、fieldList（二维数组）
	// → 各字段正确；Widgets 保持原顺序，Value 是原始 JSON；end_time "0" → EndedAt.IsZero()
}
func TestInstanceCodeIsEscaped(t *testing.T) // code "a/b?c" → 请求路径是转义后的一段，不会访问别的接口
func TestUnreadableForm(t *testing.T)        // form 为 "" 、"private{"、缺失 → "invalid_response: feishu approval instance returned an unexpected response"，不含 "private"

func TestDefinition(t *testing.T) // Name、Active（status "ACTIVE" 为 true，"INACTIVE" 为 false）、Required、fieldList 的 Children
func TestEmployeeNumber(t *testing.T) // " 1001 " → "1001"；没有 employee_no → ""，无错误
func TestDepartmentName(t *testing.T) // "财务部"；name 为空 → "invalid_response: " 开头
```

- [ ] **Step 2: 运行，确认失败**

Run: `go test -mod=mod ./service/integration/connectors/feishu/`
Expected: 编译失败，`undefined: Approval`

- [ ] **Step 3: 实现 `types.go`、`query.go`**。路径参数用 `url.PathEscape`。错误文字里的 operation 依次为 `feishu approval query`、`feishu approval instance`、`feishu approval definition`、`feishu user`、`feishu department`。

- [ ] **Step 4: 运行，确认通过**

Run: `go test -mod=mod -race ./service/integration/connectors/feishu/`
Expected: ok

- [ ] **Step 5: 提交**

`[server/service/integration/connectors/feishu/query.go]: Read approvals, employee numbers and departments`

---

### Task 4: 保存、测试和读取飞书连接

**Files:**
- Modify: `server/service/integration/kingdee_lingxing_config.go`、`kingdee_lingxing_connection.go`、`saved_connection.go`
- Test: `server/service/integration/saved_connection_test.go`、`connectors/transport/config_test.go`

**Interfaces:**
- Consumes: `feishu.NewHTTPClient`、`TestConnection`、`SystemTypeFeishu`
- Produces: `func NewFeishuClient(db *gorm.DB, configID uint) (*feishu.HTTPClient, integrationModel.KingdeeLingxingConfig, error)`，`configID` 为 0 时用默认连接，错误与 `NewBeisenClient` 相同。

- [ ] **Step 1: 写测试**

```go
func TestSaveAndTestFeishuConnection(t *testing.T) {
	// 照 TestSaveAndTestBeisenConnection；ExtraConfigJSON 为 "{}"
	// 密钥正确 → 保存、测试、设为默认都成功；密钥错误 → "auth_failed: "，不含密钥
	// 返回的 ConfigResponse：AppKey 已脱敏，AppSecret 为 "****"
}
func TestNewFeishuClient(t *testing.T)                // 照 TestNewBeisenClient；没有默认连接时含 "no active default connection for feishu"
func TestFeishuCallsAreNotCountedAsKingdee(t *testing.T) // 照北森的同名测试
func TestParseOptionsFeishu(t *testing.T)             // "" 和 "{}" 可以；{"lcid":1}、{"rootOrgId":1} → "extraConfigJson contains invalid or unsupported options"
```

- [ ] **Step 2: 运行，确认失败**

Run: `go test -mod=mod ./service/integration/ -run Feishu`
Expected: FAIL，`undefined: NewFeishuClient`

- [ ] **Step 3: 实现**：`validateSystemType`、`TestConnectionContext`、`savedConnectionTester.TestConnection` 各加一个分支，`saved_connection.go` 加 `NewFeishuClient`。

- [ ] **Step 4: 运行，确认通过**

Run: `go test -mod=mod ./service/integration/... ./api/v1/integration/...`
Expected: 全部 ok

- [ ] **Step 5: 提交**

`[server/service/integration/saved_connection.go]: Support saved Feishu connections`

---

### Task 5: 页面支持飞书

**Files:**
- Modify: `web/src/types/integration.ts`、`web/src/view/integration/labels.ts`、`web/src/view/integration/connections/connectionForm.ts`、`ConnectionDialog.vue`、`index.vue`
- Test: `connections/connectionForm.test.ts`、`labels.test.ts`、`mappings/mappingForm.test.ts`

**Interfaces:**
- Produces: `SystemType` 增加 `'feishu'`；`systemLabel('feishu') === '飞书'`

- [ ] **Step 1: 写测试**

```ts
it('builds feishu payloads', () => {
  const form = emptyForm('feishu')
  expect(form.baseUrl).toBe('https://open.feishu.cn')
  form.name = '飞书'
  form.appKey = ' cli_test_app '
  form.appSecret = 'secret'
  form.initialLookbackHours = 48
  form.externalOrderNoField = 'F_X'
  expect(validateForm(form)).toBeNull()
  expect(toPayload(form)).toMatchObject({
    systemType: 'feishu',
    appKey: 'cli_test_app',
    extraConfigJson: '{}'
  })
})

it('asks for the feishu address without a path', () => {
  const form = emptyForm('feishu')
  form.name = '飞书'
  for (const url of [
    'https://open.feishu.cn/open-apis',
    'https://open.feishu.cn/open-apis/'
  ]) {
    form.baseUrl = url
    expect(validateForm(form)).toBe('飞书接口地址只填域名，不要带 /open-apis')
  }
  form.baseUrl = 'https://open.feishu.cn/'
  expect(validateForm(form)).toBeNull()
})
// emptyForm('kingdee').baseUrl 仍为 ''；systemLabel('feishu') 为 '飞书'；otherSystem('feishu') 为 'kingdee'
```

- [ ] **Step 2: 运行，确认失败**

Run（在 `web/`）: `pnpm run test:unit`
Expected: 上面几项 FAIL

- [ ] **Step 3: 实现**

- `ConnectionDialog.vue`：飞书显示连接名称、接口地址、App ID（占位 `cli_ 开头的 App ID`）、App Secret、状态和备注，不显示“订单拉取”。凭据下方加提示：`“测试连接”只检查 App ID 和 App Secret，不检查审批和通讯录权限。`
- 领星的两个 `v-else` 分支改成明确判断领星，避免以后新增系统时误用。
- `index.vue` 说明改为：`维护金蝶云星空、领星 ERP、北森 HR 和飞书的接口连接。`，其余不变。

- [ ] **Step 4: 运行，确认通过**

Run: `pnpm run test:unit && pnpm run lint && pnpm run typecheck && pnpm run build && git checkout -- src/pathInfo.json`
Expected: 测试和类型检查通过，lint 0 个错误，构建成功

- [ ] **Step 5: 在浏览器里核对**，接口用虚构数据：四种系统切换正常；飞书的新建和编辑弹窗；金蝶、领星、北森弹窗与改动前一致。截图发给用户。

- [ ] **Step 6: 提交**

`[web/src/view/integration/connections/connectionForm.ts]: Configure Feishu connections`

---

### Task 6: 文档和整体检查

**Files:**
- Create: `aiDoc/modules/feishu-approval.md`
- Modify: `docs/integration-connections.md`、`aiDoc/frontend-backend/kingdee-lingxing-sync-contract.md`、`aiDoc/memory/business/2026-12-25-feishu-approval-kingdee.md`、`demand-index.md`

- [ ] **Step 1: 写文档**

- `docs/integration-connections.md` 增加“飞书”一节：JSON 示例；在飞书开放平台建企业自建应用、开通设计第 4 节的权限、通讯录权限范围包含所有发起审批的员工、发布版本；服务器要能访问 `open.feishu.cn`；“测试连接”只检查 App ID 和 App Secret；**保存连接不会生成任何金蝶单据**。“页面使用”第 1 条加上飞书。
- `kingdee-lingxing-sync-contract.md` 中列出系统类型的地方加 `feishu`。
- `aiDoc/modules/feishu-approval.md`：已完成和未完成的部分、代码位置、错误分类表、只定义需要字段的原因。
- 需求记录写明第 1 部分已实现，尚未连过真实飞书。

- [ ] **Step 2: 整体检查**

Run（在 `server/`）: `gofmt -l service/integration model/integration`，`go vet -mod=mod ./service/integration/...`，`go test -mod=mod ./...`，`git checkout -- go.mod`
Expected: `gofmt` 无输出；`vet` 无问题；测试只有 `utils/ast` 失败，与 `dev` 相同

- [ ] **Step 3: 检查改动里没有真实的 App ID、密钥、审批代码、姓名，也没有多余文件**

Run: `git status --short && git diff origin/dev...HEAD --stat`

- [ ] **Step 4: 提交**

`[aiDoc/modules/feishu-approval.md]: Describe the Feishu connector`

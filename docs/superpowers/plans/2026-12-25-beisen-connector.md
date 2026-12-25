# 阶段 1A：北森连接器与只读对照工具 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 能在页面上配置并测试北森连接；用命令行工具 `hr-check` 核对北森接口的真实行为，并对照北森与金蝶已有的部门、员工，全程不写任何外部系统。

**Architecture:** 新增 `connectors/beisen`，复用 `transport` 的请求、错误分类和大小限制。连接沿用 `kdlx_configs` 表，只增加系统类型和两个选项。`hr-check` 仿照 `kingdee-smoke`：`--probe` 回答设计第 9 节的问题 1–4，`--compare` 输出 CSV。比较规则是不访问网络的纯函数。

**Tech Stack:** Go、GORM、testify、httptest；Vue 3、TypeScript、Element Plus、vitest

**Spec:** `docs/superpowers/specs/2026-12-25-beisen-hr-sync-design.md` 第 3、6、7 节

## Global Constraints

- 只读。北森只调用查询接口，金蝶只调用 `Query`。`--stamp`（写北森 ID）属于 1B，这里不做，也不留开关。
- 北森员工接口默认返回证件号、住址等。**请求必须带 `columns`，且只含设计 3.2 的字段**；数据结构也只定义这些字段。
- 北森每页 300 条；滚动查询先全部读进内存再返回，不提供边读边处理的方法。
- 完整性检查不通过一律返回错误，不返回部分数据：行数与 `total` 不符、用户重复、根组织缺失、在职人数为 0。
- 令牌只放内存。令牌、密钥、姓名、工号不进入错误文字和日志。`--probe` 只输出数量、代码和代码的含义，不输出姓名、工号。
- 日期按北京时间。
- 不加依赖，不新增表，`hub.Flows()` 仍为空。现有测试的断言不修改；金蝶、领星的请求内容不变。
- Go 命令在 `server/` 下运行并加 `-mod=mod`，运行后 `git checkout -- go.mod`。前端依赖用 `pnpm install --frozen-lockfile` 安装；`pnpm run build` 会改写 `web/src/pathInfo.json`，构建后还原。
- 仓库公开，测试只用虚构数据。提交格式 `[File Name]: Info about commit.`，每个提交只含一件事。

## Review Focus

- 滚动查询中途返回空页，但 `isLastData` 为 false → 必须报错，不能死循环，也不能当成“读完了”（Task 3）。
- 状态代码有时是数字、有时是字符串，日期有 `2020-1-12` 和 `2020-01-12T00:00:00` 两种写法 → 都能读（Task 3）。
- 令牌在滚动查询中途过期 → 重取一次并重发当前页，不从头开始，也不无限重试（Task 2）。
- 金蝶的“北森 ID”字段还没添加 → 对照仍能运行，只是没有“已对应”（Task 7）。
- 用 Excel 打开 CSV：中文不乱码；以 `=`、`+`、`-`、`@` 开头的姓名不会被当成公式（Task 7）。

## 对设计的补充

- **雇佣类型在页面上用文本填写**，默认 `0,2`。公开文档的取值前后不一致，先不做成固定的勾选项，由 `--probe` 的结果决定填什么。
- **金蝶的表单和字段标识可以用 JSON 文件覆盖**（`--kingdee-fields`）。这些标识还没在 9.1 核对过，填错时不用重新编译。
- `--compare` 多输出一份机构清单，IT 据此填写“组织”映射。
- **只对照部门和员工。** 岗位在两边没有共同的编码，任岗依赖前三者，这两种等 1B、1C 开发时再加。
- **部门多一条“建议对应”规则**：编码不同，但上级路径和名称在两边都唯一且相同。两套系统的部门编码往往不是同一套，只比编码会把大多数部门判成“仅北森”和“仅金蝶”。

## 文件

| 文件 | 职责 |
|---|---|
| `server/service/integration/connectors/transport/http.go`、`errors.go`、`config.go` | Bearer 令牌、错误中的 HTTP 状态码、北森选项 |
| `server/service/integration/connectors/beisen/session.go` | 令牌、请求、返回码 |
| `server/service/integration/connectors/beisen/types.go`、`query.go` | 数据结构和四个查询 |
| `server/service/integration/saved_connection.go` | 按系统类型读取已保存的连接并解密 |
| `server/cmd/hr-check/main.go` | 参数和启动 |
| `server/cmd/hr-check/probe.go` | 核对北森接口的真实行为 |
| `server/cmd/hr-check/kingdee.go`、`compare.go`、`report.go` | 读金蝶、比较规则、写 CSV |
| `web/src/view/integration/connections/*`、`mappings/index.vue`、`labels.ts`、`web/src/types/integration.ts` | 页面支持北森 |

---

### Task 1: 传输层和连接选项

**Files:**
- Modify: `server/service/integration/connectors/transport/http.go`、`errors.go`、`config.go`
- Test: `http_test.go`、`errors_test.go`、`config_test.go`（同目录）

**Interfaces:**
- Produces: `transport.Request.Bearer string`；`transport.Error.Status int`；`transport.StatusOf(err error) int`（没有时为 0）。错误分类规则不变。
- Produces: `AuthOptions.RootOrgID int64`（`rootOrgId`）、`AuthOptions.EmployTypes []int`（`employTypes`）；`ParseOptions("beisen", raw)`。

- [ ] **Step 1: 写测试**

```go
func TestDoSendsBearerToken(t *testing.T) // Bearer: "abc" → 请求头 Authorization 为 "Bearer abc"；不填则没有这个请求头
func TestErrorCarriesHTTPStatus(t *testing.T) // 401 → StatusOf 为 401、ClassOf 为 connection；网络错误 → 0；errors.New("x") → 0

func TestParseOptionsBeisen(t *testing.T) {
	options, err := ParseOptions("beisen", `{"rootOrgId":900100000}`)
	require.NoError(t, err)
	require.EqualValues(t, 900100000, options.RootOrgID)
	require.Equal(t, []int{0, 2}, options.EmployTypes)
	options, err = ParseOptions("beisen", `{"rootOrgId":1,"employTypes":[1]}`)
	require.NoError(t, err)
	require.Equal(t, []int{1}, options.EmployTypes)
	for raw, message := range map[string]string{
		`{}`:                                 "rootOrgId must be a positive number",
		`{"rootOrgId":-1}`:                   "rootOrgId must be a positive number",
		`{"rootOrgId":1,"employTypes":[-1]}`: "employTypes must be different numbers of 0 or more",
		`{"rootOrgId":1,"employTypes":[2,2]}`: "employTypes must be different numbers of 0 or more",
	} {
		_, err := ParseOptions("beisen", raw)
		require.EqualError(t, err, message, raw)
	}
	for system, raw := range map[string]string{"kingdee": `{"rootOrgId":1}`, "lingxing": `{"employTypes":[0]}`, "beisen": `{"rootOrgId":1,"taxRate":1}`} {
		_, err := ParseOptions(system, raw)
		require.Error(t, err, system)
	}
}
```

- [ ] **Step 2: 确认失败**

Run: `go test -mod=mod ./service/integration/connectors/transport/`
Expected: 编译失败，`Bearer`、`StatusOf`、`RootOrgID` 未定义

- [ ] **Step 3: 实现。** 非 2xx 的错误带上 `Status`，文字不变。`authWording` 和 `Login` 重新包装错误时保留 `Status`。

- [ ] **Step 4: 确认通过**

Run: `go test -mod=mod ./service/integration/...`
Expected: 全部 `ok`

- [ ] **Step 5: 提交** `[server/service/integration/connectors/transport/config.go]: Accept Beisen connection options`

---

### Task 2: 北森会话

**Files:**
- Create: `server/service/integration/connectors/beisen/session.go`、`session_test.go`、`fake_test.go`

**Interfaces:**
- Consumes: Task 1 的 `Request.Bearer`、`StatusOf`、`AuthOptions`
- Produces: `beisen.NewHTTPClient(config integrationModel.KingdeeLingxingConfig, httpClient *http.Client, credentials transport.Credentials) *HTTPClient`
- Produces: 包内 `func (c *HTTPClient) call(ctx context.Context, endpoint, operation string, body map[string]any, out any) error`，`out` 接收整个响应；`fake_test.go` 的 `newFake(t) *fakeBeisen`，可以按路径设置返回内容并记录请求正文。

约定（令牌接口来自第三方文章，由 `--probe` 验证）：

- `POST {baseUrl}/token`，JSON：`{"grant_type":"client_credentials","app_key":…,"app_secret":…}`；返回 `{"access_token":…,"expires_in":7200}`。
- 令牌缓存到过期前 5 分钟；没有 `expires_in` 时按 2 小时算。
- 业务请求 `POST {baseUrl}/TenantBaseExternal/api/v5/<endpoint>`，带 `Bearer`，响应上限 `BusinessMaxBytes`。
- 同一客户端一次只发一个请求。排队时可以取消，做法与金蝶连接器相同。

返回码 `code` 可能是字符串或数字：

| 情况 | 类别 | 错误文字 |
|---|---|---|
| `200` | 成功 | — |
| `417` | rejected | `remote_error: <operation> rejected (code 417): <对方提示前 200 字>` |
| `500` | transient | `remote_error: <operation> failed (code 500)` |
| 其他代码 | rejected | 同 417 的格式 |
| 没有 `code` 或不是 JSON | transient | `invalid_response: <operation> returned an unexpected response` |
| HTTP 401 | 重取令牌后重发一次；仍为 401 则 connection | `auth_failed: beisen rejected the access token` |
| 取令牌被拒绝或没有令牌 | connection | `auth_failed: beisen token request rejected; check the App Key and App Secret` |

- [ ] **Step 1: 写测试**

```go
func TestTokenIsReusedUntilItExpires(t *testing.T) // 两次调用只取一次令牌；时间前进 1h56m 后再调用，取第二次
func TestExpiredTokenIsRenewedOnce(t *testing.T)   // 第一次业务请求 401，第二次 200：令牌 2 次、业务 2 次；一直 401：业务正好 2 次，connection 类
func TestTokenRequestBody(t *testing.T)            // 正文字段如上；密钥不出现在 URL 里
func TestResponseCodes(t *testing.T)               // 上表每一行；"200" 和 200 都算成功
func TestErrorsHideCredentials(t *testing.T)       // 令牌接口返回 400 且正文含密钥：错误文字不含密钥、令牌和地址
func TestMissingCredentials(t *testing.T)          // 没有 AppKey 或 AppSecret：不发请求，connection 类
func TestQueuedCallCanBeCanceled(t *testing.T)     // 第一个请求卡住时，取消第二个会立即返回
```

- [ ] **Step 2: 确认失败**

Run: `go test -mod=mod ./service/integration/connectors/beisen/`
Expected: 编译失败，`NewHTTPClient` 未定义

- [ ] **Step 3: 实现 `session.go`**

- [ ] **Step 4: 确认通过**：同 Step 2 的命令，另加 `-race`。Expected: `ok`

- [ ] **Step 5: 提交** `[server/service/integration/connectors/beisen/session.go]: Add the Beisen session`

---

### Task 3: 北森查询

**Files:**
- Create: `server/service/integration/connectors/beisen/types.go`、`query.go`、`query_test.go`

**Interfaces:**
- Consumes: Task 2 的 `call`、`newFake`
- Produces:

```go
type Code string    // 接受 JSON 数字、字符串和 null
type Date time.Time // 北京时间的日期；空、null、0001 年为零值

type Organization struct {
	OID, ParentOID                  int64
	Code, Name                      string
	BroadType, BroadTypeText        string
	Active, Virtual                 bool
}
type Employment struct {
	UserID, DepartmentOID           int64
	JobNumber, PositionOID          string
	Status, StatusText              string
	EmployType, EmployTypeText      string
	ServiceType, ServiceTypeText    string
	EntryDate, StartDate, LastWorkDate time.Time
}
type Employee struct { Name string; Employment }
type Position struct { OID, Code, Name string; Active bool }

func (c *HTTPClient) TestConnection(ctx context.Context) error
func (c *HTTPClient) Organizations(ctx context.Context, day time.Time) ([]Organization, error)
func (c *HTTPClient) Employees(ctx context.Context, day time.Time, latest bool) ([]Employee, error)
func (c *HTTPClient) Employments(ctx context.Context, userIDs []int64, latestOnly bool) ([]Employment, error)
func (c *HTTPClient) Positions(ctx context.Context, oids []string) ([]Position, error)
```

请求内容：

| 方法 | 接口 | 参数 |
|---|---|---|
| `Organizations` | `Organization/GetSubOrganizationTrees` | `oIds:[root]`、`isWithSelf:true`、`isWithDisable:true`、`queryDate:"2006-01-02"` |
| `Employees` | `Employee/GetEmployeeOfOrganization` | `orgOId:root`、`includeSubOrg:true`、`isWithDisable:true`、`queryDate`、`employType`、`isGetLatestRecord:latest`、`withDisabled:false`、`scrollId`、`capacity:300` |
| `Employments` | `Employee/GetServiceInfoByIds` | `oIds`、`option:1`（最新主职）；`latestOnly` 为 false 时 `option:0`、`employType:null`、`serviceType:null` |
| `Positions` | `Position/GetByOIds` | `oIds` |

- 都带 `enableTranslate:true`、`isWithDeleted:false` 和 `columns`。代码的含义取自 `translateProperties`，键是首字母大写的字段名加 `Text`，如 `EmployeeStatusText`；没有就留空。
- `columns`：组织 `OId,Code,Name,POIdOrgAdmin,BroadType,Status,IsVirtualOrg`；员工 `UserID,Name,JobNumber,OIdDepartment,OIdJobPosition,EmployeeStatus,EmployType,ServiceType,EntryDate,StartDate,LastWorkDate`；任职同员工但没有 `Name`；职位 `OId,Code,Name,Status`。
- 按 ID 查询时每 300 个一批，先去重；空列表不发请求。
- `TestConnection` 取令牌，再用 `Organization/GetByIds` 查根组织。查不到时返回 `configuration_error: beisen organization <id> does not exist`，connection 类。

- [ ] **Step 1: 写测试**

```go
func TestEmployeesReadsEveryPage(t *testing.T)      // 3 页，第 2、3 页带上一页的 scrollId；请求参数与上表一致
func TestEmployeesRefusesIncompleteData(t *testing.T) // 分别为：行数少于 total；用户重复；空页但 isLastData=false；total=0；第 2 页 code=500。都返回 nil 和错误，空页时不再请求
func TestEmployeesAsksOnlyForNeededColumns(t *testing.T) {
	// 返回内容另带 iDNumber、homeAddress：
	require.Equal(t, []any{"UserID", "Name", "JobNumber", "OIdDepartment", "OIdJobPosition", "EmployeeStatus",
		"EmployType", "ServiceType", "EntryDate", "StartDate", "LastWorkDate"}, fake.lastBody["columns"])
	require.NotContains(t, fmt.Sprintf("%+v", employees), "虚构证件号")
}
func TestOrganizationsNeedsTheRoot(t *testing.T)    // 树里没有根组织 → 错误；有 → 含停用和虚拟组织
func TestLooseValues(t *testing.T)                  // 状态 3 和 "3"；日期 "2020-1-12"、"2020-01-12T00:00:00"、null、"0001-01-01T00:00:00"；无法识别的日期 → 错误，且不含原值
func TestLookupsAreBatchedByID(t *testing.T)        // 601 个 ID（含 1 个重复）→ 2 批 300 + 300；空列表 → 0 次请求
func TestQueryDateIsChinaTime(t *testing.T)         // 2026-12-31T16:30Z → "2027-01-01"
func TestConnectionChecksTheRootOrganization(t *testing.T)
```

- [ ] **Step 2: 确认失败**

Run: `go test -mod=mod ./service/integration/connectors/beisen/`
Expected: 编译失败，`Employees` 未定义

- [ ] **Step 3: 实现 `types.go`、`query.go`。** 完整性错误的格式：`invalid_response: beisen employee list is incomplete (<原因>)`，transient 类。

- [ ] **Step 4: 确认通过**：同 Step 2 的命令，另加 `-race`。Expected: `ok`

- [ ] **Step 5: 提交** `[server/service/integration/connectors/beisen/query.go]: Read organizations and employees`

---

### Task 4: 已保存的北森连接

**Files:**
- Create: `server/service/integration/saved_connection.go`、`saved_connection_test.go`
- Modify: `server/service/integration/kingdee_client.go`、`kingdee_lingxing_connection.go`、`kingdee_lingxing_config.go`、`server/model/integration/kingdee_lingxing_constants.go`

**Interfaces:**
- Produces: `integrationModel.SystemTypeBeisen = "beisen"`
- Produces: `integration.NewBeisenClient(db *gorm.DB, configID uint) (*beisen.HTTPClient, integrationModel.KingdeeLingxingConfig, error)`，规则与 `NewKingdeeClient` 相同：0 表示启用的默认连接，错误文字可以显示。
- 包内 `loadConnection(db, configID, systemType)` 供两者共用。`NewKingdeeClient` 的错误文字不变。

- [ ] **Step 1: 写测试**

```go
func TestNewBeisenClient(t *testing.T)            // 没有连接、ID 不存在 → ErrRuntimeNotConfigured；ID 是金蝶连接 → ErrInvalidSyncRequest；默认连接 → 成功
func TestSaveAndTestBeisenConnection(t *testing.T) // SaveConfig 接受 beisen；缺 rootOrgId 被拒绝；TestConnection 对本机模拟服务成功，密钥错误时返回 auth_failed
func TestBeisenCallsAreNotCountedAsKingdee(t *testing.T) // 调用后 hub_api_usage 没有记录
```

- [ ] **Step 2: 确认失败**

Run: `go test -mod=mod ./service/integration/ -run 'Beisen|KingdeeClient'`
Expected: 编译失败，`NewBeisenClient` 未定义

- [ ] **Step 3: 实现。** `KingdeeLingxingConfigService.TestConnection` 对北森直接使用 `savedConnectionTester`，不改构造函数的参数。

- [ ] **Step 4: 确认通过**

Run: `go test -mod=mod ./service/integration/... ./api/v1/integration/ ./cmd/...`
Expected: 全部 `ok`

- [ ] **Step 5: 提交** `[server/service/integration/saved_connection.go]: Support saved Beisen connections`

---

### Task 5: 页面支持北森

**Files:**
- Modify: `web/src/types/integration.ts`、`web/src/view/integration/labels.ts`、`connections/connectionForm.ts`、`connections/ConnectionDialog.vue`、`connections/index.vue`、`mappings/index.vue`
- Create: `web/src/view/integration/mappings/mappingForm.ts`、`mappingForm.test.ts`
- Test: `web/src/view/integration/connections/connectionForm.test.ts`

**Interfaces:**
- Consumes: Task 1 的选项名 `rootOrgId`、`employTypes`
- Produces: `SystemType` 增加 `'beisen'`；`ConnectionForm` 增加 `rootOrgId: string`、`employTypes: string`；`otherSystem(system: SystemType): SystemType` 移到 `mappingForm.ts`。

- [ ] **Step 1: 写测试**

```ts
it('builds beisen payloads', () => {
  const form = emptyForm('beisen')
  form.name = '北森'
  form.baseUrl = 'https://openapi.italent.cn'
  expect(form.employTypes).toBe('0,2')
  expect(validateForm(form)).toBe('根组织 ID 须为大于 0 的整数')
  form.rootOrgId = ' 900100000 '
  form.employTypes = '0，2'
  expect(validateForm(form)).toBeNull()
  expect(toPayload(form).extraConfigJson).toBe(
    '{"rootOrgId":900100000,"employTypes":[0,2]}'
  )
  form.employTypes = '0,x'
  expect(validateForm(form)).toBe('雇佣类型须为不重复的数字，用逗号分隔')
})
it('restores beisen options') // {"rootOrgId":5,"employTypes":[1]} → '5'、'1'；保存后内容不变
it('maps beisen only to kingdee') // otherSystem('beisen') = 'kingdee'；'lingxing' → 'kingdee'；'kingdee' → 'lingxing'
```

- [ ] **Step 2: 确认失败**

Run: `cd web && pnpm run test:unit src/view/integration`
Expected: 上面 3 例 FAIL

- [ ] **Step 3: 实现**
  - `labels.ts`：`beisen: '北森 HR'`。
  - 对话框的 `v-else` 目前等于“领星”，改为按系统类型判断，避免北森显示领星的字段。
  - 北森显示：接口地址（占位 `https://openapi.italent.cn`）、App Key、App Secret、根组织 ID（说明：`一般是 900 加租户 ID，可在北森后台查看`）、雇佣类型（说明：`默认 0,2（内部员工、实习生）。取值以 hr-check --probe 的结果为准`）。不显示集成用户和密码。
  - 连接配置页的标题说明改为“维护金蝶云星空、领星 ERP 和北森 HR 的接口连接”。

- [ ] **Step 4: 确认通过**

Run: `cd web && pnpm run test:unit src/view/integration && pnpm run typecheck && pnpm run lint`
Expected: 测试全部通过；类型检查没有输出；lint 没有错误

- [ ] **Step 5: 在浏览器核对**：用虚构数据打开三种系统的新建对话框，确认各自只显示自己的字段，页面没有报错。

- [ ] **Step 6: 提交** `[web/src/view/integration/connections/connectionForm.ts]: Configure Beisen connections`

---

### Task 6: `hr-check --probe`

**Files:**
- Create: `server/cmd/hr-check/main.go`、`main_test.go`、`probe.go`、`probe_test.go`

**Interfaces:**
- Consumes: `integration.NewBeisenClient`、`NewKingdeeClient`、Task 3 的方法
- Produces:

```go
type hrSource interface { // *beisen.HTTPClient 满足；测试用假的
	TestConnection(ctx context.Context) error
	Organizations(ctx context.Context, day time.Time) ([]beisen.Organization, error)
	Employees(ctx context.Context, day time.Time, latest bool) ([]beisen.Employee, error)
	Employments(ctx context.Context, userIDs []int64, latestOnly bool) ([]beisen.Employment, error)
	Positions(ctx context.Context, oids []string) ([]beisen.Position, error)
}
func probe(ctx context.Context, out io.Writer, source hrSource, userID int64, now time.Time) error
```

参数：`-c 配置文件`、`--beisen 连接ID`、`--kingdee 连接ID`、`--probe`、`--user <UserID>`、`--compare <目录>`、`--kingdee-fields <文件>`。`--probe` 和 `--compare` 必须且只能选一个；`--user` 只能与 `--probe` 一起用，`--kingdee-fields` 只能与 `--compare` 一起用。启动方式、超时、取消和“不显示内部错误”的处理与 `kingdee-smoke` 相同。

输出内容（每步一段，出错就停止并显示错误类别）：

| 步骤 | 输出 |
|---|---|
| 1 连接 | 令牌和根组织正常 |
| 2 组织 | 总数、停用数、虚拟数；每种“组织大类”的代码、含义、数量 |
| 3 在职员工 | 人数；每种人员状态、雇佣类型的代码、含义、人数；缺工号、姓名、部门、职位的人数；重复工号的个数 |
| 4 任职类型 | 每种的代码、含义、人数；兼职涉及多少人 |
| 5 职位 | 用到多少个、查不到多少个 |
| 6 生效日 | 当前部门与最新部门不同的人数。为 0 时提示：请准备一名下月生效的调动人员，再用 `--user` 核对 |
| 7 指定人员（有 `--user` 时） | 当前部门 ID、最新部门 ID、人员状态的代码和含义、最后工作日。不在职的人只有后三项 |

- [ ] **Step 1: 写测试**

```go
func TestArguments(t *testing.T)                // 都不选、都选、--user 配 --compare、--kingdee-fields 配 --probe、多余参数 → 返回 2 且不执行
func TestFailuresStayPrivate(t *testing.T)      // 普通错误不显示原文；可显示的错误显示原文
func TestProbeReportsCodesWithoutNames(t *testing.T) // 输出含“3 正式 2 人”“缺职位 1 人”“重复工号 1 个”；不含任何姓名和工号
func TestProbeShowsPendingTransfers(t *testing.T) // 当前部门 11、最新 12 → 人数 1；--user 显示 11 和 12
func TestProbeShowsALeaver(t *testing.T)        // 不在在职名单 → 显示状态代码、含义、最后工作日，不报错
func TestProbeStopsAtTheFirstFailure(t *testing.T) // 第 3 步失败：显示类别，不再调用后面的方法
```

- [ ] **Step 2: 确认失败**

Run: `go test -mod=mod ./cmd/hr-check/`
Expected: 编译失败

- [ ] **Step 3: 实现**

- [ ] **Step 4: 确认通过**

Run: `go test -mod=mod ./cmd/hr-check/ && GOOS=windows GOARCH=amd64 go build -mod=mod -o /dev/null ./cmd/hr-check`
Expected: `ok`，Windows 版本能编译

- [ ] **Step 5: 提交** `[server/cmd/hr-check/probe.go]: Probe the Beisen endpoints`

---

### Task 7: `hr-check --compare`

**Files:**
- Create: `server/cmd/hr-check/kingdee.go`、`compare.go`、`report.go`、`kingdee-fields.json`，以及 `compare_test.go`、`report_test.go`、`kingdee_test.go`

**Interfaces:**
- Consumes: `kingdee.HTTPClient.Query`、`kingdee.CellString`、`transport.ValidFieldKey`（它不接受点号，带点的标识按点拆开后逐段检查）、Task 6 的 `hrSource`
- Produces:

```go
type kingdeeItem struct { ID, Number, StaffNumber, Name, ParentNumber, Org, SourceID string; Disabled bool }
type row struct { Result, SourceID, SourceCode, SourceName, SourceParent, KingdeeID, KingdeeNumber, KingdeeName, KingdeeParent, Note string }
func compareEmployees(source []beisen.Employee, target []kingdeeItem) []row
func compareDepartments(source []beisen.Organization, target []kingdeeItem, companyTypes []string) []row
func writeReport(dir string, name string, header []string, rows [][]string) error
```

`kingdee-fields.json` 是内置默认值，也是 `--kingdee-fields` 的样例。未知字段、不合法的标识会被拒绝。`sourceField` 为空表示还没有加“北森 ID”字段，不查询它：

```json
{
  "companyTypes": ["1"],
  "department": {"form": "BD_Department", "keyField": "FDEPTID", "numberField": "FNumber", "nameField": "FName", "parentField": "FParentID.FNumber", "orgField": "FUseOrgId.FNumber", "statusField": "FForbidStatus", "sourceField": ""},
  "employee": {"form": "BD_Empinfo", "keyField": "FID", "numberField": "FNumber", "staffNumberField": "FStaffNumber", "nameField": "FName", "statusField": "FForbidStatus", "sourceField": ""}
}
```

`companyTypes` 是北森“组织大类”中表示机构的代码。`FForbidStatus` 为 `B` 表示已禁用。

比较规则，按顺序取第一条符合的：

| # | 员工 | 部门 | 结果 |
|---|---|---|---|
| 1 | 北森 ID 相同 | 同左 | 已对应；名称不同时写在备注里 |
| 2 | 任一边有重复工号 | 任一边有重复编码 | 冲突 |
| 3 | 工号相同、姓名相同 | 编码、名称、上级路径都相同 | 建议对应 |
| 4 | 工号相同、姓名不同；或工号只有大小写不同 | 编码相同，名称或上级不同 | 冲突 |
| 5 | — | 编码不同，但“上级路径 + 名称”在两边都唯一且相同 | 建议对应 |
| 6 | 只有北森有 / 只有金蝶有 | 同左 | 仅北森 / 仅金蝶 |

- 工号先比金蝶的员工工号字段，为空时比员工编码。
- 比较前去掉首尾空格。姓名、部门名的全角与半角括号视为相同。
- 部门路径从最近的机构往下算，跳过虚拟组织。金蝶同一部门分配到多个组织时有多行，按编码合并；合并时名称不同则为冲突。
- 不进入部门报告的：机构、虚拟组织、停用且金蝶没有的部门。

输出 `departments.csv`、`employees.csv`、`organizations.csv`（机构的编码、名称、上级），屏幕上显示每种结果的数量。

- [ ] **Step 1: 写测试**

```go
func TestCompareEmployees(t *testing.T)   // 上表每一行一个例子，另加：金蝶员工已禁用且北森没有 → 仅金蝶，备注“已禁用”
func TestCompareDepartments(t *testing.T) // 上表每一行一个例子，另加：虚拟上级被跳过；两个机构下的同名部门不算重复；多组织的行合并
func TestCompareWithoutSourceField(t *testing.T) // sourceField 为空：查询的字段里没有它，结果没有“已对应”
func TestFieldsFile(t *testing.T)         // 默认文件能读；"FParentID.FNumber" 可用；未知字段、"FName;--"、"FParentID."、空的 form 被拒绝
func TestReportOpensSafelyInExcel(t *testing.T) {
	// 首 3 字节为 EF BB BF；姓名 "=1+1" 写成 "'=1+1"；文件权限 0600
}
func TestReportRefusesUnsafeFolders(t *testing.T) // 目录或上级目录含 .git → 拒绝；同名文件已存在 → 拒绝，不覆盖；都不调用北森和金蝶
func TestCompareNeverWrites(t *testing.T) // 模拟金蝶只收到登录和 ExecuteBillQuery；北森只收到令牌和查询接口
```

- [ ] **Step 2: 确认失败**

Run: `go test -mod=mod ./cmd/hr-check/`
Expected: 编译失败，`compareEmployees` 未定义

- [ ] **Step 3: 实现。** 屏幕结尾固定提示：`文件含姓名和工号：不要放进代码仓库，不要外发，用完删除。`

- [ ] **Step 4: 确认通过**：同 Step 2 的命令，另加 `-race`。Expected: `ok`

- [ ] **Step 5: 提交** `[server/cmd/hr-check/compare.go]: Compare Beisen with Kingdee`

---

### Task 8: 文档和收尾检查

**Files:**
- Create: `aiDoc/modules/beisen-hr-sync.md`
- Modify: `docs/integration-joint-test.md`、`docs/integration-connections.md`、`aiDoc/frontend-backend/kingdee-lingxing-sync-contract.md`、`aiDoc/memory/business/2026-12-25-beisen-hr-sync.md`、`demand-index.md`

- [ ] **Step 1: 写文档**
  - `integration-joint-test.md` 增加“第 9 步：北森接口与资料对照”：准备（接口账号权限、一名未来生效的调动人员、一名已离职人员、一名已退休人员）、编译命令、`--probe` 和 `--compare` 的命令与预期结果、对应设计第 9 节问题 1–5 的记录表、CSV 的保管要求。
  - `integration-connections.md`：北森连接怎么填，服务器要能访问 `openapi.italent.cn`；写明目前保存北森连接不会触发任何同步。
  - 接口约定：`systemType` 增加 `beisen` 和两个选项。
  - `beisen-hr-sync.md`：连接器方法、只取哪些字段、完整性检查、`hr-check` 用法。
  - 需求记录：1A 已实现，待测试环境验证。

- [ ] **Step 2: 全量检查**（两组互不依赖，可同时运行）

Run: `cd server && gofmt -l cmd model service; go vet -mod=mod ./service/integration/... ./cmd/...; go test -mod=mod ./...; git checkout -- go.mod`
Expected: `gofmt` 没有输出；测试只有 `utils/ast` 失败（登记在 `deploy/ci/test-exclusions.txt` 的旧问题）

Run: `cd web && pnpm run lint && pnpm run typecheck && pnpm run test:unit && pnpm run build; git checkout -- src/pathInfo.json`
Expected: 全部通过；`git status` 中没有 `dist` 或锁文件

- [ ] **Step 3: 核对范围**

Run: `git diff origin/dev...HEAD -- '*_test.go' '*.test.ts' | grep -E '^-.*(require\.|expect\()'`
Expected: 没有输出

Run: `grep -rnE '\.(Create|Update|Submit|Audit|UnAudit)\(' server/cmd/hr-check server/service/integration/connectors/beisen --include=*.go`
Expected: 没有输出

- [ ] **Step 4: 提交文档并更新 PR**，写明：只读、没有连过真实的北森和金蝶、令牌接口和字段标识待 IT 用 `hr-check` 验证。

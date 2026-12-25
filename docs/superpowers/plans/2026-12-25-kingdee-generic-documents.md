# 阶段 0A：金蝶通用方法与联调工具 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 金蝶连接器能安全地新增、更新、提交、审核任意单据，并有一个命令行工具在测试账套上验证。

**Architecture:** 先给连接器错误加上类别（稍后重试 / 结果不明 / 明确拒绝 / 连接问题），错误文字不变。通用单据方法放在新文件 `document.go`、`document_status.go`，现有销售订单改为共用同一个保存函数。命令行工具只调用这些公开方法。

**Tech Stack:** Go、testify、httptest（现有的 `fakeKingdee`）、GORM

**Spec:** `docs/superpowers/specs/2026-12-25-integration-hub-phase0-design.md` 第 3、6、7 节

## Global Constraints

- 所有现有错误文字不变；现有测试的断言不修改（只允许因类型改名调整构造代码）。
- 现有 `CreateSalesOrder` 发给金蝶的请求内容不变。
- 新的保存请求固定带：`IsDeleteEntry=false`、`IsAutoSubmitAndAudit=false`、`IsVerifyBaseDataField=true`、`ValidateFlag=true`。
- 不实现批量保存、查看、删除。
- 错误文字和工具输出不含密码、密钥、会话、接口地址和对方原始返回。
- 仓库公开：测试和示例只用虚构编码。
- Go 命令加 `-mod=mod`；运行后用 `git checkout -- server/go.mod` 还原，不提交 `go.mod`。
- 提交格式 `[File Name]: Info about commit.`，每个提交只含一件事，提交前运行 `gofmt -l`。

## Review Focus

- 外部单号只差大小写或末尾空格 → 不能把另一张单据当成已存在（Task 3）。
- 更新时内码为空或为 `0` → 拒绝，不能变成新增一张单据（Task 3）。
- 保存请求发出后服务停止，请求被取消 → 归为“结果不明”，不能当作失败直接重发（Task 1、3）。
- 保存成功但没有返回单号（自定义表单会这样）→ 立即回查补齐，不报失败（Task 3）。
- 返回的 `IsSuccess`、`MsgCode` 是字符串而不是布尔 / 数字 → 照常识别，否则会话丢失会被误判（Task 2）。

## 文件

| 文件 | 职责 |
|---|---|
| `server/service/integration/connectors/transport/errors.go` | 错误类别 |
| `server/service/integration/connectors/transport/http.go` | 按读 / 写归类网络和 HTTP 错误 |
| `server/service/integration/connectors/kingdee/session.go` | 错误码归类、状态解析、请求串行 |
| `server/service/integration/connectors/kingdee/document.go`（新） | 表单、回查、新增、更新 |
| `server/service/integration/connectors/kingdee/document_status.go`（新） | 提交、审核、反审核 |
| `server/service/integration/kingdee_client.go`（新） | 由已保存的连接创建金蝶客户端 |
| `server/cmd/kingdee-smoke/`（新） | `main.go` 参数和启动；`steps.go` 联调步骤 |

---

### Task 1: 连接器错误类别

**Files:**
- Modify: `connectors/transport/errors.go`、`connectors/transport/http.go`
- Test: `connectors/transport/errors_test.go`（新）、`connectors/transport/http_test.go`

（本任务和 Task 2–4 的路径都相对 `server/service/integration/`。）

**Interfaces:**
- Produces:

```go
type Class string
const (
	ClassTransient  Class = "transient"  // 稍后可能成功
	ClassUnknown    Class = "unknown"    // 写入已发出，结果不明
	ClassRejected   Class = "rejected"   // 对方明确拒绝
	ClassConnection Class = "connection" // 连接本身有问题
)
// Error 的文字就是 Err 的文字。Code 是对方的错误码，没有则为 0。
type Error struct { Class Class; Code int; Err error }
func WithClass(class Class, err error) error // err 为 nil 时返回 nil
func ClassOf(err error) Class                // 用 errors.As；没有类别返回 ""
func CodeOf(err error) int
```

- `Request` 增加字段 `Write bool`：请求可能改变对方数据。

- [ ] **Step 1: 写失败的测试** `TestDoClassifiesErrors`，表驱动，读写各跑一次，同时断言错误文字与改动前一致：

| 情况 | `Write=false` | `Write=true` |
|---|---|---|
| HTTP 500、502 | transient | unknown |
| HTTP 429 | transient | transient |
| HTTP 302、401、403、404 | connection | connection |
| HTTP 400 | rejected | rejected |
| 服务端直接断开连接 | transient | unknown |
| 请求 context 超时 | transient | unknown |
| 请求 context 取消 | transient | unknown |
| 响应超过 `MaxBytes` | transient | unknown |
| `BaseURL` 无效 | connection | connection |

另写 `TestLoginErrorsKeepClassAndWording`：登录超时返回 `network_timeout: authentication check timed out`，类别为 transient；`TestClassOfWrappedError`：经 `fmt.Errorf("%w")` 和 `errors.Join` 后仍能取到类别和错误码。

- [ ] **Step 2: 确认失败**

Run: `cd server && go test -mod=mod ./service/integration/connectors/transport/`
Expected: 编译失败，`undefined: ClassTransient`

- [ ] **Step 3: 实现** 上面的类型和函数。`Do` 的每个错误出口加类别；`authWording` 改写文字时保留原类别。登录请求固定 `Write=false`，因为登录失败时业务请求还没发出。

- [ ] **Step 4: 确认通过**

Run: `go test -mod=mod ./service/integration/...`
Expected: 全部 `ok`

- [ ] **Step 5: 提交** `[server/service/integration/connectors/transport]: Classify connector errors`

---

### Task 2: 金蝶错误码归类与请求串行

**Files:**
- Modify: `connectors/kingdee/session.go`、`client.go`、`query.go`、`sales_order.go`
- Test: `connectors/kingdee/session_test.go`

**Interfaces:**
- Consumes: Task 1 的类别
- Produces:

```go
// 把 IsSuccess=false 的状态变成带类别和错误码的错误，
// 文字为 "remote_error: <operation> failed: <messages>"。
func rejection(status *responseStatus, operation string, write bool) error
```

`invoke` 的签名不变，由服务名判断读写：`ExecuteBillQuery` 是读，其余都是写。

- [ ] **Step 1: 写失败的测试**

`TestRejectionClasses`，断言类别和 `CodeOf`：

| `MsgCode` | 读 | 写 |
|---|---|---|
| 13、14 | transient | transient |
| 4、6 | transient | unknown |
| 15 | connection | connection |
| 0、2、3、5、7、8、9、10、11、12、99 | rejected | rejected |

其余测试：
- `TestStatusAcceptsStringValues`：`{"IsSuccess":"false","MsgCode":"1"}` 被识别为会话丢失并重新登录；`{"IsSuccess":"true","MsgCode":""}` 被识别为成功。
- `TestLoginFailuresAreConnectionErrors`：`LoginResultType` 为 0、登录返回 HTML、缺少账套 ID，三种情况类别都是 connection。
- `TestSessionLostTwiceIsConnectionError`：对 `Save` 连续返回 `MsgCode=1`，类别 connection，`Save` 只调用 2 次。
- `TestUnreadableWriteReplyIsUnknown`：`CreateSalesOrder` 收到 HTML，类别 unknown；同样的 HTML 在查询时为 transient。
- `TestClientSerializesCalls`：10 个协程共用一个客户端调用 `invoke`，服务端记录的最大并发为 1，登录 1 次。

- [ ] **Step 2: 确认失败**

Run: `go test -mod=mod ./service/integration/connectors/kingdee/`
Expected: 编译失败，`undefined: rejection`

- [ ] **Step 3: 实现**
  - `HTTPClient` 加互斥锁，在 `invoke` 和 `TestConnection` 入口加锁；`login` 本身不加锁，因为 `invoke` 会调用它。
  - `responseStatus` 的 `IsSuccess`、`MsgCode` 同时接受原生类型和字符串；空字符串的 `MsgCode` 为 0。
  - 查询和销售订单里现有的 `remote_error` 改用 `rejection`；`invalid_response` 按读写加类别。

- [ ] **Step 4: 确认通过，并检查数据竞争**

Run: `go test -mod=mod ./service/integration/... && CGO_ENABLED=1 go test -mod=mod -race ./service/integration/connectors/kingdee/`
Expected: 全部 `ok`，没有 `DATA RACE`

- [ ] **Step 5: 提交** `[server/service/integration/connectors/kingdee]: Classify Kingdee errors and serialize calls`

---

### Task 3: 查询、回查、新增、更新

**Files:**
- Create: `connectors/kingdee/document.go`、`connectors/kingdee/document_test.go`
- Modify: `connectors/kingdee/query.go`、`query_test.go`（仅类型改名）、`masterdata.go`、`sales_order.go`、`connectors/transport/config.go`

**Interfaces:**
- Consumes: `rejection`、`invoke`、`quote`、`cellString`
- Produces:

```go
type Form struct{ ID, KeyField, NumberField string } // 后两项为空时取 FID、FBillNo
type Ref struct{ ID, Number string }

type CreateRequest struct {
	Form          Form
	ExternalField string         // F 开头的字段标识
	ExternalNo    string         // 去首尾空格后使用
	Model         map[string]any // 不含内码和外部单号字段
}
type UpdateRequest struct {
	Form   Form
	ID     string
	Fields []string       // 要改的字段；改分录时要包含分录标识和分录内的字段
	Model  map[string]any // 分录行必须带分录内码，否则金蝶会新增一行
}

func (c *HTTPClient) FindByExternalNo(ctx context.Context, form Form, field, value string) (*Ref, error)
func (c *HTTPClient) Create(ctx context.Context, req CreateRequest) (ref Ref, created bool, err error)
func (c *HTTPClient) Update(ctx context.Context, req UpdateRequest) (Ref, error)

type BillQuery struct { FormID, FieldKeys, FilterString, OrderString string; Limit int } // 由 billQuery 改名
func (c *HTTPClient) Query(ctx context.Context, q BillQuery) ([][]any, error)            // OrderString 为空时报错
func CellString(row []any, i int) string

// transport 包
func ValidFieldKey(key string) bool // 沿用现有的 ^F[A-Za-z0-9_]{1,63}$
```

- [ ] **Step 1: 写失败的测试**

回查：
- `TestFindByExternalNoUsesFormFields`：表单 `{BD_X, FXID, FNumber}`，字段 `F_ABC_No`，值 `A'1`，断言 `FieldKeys == "FXID,FNumber,F_ABC_No"`、`FilterString == "F_ABC_No = 'A''1'"`、`Limit == 10`。
- `TestFindByExternalNoRequiresExactMatch`：查 `ab1`，返回 `AB1` 和 `ab1 `（带空格）两行 → 结果为 nil。
- `TestFindByExternalNoRejectsDuplicates`：两个不同内码都精确匹配 → rejected；同一内码出现两行（带分录时）→ 返回这一张。

新增：
- `TestCreateReturnsExistingWithoutSaving`：回查到一张 → `created=false`，`Save` 调用 0 次。
- `TestCreateSendsSafeDefaults`：断言 Global Constraints 中的四个参数、`Model[KeyField]=="0"`、外部单号已写入；调用方传入的 `Model` 没有被改动。
- `TestCreateRecoversWhenReplyIsLost`：第一次回查为空，`Save` 返回 HTTP 502，第二次回查找到 → `created=true`、无错误、`Save` 调用 1 次。
- `TestCreateReportsUnknownWhenNotFoundAfterLostReply`：第二次回查仍为空 → 类别 unknown。
- `TestCreateCanceledDuringSaveIsUnknown`：`Save` 处理中取消 context → 类别 unknown。
- `TestCreateLooksUpMissingNumber`：`Save` 成功但 `Number` 为空 → 回查后返回完整的 `Ref`。
- `TestCreateRejectedDoesNotLookUpAgain`：`MsgCode=11` → rejected，`ExecuteBillQuery` 只调用 1 次。
- `TestCreateValidatesInput`：外部单号为空白、字段标识不合法、表单标识为空、`Model` 已含内码字段 → 都是 rejected，不登录。

更新：
- `TestUpdateSendsOnlyListedFields`：断言 `NeedUpDateFields`、四个固定参数、`Model[KeyField]` 等于传入的内码。
- `TestUpdateValidatesInput`：内码为 `""`、`"0"`、`" 0 "`；`Fields` 为空；`Model` 有未列入 `Fields` 的字段；`Model` 或 `Fields` 含编码字段 → 都是 rejected，不登录。

查询：
- `TestQueryRequiresOrder`：`OrderString` 为空 → rejected，不登录。没有固定排序时翻页可能重复或漏行。

- [ ] **Step 2: 确认失败**

Run: `go test -mod=mod ./service/integration/connectors/kingdee/`
Expected: 编译失败，`undefined: Form`

- [ ] **Step 3: 实现**
  - 从 `CreateSalesOrder` 抽出内部函数 `save(ctx, formID string, data map[string]any, operation string) (Ref, error)`，两边共用。保存成功但缺内码或单号时返回类别 unknown；销售订单现有错误文字不变。
  - `Create` 的流程按设计 3.4 的流程图：只有类别为 unknown 时才第二次回查；第二次回查自身出错时返回原来的 unknown 错误。
  - 逐字比对外部单号时用返回的原始字符串，不能用 `CellString`，它会去掉首尾空格。
  - 输入校验错误的文字用 `configuration_error:` 开头，类别 rejected。

- [ ] **Step 4: 确认通过**

Run: `go test -mod=mod ./service/integration/...`
Expected: 全部 `ok`；`git diff sales_order_test.go` 为空

- [ ] **Step 5: 提交** `[server/service/integration/connectors/kingdee/document.go]: Add safe create and update`

---

### Task 4: 提交、审核、反审核

**Files:**
- Create: `connectors/kingdee/document_status.go`、`connectors/kingdee/document_status_test.go`

**Interfaces:**
- Consumes: `Form`、`BillQuery`、`invoke`、`rejection`
- Produces:

```go
func (c *HTTPClient) Submit(ctx context.Context, form Form, numbers []string) error
func (c *HTTPClient) Audit(ctx context.Context, form Form, numbers []string) error
func (c *HTTPClient) UnAudit(ctx context.Context, form Form, numbers []string) error
// 返回每个编号的 FDocumentStatus。编号可能跨组织重复，所以是列表。
func (c *HTTPClient) Statuses(ctx context.Context, form Form, numbers []string) (map[string][]string, error)
```

- [ ] **Step 1: 写失败的测试**

- `TestSubmitAuditUnAuditRequests`：三个方法分别调用服务 `Submit`、`Audit`、`UnAudit`，请求体为 `{"formid": <表单>, "data": {"Numbers": ["A1","A2"]}}`；重复编号只发一次。
- `TestOperationAcceptsAlreadyReachedStatus`：操作被拒绝（`MsgCode=12`）或返回 HTTP 502 时查询状态，按下表判断。编号对应的所有行都到位才算成功：

| 操作 | 算到位的状态 |
|---|---|
| Submit | `B` 审核中、`C` 已审核 |
| Audit | `C` |
| UnAudit | `A` 创建、`D` 重新审核 |

- `TestOperationKeepsErrorWhenNotReached`：一个编号到位、另一个没有 → 返回原错误，类别不变；编号查不到 → 同样返回原错误。
- `TestOperationKeepsErrorWhenStatusQueryFails`：状态查询出错 → 返回原操作的错误。
- `TestOperationSkipsStatusOnTransientError`：`MsgCode=13` → transient，不查状态。
- `TestOperationValidatesNumbers`：空列表、含空白编号、超过 100 个 → rejected，不登录。

- [ ] **Step 2: 确认失败**

Run: `go test -mod=mod ./service/integration/connectors/kingdee/ -run Operation`
Expected: 编译失败，`undefined` `Submit`

- [ ] **Step 3: 实现** 三个方法共用一个内部函数，参数为服务名和到位状态集合。

- [ ] **Step 4: 确认通过**

Run: `go test -mod=mod ./service/integration/...`
Expected: 全部 `ok`

- [ ] **Step 5: 提交** `[server/service/integration/connectors/kingdee/document_status.go]: Add submit, audit and unaudit`

---

### Task 5: 联调命令行工具

**Files:**
- Create: `server/service/integration/kingdee_client.go`、`kingdee_client_test.go`
- Create: `server/cmd/kingdee-smoke/main.go`、`steps.go`、`main_test.go`、`steps_test.go`、`example.json`
- Modify: `docs/integration-joint-test.md`、`aiDoc/modules/kingdee-lingxing-sync.md`、`aiDoc/memory/business/2026-12-25-integration-hub-phase0.md`

**Interfaces:**
- Consumes: Task 3、4 的公开方法；`transport.ClassOf`、`transport.CodeOf`
- Produces:

```go
// configID 为 0 时用启用的默认金蝶连接。没有连接返回 ErrRuntimeNotConfigured，
// 不是金蝶连接返回 ErrInvalidSyncRequest。通用层（0B）也会用它。
func NewKingdeeClient(db *gorm.DB, configID uint) (*kingdee.HTTPClient, integrationModel.KingdeeLingxingConfig, error)
```

命令行参数：

| 参数 | 默认 | 说明 |
|---|---|---|
| `-c` | 空 | 后端配置文件，同 `integration-provision` |
| `--connection` | 0 | 连接 ID，0 为默认连接 |
| `--query-form` / `--query-key` | `BD_MATERIAL` / `FMATERIALID` | 分页检查用的表单和内码字段 |
| `--query-filter` | 空 | 分页检查的过滤条件 |
| `--write` | 空 | 写入步骤的 JSON 文件；为空则只执行登录和分页 |
| `--confirm-account` | 空 | 写入时必填，必须等于连接的账套 ID |
| `--audit` | false | 执行提交、审核、反审核；要求同时有 `--write` |

`example.json`（字段含义写进 `docs/integration-joint-test.md`）：

```json
{
  "form": "SAL_SaleOrder",
  "keyField": "FID",
  "numberField": "FBillNo",
  "externalField": "F_ABC_LxOrderNo",
  "entryKeyField": "FSaleOrderEntry_FEntryID",
  "updateField": "FNote",
  "updateValue": "smoke updated",
  "model": { "FBillTypeID": { "FNUMBER": "XSDD01_SYS" } }
}
```

- [ ] **Step 1: 写失败的测试**

`kingdee_client_test.go`：默认连接、指定 ID、未配置、领星连接 ID、密钥不匹配（错误文字不含密文）各一例。

`main_test.go`：
- `--audit` 没有 `--write`、`--write` 没有 `--confirm-account`、多余参数 → 退出码 2，不访问数据库。
- 执行失败 → 退出码 1，输出不含数据库错误详情。

`steps_test.go`，用实现同一接口的内存假客户端：
- `TestReadStepsPass`：1200 行、内码不重复 → 输出含 `共 1200 行，去重后 1200 行`。
- `TestPagingStepFailsOnDuplicates`：内码有重复 → 该步失败，后续步骤不执行。
- `TestPagingStepWarnsWhenTooFewRows`：不足 1001 行 → 通过，并提示 `数据不足 1001 条，不能证明分页正确`。
- `TestWriteRefusesOtherAccount`：账套 ID 不一致 → 在任何远程调用之前拒绝。
- `TestWriteStepsPass`：外部单号为 `SMOKE-` 加时间；第二次新增 `created=false` 且内码相同；更新后字段值正确、分录行数不变；结尾输出 `请在金蝶删除测试单据 <单号>`。
- `TestDuplicateCreateFails`：第二次新增返回不同内码 → 失败，并列出两个单号。
- `TestUpdateFailsWhenEntriesChange`：更新后分录行数变化 → 失败。
- `TestAuditSteps`：每步后查询状态，依次要求 `B` 或 `C`、`C`、`A` 或 `D`。
- `TestFailurePrintsClassAndCode`：输出含 `类别=rejected 错误码=11`；已建单据时仍输出删除提示。

- [ ] **Step 2: 确认失败**

Run: `go test -mod=mod ./service/integration/ ./cmd/kingdee-smoke/`
Expected: 编译失败，`undefined: NewKingdeeClient`

- [ ] **Step 3: 实现**
  - 启动、异常恢复和静默数据库日志的写法照 `cmd/integration-provision/main.go`。不调用建表，不修改数据库。
  - 每步输出一行：`[通过]` 或 `[失败]`、步骤名、耗时、说明。遇到失败就停止，退出码 1。
  - 整次运行最长 10 分钟；Ctrl+C 会取消。

- [ ] **Step 4: 确认通过**

Run: `go test -mod=mod ./service/integration/ ./cmd/... && go build -mod=mod -o /dev/null ./cmd/kingdee-smoke && go run -mod=mod ./cmd/kingdee-smoke --audit; echo "exit=$?"`
Expected: 测试 `ok`；最后一条提示需要 `--write`，退出码非 0

- [ ] **Step 5: 写文档**
  - `docs/integration-joint-test.md` 在第 7 步之后新增“第 8 步：金蝶通用方法（阶段 0A）”：准备事项（设计 7.1）、三条命令（只读、写入、审核）、`example.json` 每个字段的含义、每步的预期结果，以及设计 7.2 的 6 个问题的记录表。
  - 发布包不含这个工具。文档写明在开发机编译：`GOOS=windows GOARCH=amd64 go build -mod=mod -o kingdee-smoke.exe ./cmd/kingdee-smoke`，再复制到能访问测试账套和数据库的机器。
  - 提醒：不要在正式账套使用 `--write`；Windows 中文乱码时先执行 `chcp 65001`；需要设置 `INTEGRATION_SECRET_KEY`。
  - 模块文档说明新文件和错误类别；需求记录改为“0A 已实现，待测试账套验证”。

- [ ] **Step 6: 提交**，分两个：`[server/cmd/kingdee-smoke]: Add Kingdee smoke test command`、`[docs/integration-joint-test.md]: Add Kingdee generic method checks`

---

### Task 6: 收尾检查

- [ ] **Step 1: 全量检查**

Run: `cd server && gofmt -l service cmd; go vet -mod=mod ./service/integration/... ./cmd/...; go test -mod=mod ./... ; git checkout -- go.mod`
Expected: `gofmt` 不列出本次改动的文件；测试只有 `utils/ast` 失败（已登记在 `deploy/ci/test-exclusions.txt` 的旧问题）

- [ ] **Step 2: 核对范围**

Run: `git diff --stat origin/dev...HEAD && git diff origin/dev...HEAD -- '*_test.go' | grep '^-.*require\.'`
Expected: 第二条没有输出，即没有删改现有断言；没有前端和数据库模型改动

- [ ] **Step 3: 推送并更新 PR**，说明中写明：只用模拟服务测过，设计 7.2 的 6 个问题要等测试账套。

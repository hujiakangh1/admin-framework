# 飞书审批第 2 部分：审批表单、字段换算和试算 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 在新页面“审批表单”里把飞书表单的栏位对应到金蝶字段，并用一张真实审批试算，看到将要写入金蝶的内容和缺少的资料。不写入金蝶。

**Architecture:** 新增业务包 `server/service/integration/approval`：单据预设、配置校验、字段换算、基础资料查找、试算。换算只依赖几个只读接口，第 3 部分的流程直接调用同一个 `Converter`，试算结果和正式生成的内容因此一致。前端新增一个页面，规则由后端下发，判断逻辑放在可单独测试的 `approvalForm.ts`。

**Tech Stack:** Go、GORM、testify、httptest；Vue 3、TypeScript、Element Plus、vitest

**Spec:** `docs/superpowers/specs/2026-12-25-feishu-approval-kingdee-design.md` 第 3、5、6.2、7、8、10 节

## Global Constraints

- **不写金蝶。** 本部分只用金蝶的查询接口；`Converter` 拿到的金蝶接口只有 `Query`，从类型上就不能保存。
- **不建流程，不能启用表单。** 启用开关、起始时间、`Create`、外部单号、撤销检查都属于第 3 部分。
- **缺资料、对不上时报告问题，不猜。** 一次列出全部问题，不是遇到第一个就停。
- 问题说明、错误文字、日志、操作日志里**不能有姓名、金额、银行账号**。可以有：栏位名称、员工编号、资料编码、选项文字、供应商和部门名称。
- 试算会返回表单内容：单独一个接口权限，不经过操作日志中间件，结果不保存。
- 只处理人民币；金额一律四舍五入到分，用整数计算，不用浮点数相加。
- 金蝶字段标识是**暂定值**，没有找到官方资料，要在测试账套核对。所以全部可以在页面上改，不需要发版。
- 仓库公开，测试只用虚构数据；真实的审批定义代码、栏位和组织编码不提交。
- 现有测试的断言不修改。金蝶、领星、北森、流程任务的行为不变。
- Go 命令在 `server/` 下运行并加 `-mod=mod`，运行后 `git checkout -- go.mod`。`pnpm run build` 会改写 `web/src/pathInfo.json`，构建后还原。
- 提交格式 `[File Name]: Info about commit.`，每个提交只含一件事。

## Review Focus

- 飞书的金额是浮点数，可能写成 `1.0E7` 或 `33.333333` → 换算为 `10000000.00`、`33.33`，合计按分比较，不能有浮点误差（Task 2）。
- 明细里只有一行是美元，或读不出币种 → 整张审批不能生成，并指出第几行（Task 2）。
- 明细某一行没填选填栏位，飞书可能不返回这个栏位 → 当作空；所有行都没有才算“栏位已删除”（Task 2）。
- 同一个供应商分配给多个组织，金蝶返回多行但编码相同 → 算一个，不能报“同名多条”（Task 3）。
- 试算遇到网络错误 → 显示错误，不能显示成“没有问题”或“缺少映射”（Task 3、4）。

## 对设计的补充

- **启用开关和起始时间移到第 3 部分。** 现在能启用的话，起始时间会从现在算起；等流程上线，财务这段时间手工录过的审批会被再生成一遍。
- **币种怎样判断：** 只看用到的“金额”栏位，依次读 `currency`、`ext.currency`，不是 `CNY` 就报问题。都没有时报“读不出币种”。“数字”“计算公式”栏位没有币种，视为人民币。
- **合计核对**由两个下拉框配置：主表的总金额栏位、明细的金额栏位，都选了才核对。核对的是飞书表单自己的两个数，与金蝶字段无关。
- **基础资料字段用点号写标识**，如 `FProposerID.FSTAFFNUMBER`，点号后面是金蝶用来识别资料的属性。员工按哪个属性填写还没核对，这样写不用改代码。
- **表单中的部门**先按飞书部门 ID 查映射，再按名称查映射，最后按名称在金蝶匹配。两个公司都有“行政部”时，可以按 ID 分别映射。
- **员工**除了发起人，也可以取“联系人”栏位，但必须恰好一个人。用于代他人报销。
- **“收款账户”栏位先不支持。** 飞书文档没有写它的格式。选到它或读不出币种时，问题说明里附上内容的**结构**（只有键名，没有值），用一次真实试算就能完成设计第 10 节第 5 项验证，再补代码。
- **付款部分只是一组预设。** 财务如果确认付款前已有应付单，只需去掉付款预设，其余都不用重做。
- 设计 5.2 说必填由系统规定；因为必填项也没有核对过，改为每个字段可以勾选是否必填，预设先勾好。

## 字段规则

| 类型 `kind` | 标识 | 可选来源 | 写入金蝶 |
|---|---|---|---|
| `text` 文本 | 不带点号 | 栏位、审批编号、固定值 | 字符串 |
| `date` 日期 | 不带点号 | 栏位、通过日期 | `2026-12-25`，按中国时区 |
| `amount` 金额 | 不带点号 | 栏位 | 两位小数的数字 |
| `bool` 是否 | 不带点号 | 固定值 `true`、`false` | 布尔 |
| `code` 固定编码 | 带点号 | 固定值 | `{"FNumber": "100"}` |
| `employee` 员工 | 带点号 | 发起人、栏位 | 同上，员工编号 |
| `department` 部门 | 带点号 | 发起人的部门、栏位 | 同上 |
| `expense_item` 费用项目、`supplier` 供应商 | 带点号 | 栏位 | 同上 |

各类型接受的飞书栏位 `WidgetTypes`：

| 类型 | 栏位类型 |
|---|---|
| `text` | `input` `textarea` `radio` `radioV2` `checkbox` `checkboxV2` `date` `number` `amount` `formula` `address` |
| `date` | `date` |
| `amount` | `amount` `number` `formula` |
| `employee` | `contact` |
| `department` | `department` |
| `expense_item`、`supplier` | `input` `radio` `radioV2` `checkbox` `checkboxV2` |

## 单据预设（暂定）

`*` 为必填。来源写作“栏位”的由使用者选择，写作“固定”且没有值的由使用者填写。

| 费用报销单 `ER_ExpReimbursement`，明细 `FEntity` | 标识 | 类型 | 默认来源 |
|---|---|---|---|
| 申请日期 * | `FDate` | date | 通过日期 |
| 申请人 * | `FProposerID.FSTAFFNUMBER` | employee | 发起人 |
| 申请部门 * | `FRequestDeptID.FNumber` | department | 发起人的部门 |
| 申请组织 * | `FOrgID.FNumber` | code | 固定 |
| 费用承担组织 * | `FExpenseOrgId.FNumber` | code | 固定 |
| 费用承担部门 * | `FExpenseDeptID.FNumber` | department | 发起人的部门 |
| 付款组织 * | `FPayOrgId.FNumber` | code | 固定 |
| 币别 * | `FCurrencyID.FNumber` | code | 固定 `PRE001` |
| 往来单位类型 * | `FCONTACTUNITTYPE` | text | 固定 `BD_Empinfo` |
| 往来单位 * | `FCONTACTUNIT.FNumber` | employee | 发起人 |
| 申请付款 * | `FRequestType` | text | 固定 `1` |
| 事由 * | `FCausa` | text | 栏位 |
| 明细：费用项目 * | `FExpID.FNumber` | expense_item | 栏位 |
| 明细：费用金额 * | `FExpenseAmount` | amount | 栏位 |
| 明细：申请报销金额 * | `FExpSubmitAmount` | amount | 栏位 |
| 明细：申请付款金额 * | `FReqSubmitAmount` | amount | 栏位 |
| 明细：备注 | `FRemark` | text | 不填 |

| 付款申请单 `CN_PAYAPPLY`，明细 `FPAYAPPLYENTRY` | 标识 | 类型 | 默认来源 |
|---|---|---|---|
| 单据类型 * | `FBILLTYPEID.FNumber` | code | 固定 |
| 业务日期 * | `FDATE` | date | 通过日期 |
| 往来单位类型 * | `FCONTACTUNITTYPE` | text | 固定 `BD_Supplier` |
| 往来单位 * | `FCONTACTUNIT.FNumber` | supplier | 栏位 |
| 收款单位类型 * | `FRECTUNITTYPE` | text | 固定 `BD_Supplier` |
| 收款单位 * | `FRECTUNIT.FNumber` | supplier | 栏位 |
| 币别 * | `FCURRENCYID.FNumber` | code | 固定 `PRE001` |
| 付款组织 * | `FPAYORGID.FNumber` | code | 固定 |
| 结算组织 * | `FSETTLEORGID.FNumber` | code | 固定 |
| 明细：结算方式 * | `FSETTLETYPEID.FNumber` | code | 固定 |
| 明细：付款用途 * | `FPAYPURPOSEID.FNumber` | code | 固定 |
| 明细：申请付款金额 * | `FAPPLYAMOUNTFOR` | amount | 栏位 |
| 明细：对方银行账号 | `FEACHBANKACCOUNT` | text | 不填 |
| 明细：对方账户名称 | `FEACHCCOUNTNAME` | text | 不填 |
| 明细：对方开户行 | `FEACHBANKNAME` | text | 不填 |
| 明细：备注 | `FDescription` | text | 不填 |

付款用途选“付款”时，页面提示：单据类型不能用“费用报销申请”。

## 文件

| 文件 | 职责 |
|---|---|
| `server/model/integration/hub_approval_form.go`、`kingdee_lingxing_constants.go` | 表 `hub_approval_forms`、三个映射类型 |
| `server/service/integration/approval/documents.go` | 单据预设、来源和栏位类型规则 |
| `server/service/integration/approval/form.go` | 配置结构、校验、保存和列表 |
| `server/service/integration/approval/widgets.go` | 读取飞书栏位的值 |
| `server/service/integration/approval/convert.go` | 审批内容 → 金蝶单据内容和问题清单 |
| `server/service/integration/approval/basedata.go` | 映射、名称匹配、任岗部门 |
| `server/service/integration/approval/trial.go` | 最近的审批、试算 |
| `server/api/v1/integration/approval.go`、`router/integration/approval.go`、`provision.go` | 接口、权限、菜单 |
| `web/src/types/integrationApproval.ts`、`web/src/api/integrationApproval.ts` | 类型和请求 |
| `web/src/view/integration/approvals/*` | 页面、弹窗、试算、判断逻辑 |

---

### Task 1: 表单配置的保存和校验

**Files:**
- Create: `server/model/integration/hub_approval_form.go`、`server/service/integration/approval/documents.go`、`form.go`
- Modify: `server/model/integration/kingdee_lingxing_constants.go`、`server/initialize/gorm_biz.go`
- Test: `server/service/integration/approval/form_test.go`

**Interfaces:**
- Produces:

```go
// model/integration
const (
	MappingTypeExpenseItem = "expense_item"
	MappingTypeSupplier    = "supplier"
	MappingTypeDepartment  = "department"
)
type HubApprovalForm struct { // 表 hub_approval_forms
	HubModel
	Purpose      string // size:32
	ApprovalCode string // size:64，唯一索引
	Name         string // size:255
	Config       string `json:"-"` // JSON，size:16777215
	UpdatedBy    uint
}

// service/integration/approval
type Document struct { // 一种单据的预设，下发给页面
	Purpose, Title string // "expense" 报销 → 费用报销单；"payment" 付款 → 付款申请单
	Form, EntryKey string
	Fields         []Field
}
func Documents() []Document
var WidgetTypes map[string][]string // 见“字段规则”

type Config struct {
	EntryKey     string            `json:"entryKey"`
	DetailWidget string            `json:"detailWidget"` // 空：没有明细表，用主表生成一行
	TotalWidget  string            `json:"totalWidget"`
	DetailAmount string            `json:"detailAmount"`
	Fields       []Field           `json:"fields"`
	WidgetNames  map[string]string `json:"widgetNames"` // 栏位 ID → 名称，只用于提示
}
type Field struct {
	Key      string `json:"key"`
	Title    string `json:"title"`
	Kind     string `json:"kind"`
	Entry    bool   `json:"entry"`
	Required bool   `json:"required"`
	Source   string `json:"source"` // "" 不填、widget、approval、applicant_department、fixed
	Value    string `json:"value"`  // 栏位 ID、applicant / serial / end_date、固定值
}
func (c Config) Validate() error // 结构错误，文字是中文，带字段名

type Form struct {
	integrationModel.HubApprovalForm
	Config Config `json:"config"`
}
var ErrInvalidForm = errors.New("审批表单不正确")
func SaveForm(db *gorm.DB, form Form, operatorID uint) (Form, error) // ID 为 0 时新增
func ListForms(db *gorm.DB) ([]Form, error)                          // 按 ID 升序，没有时返回空数组
```

- [ ] **Step 1: 写测试**

```go
func TestDocumentsAreValid(t *testing.T) // 两个预设各自作为 Config 时 Validate 通过；标识、必填、默认来源与“单据预设”两张表逐行相同
func TestConfigValidate(t *testing.T) {
	// 从报销预设改一处，每行期望的错误都包含字段名：
	// 标识 "Date"、"F-Date"                         → 标识不正确
	// text 的标识带点号；employee 的标识不带点号    → 标识与类型不符
	// 同一层里 FCausa 出现两次、"fcausa" 与 "FCausa"、"FOrgID.FNumber" 与 "FOrgID.FName" → 重复
	// 表头和明细各有一个 FRemark                    → 允许
	// 标识 FID、FBillNo（不分大小写）               → 不能填写
	// kind、source 不在规则表中；bool 的固定值是 "yes"；approval 的 Value 与类型不符 → 错误
	// source 为空但 Value 有值；EntryKey 不正确；没有任何明细字段 → 错误
	// 必填字段没有选来源或没有填值 → 允许保存（试算时报告）
	// 只选了 TotalWidget 没选 DetailAmount → 允许，不核对
}
func TestSaveForm(t *testing.T) {
	// 新增后 ListForms 能读回完全相同的 Config，UpdatedBy 正确；再保存同一 ID 会更新
	// 审批定义代码去掉首尾空格；为空、超过 64 字、含空白或 "/" → ErrInvalidForm
	// 代码与另一张表单相同 → ErrInvalidForm，文字“这个审批定义代码已经配置过”；ID 不存在 → gorm.ErrRecordNotFound
	// Purpose 不是 expense、payment → ErrInvalidForm
}
func TestNoApprovalForms(t *testing.T) // ListForms 返回长度为 0 的非 nil 切片
```

- [ ] **Step 2: 运行，确认失败**：`go test -mod=mod ./service/integration/approval/`，Expected: 编译失败，包不存在
- [ ] **Step 3: 实现。** 标识用 `transport.ValidFieldKey` 逐段检查；表加入 `bizModels()`
- [ ] **Step 4: 运行，确认通过**：`go test -mod=mod ./service/integration/approval/ ./initialize/`，Expected: ok
- [ ] **Step 5: 提交** `[server/service/integration/approval/form.go]: Store and validate approval forms`

---

### Task 2: 把审批内容换算成金蝶单据

**Files:**
- Create: `server/service/integration/approval/widgets.go`、`convert.go`
- Modify: `server/service/integration/connectors/feishu/types.go`（`Widget` 增加 `Currency string`，标签 `json:"currency"`）
- Test: `server/service/integration/approval/convert_test.go`

**Interfaces:**
- Consumes: Task 1 的 `Config`；`feishu.Instance`、`feishu.Widget`
- Produces:

```go
type Problem struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}
// Code 的取值：not_configured、field_changed、value_missing、value_invalid、currency、
// total_mismatch、employee_missing、department_missing、mapping_missing、target_repeated

type Line struct { // 给人看的一行
	Row   int    `json:"row"` // 0 是表头，从 1 起是明细
	Key   string `json:"key"`
	Title string `json:"title"`
	Value string `json:"value"` // 写入金蝶的值
	From  string `json:"from"`  // 基础资料在飞书里的文字，其他为空
}
type Result struct {
	Model    map[string]any // 金蝶 Save 的 Model，不含外部单号
	Lines    []Line
	Problems []Problem // 有问题时 Model 不能使用
}

// BaseData 由 Task 3 实现。problem 不为 nil 表示要人处理；err 表示这次没查成。
type BaseData interface {
	Employee(ctx context.Context, openID string) (code string, problem *Problem, err error)
	PostedDepartment(ctx context.Context, employeeCode string) (code string, problem *Problem, err error)
	Department(ctx context.Context, openDepartmentID string) (code, name string, problem *Problem, err error)
	Named(ctx context.Context, kind, name string) (code string, problem *Problem, err error) // expense_item、supplier
}
func Convert(ctx context.Context, config Config, instance feishu.Instance, data BaseData) (Result, error)
```

- [ ] **Step 1: 写测试**，`BaseData` 用内存假实现

```go
func TestConvertExpense(t *testing.T) {
	// 主表：事由、总金额 300.5；明细两行：差旅费 100、招待费 200.50；预设填好组织
	// Model 等于：
	// {"FDate":"2026-12-25","FProposerID":{"FSTAFFNUMBER":"E001"},"FRequestDeptID":{"FNumber":"D01"},…,
	//  "FEntity":[{"FExpID":{"FNumber":"6601"},"FExpenseAmount":100.00,…},{…200.50…}]}
	// 序列化后金额是 100.00、200.50（json.Number），Problems 为空
	// Lines 按表头、第 1 行、第 2 行排列；费用项目一行 Value "6601"、From "差旅费"
}
func TestConvertWithoutADetailTable(t *testing.T) // DetailWidget 为空 → FEntity 恰好一行，取主表栏位
func TestConvertAmounts(t *testing.T) {
	// 1234.5678→1234.57  "88"→88.00  1.0E7→10000000.00  33.335→33.34  -5→-5.00  0→0.00
	// "abc"、{}、1e400 → value_invalid，说明里没有原值
}
func TestConvertDates(t *testing.T) // 2019-10-01T20:00:00Z → 2019-10-02；"昨天" → value_invalid
func TestConvertTexts(t *testing.T) // 多选用“、”连接；日期、金额、数字栏位可以当文本；首尾空格去掉
func TestConvertCurrency(t *testing.T) {
	// currency "CNY"、ext {"currency":"CNY"}、ext 是 JSON 字符串 "{\"currency\":\"CNY\"}" → 通过
	// 明细第 2 行 "USD" → currency，说明“第 2 行‘金额’不是人民币（USD）”
	// 都没有 → currency，说明以“读不出币种”开头，并含结构“{capitalValue,isCapital}”，不含任何值
	// number、formula 栏位 → 不检查；没有用到的外币栏位 → 不检查
}
func TestConvertChecksTheTotal(t *testing.T) {
	// 0.1 三行，总金额 0.3 → 通过；总金额 0.31 → total_mismatch，说明里没有金额
	// 只选了一个核对栏位 → 不核对；核对栏位不是人民币 → currency
}
func TestConvertEmptyValues(t *testing.T) {
	// 必填为空（null、""、[]、没有 value）→ value_missing，带栏位名称和行号；选填为空 → Model 里没有这个键
	// 必填没有选来源 → not_configured；明细表一行都没有 → value_missing
	// EndedAt 为零值、SerialNumber 为空时按空处理
}
func TestConvertChangedForm(t *testing.T) {
	// 主表栏位不存在 → field_changed，说明里是 WidgetNames 的名称，没有名称时用 ID
	// 明细某一行缺这个栏位 → 当作空；所有行都缺 → field_changed，只报一次
	// 栏位类型变成不接受的类型 → field_changed；类型 account → field_changed，说明附结构，不含值
}
func TestConvertPeople(t *testing.T) {
	// contact 恰好一个 open_id → Employee；零个 → 按空处理；两个 → value_invalid
	// expense_item 的多选栏位选了两个 → value_invalid
	// PostedDepartment 用发起人的员工编号；员工没有编号时只报 employee_missing，不再查部门
}
func TestConvertReportsEverything(t *testing.T) // 同时缺映射、缺必填、外币 → Problems 里都有；同一个缺少的映射用在两行只报一次
func TestConvertStopsOnAFailedLookup(t *testing.T) // BaseData 返回 err → Convert 返回这个 err，ClassOf 不变，Result 为空
func TestProblemsHoldNoPrivateData(t *testing.T) // 用含姓名、金额、账号标记的审批触发上面每种问题，标记都不出现
```

- [ ] **Step 2: 运行，确认失败**：`go test -mod=mod ./service/integration/approval/`，Expected: 编译失败，`undefined: Convert`
- [ ] **Step 3: 实现。** 金额先用 `^-?\d{1,15}(\.\d{1,20})?([eE][+-]?\d{1,2})?$` 检查文字，再用 `big.Rat` 乘 100，四舍五入（远离零）成整数分。结构说明用一个函数 `shape(raw) string`，对象返回排序后的键名，数组取第一个元素，其他返回类型名
- [ ] **Step 4: 运行，确认通过**：`go test -mod=mod -race ./service/integration/approval/ ./service/integration/connectors/feishu/`，Expected: ok
- [ ] **Step 5: 提交** `[server/service/integration/approval/convert.go]: Convert an approval to a Kingdee document`

---

### Task 3: 查找基础资料

**Files:**
- Create: `server/service/integration/approval/basedata.go`
- Test: `server/service/integration/approval/basedata_test.go`

**Interfaces:**
- Consumes: Task 2 的 `BaseData`、`Problem`；`hr.Querier`、`hr.Load`、`hr.DefaultFields()`；`KingdeeLingxingMappingService.FindRequiredMapping`
- Produces:

```go
type Directory interface { // *feishu.HTTPClient
	EmployeeNumber(ctx context.Context, openID string) (string, error)
	DepartmentName(ctx context.Context, departmentID string) (string, error)
}
func NewBaseData(db *gorm.DB, directory Directory, kingdee hr.Querier) BaseData
```

同一个 `BaseData` 只用于一张审批，查过的结果记在内存里，明细多行不重复查询。

| 资料 | 金蝶表单、主键 | 匹配 |
|---|---|---|
| 费用项目 | `BD_Expense`、`FEXPID` | `FNumber`、`FName` |
| 供应商 | `BD_Supplier`、`FSupplierId` | 同上 |
| 部门 | `hr.DefaultFields().Department` | 同上 |
| 任岗 | `hr.DefaultFields().Assignment` | `FEmpInfoId.FNumber` = 员工编号（暂定） |

- [ ] **Step 1: 写测试**，金蝶用实现 `Query` 的假对象，数据库用 SQLite

```go
func TestNamedUsesTheMappingFirst(t *testing.T) // 有启用的映射 → 返回目标编码，不查金蝶；映射停用 → 查金蝶
func TestNamedMatchesTheExactName(t *testing.T) {
	// 过滤条件恰好是 FName = '差旅''费'（引号转义）
	// 一个已审核、未禁用 → 返回编码；两行编码相同（分配给两个组织）→ 返回编码
	// 只有未审核或已禁用的、只是大小写不同的（abc / ABC）→ mapping_missing
	// 两个不同编码 → target_repeated，说明列出两个编码
	// mapping_missing 的说明：“请在‘基础资料映射’中新增：类型 费用项目，来源系统 飞书，来源编码 差旅费”
}
func TestDepartmentFromTheForm(t *testing.T) {
	// 按部门 ID 有映射 → 用它，不取名称；按名称有映射 → 用它；都没有 → 按名称匹配
	// 找不到 → 说明里同时有部门名称和 ID；DepartmentName 返回 connection 错误 → 原样返回
}
func TestEmployee(t *testing.T) // 有工号 → 返回工号；空 → employee_missing，说明“飞书里没有填写工号，或应用没有 contact:user.employee_number:read 权限”；员工不在通讯录权限范围（rejected）→ employee_missing，保留错误码
func TestPostedDepartment(t *testing.T) {
	// 一个启用的任岗 → 部门编码；两个任岗同一部门 → 该部门
	// 没有、只有停用的 → department_missing；两个不同部门 → department_missing，列出两个编码
}
func TestLookupsAreRememberedAndFailuresAreNot(t *testing.T) // 同一名称查两次只发一次请求；第一次网络错误后再查会重新请求
func TestLookupErrorsKeepTheirClass(t *testing.T) // 金蝶 connection、transient 错误原样返回，不变成 mapping_missing
```

- [ ] **Step 2: 运行，确认失败**：Expected: 编译失败，`undefined: NewBaseData`
- [ ] **Step 3: 实现。** 名称在本地再比较一次，因为金蝶数据库通常不分大小写
- [ ] **Step 4: 运行，确认通过**：`go test -mod=mod -race ./service/integration/...`，Expected: 全部 ok
- [ ] **Step 5: 提交** `[server/service/integration/approval/basedata.go]: Look up employees, departments and named base data`

---

### Task 4: 试算、接口、权限和菜单

**Files:**
- Create: `server/service/integration/approval/trial.go`、`server/api/v1/integration/approval.go`、`server/router/integration/approval.go`、`server/model/integration/request/approval.go`
- Modify: `server/api/v1/integration/enter.go`、`server/router/integration/enter.go`、`server/initialize/router_biz.go`、`server/service/integration/provision.go`、`server/router/integration/routes_test.go`（登记新路由）、`server/docs/*`
- Test: `server/service/integration/approval/trial_test.go`、`server/api/v1/integration/approval_test.go`、`server/service/integration/provision_test.go`

**Interfaces:**
- Produces:

```go
type Recent struct {
	InstanceCode string     `json:"instanceCode"`
	SerialNumber string     `json:"serialNumber"`
	EndedAt      *time.Time `json:"endedAt"` // 飞书没给时为 null
}
func RecentApprovals(ctx context.Context, client *feishu.HTTPClient, approvalCode string, now time.Time) ([]Recent, error) // 90 天内，完成时间从新到旧，最多 10 张

type Trial struct {
	SerialNumber string    `json:"serialNumber"`
	Lines        []Line    `json:"lines"`
	Problems     []Problem `json:"problems"`
}
func RunTrial(ctx context.Context, db *gorm.DB, approvalCode string, config Config, instanceCode string) (Trial, error)
```

| 方法和路径（前缀 `/integration/approval`） | 说明 | 操作日志 |
|---|---|---|
| `GET /formList` | `{list, documents, widgetTypes}` | 否 |
| `POST /form` | 保存审批表单，带 ID 时为编辑 | 是 |
| `GET /definition?approvalCode=` | 读取飞书表单栏位：`{name, active, fields}` | 否 |
| `GET /recent?approvalCode=` | 最近 10 张已通过的审批，只有编号和时间 | 否 |
| `POST /trial` | 试算，正文 `{approvalCode, instanceCode, config}`，用页面上未保存的配置 | **否** |

菜单：`integrationApprovals`，路径 `approvals`，组件 `view/integration/approvals/index.vue`，标题“审批表单”，图标 `document-checked`，排序 5。

- [ ] **Step 1: 写测试**。接口测试用已保存的飞书、金蝶连接指向 `httptest` 服务器，走完整链路

```go
func TestRecentApprovals(t *testing.T)  // 12 张 → 返回最新 10 张；没有完成时间的排最后，endedAt 为 null；查询跨度 90 天
func TestTrialEndToEnd(t *testing.T) {
	// 假飞书 + 假金蝶 → lines、problems 与 Convert 的结果一致；lines 和 problems 为空时是 [] 不是 null
	// 假金蝶收到的请求只有登录和 ExecuteBillQuery，没有 Save
}
func TestTrialRefusals(t *testing.T) {
	// 审批不属于这个审批定义 → “这张审批不属于所选表单”；状态不是 APPROVED 或已撤销 → “只能用已通过的审批试算”
	// 配置结构错误 → 校验文字；没有默认飞书或金蝶连接 → 说明是哪个系统
	// 飞书 1390002 → “读取飞书失败：…code 1390002…”；金蝶超时 → “查询金蝶失败：…”，data 里没有 lines
}
func TestApprovalFormAPI(t *testing.T)   // 保存、编辑、列表；UpdatedBy 是登录用户；ErrInvalidForm 显示原文，数据库错误只显示“保存失败”
func TestDefinitionAPI(t *testing.T)     // 返回栏位树；代码为空 → 参数错误
func TestTrialIsNotRecorded(t *testing.T) // 试算和读取表单后 sys_operation_records 为 0 行；保存表单为 1 行
```

  `TestIntegrationAPIsMatchRegisteredRoutes` 加上新路由后应保持通过；再加 `TestUpgradeAddsApprovalAccess`：旧部署执行 `Apply` 后多 5 个接口、5 条权限和“审批表单”菜单，其他角色的权限不变。

- [ ] **Step 2: 运行，确认失败**：`go test -mod=mod ./service/integration/... ./api/v1/integration/ ./router/integration/`，Expected: 编译失败
- [ ] **Step 3: 实现。** 试算自己建飞书和金蝶客户端（`integration.NewFeishuClient(db, 0)`、`NewKingdeeClient(db, 0)`），用请求的 `context`，关掉页面就停止
- [ ] **Step 4: 运行，确认通过**：同 Step 2，加 `./initialize/`，Expected: 全部 ok
- [ ] **Step 5: 重新生成 Swagger**

Run: `go run -mod=mod github.com/swaggo/swag/cmd/swag@v1.16.4 init && git checkout -- go.mod && git diff -- docs/swagger.json | grep '^-[^-]'`
Expected: 没有输出（只新增，没有删除）

- [ ] **Step 6: 提交**，分三个：`[server/service/integration/approval/trial.go]: Try an approval without writing to Kingdee`、`[server/api/v1/integration/approval.go]: Serve approval forms and trials`（含路由、权限、菜单）、`[server/docs]: Regenerate Swagger for approval forms`

---

### Task 5: 前端类型、请求和判断逻辑

**Files:**
- Create: `web/src/types/integrationApproval.ts`、`web/src/api/integrationApproval.ts`、`web/src/view/integration/approvals/approvalForm.ts`
- Modify: `web/src/view/integration/labels.ts`（映射类型加“费用项目”“供应商”“部门”）、`web/src/view/integration/mappings/index.vue`（新建时选“飞书”，类型默认为“费用项目”；说明文字加上飞书）
- Test: `web/src/view/integration/approvals/approvalForm.test.ts`、`labels.test.ts`

**Interfaces:**
- Consumes: Task 4 的接口和 JSON 字段
- Produces:

```ts
export const newForm = (document: ApprovalDocument): ApprovalFormDraft
export const sourceOptions = (kind: FieldKind): { value: FieldSource; label: string }[] // 总是含“不填”
export const widgetOptions = (field: ConfigField, detailWidget: string, widgets: Widget[], types: Record<string, string[]>): Widget[]
export const detailOptions = (widgets: Widget[]): Widget[]        // fieldList
export const removedWidgets = (config: ApprovalConfig, widgets: Widget[]): string[] // 已配置但表单里没有的栏位名称
export const missingFields = (config: ApprovalConfig): string[]   // 必填但没有配置的字段名称
export const toPayload = (form: ApprovalFormDraft, widgets: Widget[]): SaveApprovalForm // 去空格，补 widgetNames
export const changeDetail = (config: ApprovalConfig, detailWidget: string): ApprovalConfig // 清掉失效的明细栏位
```

- [ ] **Step 1: 写测试**

```ts
// newForm：字段是预设的深拷贝，改动不影响 document；entryKey 正确
// sourceOptions：text 有 不填/栏位/审批编号/固定值；amount 只有 不填/栏位；bool、code 只有 不填/固定值；department 有“发起人的部门”
// widgetOptions：表头字段只列主表栏位；明细字段列明细表的列，加上主表栏位；没有选明细表时只列主表；按 widgetTypes 过滤
// removedWidgets：主表、明细、合计核对用到的都检查；没读取过表单（widgets 为空）时返回 []
// missingFields：必填且来源为空、或来源不是“发起人的部门”但没有值 → 列出名称；选填的不列
// toPayload：标识和固定值去掉首尾空格；widgetNames 只含用到的栏位；没读取过表单时保留原来的名称
// changeDetail：换明细表后，指向旧列的明细字段和 detailAmount 清空，指向主表的保留
// labels：mappingTypeLabel('expense_item') 为“费用项目”
```

- [ ] **Step 2: 运行，确认失败**：`pnpm exec vitest run src/view/integration`，Expected: 找不到 `approvalForm`
- [ ] **Step 3: 实现**
- [ ] **Step 4: 运行，确认通过**：`pnpm exec vitest run src/view/integration && pnpm run typecheck`，Expected: 全部通过
- [ ] **Step 5: 提交** `[web/src/view/integration/approvals/approvalForm.ts]: Decide what an approval form can use`

明细字段可以选主表栏位，是因为有的表单把费用类型放在主表、只在明细里填金额；这时每一行写同一个值。

---

### Task 6: 审批表单页面

**Files:**
- Create: `web/src/view/integration/approvals/index.vue`、`FormDialog.vue`、`TrialPanel.vue`

**Interfaces:**
- Consumes: Task 5 的全部函数和请求

- [ ] **Step 1: 列表 `index.vue`。** 列：表单名称、用途、审批定义代码、更新时间、编辑。说明文字：“把飞书审批表单的栏位对应到金蝶单据。现在只能配置和试算，还不会自动生成单据。”空表时提示先在“连接配置”里建好飞书连接。加载失败显示重试提示，写法与 `mappings/index.vue` 相同
- [ ] **Step 2: 弹窗 `FormDialog.vue`**，宽 960px，布局按设计 6.2，差别只有：没有起始时间；每行多一个“必填”勾选；合计核对两个下拉框放在明细标题下面
  - 切换用途时，已改过内容要先确认，再换成另一种预设；编辑已有表单时不能切换
  - “读取表单”后显示名称；表单在飞书已停用时给出提示；`removedWidgets` 不为空时用警告列出
  - 没有读取表单时，已配置的栏位按 `widgetNames` 显示名称，不显示一串 ID
  - 保存不要求必填项都配置好，但用提示列出 `missingFields`
  - 审批定义代码旁的说明：“在飞书审批管理后台打开该审批的编辑页，网址中 `definitionCode=` 后面的一段”（与飞书文档的说明一致）
- [ ] **Step 3: 试算 `TrialPanel.vue`**，在弹窗下方展开：选择审批（编号 + 通过时间）→ “试算”
  - 有问题：先列问题，标题“有 N 处要处理”；没有问题：“可以生成”
  - 表格列：位置（表头、第 1 行…）、金蝶字段、写入的值、飞书内容
  - 改动配置后，上一次的结果标为“配置已改动，请重新试算”；关闭弹窗即清除；晚返回的旧结果不能覆盖新结果
- [ ] **Step 4: 检查**：`pnpm run lint && pnpm run typecheck && pnpm run test:unit && pnpm run build`，Expected: 0 个错误，全部通过；还原 `pathInfo.json`
- [ ] **Step 5: 在浏览器里走一遍**（Playwright，接口用虚构数据）：新建 → 读取表单 → 配置 → 试算有问题 → 改配置 → 试算通过 → 保存 → 再打开内容一致；切换用途的确认；1280 宽度下弹窗不溢出。截图发给用户
- [ ] **Step 6: 提交** `[web/src/view/integration/approvals/index.vue]: Configure and try approval forms`

---

### Task 7: 文档和收尾检查

**Files:**
- Modify: `aiDoc/modules/feishu-approval.md`、`docs/integration-connections.md`、`aiDoc/memory/business/2026-12-25-feishu-approval-kingdee.md`、`demand-index.md`、`docs/superpowers/specs/2026-12-25-feishu-approval-kingdee-design.md`
- Create: `aiDoc/frontend-backend/feishu-approval-contract.md`

- [ ] **Step 1: 写文档**
  - `feishu-approval.md`：第 2 部分改为“已完成”；包的结构、字段规则、问题代码表、怎样加一种栏位类型；第 3 部分要接着做的事（启用、起始时间、`EndedAt` 为零值）
  - `integration-connections.md`“飞书”一节：怎样配置表单和试算；三种新映射怎样填；升级后只有超级管理员有菜单，其他角色要授权；**有“试算”权限的人能看到审批内容**
  - 接口契约：5 个接口的参数和返回
  - 设计文档第 6.2、9 节注明“对设计的补充”中的调整，并在第 10 节加一项验证：按条件隐藏的栏位，审批内容里是否还会返回（影响 `field_changed`）
- [ ] **Step 2: 全部检查**
  - `gofmt -l service api router model initialize`，Expected: 没有输出
  - `go vet -mod=mod ./service/integration/... ./api/v1/integration/... ./router/integration/...`，Expected: 没有输出
  - `go test -mod=mod ./...`，Expected: 只有 `utils/ast` 的 `TestPluginGenModel_Injection` 失败（`dev` 上原有，已列在 `deploy/ci/test-exclusions.txt`）
  - `git diff origin/dev | grep -nEi "cli_[a-z0-9]{8,}|BEGIN .*KEY"`，Expected: 没有输出；再逐个看新增的编码都是虚构的
- [ ] **Step 3: 提交** `[aiDoc/modules/feishu-approval.md]: Describe approval forms and trials`

## 合并后要做的验证（需要真实飞书和金蝶测试账套）

在“审批表单”页面完成，不用写代码：

1. 读取报销、付款两张真实表单，明细表的列都能列出（设计第 10 节第 8 项）。
2. 各试算一张人民币审批，币种能读出来；付款表单有“收款账户”时，把问题说明里的结构发给开发（第 5 项）。
3. 试算一张发起人已离职的审批（第 7 项）。
4. 在金蝶 WebAPI 文档页面核对两张预设表的标识和必填项，直接在页面上改正（第 1 项）。

## 实施时的调整

- 没有新建 `model/integration/request/approval.go`：请求直接用 `approval.Form` 和 `approval.TrialRequest`，否则包会循环引用。保存时只取用途、代码、名称和配置。
- `feishu.Widget.Currency` 保留原始 JSON。文档没有写它的格式，定成字符串的话，遇到别的格式会读不出整张表单。
- 飞书拒绝提供某个部门的名称时，报“缺少映射”，不当成连接错误。
- 金蝶明细标识也能在页面上改；文本字段可以选“收款账户”栏位，只用于试算时查看它的结构。
- **审查后增加：**
  - 选了明细表时，明细里的金额只能取明细表的列（`amount_repeated`）。取主表的总金额会让每一行都写入整张审批的金额，合计核对也发现不了。
  - 数字栏位写进文本字段时最多 15 位，否则银行账号末尾几位可能变掉。
  - 没有类型的栏位不能使用，否则会跳过币种检查。
  - 试算失败时清掉上一次的结果；保存完成前弹窗不能关闭。
- 基础资料映射在 MySQL 上不区分大小写，保持不变：唯一索引也不区分，严格比较会让“abc”既找不到映射，又因为已有“ABC”而加不进去。
- `gofmt -l` 会列出 `service/system` 等目录里 `dev` 上原有的 10 个文件，没有改动；这次新增和修改的 Go 文件都已格式化。

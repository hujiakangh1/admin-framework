# 飞书审批第 3 部分：自动生成金蝶单据 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 飞书报销、付款审批通过后，约 10 分钟内在金蝶自动出现一张已保存、未提交的单据；同一张审批不会重复建单，对不上的转人工。

**Architecture:** 在 `server/service/integration/approval` 里增加两个流程 `feishu_expense`、`feishu_payment`，跑在现有的流程任务通用层上。拉取时逐张表单查询近 90 天已通过的审批并检查撤销；执行时只有一步：现取审批内容 → 用第 2 部分的 `Convert` 换算 → 用现有的 `Create` 保存。流程默认关闭，表单默认停用。

**Tech Stack:** Go、GORM、testify、httptest；Vue 3、TypeScript、Element Plus、vitest

**Spec:** `docs/superpowers/specs/2026-12-25-feishu-approval-kingdee-design.md` 第 3–9 节；现状见 `aiDoc/modules/feishu-approval.md`、`aiDoc/modules/integration-hub.md`

## Global Constraints

- **只保存，不提交、不审核、不修改、不删除金蝶单据。** 流程代码里只能出现 `Create`、`FindByExternalNo` 和查询。
- **换算只用第 2 部分的 `Convert`**，不另写一份，保证试算和正式生成一致。
- **宁可少生成一张，也不生成一张错的。** 拿不准时转人工。
- 外部单号就是任务的业务键：`审批编号_审批实例ID`。没有审批编号时只用实例 ID。一旦用过就不再变。
- 任务、日志、错误提示里不能有姓名、金额、银行账号。可以有：审批编号、实例 ID、金蝶单号、表单名称、栏位名称、资料编码。
- 流程名和步骤名会存库，上线后不能改：`feishu_expense`、`feishu_payment`，步骤 `create`。
- 两个流程和所有表单默认关闭；升级后不会自己开始生成单据。
- 仓库公开，测试只用虚构数据。现有测试的断言不修改；金蝶、领星、北森和已有流程的行为不变。
- Go 命令在 `server/` 下运行并加 `-mod=mod`，运行后 `git checkout -- go.mod`。`pnpm run build` 会改写 `web/src/pathInfo.json`，构建后还原。
- 提交格式 `[File Name]: Info about commit.`，每个提交只含一件事。

## Review Focus

- 飞书的“撤销”和“修改”会各产生一张新审批，它们也可能是“已通过” → 撤销申请不生成单据；修改后的审批转人工，不能再建一张（Task 4）。
- 财务在金蝶删掉一张生成的单据 → 之后每次拉取都不会把它重新生成出来（Task 5）。
- 保存超时，或保存成功但进程在记录之前中断 → 金蝶仍只有一张（Task 4）。
- 列表说“已通过”，详情却还是“审批中”（飞书有延迟） → 等待后再看，不能当成“不用处理”而漏掉（Task 4）。
- 一张表单读取失败 → 其他表单照常处理；失败的那张不能因为“没查到”而被当成撤销（Task 5）。

## 对设计的补充

写计划时重新核对了飞书文档和通用层代码，有七处要补充：

1. **撤销申请和修改后的审批。** 飞书审批详情里有 `reverted_instance_code`（撤销的原实例）和 `modified_instance_code`（修改的原实例），说明撤销、修改本身也是审批实例。文档没有写它们会不会出现在“已通过”的列表里。会出现的话，按原设计会给同一笔报销再建一张单据，付两次钱。所以：撤销申请直接跳过；修改后的审批转人工。
2. **新增一张表 `hub_approval_items`**，记录每张处理过的审批属于哪张表单、何时发起、版本和业务键。原设计想从旧任务里读，但任务成功后通用层会清掉来源数据，读不到。原设计给通用层加的“返回处理过的业务键”方法因此不需要了。
3. **撤销检查按发起时间算 90 天**，不按通过时间。飞书列表按发起时间查询，按通过时间算会把很多早发起、晚通过的审批误当成“没查到”，每次都要逐张读取。
4. **撤销后以金蝶为准。** 用外部单号在金蝶查：有单据就转人工；没有就结束，并写明原因。财务删掉单据后点“重试”也能结束，不一定要点“忽略”。
5. **起始时间在执行时再核对一次。** 把起始时间改晚后，还没处理的旧审批转人工，不再生成。
6. **启用过的表单不能改用途和审批定义代码。** 改用途会让同一张审批在两个流程里各生成一张单据。
7. **任务详情里写明为什么没有生成单据。** 任务显示“成功”却没有单据，会让人以为出错了。

**已知限制：** 已成功的审批不能重新生成。单据做错时，财务在金蝶里直接改，或删掉后手工录入。

## 开工条件

设计第 10 节要求先用真实飞书和金蝶核对 9 项再开工，目前还没有收到结果。这份计划建议**先开发，核对完再启用**：

- 第 1、3、4 项（金蝶标识、必填、付款金额）只影响页面上的配置，不改代码。
- 第 5、6、9 项（币种和收款账户格式、撤销标记、没填的栏位）如果和预期不同，改动都在第 2 部分的换算或本计划的一个判断里。
- 流程和表单都默认关闭，合并后不会生成单据。

核对步骤写进 `docs/integration-joint-test.md` 第 10 步（Task 7），**没有全部通过之前不要开启流程**。

## 文件

| 文件 | 职责 |
|---|---|
| `server/service/integration/connectors/transport/config.go`、`kingdee/session.go` | 金蝶连接的 `approvalNoField` |
| `server/service/integration/connectors/feishu/types.go`、`query.go` | 发起时间、撤销和修改的原实例 |
| `server/service/integration/hub/connections.go`、`exec.go`、`poll.go`、`runner.go` | `Feishu()`、`DB()`、`Note()` |
| `server/model/integration/hub_approval_form.go`、`hub_approval_item.go` | 启用开关和起始时间；处理过的审批 |
| `server/service/integration/approval/form.go` | 启用、停用和修改限制 |
| `server/service/integration/approval/flow.go` | 两个流程和“生成单据”一步 |
| `server/service/integration/approval/poll.go` | 拉取和撤销检查 |
| `server/service/integration/flows/flows.go` | 登记流程 |
| `server/api/v1/integration/approval.go`、`router/integration/approval.go`、`provision.go` | 启用接口和权限 |
| `web/src/view/integration/approvals/index.vue`、`EnableDialog.vue`，`connections/*`，`hub/hubView.ts` | 页面 |

---

### Task 1: 金蝶连接的“飞书审批编号字段”

**Files:**
- Modify: `server/service/integration/connectors/transport/config.go`、`server/service/integration/connectors/kingdee/session.go`、`web/src/view/integration/connections/connectionForm.ts`、`ConnectionDialog.vue`、`docs/integration-connections.md`、`aiDoc/frontend-backend/kingdee-lingxing-sync-contract.md`
- Test: `config_test.go`、`session_test.go`、`connectionForm.test.ts`

**Interfaces:**
- Produces: `AuthOptions.ApprovalNoField string`（`json:"approvalNoField,omitempty"`，只有金蝶可用）；`func (c *kingdee.HTTPClient) ApprovalNoField() (string, error)`

- [ ] **Step 1: 写测试**，照 `BeisenIDField` 的三组测试

```go
func TestParseOptionsApprovalNoField(t *testing.T) {
	// kingdee "F_ABC_FeishuNo" → 读回；"x"、"F-1" → "approvalNoField must start with F and contain only letters, digits and underscores"
	// lingxing、beisen、feishu 带这个字段 → 拒绝
}
func TestApprovalNoFieldIsRequired(t *testing.T) {
	// 已填写 → 返回；没有填写 → ClassConnection，文字含 金蝶连接没有填写“飞书审批编号字段”
}
```

```ts
// connectionForm.test.ts
it('保存和读回飞书审批编号字段') // 首尾空格去掉；'x' → '飞书审批编号字段标识须以 F 开头，只含字母、数字、下划线'；非金蝶连接不提交
```

- [ ] **Step 2: 运行，确认失败**：`go test -mod=mod ./service/integration/connectors/...`，Expected: 编译失败，`undefined: ApprovalNoField`；`pnpm exec vitest run src/view/integration/connections`，Expected: 新用例失败
- [ ] **Step 3: 实现。** 弹窗在“北森同步”后加一组“飞书审批”，说明文字：`费用报销单和付款申请单上保存飞书审批编号的文本字段标识，两种单据须相同，长度至少 100。不用飞书审批时留空。`
- [ ] **Step 4: 运行，确认通过**：Step 2 的两条命令，Expected: ok
- [ ] **Step 5: 提交** `[server/service/integration/connectors/kingdee/session.go]: Add the field that holds the Feishu approval number`

---

### Task 2: 连接器和通用层补充

**Files:**
- Modify: `connectors/feishu/types.go`、`query.go`；`hub/connections.go`、`exec.go`、`poll.go`、`runner.go`（均在 `server/service/integration/`）
- Test: `connectors/feishu/query_test.go`、`hub/runner_test.go`、`hub/poll_test.go`

**Interfaces:**
- Produces:

```go
// feishu
type Approval struct {
	InstanceCode, SerialNumber string
	StartedAt, EndedAt         time.Time // 飞书没有给时为零值
}
// Instance 增加
RevertedCode string // reverted_instance_code：这张审批是撤销申请，值是原审批
ModifiedCode string // modified_instance_code：这张审批是修改，值是原审批

// hub
func (p *PollRun) Feishu() (*feishu.HTTPClient, error) // 与 Kingdee() 相同：共用一个客户端，连接修改后换新
func (x *Exec) Feishu() (*feishu.HTTPClient, error)
func (p *PollRun) DB() *gorm.DB // 流程自己的表；不要用来改 hub_* 任务表
func (x *Exec) DB() *gorm.DB
func (x *Exec) Note(text string) // 写进本步骤成功日志的 Message，供人查看；规则与 Manual 的文字相同
```

- [ ] **Step 1: 写测试**

```go
// feishu
func TestApprovedInstancesStartTime(t *testing.T) // start_time "1766592000000" → StartedAt；没有或 "0" → 零值
func TestInstanceOfARevertAndAChange(t *testing.T) // 两个字段各自读出；没有时为空

// hub
func TestFlowsShareOneFeishuClient(t *testing.T) {
	// Exec、PollRun 取到同一个 *feishu.HTTPClient；保存连接后换新；没有默认飞书连接 → ClassConnection
}
func TestNoteIsShownInTheTaskLog(t *testing.T) {
	// 两步都成功，第一步 Note("说明") → 第一步的日志 Message 为“说明”，第二步为空
	// 步骤 Note 后返回错误 → 日志仍是错误文字
}
```

- [ ] **Step 2: 运行，确认失败**：`go test -mod=mod ./service/integration/hub/ ./service/integration/connectors/feishu/`，Expected: 编译失败
- [ ] **Step 3: 实现。** `connections` 里两个客户端用同一个泛型缓存，判断规则与现在的 `kingdee()` 一样（配置 ID 或更新时间变化就换新）
- [ ] **Step 4: 运行，确认通过**：`go test -mod=mod -race ./service/integration/hub/ ./service/integration/connectors/... ./service/integration/hr/`，Expected: ok
- [ ] **Step 5: 提交两次**：`[server/service/integration/connectors/feishu/query.go]: Read start times and the origin of reverts and changes`、`[server/service/integration/hub/exec.go]: Give flows Feishu, the database and notes`

---

### Task 3: 表单的启用开关和起始时间

**Files:**
- Modify: `server/model/integration/hub_approval_form.go`、`server/service/integration/approval/form.go`、`server/api/v1/integration/approval.go`、`server/router/integration/approval.go`、`server/service/integration/provision.go`、`server/docs/*`（`swag init`）
- Test: `approval/form_test.go`、`api/v1/integration/approval_test.go`、`provision_test.go`

**Interfaces:**
- Produces:

```go
// HubApprovalForm 增加
Enabled bool       `json:"enabled" gorm:"not null;default:false;comment:是否启用"`
StartAt *time.Time `json:"startAt" gorm:"comment:只处理这个时间之后通过的审批"` // 从没启用过时为空

func (c Config) Missing() []string // 必填但没有配置的字段名称，规则与 Convert 的 not_configured 相同

type EnableRequest struct {
	ID      uint       `json:"id"`
	Enabled bool       `json:"enabled"`
	StartAt *time.Time `json:"startAt"` // 启用时可选
}
func SetEnabled(db *gorm.DB, req EnableRequest, operatorID uint, now time.Time) (Form, error)
```

- 接口 `POST /integration/approval/form/enabled`，记操作日志，权限说明“启用或停用审批表单（启用后会自动生成金蝶单据）”

- [ ] **Step 1: 写测试**

```go
func TestSetEnabled(t *testing.T) {
	// 第一次启用不填起始时间 → StartAt = now；填了 → 用填的，精确到毫秒，允许将来的时间
	// 停用 → StartAt 不变；再启用不填 → 沿用原来的；填了 → 改成新的
	// 有必填字段没有配置 → ErrInvalidForm，文字“必填字段还没有配置：申请组织、费用项目”，状态不变
	// 停用时不检查必填；ID 不存在 → gorm.ErrRecordNotFound；UpdatedBy 正确
}
func TestSaveFormKeepsTheSwitch(t *testing.T) {
	// 请求里带 enabled、startAt → 忽略，数据库里的值不变
	// 启用中的表单去掉一个必填字段的来源 → ErrInvalidForm，文字同上；停用后可以保存
	// StartAt 有值（启用过）后改用途 → “启用过的表单不能改用途，请新建一张”；改审批定义代码 → “启用过的表单不能改审批定义代码，请新建一张”
	// 从没启用过 → 两者都能改（现有测试已覆盖）
}
func TestMissingMatchesConvert(t *testing.T) // 两个预设：Missing 的字段与 Convert 报 not_configured 的字段相同
func TestApprovalEnableAPI(t *testing.T) {
	// 启用、停用各一次，返回保存后的表单；必填缺失 → code 7 和上面的文字；ID 不存在 → “审批表单不存在”
	// 两次都写入操作日志
}
```

`provision_test.go`：升级时新增这个接口，并只授予 `authorityID` 的角色。

- [ ] **Step 2: 运行，确认失败**：`go test -mod=mod ./service/integration/approval/ ./api/v1/integration/ ./service/integration/`，Expected: 编译失败，`undefined: SetEnabled`
- [ ] **Step 3: 实现。** `SaveForm` 和 `SetEnabled` 都在事务里用 `clause.Locking{Strength: "UPDATE"}` 读这一行，互相不会覆盖
- [ ] **Step 4: 运行，确认通过**：Step 2 的命令加 `-race`，Expected: ok
- [ ] **Step 5: 提交** `[server/service/integration/approval/form.go]: Switch approval forms on from a start time`

---

### Task 4: 生成单据

**Files:**
- Create: `server/service/integration/approval/flow.go`
- Modify: `server/service/integration/approval/documents.go`（包说明不再是“只读”）、`trial.go`（撤销申请和修改后的审批不能试算）
- Test: `server/service/integration/approval/flow_test.go`

**Interfaces:**
- Consumes: Task 1 `ApprovalNoField`；Task 2 `Feishu`、`DB`、`Note`、`RevertedCode`、`ModifiedCode`；Task 3 `StartAt`；第 2 部分 `Convert`、`NewBaseData`、`ListForms`、`Documents`
- Produces:

```go
type task struct { // 任务的来源数据。JSON 改变会让旧任务的内容摘要变化，不要随意加字段
	ApprovalCode string `json:"approvalCode"`
	InstanceCode string `json:"instanceCode"`
	Reverted     bool   `json:"reverted,omitempty"`
}
type documentFlow struct {
	purpose, name, title string
	now                  func() time.Time
}
func (f documentFlow) flow() hub.Flow // Interval 10 分钟，一步 create“生成单据”
func (f documentFlow) create(ctx context.Context, x *hub.Exec) error
```

`create` 按这个顺序判断，前面的成立就不再往后：

| # | 情况 | 结果 |
|---|---|---|
| 1 | 金蝶连接不可用，或没有填“飞书审批编号字段” | 流程暂停，不访问飞书 |
| 2 | 任务标记为已撤销 | 按下面的“撤销处理” |
| 3 | 表单配置不存在 | `Manual("form_missing")` |
| 4 | `RevertedCode` 有值 | `Note("这是一张撤销申请，不生成单据")`，成功 |
| 5 | `Reverted`，或状态是 `REJECTED`、`CANCELED`、`DELETED` | 撤销处理 |
| 6 | 状态不是 `APPROVED` | `hub.Wait("飞书审批详情还不是“已通过”")` |
| 7 | `ModifiedCode` 有值 | `Manual("approval_modified")`：这张审批修改了一张已通过的审批，原审批可能已生成单据，请在金蝶核对并手工处理，再点“忽略” |
| 8 | 没有通过时间 | `Manual("end_time_missing")` |
| 9 | 通过时间早于起始时间 | `Manual("before_start")`：不会自动生成；已在金蝶录过的点“忽略”，要生成就把起始时间改早后重试 |
| 10 | `Convert` 有问题 | `Manual`，代码用第一个问题的；多个问题时文字为“共 3 个问题：1. …；2. …；3. …” |
| 11 | 其他 | `Create`，外部单号为 `x.BizKey`，再 `SaveLink(x.BizKey, kingdee, 单据标识, ref)` |

**撤销处理：** 用 `FindByExternalNo` 在金蝶查。没有 → `Note("审批已撤销，金蝶里没有这张单据")`，成功；有 → `Manual("approval_reverted")`：审批已撤销，但金蝶里已有单据 {单号}，请在金蝶处理后点“重试”或“忽略”。

- [ ] **Step 1: 写测试。** 新建夹具：真实的 `hub.Runner` 加 SQLite，模拟飞书，模拟金蝶（按外部单号保存和查询，能设定“拒绝”“保存成功但不返回”“查询失败”）。任务直接用 `hub.Queue` 放入

```go
func TestCreateExpense(t *testing.T) {
	// 任务成功；金蝶恰好一张 ER_ExpReimbursement，审批编号字段 = 业务键，内容与同一配置试算的 Lines 一致
	// 单据关联里有金蝶单号；金蝶只收到登录、查询和一次 Save，没有 Submit、Audit
	// 保存参数 IsAutoSubmitAndAudit 为 false
}
func TestCreatePayment(t *testing.T) // 同上，CN_PAYAPPLY
func TestCreateOnlyOnce(t *testing.T) {
	// 保存成功但响应超时 → 任务成功，一张
	// 保存成功、SaveLink 前中断（让 hub_doc_links 写入失败一次）→ 重试后成功，一张
	// 同一任务再执行一次 → 一张
}
func TestCreateSkipsAndStops(t *testing.T) // 上表第 2–9 行逐行：状态、错误码、说明文字、金蝶是否收到 Save（都没有）
func TestLateDetailIsNotLost(t *testing.T) // 详情先是 PENDING → 等待；变成 APPROVED 后自动生成
func TestRevertedAfterCreation(t *testing.T) // 有单据 → 待人工并带单号；在金蝶删掉后重试 → 成功，日志写明原因；没有任何修改、删除请求
func TestProblemsGoToAPerson(t *testing.T) {
	// 缺映射 → 待人工，错误码 mapping_missing；补映射后重试 → 成功
	// 三个问题 → 说明里按 1、2、3 列出；金蝶拒绝保存 → 待人工，带金蝶的原因
	// 修改配置后重试 → 使用新配置
}
func TestConnectionProblemsPauseTheFlow(t *testing.T) // 没有填审批编号字段 → 暂停，飞书没有收到请求；App Secret 错误 → 暂停，失败次数不增加
func TestTasksHoldNoPrivateData(t *testing.T) // 审批里放姓名、金额、账号标记，走完成功、缺映射、金额不符、撤销 → 任务、日志、单据关联的所有列都不含标记
func TestTrialRefusesRevertsAndChanges(t *testing.T) // “只能用已通过的审批试算”
```

- [ ] **Step 2: 运行，确认失败**：`go test -mod=mod ./service/integration/approval/`，Expected: 编译失败，`undefined: documentFlow`
- [ ] **Step 3: 实现**
- [ ] **Step 4: 运行，确认通过**：`go test -mod=mod -race ./service/integration/approval/`，Expected: ok
- [ ] **Step 5: 提交** `[server/service/integration/approval/flow.go]: Create Kingdee documents from approved requests`

---

### Task 5: 拉取和撤销检查

**Files:**
- Create: `server/model/integration/hub_approval_item.go`、`server/service/integration/approval/poll.go`
- Modify: `server/initialize/gorm_biz.go`、`server/service/integration/flows/flows.go`
- Test: `server/service/integration/approval/poll_test.go`、`flows/flows_test.go`

**Interfaces:**
- Consumes: Task 2 `PollRun.Feishu`、`DB`；Task 4 `task`、`documentFlow`
- Produces:

```go
type HubApprovalItem struct { // 表 hub_approval_items：已经交给流程的审批
	HubModel
	KeyHash      string    // HubKeyHash(审批定义代码, 实例 ID)，唯一索引
	ApprovalCode string    // size:64，索引
	InstanceCode string    // size:64
	BizKey       string    // size:128
	Version      int64
	StartedAt    time.Time // 飞书没有给时用通过时间
	Reverted     bool
}
func Flows() []hub.Flow // feishu_expense“飞书报销 → 费用报销单”、feishu_payment“飞书付款 → 付款申请单”
func (f documentFlow) poll(ctx context.Context, p *hub.PollRun) error
```

一次拉取，`from` = 现在减 90 天，截到毫秒：

1. 先取金蝶审批编号字段和飞书客户端，任一不可用 → 流程暂停。
2. 逐张处理本用途的表单。停用且没有近 90 天处理记录的跳过；**停用但有记录的仍要查列表**，只做撤销检查。
3. 新审批：表单启用，且通过时间不早于起始时间（没有通过时间的也交出，由 Task 4 转人工）。版本 = 通过时间毫秒；没有时用发起时间毫秒，再没有用 1。**已有记录且版本不大于记录的，不再交出。**
4. 先 `Emit`，再保存记录。中断在两者之间时，下次会再交一次，由通用层去重。
5. 撤销检查：近 90 天发起、没有标记撤销、这次列表里没有的记录，逐个取详情。`Reverted` 或状态为 `REJECTED`、`CANCELED`、`DELETED` → 用同一业务键、版本加 1、`Reverted: true` 交出，并更新记录。
6. 一张表单出错：连接类错误立即返回；数据库等未分类的错误立即返回；其他错误记下来，继续下一张，最后返回 `hub.Manual("form_failed", "“日常报销”：…；“差旅报销”：…")`。**出错的表单不做撤销检查。**

- [ ] **Step 1: 写测试**，用 Task 4 的夹具加真实拉取，`now` 可设定

```go
func TestPollToDocument(t *testing.T) // 两张报销表单、一张付款表单 → 各自生成正确的单据；报销流程不处理付款表单
func TestPollStartTime(t *testing.T) {
	// 起始时间前 1 毫秒通过 → 不建任务；正好等于 → 建；起始时间改早后 → 补上
	// 流程关闭期间通过的 → 开启后补上；表单停用期间通过的 → 重新启用后补上
}
func TestPollWindow(t *testing.T) // 查询范围恰好 90 天；89 天前发起、今天通过 → 处理；91 天前发起 → 不处理
func TestPollTwice(t *testing.T) {
	// 连续拉取三次 → 一个任务、一张单据、执行一次
	// 金蝶单据被删除后再拉取 → 不会重新生成
	// 审批编号变化 → 业务键不变；Emit 后保存记录失败 → 下次拉取成功，仍是一个任务
}
func TestPollReverts(t *testing.T) {
	// 生成后撤销 → 待人工，只触发一次；之后的拉取不再读取它的详情
	// 生成前撤销 → 成功，没有单据
	// 列表里没有、详情仍是已通过 → 没有变化；下次列表恢复 → 没有变化
	// 停用的表单 → 仍能发现撤销，但不生成新单据；从没启用过 → 不访问飞书
	// 撤销后列表仍短暂返回旧的“已通过” → 不会改回来
}
func TestPollKeepsGoingAfterABadForm(t *testing.T) {
	// 第一张返回 1390002 → 第二张照常生成；卡片说明含第一张的名称，不含第二张；第一张的旧审批没有被当成撤销，也没有逐张读取
	// 飞书密钥错误 → 流程暂停，不再试第二张
	// 数据库错误 → 卡片只显示“拉取出错，详情请查看服务日志”
}
func TestPollWithoutForms(t *testing.T) // 没有启用的表单 → 拉取成功，不访问飞书
```

`flows_test.go`：`All()` 依次包含北森部门、北森岗位、`feishu_expense`、`feishu_payment`，且都默认关闭。

- [ ] **Step 2: 运行，确认失败**：`go test -mod=mod ./service/integration/approval/ ./service/integration/flows/`，Expected: 编译失败，`undefined: Flows`
- [ ] **Step 3: 实现。** 新表加入 `bizModels()`
- [ ] **Step 4: 运行，确认通过**：`go test -mod=mod -race ./service/integration/... ./initialize/ ./api/v1/integration/`，Expected: ok
- [ ] **Step 5: 提交** `[server/service/integration/approval/poll.go]: Poll approved requests and notice reverts`

---

### Task 6: 页面

**Files:**
- Create: `web/src/view/integration/approvals/EnableDialog.vue`
- Modify: `web/src/view/integration/approvals/index.vue`、`FormDialog.vue`、`web/src/types/integrationApproval.ts`、`web/src/api/integrationApproval.ts`、`web/src/view/integration/hub/hubView.ts`
- Test: `approvals/dialogs.test.ts`、`hub/hubView.test.ts`

**Interfaces:**
- Consumes: Task 3 的接口和字段
- Produces: `setApprovalFormEnabled(data: { id: number; enabled: boolean; startAt?: string })`；`ApprovalForm` 增加 `enabled: boolean`、`startAt: string | null`

页面内容：

- 列表增加“状态”（已启用 / 已停用 / 未启用过）和“起始时间”两列；操作增加“启用”或“停用”。停用前确认：`停用后不再处理新通过的审批，已经拉取的会继续做完。`
- “启用”弹窗：起始时间选择器，默认原来的起始时间，从没启用过时默认现在。说明：`这个时间之后通过的审批都会自动生成金蝶单据，包括停用期间通过的。财务已经手工录过的，请把起始时间改到它们之后，否则会重复。` 要改起始时间，先停用再启用。
- 标题说明改为：`启用后，还要在“流程任务”里开启对应的流程，才会自动生成单据。单据只保存，不提交。`
- 启用过的表单，编辑时审批定义代码不能修改（用途现在就不能改）。
- `hubView.ts` 补错误说明：

| 代码 | 文字 | 代码 | 文字 |
|---|---|---|---|
| `not_configured` | 必填字段未配置 | `employee_missing` | 缺少员工工号 |
| `field_changed` | 飞书栏位有变化 | `department_missing` | 金蝶部门不确定 |
| `value_missing` | 必填内容为空 | `form_missing` | 审批表单未配置 |
| `value_invalid` | 内容无法识别 | `approval_reverted` | 审批已撤销 |
| `currency` | 不是人民币 | `approval_modified` | 审批被修改过 |
| `total_mismatch` | 合计不一致 | `end_time_missing` | 没有通过时间 |
| `amount_repeated` | 金额来源不正确 | `before_start` | 早于起始时间 |

- [ ] **Step 1: 写测试**

```ts
it('第一次启用默认现在，再次启用默认原来的起始时间')
it('启用被拒绝时弹窗不关闭，可以重试') // code 7；请求层已经提示，不重复提示
it('保存中不能关闭弹窗，也不能重复提交')
it('停用要先确认，取消时不发请求')
it('启用过的表单不能改审批定义代码')
it('流程任务能显示审批的错误说明') // 上表 14 个代码；'rejected:1390002' 仍显示“对方拒绝（1390002）”
```

- [ ] **Step 2: 运行，确认失败**：`pnpm exec vitest run src/view/integration`，Expected: 新用例失败
- [ ] **Step 3: 实现**
- [ ] **Step 4: 运行，确认通过**：`pnpm exec vitest run`、`pnpm run typecheck`、`pnpm run lint`、`pnpm run build`，Expected: 全部通过，lint 0 error
- [ ] **Step 5: 在浏览器用虚构数据走一遍**：启用、停用、再启用、流程任务里看到两个流程和一个待人工任务的说明。截图给用户，用于 PR
- [ ] **Step 6: 提交** `[web/src/view/integration/approvals/index.vue]: Switch approval forms on and off`

---

### Task 7: 联调步骤和说明文档

**Files:**
- Modify: `docs/integration-joint-test.md`、`docs/integration-connections.md`、`aiDoc/modules/feishu-approval.md`、`aiDoc/modules/integration-hub.md`、`aiDoc/frontend-backend/feishu-approval-contract.md`、`aiDoc/memory/business/2026-12-25-feishu-approval-kingdee.md`、`demand-index.md`、设计文档第 3–5、8、10 节

不改 `docs/integration-it-checklist.md`：它对应已经发给 IT 的 Word 版，只含第 8、9 步。

- [ ] **Step 1: 联调文档增加“第 10 步：飞书审批生成金蝶单据”**，分“准备”“核对”“验收”三张表：

| 编号 | 谁做 | 内容 | 对应 |
|---|---|---|---|
| 10.0a | IT | 两种单据加同一标识的文本字段，长度至少 100，界面锁定不能手改；BOS 能设置时，复制单据不带出这个字段 | 设计 10-2 |
| 10.0b | IT | 集成用户只授予两种单据的查询、保存，以及员工、任岗、部门、费用项目、供应商的查询权限 | 设计 10 |
| 10.0c | IT | 飞书应用和连接，金蝶连接填审批编号字段 | 设计 10 |
| 10.1 | 财务 | 两张真实表单各读取、试算一次；核对标识、必填、员工编号、币种、明细列、没填的栏位 | 设计 10-1、5、8、9 |
| 10.2 | 财务 | 只启用报销表单，再开启报销流程；提一张报销，10 分钟内出现单据；检查审批编号完整、付款金额正确 | 设计 10-2、3 |
| 10.3 | 财务 | 付款同样做一遍，每种单据类型各一张 | 设计 10-4 |
| 10.4 | 财务 | 撤销一张已生成单据的审批：流程任务出现提示，金蝶单据没有变化，**撤销申请没有另外生成单据** | 设计 10-6 |
| 10.5 | 财务 | 修改一张已通过的审批（飞书允许时）：转人工，没有第二张单据 | 补充 1 |
| 10.6 | 人事 | 用已离职员工发起过的审批试算 | 设计 10-7 |
| 10.7 | 财务 | 设计第 9 节“上线验收”5 条 | 设计 9 |

- [ ] **Step 2: 使用说明**：启用的顺序（核对 → 启用表单 → 开启流程）、起始时间怎样选、待人工的每种情况怎样处理、撤销和修改怎样处理、已成功的不能重新生成。去掉“现在不会生成任何金蝶单据”
- [ ] **Step 3: 模块说明**：状态改为“已开发，未连过真实系统”；写明 `hub_approval_items` 的用途、`task` 的 JSON 不能随意改、`create` 的判断顺序；`integration-hub.md` 补 `Feishu`、`DB`、`Note`
- [ ] **Step 4: 设计文档按“对设计的补充”改正**，业务记录写明进度
- [ ] **Step 5: 检查**：`git diff --check`；文档里没有真实表单、编码、账号
- [ ] **Step 6: 提交** `[docs/integration-joint-test.md]: Add the steps for Feishu approvals`

---

## 完成前检查

- [ ] `go vet -mod=mod ./...`；`go test -mod=mod ./...`，Expected: 只有 `utils/ast` 的 `TestPluginGenModel_Injection` 失败，`dev` 上原来就有
- [ ] 修改过的 Go 文件 `gofmt -l` 没有输出
- [ ] `grep -nE "\.(SubmitIDs|AuditIDs|UnAuditIDs|Forbid|Enable)\(|kingdee\.UpdateRequest" server/service/integration/approval/*.go` 没有输出
- [ ] 前端测试、类型检查、lint、构建都通过，`web/src/pathInfo.json` 已还原
- [ ] 全部改动没有密钥、真实审批定义代码、组织编码

## 实施时的调整

和上面的任务不同的地方，以代码和 `aiDoc/modules/feishu-approval.md` 为准：

- **每张审批只交给流程一次。** 原计划在没有通过时间时先转人工，飞书补上时间后自动再处理。但财务这时可能已经手工录入并忽略，再处理就会重复。现在只有撤销会再交一次，其他改动由人点“重试”。
- **生成前先按审批编号在金蝶查一次**，查到就记录对应关系并结束，不再往下判断。否则“已保存但没记录”的单据，在起始时间或配置改动后会提示“没有单据”。
- **停止服务时正在保存的任务，5 分钟后才继续**（通用层 `runner.go`）。原来马上继续，金蝶还没保存完时会查不到，再建一张。
- **停用的表单，飞书拒绝读取它的审批时不再报错。** 否则换了审批并删掉旧的以后，流程会一直显示失败，最长 90 天，盖住真正的问题。
- **撤销检查中，一张审批读不到时继续检查其他的**，最后再报错。只有连接问题才停止。
- 已撤销、已删除的审批，表单内容读不到时也能判断状态。
- “早于起始时间”的提示不再建议把起始时间改早，因为两个时间之间的审批都会生成单据。
- 开启这两个流程时，确认框会提醒关闭期间通过的审批也会补上。
- 试算遇到撤销申请或修改后的审批时，有单独的提示。
- 查询范围是 90 天减 1 毫秒，这样三次查询就够。

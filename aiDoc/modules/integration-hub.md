# 集成平台流程任务通用层

代码在 `server/service/integration/hub/`，由 `server/initialize/hub_timer.go` 每分钟触发一次。

一个流程只需要写“怎么拉取”和“每一步做什么”。去重、重试、转人工、暂停和崩溃恢复由通用层负责。流程清单在 `server/service/integration/flows/flows.go`，目前有“北森部门同步”和“北森岗位同步”（`aiDoc/modules/beisen-hr-sync.md`），以及“飞书报销 → 费用报销单”“飞书付款 → 付款申请单”和“飞书销售合同 → 销售订单”（`aiDoc/modules/feishu-approval.md`）。流程默认关闭，关闭时不访问外部系统。

现有的金蝶 ↔ 领星同步不经过这里，仍使用 `kdlx_*` 表。

## 表

| 表 | 用途 |
|---|---|
| `hub_flows` | 每个流程一行：开关、频率、拉取进度、暂停原因、最近一次拉取结果 |
| `hub_tasks` | 每个业务对象在每个流程一行：当前步骤、状态、失败次数、来源数据密文 |
| `hub_task_logs` | 每一步的结果和人工操作，保留 180 天 |
| `hub_doc_links` | 来源单号对应的目标单据 |
| `hub_approval_forms`、`hub_approval_items` | 只供飞书审批使用，见 `aiDoc/modules/feishu-approval.md` |
| `hub_source_items` | 按快照拉取的流程：每个来源对象上次的状态（在册、停用、缺失），不含姓名和内容 |
| `hub_alert_channels`、`hub_alert_states` | 群提醒的设置（地址和密钥为密文），以及每个还没结束的问题 |
| `hub_api_usage` | 每个金蝶连接每天（北京时间）的调用次数，领星同步也计入 |

唯一索引建在摘要 `key_hash` 上，因为 MySQL 默认不区分大小写。查询单个任务或单据时用 `integrationModel.HubKeyHash`。

## 状态

| 状态 | 含义 | 之后 |
|---|---|---|
| `pending` | 待处理 | 下一次触发时执行 |
| `running` | 正在执行 | 进程崩溃时，10 分钟后自动从当前步骤继续。正常停止服务时退回 `pending`：正在保存、结果不明的 5 分钟后继续，其他的马上可以继续 |
| `retrying` | 等待重试 | 5、15、30、60 分钟后重试；同一步第 5 次失败转人工。错误为“等待前置数据”时每 10 分钟再看一次，不计失败次数 |
| `manual` | 待人工 | 重试、重来或忽略；来源有新版本时自动重新处理 |
| `success` | 成功 | 来源有新版本时重新处理 |
| `ignored` | 已忽略 | 同上 |

步骤返回的错误怎样处理：

| 错误 | 处理 |
|---|---|
| `hub.Manual(code, message)`、类别 `rejected` | 直接转人工 |
| `hub.Wait(reason)` | 等待 10 分钟后重新执行当前步骤，次数不限。原因不变时只记一次日志；进入等待会清零之前的失败次数；等待超过 24 小时在卡片上提醒 |
| 类别 `transient`、`unknown` | 重试 |
| 类别 `connection` | 不计次数，整个流程暂停 5 分钟 |
| 没有类别的错误、panic | 重试；原文只写服务日志，因为可能含来源数据 |

拉取失败时同样按 5、15、30、60 分钟重试（连接问题为 5 分钟），但不晚于下一个周期；拉取中途进程崩溃，约 12 分钟后重新拉取。

执行期间来源有新版本时，本次用旧数据执行完，再用新数据从第一步执行一次。

## 快照和批量保护

来源不能按修改时间取变动时，`Poll` 每次读取完整名单，调用一次 `p.EmitSnapshot(items)`。通用层只为内容有变化的对象建任务。

- 每个对象带状态：`SourceActive` 在册、`SourceInactive` 来源明确停用、`SourceMissing` 来源不再返回。步骤只能看到 `Payload`，所以 `Payload` 里也要写明状态。
- 名单里没有提到的对象保持原样。要处理“缺失”，流程先用 `p.Known()` 取上次在册的业务键（也可以传入别的状态），把这次没有返回的作为 `SourceMissing` 提交。
- **名单不完整时要返回错误**，不要提交部分名单。拉取失败不会改变任何状态。
- `p.Beisen()` 每次返回新的客户端，滚动查询不会和别的流程交错。
- 一个流程只能用 `Emit` 或 `EmitSnapshot` 中的一种。

**批量保护：** 与上次相比，新停用和新缺失的对象合计多于 3 个，并且超过在册数量的 5% 时，整批数据都不处理（包括新增和修改），卡片上显示待确认数量和前 20 个业务键。先缺失、后来变成停用的对象会再算一次，因为这时才会真正停用。

- 核对后点“确认处理”，1 分钟内重新拉取。确认 1 小时内有效，只放行一次，并且只放行已列出的这些对象；出现别的停用或缺失时重新等待确认。
- 要撤回确认，在重新拉取之前关闭流程。开关流程会清掉确认和待确认数量，重新开启后按新的拉取结果重新判断。
- 来源恢复正常后，下一次拉取会自动处理，不需要确认。
- 第一次拉取没有可比较的数据，不受保护。

## 页面

“系统集成 → 流程任务”，接口见 `aiDoc/frontend-backend/integration-hub-contract.md`。升级后只有超级管理员自动获得菜单和接口权限，其他角色要在“角色管理”中授权。

- **流程卡片**：开关、频率、立即拉取、各状态任务数和提醒，每分钟自动刷新。加载失败后停止自动刷新，重试成功后恢复。
- **确认处理**：一次停用太多时出现在卡片上，见上一节。
- **任务列表**：默认只显示“待人工”。只有待人工的任务可以勾选，自动刷新不会清掉勾选。
- **重试**：从当前步骤继续，已完成的步骤不再执行。排除原因后一般用这个。如果当前步骤在新版本中已删除，会从第一步重做，任务详情里会说明。
- **从头重做**：从第一步重来，可能再次修改目标系统中的单据，所以只能在任务详情里逐个操作。
- **忽略**：不再处理，必须填写原因。来源有新版本时仍会重新处理。“等待前置数据”的任务也可以在任务详情里忽略，只在确定前置数据不会再有时使用：以后前置数据补上了，来源没有变化时不会自动恢复。

流程关闭时，重试的任务会变成待处理，但要等流程开启后才会执行，页面会提示。

## 群提醒

代码在 `server/service/integration/notify/`，由 `server/initialize/alert_timer.go` 每分钟第 30 秒触发一次。它只读取流程数据，流程代码不依赖它。设计见 `docs/superpowers/specs/2026-12-28-feishu-group-alerts-design.md`，设置步骤见 `docs/integration-connections.md`，接口见 `aiDoc/frontend-backend/integration-hub-contract.md`。

| 文件 | 内容 |
|---|---|
| `checks.go` | 检查哪些问题，消息里怎么写 |
| `notifier.go` | 与 `hub_alert_states` 比较，决定发什么、什么时候发 |
| `settings.go`、`robot.go` | 设置的保存和测试；飞书机器人的地址检查、签名和错误说明 |

- **新流程不用改这里**，`Overview` 里的提醒会自动发到群里。新增一种提醒（`alerts.go`）时，要在 `flowChecks` 加一项，否则只显示在页面上。
- **消息里只能有流程名和数量**，不能有单号、姓名、金额，也不能有连接错误的原文。
- `check.key` 已存库，不要改。
- 连接暂停、连续拉取失败、长时间没有拉取成功合为一个问题，因为它们往往是同一次断线。
- 关闭流程或自动计划后不再检查它，已记录的问题直接清除，不发“已恢复”。
- 领星同步的“部分失败”不单独提醒，失败 5 次、不再自动重试的记录会提醒。“失败重试”计划不单独检查。
- 发送失败时不更新问题的状态，所以下次会把同样的内容再发一遍。

## 每日对账

代码在 `server/service/integration/reconcile/`，由 `server/initialize/reconcile_timer.go` 每分钟第 15 秒检查是否到时间。设计见 `docs/superpowers/specs/2026-12-29-daily-reconciliation-design.md`。

| 文件 | 内容 |
|---|---|
| `reconcile/check.go` | `Check` 的定义、差异类型、共用的连接，错误怎样显示 |
| `reconcile/service.go` | 设置、每天只运行一次、保存差异、忽略 |
| `reconcile/orders.go` | 领星订单 |
| `approval/reconcile.go`、`hr/reconcile.go` | 审批、北森资料；与各自的流程放在一起 |

表：`hub_reconcile_settings`（只有一行）、`hub_reconcile_checks`（每个项目的上次结果）、`hub_reconcile_items`（还存在的差异，消失后删除）。

- **只能读取外部系统**，不能在 `Check.Run` 里写入。
- 新增一个项目：写一个 `reconcile.Check`，加到 `flows.Checks()`。`Check.Name` 和差异类型已存库，不要改；差异类型的中文在 `web/src/view/integration/reconcile/reconcileView.ts`。
- 任何一步读不全都要返回错误，不能返回部分结果，否则会误报，或把已有的差异清掉。要显示给人看的原因用 `reconcile.Problem`。
- 与流程比较前先调用 `Sources.Polled`，只报告任务状态为成功的对象。
- 差异的说明不能有姓名和金额。
- 项目没有开启时（`skipped`）会删除它的差异，包括忽略的。
- 联调清单：`docs/integration-reconcile-checklist.md`，改了页面名称或规则要一起更新。

## 新增一个流程

```go
var orderFlow = hub.Flow{
	Name: "contract_to_order", Title: "合同转销售订单", Interval: 30 * time.Minute,
	Poll: func(ctx context.Context, p *hub.PollRun) error {
		contracts, latest, err := listContracts(ctx, p.Since) // p.Since 第一次为零值
		if err != nil {
			return err
		}
		return p.Emit(contracts, latest) // []hub.Change；latest 之前的变更都已交出
	},
	Steps: []hub.Step{{Name: "create", Title: "新增订单", Run: func(ctx context.Context, x *hub.Exec) error {
		client, err := x.Kingdee()
		if err != nil {
			return err
		}
		ref, _, err := client.Create(ctx, orderRequest(x))
		if err != nil {
			return err
		}
		return x.SaveLink(x.BizKey, integrationModel.SystemTypeKingdee, "SAL_SaleOrder", ref)
	}}},
}
```

然后加进 `flows.All()`。流程默认关闭，上线后再开启。`Interval` 只能是 5、10、30、60、1440 分钟。

必须遵守：

- **每一步都可以重复执行。** 崩溃或结果不明时会再执行一次。
- **新增金蝶单据用 `Create`**，它先按外部单号查找，不会重复建单。
- **要等别的数据先处理完时用 `hub.Wait`**，如上级部门还没有同步。它的文字同样会保存并显示。
- **需要人处理的问题用 `hub.Manual`。** 它的文字会保存并显示，不要放敏感数据。用 `%w` 给错误补充的说明只写服务日志，不会保存。
- **每一步可以用 `x.Kingdee()`、`x.Feishu()`、`x.DB()`**，拉取可以用 `p.Kingdee()`、`p.Beisen()`、`p.Feishu()`、`p.DB()`。连接用启用的默认连接，没有时整个流程暂停。`DB()` 用来读流程自己的配置和记录，不要直接改 `hub_flows`、`hub_tasks`。
- **步骤成功但没有产生结果时，用 `x.Note(text)` 写明原因**，它会显示在任务详情的成功日志里。只保留最后一次的文字，不要放敏感数据。
- **来源数据里不放每次读取都会变的字段**（如读取时间），否则每次都算有变化。
- **`Version` 用来源的修改时间（毫秒）或版本号**，较旧的版本会被丢弃。
- **`Emit` 的进度**：来源不按时间排序时，前面各页传零值，最后一页再传。
- **单步最长 5 分钟**，要使用传入的 `ctx`，服务停止时才能及时结束。
- 流程和步骤的 `Name` 会存库，上线后不要改；任务停在已不存在的步骤时，会从第一步重来。

## 测试

`go test ./service/integration/hub/` 默认用 SQLite 文件库。正式环境是 MySQL，改动队列后请再用 MySQL 跑一遍：设置环境变量 `HUB_TEST_MYSQL_DSN`，连接串要带 `parseTime=True`。

**只能指向专用的空测试库**：测试会清空 `hub_*`、连接配置、映射表和**用户表**。

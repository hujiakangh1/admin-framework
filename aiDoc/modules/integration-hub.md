# 集成平台流程任务通用层

代码在 `server/service/integration/hub/`，由 `server/initialize/hub_timer.go` 每分钟触发一次。

一个流程只需要写“怎么拉取”和“每一步做什么”。去重、重试、转人工、暂停和崩溃恢复由通用层负责。目前 `hub.Flows()` 为空，还没有实际流程；清单为空时不访问数据库和外部系统。

现有的金蝶 ↔ 领星同步不经过这里，仍使用 `kdlx_*` 表。

## 表

| 表 | 用途 |
|---|---|
| `hub_flows` | 每个流程一行：开关、频率、拉取进度、暂停原因、最近一次拉取结果 |
| `hub_tasks` | 每个业务对象在每个流程一行：当前步骤、状态、失败次数、来源数据密文 |
| `hub_task_logs` | 每一步的结果和人工操作，保留 180 天 |
| `hub_doc_links` | 来源单号对应的目标单据 |
| `hub_api_usage` | 每个金蝶连接每天（北京时间）的调用次数，领星同步也计入 |

唯一索引建在摘要 `key_hash` 上，因为 MySQL 默认不区分大小写。查询单个任务或单据时用 `integrationModel.HubKeyHash`。

## 状态

| 状态 | 含义 | 之后 |
|---|---|---|
| `pending` | 待处理 | 下一次触发时执行 |
| `running` | 正在执行 | 进程崩溃时，10 分钟后自动从当前步骤继续 |
| `retrying` | 等待重试 | 5、15、30、60 分钟后重试；同一步第 5 次失败转人工 |
| `manual` | 待人工 | 重试、重来或忽略；来源有新版本时自动重新处理 |
| `success` | 成功 | 来源有新版本时重新处理 |
| `ignored` | 已忽略 | 同上 |

步骤返回的错误怎样处理：

| 错误 | 处理 |
|---|---|
| `hub.Manual(code, message)`、类别 `rejected` | 直接转人工 |
| 类别 `transient`、`unknown` | 重试 |
| 类别 `connection` | 不计次数，整个流程暂停 5 分钟 |
| 没有类别的错误、panic | 重试；原文只写服务日志，因为可能含来源数据 |

拉取失败时同样按 5、15、30、60 分钟重试（连接问题为 5 分钟），但不晚于下一个周期；拉取中途进程崩溃，约 12 分钟后重新拉取。

执行期间来源有新版本时，本次用旧数据执行完，再用新数据从第一步执行一次。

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

然后加进 `hub.Flows()`。流程默认关闭，上线后再开启。`Interval` 只能是 5、10、30、60、1440 分钟。

必须遵守：

- **每一步都可以重复执行。** 崩溃或结果不明时会再执行一次。
- **新增金蝶单据用 `Create`**，它先按外部单号查找，不会重复建单。
- **需要人处理的问题用 `hub.Manual`。** 它的文字会保存并显示，不要放敏感数据。用 `%w` 给错误补充的说明只写服务日志，不会保存。
- **来源数据里不放每次读取都会变的字段**（如读取时间），否则每次都算有变化。
- **`Version` 用来源的修改时间（毫秒）或版本号**，较旧的版本会被丢弃。
- **`Emit` 的进度**：来源不按时间排序时，前面各页传零值，最后一页再传。
- **单步最长 5 分钟**，要使用传入的 `ctx`，服务停止时才能及时结束。
- 流程和步骤的 `Name` 会存库，上线后不要改；任务停在已不存在的步骤时，会从第一步重来。

## 测试

`go test ./service/integration/hub/` 默认用 SQLite 文件库。正式环境是 MySQL，改动队列后请再用 MySQL 跑一遍：设置环境变量 `HUB_TEST_MYSQL_DSN`，连接串要带 `parseTime=True`。

**只能指向专用的空测试库**：测试会清空 `hub_*`、连接配置和映射表。

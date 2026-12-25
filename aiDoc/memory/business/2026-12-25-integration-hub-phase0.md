# 阶段 0 详细设计：金蝶通用方法与集成平台通用层

- 日期：2026-12-25
- 需求：用户要求开始总方案阶段 0 的详细设计。
- 范围：分三个 PR：0A 金蝶通用方法与联调工具，0B 流程 / 任务通用层，0C “流程任务”页面。
- 已确认（2026-12-25）：任务存数据库、由后端进程内定时器执行，不引入 Redis；每个业务对象在每个流程只有一行任务；新增单据必须带外部单号并先回查；写入结果不明时先回查再重试；不改 `kdlx_*` 表。
- 对总方案的调整：`hub_events` 和推送入口推迟到云之家 / 钉钉确定后；新增 `hub_flows`、`hub_api_usage`。
- 待验证：见设计第 7.2 节，需要金蝶测试账套。
- 设计中发现的现有问题（已修复，见 `2026-12-25-kingdee-interrupted-records.md`）：领星同步处理记录时进程异常退出，该记录会一直停在“处理中”，后续同步跳过它且不再推进进度，页面无法重试。
- 0A 已实现，待测试账套验证：目前只用本地模拟服务测过，验证步骤见 `docs/integration-joint-test.md` 第 8 步。计划：`docs/superpowers/plans/2026-12-25-kingdee-generic-documents.md`。
- 0B 已实现：流程清单为空，还没有实际流程；用法见 `aiDoc/modules/integration-hub.md`。计划：`docs/superpowers/plans/2026-12-25-integration-hub-core.md`。写计划时对设计的补充：唯一索引改用摘要（MySQL 不区分大小写）；没有分类的错误文字不入库；调用量统计放在上级包。
- 0C 已实现：6 个接口、“流程任务”页面，连接配置页增加“每日调用上限”。流程清单仍为空，页面显示“还没有可用的流程”；接口约定见 `aiDoc/frontend-backend/integration-hub-contract.md`，计划：`docs/superpowers/plans/2026-12-25-integration-hub-page.md`。写计划时对设计的补充：接口多返回可选频率、步骤名称和操作人昵称。
- 设计：`docs/superpowers/specs/2026-12-25-integration-hub-phase0-design.md`。

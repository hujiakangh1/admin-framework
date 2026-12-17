# 金蝶 ↔ 领星定时自动同步

- 日期：2026-12-16
- 用户需求：“接着做定时自动同步”；确认开关和频率“实施人员在后台调”。
- 设计：`docs/superpowers/specs/2026-12-16-kingdee-lingxing-scheduled-sync-design.md`；计划：`docs/superpowers/plans/2026-12-16-kingdee-lingxing-scheduled-sync.md`。
- 范围：
  - 同步中心“自动同步”面板：销售订单、仓库、物料、失败重试四项各自开关和频率（5/10/30/60 分钟、每天），立即生效，显示上次结果和下次运行时间。
  - 计划存 `kdlx_schedules`，默认全部关闭；后台每分钟派发到期项，同一项不会重复运行，单次最长 30 分钟。
  - 打开销售订单前弹确认框（会在金蝶自动建单）。
  - 原有 4 个只写日志的定时任务移除；修复 `Reload()` 重复注册定时任务；服务关闭时停止派发。
- 约束：连接器尚未在真实账套联调，故默认关闭、由人逐项开启。未配置连接时跳过且不写运行日志。
- 不在本次：cron 表达式或指定时刻、多实例部署、失败告警、按店铺设置计划。
- 部署：已有部署需重新执行 `go run ./cmd/integration-provision --provision --authority=888 --apply` 并重启后端。

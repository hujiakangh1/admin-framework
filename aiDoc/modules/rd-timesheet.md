# 研发项目与工时

规则见 `docs/superpowers/specs/2026-12-29-rd-timesheet-design.md`。

## 代码位置

- 后端：`server/{model,service,api/v1,router}/rdproject/`；飞书登录在 `server/service/integration/connectors/feishu/login.go`。
- 接口和菜单清单：`server/service/rdproject/provision.go`，由 `initialize/auto_upgrade_access.go` 的 `rd-access` 登记给角色 888。
- 前端后台：`web/src/view/rd/{projects,timesheets,people}`；飞书页面：`web/src/view/rd/mobile`，静态路由 `/timesheet`。

## 修改时要注意

- **两套登录互不相通**：`/rd/my/*` 只认 `x-rd-token`，密钥由 `jwt.signing-key` 派生；后台接口只认 `x-token`。不要把 `/rd/my/*` 移到 `privateGroup`。
- **写操作都要经过 `Service.write`**，它锁住 `rd_settings` 第 1 行，锁定月份、确认和保存才不会交叉。
- 日期是北京时间的 `YYYY-MM-DD` 文本，工时在库里是半小时的整数，接口里是小时。
- 状态、阶段、核算方式存在 `rd_project_phases`，按日期取值用 `timeline.at`，不要在 `rd_projects` 另存当前值。
- 去向的写法：`p:<项目ID>`、`common`、`n:<受益部门>`。
- 给用户看的错误用 `invalid(...)`；其他错误只写日志。
- `rd_project_changes`、`rd_timesheet_events` 只新增，不修改、不删除。

## 接口约定

- 失败时 `code` 为 7，`msg` 可以直接显示。工时页登录失效返回 HTTP 401。
- 确认和退回要带上审核人看到的合计 `hours`，不一致时拒绝，防止确认已改动的内容。
- 工时页登录失败时由 `LoginProblem` 给出提示和飞书错误码；改提示要同时改 `docs/integration-rd-checklist.md` 第五节。
- 导出成功返回 xlsx，失败返回 JSON。

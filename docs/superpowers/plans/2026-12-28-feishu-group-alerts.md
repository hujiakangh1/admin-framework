# 飞书群异常提醒 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 集成流程出问题时，飞书群在几分钟内收到一条不重复的提醒，恢复后收到“已恢复”。

**Architecture:** 新包 `server/service/integration/notify` 每分钟读取 `hub.Admin.Overview` 和 `kdlx_*` 表，把问题与 `hub_alert_states` 比较，决定发什么，再交给群机器人。它只读流程数据，流程代码不依赖它。

**Tech Stack:** Go、GORM、testify；Vue 3、TypeScript、Element Plus、vitest

**Spec:** `docs/superpowers/specs/2026-12-28-feishu-group-alerts-design.md`

## Global Constraints

- 消息、接口响应、日志里不能有机器人地址、签名密钥和连接错误原文。
- 发送失败不能影响任何流程。
- 默认关闭；现有流程、同步的行为和现有测试的断言不变。
- Go 命令加 `-mod=mod`，之后还原 `go.mod`；`pnpm run build` 后还原 `web/src/pathInfo.json`。
- 提交格式 `[File Name]: Info about commit.`

## Review Focus

- 连接一直中断，流程每 5 分钟短暂恢复再中断 → 只发一次，不发“已恢复”（Task 2）。
- 机器人地址失效 → 每 5 分钟试一次；修好后问题仍会发出，不丢（Task 2）。
- 流程有问题时被关闭 → 不发“已恢复”（Task 2）。
- 两个后端进程同时检查 → 同一分钟只有一个会发（Task 2）。
- 更换机器人却没填新密钥 → 不会用旧密钥签名（Task 1）。

## Task 1：设置和发送

**Files:** Create `server/model/integration/hub_alert.go`、`server/service/integration/notify/{robot,settings}.go` 及测试；Modify `server/initialize/gorm_biz.go`

**Produces:** `NewService(db *gorm.DB, client *http.Client) *Service`；`(*Service).Setting() (View, error)`；`Save(Input) (View, error)`；`Test(ctx, Input) error`；`ErrInvalid`、`ErrSend`

- [x] 测试：签名等于 Base64(HMAC-SHA256(key=`秒级时间戳\n密钥`, 空内容))；19001、19021、19022、19024 有中文说明；HTTP 200 但没有 `code` 算失败；错误文字不含地址
- [x] 测试：拒绝其他主机、http、别的路径；密文入库；留空保留；换地址不沿用旧密钥；没有地址不能开启
- [x] 实现，运行 `go test -mod=mod ./service/integration/notify/`，提交

## Task 2：检查和去重

**Files:** Create `server/service/integration/notify/{checks,notifier}.go` 及测试

**Produces:** `(*Service).Check(ctx context.Context, flows []hub.Flow, now time.Time) error`

- [x] 测试：设计中每一种问题；第一次、24 小时后、恢复后各发一次；Review Focus 前四项；关闭时不发
- [x] 实现、运行测试、提交

## Task 3：定时、接口、权限

**Files:** Create `server/initialize/alert_timer.go`、`server/api/v1/integration/alert.go`、`server/router/integration/alert.go` 及测试；Modify `timer.go`、`router_biz.go`、各 `enter.go`、`provision.go`、`routes_test.go`、`server/docs/`

**Produces:** `GET/PUT /integration/alert/setting`、`POST /integration/alert/test`

- [x] 测试：响应和操作日志里没有地址、密钥；没有传 `enabled` 时拒绝；路由与权限清单一致；重复注册只有一个定时任务
- [x] 实现、生成 Swagger、运行测试、提交

## Task 4：页面和文档

**Files:** Create `web/src/api/integrationAlert.ts`、`web/src/types/integrationAlert.ts`、`web/src/view/integration/hub/AlertDialog.vue`、`alertDialog.test.ts`；Modify `hub/index.vue`、`aiDoc/`、`docs/integration-connections.md`

- [x] 测试：加载失败不能保存；地址不回显；保存、测试发送的内容正确
- [x] 实现；运行 vitest、typecheck、lint、build；截图核对；提交

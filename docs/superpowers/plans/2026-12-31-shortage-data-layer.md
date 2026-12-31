# 缺料分析：数据层 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 提供统一的只读数据源：默认模拟数据，可切换到金蝶；附 25 个缺料场景和单独存放的标准答案。

**Architecture:** `model/shortage` 定义数据，`service/shortage/source` 提供 `Source` 接口和两个实现。模拟数据由 `cmd/shortage-mockgen` 生成并提交；金蝶实现只通过一个只有 `Query` 的客户端读取，单据和字段来自本地文件。

**Tech Stack:** Go、testify、`math/rand/v2`（PCG）

**Spec:** `docs/superpowers/specs/2026-12-31-shortage-agent-design.md`

本计划只包含第 2 步。计算引擎、Agent、页面在各自开始前再写计划。

## Global Constraints

- 对金蝶只读：不能发出登录和 `ExecuteBillQuery` 以外的请求。
- 不猜单据和字段：缺少时报错并列出名称。
- 任何一类数据读不全都返回错误，不返回部分结果。
- 业务代码不读取标准答案；错误和日志里没有金蝶返回的原文。
- 数量为放大 10⁶ 倍的整数；日期按北京时间，只到天。
- Go 命令用 `GOFLAGS=-mod=mod`，之后还原 `go.mod`；提交格式 `[File Name]: Info about commit.`；不推送。

## Review Focus

- 切换到金蝶但没填连接 ID → 拒绝，不使用默认连接（Task 4）。
- 金蝶返回没见过的库存状态 → 报错并给出这个值，不当成可用（Task 5）。
- 生产订单超过一次查询能放下的数量 → 分批查询，不丢行（Task 5）。
- 用料清单里的物料在物料资料中查不到 → 报错，不当成 0（Task 1）。
- 服务运行过零点 → 模拟数据的基准日跟着变（Task 3）。

## Task 1：数据结构

**Files:** Create `server/model/shortage/{types,snapshot}.go` 及测试

**Produces:** `Qty`（`ParseQty(string) (Qty, error)`、`Units(int64) Qty`、JSON 为数字）；`Date`（`ParseDate`、`DateOf(time.Time)`、`AddDays`、可直接比较和相减；0 表示没有，JSON 为 `YYYY-MM-DD` 或空）；`Snapshot` 及 9 类数据；`(*Snapshot).Validate() error`

- [x] 测试：`0.1+0.2` 相加准确；`1E+2`、`10.0000000000` 可读；空、`1/3`、`1e999` 拒绝；负数保留；日期跨月相加、相减；北京时间零点前后
- [x] 测试：`Validate` 拒绝未知物料、未知生产订单、没有需求日期、没有到货日期、负的库存和采购数量、重复单号、未知状态；错误里有单号
- [x] 实现、运行测试、提交

## Task 2：模拟数据和标准答案

**Files:** Create `server/cmd/shortage-mockgen/{main,scenarios}.go` 及测试、`server/service/shortage/source/mock-data.json`、`server/service/shortage/testdata/answers.json`、`server/service/shortage/answers_test.go`

**Produces:** `generate() *shortage.Snapshot`，基准日 `2027-01-04`

- [x] 测试：两次生成相同，并与提交的文件相同；50 个物料、20 张生产订单；通过 `Validate`；单号都带 `DEMO`
- [x] 测试：答案 25 个缺料、8 个不缺料；按主要原因 5/4/4/4/3/2/3；答案中的订单、物料、单据都存在；1 个逾期、20 个两周内、4 个两周后
- [x] 测试：`server/{api,config,initialize,mcp,model,router,service}` 的非测试代码没有提到 `answers.json`
- [x] 实现生成器；人工推算答案，每条写明推算过程；运行测试、提交

## Task 3：模拟数据源

**Files:** Create `server/service/shortage/source/{source,mock}.go` 及测试

**Produces:** `type Source interface { Load(ctx context.Context) (*shortage.Snapshot, error) }`；`NewMock(base shortage.Date, now func() time.Time) *Mock`，`base` 为 0 时用当天

- [x] 测试：固定基准日时两次结果相同；基准日后移 10 天，所有日期都后移 10 天（用反射检查没有遗漏）；跨过零点后基准日变化；修改返回的数据不影响下一次
- [x] 实现、运行测试、提交

## Task 4：只读金蝶客户端

**Files:** Create `server/service/integration/connectors/kingdee/readonly.go` 及测试；Modify `server/service/integration/saved_connection.go` 及测试

**Produces:** `kingdee.NewReadOnly(config, httpClient, credentials) *ReadOnly`，只有 `Query`；`integration.NewReadOnlyKingdeeClient(db, configID) (*kingdee.ReadOnly, error)`

- [x] 测试：登录和查询可用；同一个 HTTP 客户端用于保存、提交、审核、反审核时，服务器收不到请求；连接 ID 为 0 时拒绝，即使有默认连接
- [x] 实现、运行测试、提交

## Task 5：金蝶数据源和配置

**Files:** Create `server/service/shortage/source/{kingdee,fields}.go`、`kingdee-fields.example.json` 及测试、`server/config/shortage.go`；Modify `server/config/config.go`、`server/config.yaml`、`server/config.docker.yaml`、`server/config.init.yaml`、`source.go`

**Consumes:** Task 3 的 `Source`、Task 4 的 `NewReadOnlyKingdeeClient`

**Produces:** `ReadFields(path string) (Fields, error)`；`NewKingdee(client Querier, fields Fields, now func() time.Time) *Kingdee`；`Open(config config.Shortage, db *gorm.DB) (Source, error)`

- [x] 测试：示例文件列出全部缺少的必填项；字段名不合法、多余的键被拒绝
- [x] 测试：9 类数据正确转换；230 张生产订单分 3 批查询用料清单；没见过的状态报错；任何一次查询失败时返回错误且没有数据；没有未完工订单时不查询其他数据
- [x] 测试：`Open` 默认模拟；未知来源、错误的基准日、没有连接 ID、没有字段文件都报错
- [x] 实现、运行全部后端测试、提交

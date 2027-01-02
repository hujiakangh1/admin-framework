# 缺料分析：计算引擎 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 从一份快照算出每条缺料的数量、主要和次要原因、单据依据和处理建议。

**Architecture:** `service/shortage` 是纯计算：先对全部未结束订单分配供应，再判断原因、生成建议，最后按条件筛选。不读数据库、不访问网络、不调用大模型。结果类型放在 `model/shortage/result.go`，后面的接口和工具直接使用。

**Tech Stack:** Go、testify

**Spec:** `docs/superpowers/specs/2026-12-31-shortage-agent-design.md` 第 5 节

## Global Constraints

- 未领用需求 = 应发 − 已领，小于 0 按 0；缺料 = 未领用需求 − 已分配，最小为 0。
- 需求按需求日期、生产订单号、用料清单号、行号排序；先用可用库存，再用需求日期当天及之前到货、且没有过期的采购。
- 同一份供应不重复分配，也不重复认领。
- 主要原因：先取能解释全部缺口的，再取补缺最多的；相同时按 工程变更 > 库存不可用 > 采购到货晚 > 未下采购 > 库存被占用 > 提前期不准。
- 引擎与标准答案不一致时先查引擎，不为个别场景写死逻辑。

## Review Focus

- 晚到的采购已经分给需求更晚的订单 → 仍是“采购到货晚”，但补缺数量不重复计算（Task 2）。
- 同一订单的两行用同一物料 → 不能说“库存被自己占用”（Task 2）。
- 数据的先后顺序变了 → 结果完全相同（Task 1、2）。
- 待检库存没有来源单号 → 依据和建议显示仓库、批号和“无单据号”，不留空白（Task 3）。
- 需求日期已过 → 建议不能写“提前到过去的日期”（Task 3）。

## Task 1：分配供应

**Files:** Create `server/model/shortage/result.go`、`server/service/shortage/{engine,engine_test,fixture_test}.go`

**Produces:** `Calculate(s *shortage.Snapshot) *shortage.Result`；`Result{BaseDate, Lines}`，`Lines` 是还有未领用需求的全部行；`Line{Order, List, Line, Product, Material, NeedDate, Overdue, Required, Issued, Demand, Allocated, Short, Allocations, Reasons}`

- [x] 测试：库存先于采购；当天到货算、晚一天不算、过期未到不算；日期优先，同日按单号；超领按 0；已完工、结案、作废不算；待检和冻结不分配
- [x] 测试：300 份随机数据中，每份供应分出的数量不超过原数量，缺料 = 需求 − 分配，缺料时没有剩余的可用供应；打乱输入结果相同
- [x] 实现、运行测试、提交

## Task 2：原因

**Files:** Create `server/service/shortage/{reasons,reasons_test}.go`

**Produces:** `Reason{Code, Primary, Covers, Evidence, Advice}`；`Line.Reasons` 主要原因在最前；编码 `engineering_change`、`stock_unavailable`、`purchase_late`、`not_purchased`、`stock_taken`、`lead_time`、`unknown`

- [x] 测试：7 种原因各自成立和差一点不成立；补缺数量按需求先后认领；主要原因的三条规则；Review Focus 前三项
- [x] 测试：25 个场景的数量、原因、单据号与标准答案一致，8 个干扰场景不缺料，没有多出的缺料
- [x] 实现、运行测试、提交

## Task 3：建议、筛选和汇总

**Files:** Create `server/service/shortage/{advice,query}.go` 及测试

**Produces:** `(Reason).Advice`；`Filter{From, To, Overdue, Order, Material, Reason}`；`NextDays(base Date, days int) Filter`；`Select(r *Result, f Filter) []Line`；`Summarize(lines []Line) Summary{Orders, Materials, Earliest}`

- [x] 测试：每种原因的建议含单据号和数量；Review Focus 后两项
- [x] 测试：两周含当天共 14 天，默认带上已逾期；筛选不改变数量；汇总不重复计数
- [x] 实现、运行全部后端测试、提交

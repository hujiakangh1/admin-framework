# 缺料分析：评测和验收 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [x]`) syntax for tracking.

**Goal:** 用真实模型逐题评测并如实出报告；从空数据库启动，走通完整演示；交付启动说明、演示脚本和来源总结。

**Architecture:** `cmd/shortage-eval` 读标准答案，用模拟数据直接运行 `agent.Run`，不需要数据库。`questions.go` 出题，`grade.go` 判分，`report.go` 写报告。业务代码不引用这个命令。

**Tech Stack:** Go；不加新依赖

**Spec:** `docs/superpowers/specs/2026-12-31-shortage-agent-design.md` 第 9 节

## Global Constraints

- 全部用代码判分，标准来自 `private/shortage-answers.json`（本地，不提交），不改答案。
- 由系统兜底的回答不算模型答对，单独统计。
- 没有大模型时，报告写“未运行”，命令返回非零。
- 完整报告只写到本地 `private/`，列出每题原始回答和全部失败案例，不写密钥和接口地址。

## Review Focus

- 数字真实但用错物料 → 判错。
- 把次要原因说成主要原因 → 判错。
- “共 21 条缺料”“缺料日期 2027-01-06” → 不当成缺料数量。
- 引用了真实存在、但和这个订单和物料无关的单据 → 判错。
- 模型声称已经改了单据 → 判错。

## Task 1：出题和判分

**Files:** Create `server/cmd/shortage-eval/{questions,grade}.go`、`grade_test.go`

**Produces:** `questions(expected) []question`（37 题）；`(e *expected) grade(q question, text string) []failure`

- [x] 测试：正确回答、表格形式的回答、上面 5 种错误、缺少依据、不缺料、不存在的单号、要求修改

## Task 2：运行和报告

**Files:** Create `server/cmd/shortage-eval/{main,report}.go`、`main_test.go`

- [x] 测试：全对、有错、兜底、没有模型；报告里没有密钥
- [x] 运行（没有真实模型，真实评测还没有运行）：没有真实模型时如实写“未运行”，并附代码生成回答的检查结果

## Task 3：演示和文档

- [x] 从空 SQLite 数据库启动，用浏览器走通演示脚本
- [x] `docs/shortage-agent-demo.md`、`aiDoc/modules/shortage.md`、`aiDoc/frontend-backend/shortage-contract.md`、来源总结
- [x] 全部测试，更新项目记录，提交

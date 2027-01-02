# 缺料分析：页面 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [x]`) syntax for tracking.

**Goal:** 一个页面看到缺料汇总和清单，点开看单据依据，并在侧边提问，看到回答和工具调用过程。

**Architecture:** `index.vue` 管汇总、筛选和清单；`LineDrawer.vue` 按订单、用料清单号、行号读取一条明细；`AskPanel.vue` 管对话。两处都用 `shortage.ts` 里的文字转换。事件流解析放在 `utils/eventStream.ts`。

**Tech Stack:** Vue 3、TypeScript、Element Plus、Vitest；不加新依赖

**Spec:** `docs/superpowers/specs/2026-12-31-shortage-agent-design.md` 第 8 节

## Global Constraints

- 页面不计算数量和原因，只显示接口返回的值。
- 模拟数据始终有标记；默认显示“未来两周”，和示例问题的数字一致。
- 大模型不可用或对话失败时，左侧清单不受影响。
- 回答是 Markdown，用现有的 `MarkdownArticle` 显示（已过滤脚本和外部图片）。
- 沿用标准成本页面的结构和样式变量，窄屏时对话区在清单下方。

## Review Focus

- 快速切换筛选 → 只显示最后一次的结果，旧结果晚到也不覆盖。
- 取数失败 → 显示后端给的原因，可以重试，不显示旧的清单。
- 连接中途断开、没有收到回答 → 明确提示，不一直转圈。
- 输入法选词时按回车 → 不发送。
- 一个中文字被拆在两段网络数据里 → 不乱码。

## Task 1：接口、事件流和文字转换

**Files:** Create `web/src/{types,api}/shortage.ts`、`web/src/utils/eventStream{,.test}.ts`、`web/src/view/production/shortage/shortage.ts`

**Produces:** `readEvents(body, onEvent: (name, data) => void): Promise<void>`；`askShortage(question, conversation, onCall, signal): Promise<ShortageReply>`；`describeEvidence(evidence, unit, baseDate): string`

- [x] 测试：事件跨段、中文跨段、心跳、末尾没有空行

## Task 2：清单和明细

**Files:** Create `web/src/view/production/shortage/{index,LineDrawer}.vue`、`shortage.test.ts`

- [x] 测试：汇总和模拟标记；默认 14 天；筛选参数；空结果说明；失败和重试；旧结果晚到；明细里的分配、主次原因、依据、建议

## Task 3：对话

**Files:** Create `web/src/view/production/shortage/AskPanel.vue`

- [x] 测试：示例问题、调用过程、回答、依据表；模型不可用的说明；停止；普通 JSON 错误；连接中断；新对话；恢复上次对话

## Task 4：菜单和验证

**Files:** Modify `server/service/shortage/provision.go`；Create `server/service/shortage/provision_test.go`

- [x] 测试：菜单的组件文件存在
- [x] 前端全部测试、lint、类型检查、构建；浏览器中走通并截图；提交

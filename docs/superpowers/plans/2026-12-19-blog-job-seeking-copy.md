# 公开博客求职场景文案 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 把公开博客写死的客户导向文案替换为中性的职业口吻，便于放进简历展示。

**Architecture:** 只改 Vue 模板中的静态文案和后台表单标签，不动接口、字段与样式。用读取源码的 Vitest 测试锁定新文案存在、旧文案消失（沿用 `blog-admin.test.ts` 读源码的做法）。

**Tech Stack:** Vue 3、Vitest

**Spec:** `docs/superpowers/specs/2026-12-19-blog-job-seeking-copy-design.md`

## Global Constraints

- 不出现“求职中 / 正在找工作 / 求职”字样。
- 字段名 `biography`、`professionalFocus`、`collaborationApproach` 不变。
- 不新增样式类、不改布局。
- 所有新文案逐字取自设计文档“文案对照”表。

## Review Focus

- 后台站点资料表单标签与公开页“关于我”三节标题不一致 → 后台标签改为“工作经历 / 技术能力 / 工作方式”，测试一并断言。
- 客户导向用语残留在其他公开页面 → 测试断言 `web/src/view/public/` 与 `ContactPanel.vue` 中不再含“项目合作”“协作方式”“COLLABORATION”。
- 站点资料为空时首页回退文案仍可读 → 不改回退文案，无需测试。

---

### Task 1: 替换公开页与后台表单文案

**Files:**
- Modify: `web/src/view/public/home/index.vue`
- Modify: `web/src/view/public/about/index.vue`
- Modify: `web/src/view/public/cases/detail.vue`
- Modify: `web/src/components/public/ContactPanel.vue`
- Modify: `web/src/view/blog/components/ProfileForm.vue`
- Test: `web/src/view/public/public-copy.test.ts`

**Interfaces:** 无（纯文案）。

- [ ] **Step 1: 写失败测试 `public-copy.test.ts`**

读取上面五个文件源码，断言：
- home 含 `看我做过的项目`、`技术文章`、`二次开发 · 系统集成 · 全栈交付`、`我能负责的工作。`、`代表项目`、`我负责什么、解决了什么问题、带来了什么结果`；
- about 含 `ABOUT / EXPERIENCE`、`经历、技术能力与工作方式。`、`工作经历`、`技术能力`、`工作方式`；
- ContactPanel 含 `欢迎联系。`、`工作机会、技术交流，欢迎通过以下渠道联系。`；
- cases/detail 含 `了解我的经历 ↗`；
- ProfileForm 含 `label: '工作经历'`、`label: '技术能力'`、`label: '工作方式'`；
- 以上所有公开页文件均不含 `项目合作`、`协作方式`、`COLLABORATION`、`求职`。

- [ ] **Step 2: 运行确认失败**

Run: `npx vitest run src/view/public/public-copy.test.ts`
Expected: FAIL（新文案不存在）

- [ ] **Step 3: 按设计文档文案对照表逐条替换**

案例副标题放在 home 案例板块 `section-heading` 的第一个 `<div>` 内、`<h2>` 之后，用 `<p class="section-note">`（复用现有类）。

- [ ] **Step 4: 运行确认通过**

Run: `npx vitest run src/view/public/public-copy.test.ts`
Expected: PASS

- [ ] **Step 5: 全量检查**

Run: `npm run lint && npm run test:unit && npm run build`
Expected: 全部通过

- [ ] **Step 6: 更新业务记忆与索引并提交**

新增 `aiDoc/memory/business/2026-12-19-blog-job-seeking-copy.md`，在 `demand-index.md` 末尾追加一行。按文件分别提交，消息格式 `[File Name]: Info about commit.`

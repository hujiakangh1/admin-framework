# 博客第一批体验优化 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 写文章不丢稿、返回列表不丢位置、首页更轻、全站有描述和分享信息。

**Architecture:** 只改 `web/`。防丢稿和返回位置各放一个组合函数，页面只接线；地址校验与代码高亮拆成独立模块，让首页不再依赖正文渲染。

**Tech Stack:** Vue 3 / TypeScript / vue-router、Element Plus、Vitest、Playwright 验收脚本

**Spec:** `docs/superpowers/specs/2026-12-25-blog-first-batch-polish-design.md`

## Global Constraints

- 不改后端、数据库、`deploy/`；不新增依赖。
- 公开页不出现“求职”字样。
- 提交格式 `[File Name]: Info about commit.`；格式遵循 `web/.prettierrc`。

## Review Focus

- 保存成功后仍留着暂存，下次误报“有未保存内容” → 保存后暂存清除，且不会被迟到的定时写入写回（Task 1）。
- 本机存储不可用或已满 → 编辑照常，提示暂存失败，不报错（Task 1）。
- 暂存后服务器内容又更新 → 恢复前提示会覆盖较新内容（Task 1）。
- 点过文章目录后再点“返回” → 一次回到列表原位置（Task 2）。
- 后退后再从导航进入同一列表 → 从顶部开始并重新请求，不显示旧列表（Task 2）。

---

### Task 1: 编辑器防丢稿

**Files:**
- Create: `web/src/view/blog/components/localDraft.ts`、`localDraft.test.ts`、`useDraftGuard.ts`、`useDraftGuard.test.ts`（同目录）
- Modify: `ArticleFormDialog.vue`、`CaseFormDialog.vue`（同目录）

**Interfaces:**
- `localDraft.ts`：`draftKey(userId: number | string, kind: 'article' | 'case', id?: number): string`；`readDraft<T>(key): LocalDraft<T> | null`；`writeDraft<T>(key, draft): boolean`；`clearDraft(key): void`；`LocalDraft<T> = { value: T; savedAt: string; baseUpdatedAt: string }`
- `useDraftGuard<T>({ form, payload }): { note, start(options), confirmClose(): Promise<boolean>, finish() }`；`start({ key, updatedAt, keep })`，`keep` 为恢复时不覆盖的字段。

- [ ] 写失败测试：键按用户、类型、编号区分；损坏的 JSON 当作没有；存储抛错时 `writeDraft` 返回 `false`；修改 1 秒后写入，改回原样则删除；`finish()` 后迟到的定时器不再写入；无修改直接关闭、有修改先确认；恢复、不恢复、基准时间变化时的提示；`keep` 字段保留；`pagehide` 立即写入。
- [ ] 运行 `npx vitest run src/view/blog/components`，Expected: FAIL
- [ ] 实现并接到两个编辑窗口（`:before-close`、取消按钮、底部提示）
- [ ] 再次运行，Expected: PASS；提交

### Task 2: 返回列表保留位置

**Files:**
- Create: `web/src/composables/usePublicVisits.ts`、`usePublicVisits.test.ts`、`web/src/components/public/BackLink.vue`
- Modify: `web/src/view/public/layout/index.vue`、`articles/detail.vue`、`cases/detail.vue`、`web/src/components/public/CertificationGallery.vue`

**Interfaces:**
- `usePublicVisits(portal: Ref<HTMLElement | null>): { visitKey: Readonly<Ref<string>> }`，布局用 `<KeepAlive :exclude :max="10">` 与 `:key="visitKey"`。

- [ ] 写失败测试（真实 router + jsdom）：后退恢复同一 `visitKey` 和滚动值；重新进入得到新 `visitKey` 且滚动为 0；仅锚点变化时两者不变；后退后走新路径，旧的前进记录作废。
- [ ] 运行 `npx vitest run src/composables`，Expected: FAIL
- [ ] 实现；目录点击改为滚动加 `router.replace({ hash })`
- [ ] 再次运行，Expected: PASS；提交

### Task 3: 首页瘦身

**Files:**
- Create: `web/src/utils/blogSafeUrl.ts`、`web/src/utils/highlight.ts`、`web/src/utils/highlight.test.ts`
- Modify: `web/src/utils/blogMarkdown.ts` 及 `safeBlogImage` / `sanitizeBlogHref` 的引用方、`previewCodeDialog.vue`

- [ ] 写失败测试：`highlight.ts` 支持 `csharp, sql, python, vbnet, javascript, go, json, xml, powershell, dockerfile, nginx`，不含 `isbl`；公开卡片组件与首页源码不引用 `@/utils/blogMarkdown`；`src` 内不再直接 `import 'highlight.js'`。
- [ ] 运行确认失败 → 实现 → 运行确认通过；提交
- [ ] 构建后实测首页下载量，Expected: 不含 `vendor-markdown`

### Task 4: 全站搜索与分享信息

**Files:**
- Create: `web/public/robots.txt`、`web/src/composables/usePageDescription.ts`、`usePageDescription.test.ts`、`web/src/view/public/public-meta.test.ts`
- Modify: `web/index.html`、`articles/detail.vue`、`cases/detail.vue`

**Interfaces:**
- `usePageDescription(source: () => string | undefined): void`，空值或离开时恢复 `index.html` 的描述。

- [ ] 写失败测试：`index.html` 含规格中的描述、关键词与 `og:title / og:description / og:type / og:site_name / og:locale`，不含“后台管理框架”；`robots.txt` 禁止 `/admin /layout /login /init /scanUpload`，不禁止 `/` 与 `/api`；切换与离开时描述正确。
- [ ] 运行确认失败 → 实现 → 运行确认通过；提交

### Task 5: 验收与文档

- [ ] 修好并扩展 `web/tests/blog-browser.cjs`：Esc 确认、刷新后恢复草稿、返回列表位置与已加载数量、点目录后返回。
- [ ] 运行 `npm run lint`、`npm run typecheck`、`npm run test:unit`、`npm run build` 与验收脚本，Expected: 全部通过
- [ ] 更新 `aiDoc/frontend-backend/blog-public-admin-contract.md`、业务记忆与需求索引；提交

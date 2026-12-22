# 公开博客精简完善 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 案例能写明本人角色，首页先看到代表项目，关于我更直观。

**Architecture:** 案例模型加一个可选字段，经现有 Request → Service → Response 传到后台表单、公开卡片和详情。其余为 Vue 模板与 `public.scss` 的小改动；技术能力拆行放在独立纯函数里。

**Tech Stack:** Go / Gin / GORM、Vue 3 / TypeScript、Vitest、testify

**Spec:** `docs/superpowers/specs/2026-12-22-blog-lean-refinement-design.md`

## Global Constraints

- 接口字段 `myRole`，数据库列 `my_role`，GORM 标签 `size:300;not null;default:''`，最多 300 字（按字符），保存时去首尾空格。
- 不是发布必填项；为空时公开页整行不显示。
- 公开页不出现“求职”字样；不编造角色、经历或成果。
- 首页顺序：开头介绍 → 代表项目 → 能力 → 认证 → 开源项目 → 文章 → 联系。
- 只用现有颜色变量；Prettier 规则见 `web/.prettierrc`；提交格式 `[File Name]: Info about commit.`
- 前端没有组件挂载测试工具，不新增依赖：纯逻辑用单元测试，模板用读源码测试（同 `public-copy.test.ts`），显示效果用浏览器核对。

## Review Focus

- 在案例列表“保存排序”后已填角色被清空 → 排序不影响角色（Task 2）。
- 300 个汉字的角色被误判超长 → 按字符数计，300 字可存、301 字拒绝（Task 1）。
- 编辑已发布的旧案例、角色为空 → 照常保存，公开页不出现空的“我的角色：”（Task 1、2）。
- 技术能力某行没有冒号或含网址 → 整行显示，不丢字、不在 `://` 处拆开（Task 3）。
- 头像缺失或加载失败 → 标题区不留空位、不显示破图（Task 3）。

---

### Task 1: 后端案例字段 `myRole`

**Files:**
- Modify: `server/model/blog/case_study.go`、`server/model/blog/request/blog.go`、`server/model/blog/response/blog.go`、`server/service/blog/case_study.go`
- Modify: `server/docs/`（Swagger）、`aiDoc/frontend-backend/blog-public-admin-contract.md`
- Test: `server/service/blog/case_study_test.go`、`server/initialize/auto_upgrade_schema_test.go`、`server/api/v1/blog/public_test.go`

**Interfaces:**
- Produces: `CaseStudy.MyRole string`；`SaveCaseStudyReq.MyRole` 与 `PublicCaseSummary.MyRole`，JSON 均为 `myRole`。详情和管理端响应经嵌入自动带上。

- [ ] **Step 1: 写失败测试**
  - `TestCaseServiceSavesAndExposesMyRole`：以 `"  方案设计、接口联调  "` 保存并发布；断言 `Save` 返回值、`ListPublic` 条目、`FindPublicBySlug`、`FindAdminByID` 的 `MyRole` 都等于 `"方案设计、接口联调"`。
  - `TestCaseServiceLimitsMyRoleByCharacters`：`strings.Repeat("角", 300)` 保存成功；301 个返回 `EqualError` `"我的角色超出长度限制"`，且原记录不变。
  - `TestCaseServiceMyRoleIsOptional`：空角色可发布，发布后再次保存成功，公开详情 `MyRole` 为 `""`。
  - `TestUpgradeAddsCaseStudyMyRoleColumn`：仿 `TestUpgradeAddsGitHubProjectPlatformColumn`，旧表已有一行，升级后该行 `my_role` 为 `""`。
  - 在 `TestPublicCaseDetailHasNoAdminFields` 中断言响应含 `myRole`。

- [ ] **Step 2: 运行确认失败**

Run: `cd server && go test ./service/blog/ ./initialize/ ./api/v1/blog/`
Expected: FAIL（`MyRole` 未定义）

- [ ] **Step 3: 实现**
  - 在 `Save` 中用现有 `bounded(value, 300, "我的角色")` 校验去空格后的值，放在开启事务前。
  - `ListPublic` 与 `FindPublicBySlug` 的 `Select` 都加 `"my_role"`；`toPublicCaseSummary` 映射该字段。
  - 不加入发布必填校验。

- [ ] **Step 4: 运行确认通过**

Run: `cd server && gofmt -l model/blog service/blog initialize api/v1/blog && go vet ./service/blog/ && go test ./...`
Expected: `gofmt` 无输出，测试全部 PASS

- [ ] **Step 5: 更新 Swagger 与接口契约并提交**

用 `go.mod` 中的 swag 版本执行 `swag init`；若产生无关改动，只保留 `myRole` 相关部分。契约文档第 11、36 行的字段列表加入 `myRole`，并注明可选、最多 300 字。

---

### Task 2: 后台填写与公开展示“我的角色”

**Files:**
- Modify: `web/src/types/blog.ts`、`web/src/view/blog/components/editor.ts`、`web/src/view/blog/components/CaseFormDialog.vue`
- Modify: `web/src/components/public/CaseCard.vue`、`web/src/view/public/cases/detail.vue`、`web/src/style/public.scss`
- Test: `web/src/view/blog/components/editor.test.ts`、`web/src/view/public/public-layout.test.ts`（新建）

**Interfaces:**
- Consumes: 接口字段 `myRole: string`（Task 1）。
- Produces: `PublicCaseSummary.myRole: string`；`casePayload()` 返回值含 `myRole`，默认 `''`。

- [ ] **Step 1: 写失败测试**
  - `editor.test.ts`：`casePayload({ myRole: '接口联调', sortOrder: 3 }).myRole` 为 `'接口联调'`；`casePayload().myRole` 为 `''`；`missingCaseFields(casePayload())` 不含“我的角色”。“保存排序”走同一个 `casePayload(row)`，由此锁定。
  - `public-layout.test.ts` 读源码：`CaseCard.vue` 含 `v-if="item.myRole"` 与 `我的角色：`；`cases/detail.vue` 同样包含，且其位置在 `item.resultSummary` 之后、`technology-stack` 之前；`CaseFormDialog.vue` 含 `v-model="form.myRole"` 与 `maxlength="300"`。

- [ ] **Step 2: 运行确认失败**

Run: `cd web && npx vitest run src/view/blog/components/editor.test.ts src/view/public/public-layout.test.ts`
Expected: FAIL

- [ ] **Step 3: 实现**
  - 表单项放在“一句话成果”之后，标签“我的角色（选填）”，占位文字 `例如 方案设计、BOS 插件开发、接口联调`；结构化预览在有值时显示“我的角色：……”。
  - 卡片放在 `card-description` 之后；卡片与详情共用新样式类 `.case-role`。

- [ ] **Step 4: 运行确认通过并提交**

Run: 同 Step 2，另加 `npm run typecheck`
Expected: PASS

---

### Task 3: 首页顺序、能力卡片与关于我

**Files:**
- Create: `web/src/utils/skillLines.ts`、`web/src/utils/skillLines.test.ts`
- Modify: `web/src/view/public/home/index.vue`、`web/src/view/public/about/index.vue`、`web/src/style/public.scss`
- Test: `web/src/view/public/public-layout.test.ts`

**Interfaces:**
- Produces: `parseSkillLines(text: string): { name: string; detail: string }[]`

- [ ] **Step 1: 写失败测试**

```ts
expect(parseSkillLines('BOS 二次开发：表单插件。\r\n\r\n  集成: 金蝶：领星  ')).toEqual([
  { name: 'BOS 二次开发', detail: '表单插件。' },
  { name: '集成', detail: '金蝶：领星' }
])
expect(parseSkillLines('熟悉财务流程')).toEqual([{ name: '', detail: '熟悉财务流程' }])
expect(parseSkillLines('https://example.test/a')).toEqual([
  { name: '', detail: 'https://example.test/a' }
])
expect(parseSkillLines('文档 https://example.test：说明')).toEqual([
  { name: '文档 https://example.test', detail: '说明' }
])
expect(parseSkillLines('：只有说明')).toEqual([{ name: '', detail: '：只有说明' }])
expect(parseSkillLines('只有名称：')).toEqual([{ name: '', detail: '只有名称：' }])
expect(parseSkillLines(' \n ')).toEqual([])
```

  `public-layout.test.ts` 读源码：
  - home 中 `SELECTED WORK`、`WHAT I DO`、`PROFESSIONAL CERTIFICATIONS`、`OPEN SOURCE`、`ENGINEERING NOTES`、`<ContactPanel` 依次出现；
  - home 的 `capability-grid` 到其 `</section>` 之间不含 `↗`；`public.scss` 不含 `.capability-grid article > span:last-child`；
  - about 含 `safeBlogImage(getUrl(`、`@error=` 与 `parseSkillLines(`。

- [ ] **Step 2: 运行确认失败**

Run: `cd web && npx vitest run src/utils/skillLines.test.ts src/view/public/public-layout.test.ts`
Expected: FAIL

- [ ] **Step 3: 实现**
  - 整体移动首页案例板块，不改内容。移除能力卡片箭头及浅色、深色两处样式；深色规则里的 `.state-mark` 要保留。
  - 头像：`safeBlogImage(getUrl(profile.avatarUrl) || '')` 有值且未触发 `error` 时才渲染，96px 圆形、`object-fit: cover`，`alt="个人头像"`；头像地址变化时重置失败标记。职业定位显示在“关于我”标题下，没有值时不显示。
  - 技术能力用 `<dl>` 展示；`name` 为空时说明占满整行；解析结果为空时显示“资料正在整理中。”。手机宽度沿用现有断点改为上下排列。

- [ ] **Step 4: 运行确认通过**

Run: `cd web && npm run lint && npm run typecheck && npm run test:unit && npm run build`
Expected: lint 0 errors，其余全部通过；构建若改动 `src/pathInfo.json` 则还原

- [ ] **Step 5: 浏览器核对**

用 Playwright 拦截公开接口返回模拟数据，在 1280px 与 390px、浅色与深色下查看首页、案例详情、关于我；另测头像为空、头像 404、角色为空三种情况。
Expected: 无横向溢出、无破图、无空的“我的角色：”

- [ ] **Step 6: 更新业务记忆与索引并提交**

新增 `aiDoc/memory/business/2026-12-22-blog-lean-refinement.md`，`demand-index.md` 追加一行。

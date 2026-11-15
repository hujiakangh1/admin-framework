# Blog Certification Showcase Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 为现有博客加入可由后台维护的认证展示，支持飞书及金蝶等机构。

**Architecture:** 在站点资料单例中持久化认证 JSON，复用已有读写 API 和媒体选择器；公共 DTO 过滤非公开认证。Vue 门户增加独立认证页、首页精选卡片和关于页入口。

**Tech Stack:** Go / Gin / GORM、Vue 3 / TypeScript、现有 Element Plus 和媒体库、Vitest 与浏览器验收。

**Spec:** docs/superpowers/specs/2026-11-04-blog-certification-showcase-design.md

## Global Constraints

- 不写入真实证书、获证时间、编号、个人资料或新依赖；不操作线上环境。
- 最多 50 条；名称和机构各 200 字符；验证链接最多 1024 字符，仅 HTTPS 且禁止用户信息。
- 日期为真实 YYYY-MM-DD，截止日不得早于获证日；按 Asia/Shanghai 判断过期，截止日当天仍有效。
- 公开项要求名称、机构，以及图片或验证链接至少之一；新项默认不公开、不精选。
- 图片复用受保护媒体库和可信上传校验；首页最多四条公开精选；排序升序，同序保持录入顺序。
- 旧保存请求遗漏认证字段保留已有数据，显式 [] 才清空。
- 当前隔离工作区内实施；不自动提交、推送或发布。保留已有案例草稿文件。

## Review Focus

- 旧客户端遗漏字段不得误删认证：Task 1 覆盖遗漏/null/[] 保存行为。
- 私有精选记录不得泄露：Task 1 JSON 响应断言；Task 2 公共预览选择断言。
- 时区跨日与截止日当天：Task 2 使用 UTC 跨上海午夜固定时刻验证。
- 表单别名引用不得污染原资料：Task 2 深拷贝测试及 Task 3 浏览器编辑预览验证。
- 旧公共响应无认证字段、失效图片及键盘预览：Task 2 空值测试；Task 3 浏览器覆盖。

## Task 1: 后端持久化与公开合约

**Files:** 新增 `server/service/blog/certifications.go`、`certifications_test.go`；修改 `server/model/blog/site_profile.go`、`request/blog.go`、`response/blog.go`、`server/service/blog/site_profile.go`；API 边界测试按需放 `server/api/v1/blog/admin_test.go`。

**Interfaces:** 模型 `Certification` 含 name/issuer/issuedOn/expiresOn/imageUrl/verificationUrl/sortOrder/isPublic/featured；公共 `PublicCertification` 不带 isPublic。保存请求 `Certifications *[]blog.Certification`，后台 DTO 顶层覆盖内嵌公共 DTO 的同名字段。

- [x] 写服务测试，通过 JSON 绑定模拟新字段，断言公开过滤、名称规范化、排序、遗漏/null 保留与 [] 清空；格式/媒体/数量校验应失败且不改变已有数据。
- [x] 运行 `go test ./service/blog -run Certification -count=1`，确认缺少功能的断言失败。
- [x] 实现模型、事务保存、解码与公共转换、参数校验。null 与遗漏一致，显式 [] 清空。错误使用现有 validationError。
- [x] 运行上述测试及 `go test ./service/blog ./model/blog ./api/v1/blog ./router/blog`，预期通过。

## Task 2: 前端模型与展示选择规则

**Files:** 修改 `web/src/types/blog.ts`、`view/blog/components/editor.ts`；新增 `web/src/utils/certifications.ts`、`certifications.test.ts`；修改 `editor.test.ts`、`router/public-routes.test.ts`。

**Interfaces:** `PublicCertification`、`Certification extends PublicCertification`；公开资料 `certifications` 数组；管理资料覆盖为 Certification[]。`profilePayload(value?: Partial<AdminSiteProfile>)` 深拷贝；`publicCertifications`、`featuredCertifications`、`isCertificationExpired` 用于真实消费者。

- [x] 先写选择、稳定排序、四条上限、私有过滤、旧数据空数组、上海日期边界、深拷贝和匿名路由测试。
- [x] 运行 `npm run test:unit -- src/utils/certifications.test.ts src/view/blog/components/editor.test.ts src/router/public-routes.test.ts`，观察缺失行为失败。
- [x] 实现类型、纯函数及表单 payload，注册 `/certifications` 公共路由；与页面同时完成，避免悬空导入。
- [x] 重跑单元测试，预期通过。

## Task 3: 后台编辑与门户页面

**Files:** 新增 `web/src/view/blog/components/CertificationEditor.vue`、`web/src/components/public/CertificationCard.vue`、`CertificationGallery.vue`、`web/src/view/public/certifications/index.vue`；修改 `ProfileForm.vue`、public home/about/layout、`web/src/style/public.scss`、`web/tests/blog-browser.cjs`。

**Interfaces:** 后台编辑器 v-model Certification[]；卡片接受 PublicCertification，图库处理图片预览与键盘关闭。门户使用 Task 2 的选择与过期函数，私有记录不进入预览。

- [x] 先扩展合成浏览器验收，验证导航、首页四条精选、认证页排序/缺图/放大/关闭、公开预览过滤、后台新增保存及重载。
- [x] 在旧构建上运行浏览器验收，观察缺少认证入口的失败。
- [x] 实现后台可重复表单与媒体选择；认证页状态与重试；首页精选、关于页入口；响应式卡片和可访问图片预览。所有文字按文本渲染。
- [x] 构建并运行浏览器验收，预期通过；检查桌面与移动端截图。

## Task 4: 文档、合约与最终验证

**Files:** 修改 `aiDoc/frontend-backend/blog-public-admin-contract.md`、`docs/operations/blog-provision.md`、`docs/content/blog-initial-content-checklist.md`、`server/docs/docs.go`、`swagger.json`、`swagger.yaml`。

**Interfaces:** 仍使用现有 `/blog/site-profile` 和 `/public/site-profile`，错误与鉴权封套不变；部署沿用 blog-provision migrate。

- [x] 同步认证字段、保存兼容语义、后台操作及迁移说明，生成 Swagger，检查只包含预期差异。
- [x] 运行 gofmt、博客相关 Go 测试和 `go test ./...`；记录已有完整套件失败。
- [x] 运行全部前端单元测试、类型检查、lint、build 与浏览器验收。
- [x] 独立代理只读审阅整体差异；已为验证链接端口越界写出失败测试并修复，回归验证通过，交付未提交代码与部署说明。完整 Go 套件仍有已记录的原有 AST fixture 失败。

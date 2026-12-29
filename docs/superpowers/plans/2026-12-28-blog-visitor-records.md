# 博客访客记录与专属链接 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 后台能看到谁访问了博客、看了什么，并用专属链接认出是哪份简历带来的访问。

**Architecture:** 公开页面布局在每次切换页面时向 `POST /public/visits` 上报；后端限流、过滤、校验后写入三张新表。后台新增「访客记录」页面，读取列表、汇总和专属链接。地区由本机离线库 ip2region 查询。

**Tech Stack:** Go + Gin + GORM（MySQL 生产 / SQLite 测试）、ip2region xdb、testify；Vue 3 + TS + Element Plus、vitest。

**Spec:** `docs/superpowers/specs/2026-12-28-blog-visitor-records-design.md`

## Global Constraints

- 新访问的间隔 30 分钟；每次访问最多 200 页；每个 IP 每分钟最多 60 次；请求正文最多 4 KB；专属链接最多 200 个，名字 1–50 字、单行；代码 8 位，字符集 `abcdefghjkmnpqrstuvwxyz23456789`；保留 180 天（`4320h`）。
- `POST /public/visits` 无论是否记录都返回 `code: 0`；它是唯一的匿名写接口。
- 日期按北京时间，用 `time.FixedZone`：生产是 Windows，没有时区数据文件。
- 写库和比较时间一律用 UTC。
- 只能用 `GOFLAGS=-mod=mod` 跑 Go 命令；`server/go.mod` 只手工加 ip2region 一行（`v0.0.0-20260901011515-c1a1fc7d5941`），其余改动还原；`go.sum` 不提交。
- 前端上报失败不提示、不重试。
- 所有取来源 IP 的地方用 `c.ClientIP()`。

## Review Focus

- 数据库没有这三张表或写入失败：公开页面照常，接口仍返回 `code: 0` → Task 3 `TestRecordVisitAlwaysSucceedsForVisitors`。
- 微信转发给地址加 `?from=singlemessage`，或 `ref` 是不认识的代码：照常记录，不归到任何链接 → Task 2 `TestRecordIgnoresUnknownRef`。
- 链接删除后有人再打开：访问照常记录，不再归到该链接；旧记录仍显示名字 → Task 2 `TestDeletedLinkKeepsHistory`。
- 文章改名、下线或删除后看历史：列表显示现在的标题，不丢记录 → Task 2 `TestVisitListShowsCurrentTitles`。
- 浏览器禁用本地存储：上报不报错，同一次打开内编号不变 → Task 5 `keeps one id when storage is unavailable`。

---

### Task 1: 识别来源、设备、爬虫和地区

**Files:**
- Create: `server/service/blog/visit_client.go`、`server/service/blog/visit_region.go`、`server/resource/ip2region/ip2region_v4.xdb`、`server/resource/ip2region/README.md`
- Modify: `server/go.mod`、`THIRD_PARTY_NOTICES.md`
- Test: `server/service/blog/visit_client_test.go`、`server/service/blog/visit_region_test.go`

**Interfaces:**
- Produces:
  - `func isBot(userAgent string) bool`（空 UA 也算）
  - `func parseClient(userAgent string) (device, browser string)`
  - `func sourceLabel(referrerHost, browser string) string`
  - `func cleanReferrerHost(raw string) string`：合法域名转小写，否则空
  - `type RegionFinder struct`；`func NewRegionFinder(path string) *RegionFinder`；`func (f *RegionFinder) Find(ip string) string`；首次使用时加载，失败只记一次日志并返回空
  - `const RegionDataPath = "resource/ip2region/ip2region_v4.xdb"`

- [ ] **Step 1: 写失败测试**
  - `TestIsBot`：Baiduspider、Googlebot、bingbot、HeadlessChrome、curl、python-requests、空串为真；普通 Chrome、微信、iPhone Safari 为假。
  - `TestParseClient`：Windows Edge → `Windows`/`Edge`；iPhone 微信 → `iPhone`/`微信`；Android 飞书 → `Android`/`飞书`；鸿蒙 → `鸿蒙`；企业微信 → `企业微信`，不是 `微信`；Mac Safari → `Mac`/`Safari`；不认识 → `未知设备`/`其他浏览器`。
  - `TestSourceLabel`：`www.baidu.com`→`百度搜索`；`www.zhipin.com`→`BOSS直聘`；`notbaidu.com`→`notbaidu.com`；空 + `微信`→`微信`；空 + `Chrome`→`直接打开`。
  - `TestRegionFinder`：`116.25.146.177`→`广东 深圳`；`202.96.209.5`→`上海`；`203.198.7.66`→`香港`；`8.8.8.8`→`美国`；`127.0.0.1`→`内网`；`2001:db8::1` 和非法值→空；文件不存在→空且不 panic；并发查询在 `-race` 下通过。
- [ ] **Step 2: 确认失败**：`cd server && GOFLAGS=-mod=mod go test ./service/blog -run 'IsBot|ParseClient|SourceLabel|RegionFinder'` → 编译失败
- [ ] **Step 3: 实现**。数据文件取自 Go 模块代理的 `github.com/lionsoul2014/ip2region@v3.18.0`，与读取库同一提交；整个文件读入内存。国家代码用 `golang.org/x/text/language/display` 转中文。
- [ ] **Step 4: 确认通过**（加 `-race`）
- [ ] **Step 5: 提交**

### Task 2: 数据表、记录、列表、汇总和专属链接

**Files:**
- Create: `server/model/blog/visit.go`、`server/model/blog/request/visit.go`、`server/model/blog/response/visit.go`、`server/service/blog/visit.go`、`server/service/blog/visitor_link.go`
- Modify: `server/service/blog/schema.go`、`server/service/blog/provision.go`（Migrate）、`server/initialize/gorm_biz.go`、`server/initialize/ensure_tables.go`、`server/task/clearTable.go`
- Test: `server/service/blog/visit_test.go`、`server/service/blog/visitor_link_test.go`、`server/task/clearTable_test.go`

**Interfaces:**
- Consumes: Task 1 全部。
- Produces:
  - 模型 `blog.VisitorLink`、`blog.Visit`、`blog.VisitPage`，表名见设计。
  - `type VisitInput struct{ VisitorID, Path, Referrer, Ref, IP, UserAgent string }`
  - `func NewVisitService(db *gorm.DB, regions *RegionFinder) *VisitService`，字段 `Now func() time.Time`
  - `func (s *VisitService) Record(in VisitInput) error`（被忽略的访问返回 nil）
  - `func (s *VisitService) List(req blogReq.VisitListReq) (commonRes.PageResult, error)`，条目 `blogRes.Visit{ id, startedAt, lastSeenAt, source, linkId, linkName, region, ip, device, browser, pages: [{path, title, viewedAt}] }`
  - `func (s *VisitService) Summary() (blogRes.VisitSummary, error)`：`{ today, last7Days, last30Days: {visitors, views}, popular: [{path, title, views}] }`
  - `func NewVisitorLinkService(db *gorm.DB) *VisitorLinkService`；`List() ([]blogRes.VisitorLink, error)`、`Save(blogReq.SaveVisitorLinkReq) (blogRes.VisitorLink, error)`、`Delete(id uint) error`；条目 `{ id, name, code, visits, lastVisitAt, createdAt }`

- [ ] **Step 1: 写失败测试**
  - `TestRecordGroupsPagesIntoVisits`：首页→案例→关于我是一次访问三页；29 分钟后仍是同一次，超过 30 分钟是新的一次。
  - `TestRecordSkipsRepeatedPage`：连续两次同一路径只有一行，最近时间更新。
  - `TestRecordOnlyKnownPages`：草稿、不存在的 Slug、`/admin`、`/articles/a/b` 都不产生记录；`/about/` 记为 `/about`。
  - `TestRecordIgnoresBotsAndBadIDs`。
  - `TestRecordAttributesPersonalLink`：带代码进来归到该链接；次日直接打开仍归到它；换另一个代码立即开始新访问。
  - `TestRecordIgnoresUnknownRef`、`TestDeletedLinkKeepsHistory`、`TestVisitListShowsCurrentTitles`。
  - `TestRecordStopsAtPageLimit`：第 201 页不写。
  - `TestVisitSummaryUsesBeijingDays`：北京时间 00:30 时，昨天 23:59 的访问不算今日，算近 7 天；同一访客两次访问算一人。
  - `TestVisitorLinkValidation`：空名、51 字、含换行被拒；代码 8 位且不含名字；改名不改代码；第 201 个被拒。
  - `TestClearTableDropsOldBlogVisits`：181 天前的删，179 天前的留，专属链接不删。
- [ ] **Step 2: 确认失败** → 编译失败
- [ ] **Step 3: 实现**。`Record` 用包级互斥锁串行，防止同一访客并发上报产生两次访问（部署只有一个 API 进程）；新访问没有有效代码时沿用该访客上一次访问的链接，前提是链接仍存在。
- [ ] **Step 4: 确认通过**：`go test ./service/blog ./task ./initialize`
- [ ] **Step 5: 提交**

### Task 3: 接口、路由、限流和权限登记

**Files:**
- Create: `server/api/v1/blog/visit.go`、`server/router/blog/visit.go`
- Modify: `server/api/v1/blog/enter.go`、`server/router/blog/enter.go`、`server/service/blog/provision.go`、`server/source/system/api_ignore.go`、`server/initialize/auto_upgrade_access.go`、`server/docs/*`
- Test: `server/api/v1/blog/visit_test.go`、`server/router/blog/router_test.go`、`server/service/blog/provision_test.go`、`server/source/system/api_ignore_test.go`

**Interfaces:**
- Consumes: Task 2 的两个服务。
- Produces: `POST /public/visits`；`GET /blog/visits`（`page, pageSize, linkId`）、`GET /blog/visits/summary`、`GET|POST /blog/visitor-links`、`PUT|DELETE /blog/visitor-links/:id`；`func PublicPOSTPaths() []string`；菜单 `blogVisit`（`view/blog/visits/index.vue`，排序 5，标题「访客记录」）。

- [ ] **Step 1: 写失败测试**
  - `TestRecordVisitAlwaysSucceedsForVisitors`：正常、非法 JSON、超过 4 KB、爬虫、没有数据表，都是 HTTP 200 且 `code: 0`；只有正常的产生记录。
  - `TestRecordVisitLimitsEachAddress`：同一 IP 第 61 次不记录，另一 IP 不受影响，下一分钟恢复。
  - `TestVisitAdminEndpoints`：增删改查和筛选；`linkId` 非数字返回参数无效。
  - 路由测试：匿名写接口只允许 `POST /public/visits`。
  - 登记测试：新接口、菜单、策略、忽略项都写入，重复执行不重复。
- [ ] **Step 2: 确认失败**
- [ ] **Step 3: 实现**，重新生成 Swagger：`go run github.com/swaggo/swag/cmd/swag@v1.16.4 init`
- [ ] **Step 4: 确认通过**：`go test ./...`（`utils/ast` 为已知失败）
- [ ] **Step 5: 提交**（Swagger 单独提交）

### Task 4: 公开页面上报

**Files:**
- Create: `web/src/utils/visitReport.ts`、`web/src/utils/visitReport.test.ts`
- Modify: `web/src/api/blog/public.ts`、`web/src/types/blog.ts`、`web/src/view/public/layout/index.vue`、`web/src/style/public.scss`（如需要）、`web/src/view/public/public-layout.test.ts`

**Interfaces:**
- Produces: `reportVisit(path: string, ref?: unknown): void`；`recordPublicVisit(data: RecordVisitPayload)`。

- [ ] **Step 1: 写失败测试**
  - 有 `token` 或 `x-token` cookie 时不上报，并记住此浏览器；清除登录后仍不上报。
  - 编号是 UUID 且跨次相同；`keeps one id when storage is unavailable`。
  - 来源只在第一次上报时传，只传域名；本站来源传空。
  - 接口失败不抛出。
  - 布局：切换路径时上报；页脚含「本站会记录访问情况」。
- [ ] **Step 2: 确认失败**：`pnpm run test:unit src/utils/visitReport.test.ts`
- [ ] **Step 3: 实现**
- [ ] **Step 4: 确认通过**
- [ ] **Step 5: 提交**

### Task 5: 后台「访客记录」页面

**Files:**
- Create: `web/src/view/blog/visits/index.vue`、`web/src/view/blog/components/VisitorLinks.vue`、`web/src/utils/visitorLinks.ts` 及测试
- Modify: `web/src/api/blog/admin.ts`、`web/src/types/blog.ts`、`web/src/style/blog-admin.scss`、`web/tests/blog-browser.cjs`

**Interfaces:**
- Consumes: Task 3 的接口。
- Produces: `visitorLinkUrl(code: string, origin?: string): string` → `https://站点/?ref=代码`。

- [ ] **Step 1: 写失败测试**：`visitorLinkUrl` 的结果；页面挂载后显示汇总、列表、专属链接名；加载失败显示提示；从专属链接点「查看记录」后按 `linkId` 请求。
- [ ] **Step 2: 确认失败**
- [ ] **Step 3: 实现**
- [ ] **Step 4: 确认通过**：单测、类型检查、lint、build
- [ ] **Step 5: 启动真实后端（SQLite）和前端，用浏览器走一遍**：生成专属链接 → 新浏览器打开 → 看两页 → 后台能看到名字和路径；截图检查桌面和手机宽度
- [ ] **Step 6: 提交**

### Task 6: 文档与需求记录

**Files:**
- Create: `aiDoc/memory/business/2026-12-28-blog-visitor-records.md`
- Modify: `aiDoc/memory/business/demand-index.md`、`aiDoc/frontend-backend/blog-public-admin-contract.md`、`docs/operations/blog-provision.md`

- [ ] **Step 1: 更新契约、运维说明（上线后如何检查、更新 IP 库的方法）和需求记录**
- [ ] **Step 2: 提交**

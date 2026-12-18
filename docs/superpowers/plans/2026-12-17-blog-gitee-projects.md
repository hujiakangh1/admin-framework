# 博客开源项目支持 Gitee 仓库 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 让「开源项目」清单同时容纳 GitHub 与 Gitee 仓库：地址自动识别平台，按平台同步，前后台显示平台标签。

**Architecture:** `RepositoryRef` 增加 `Platform`，解析、唯一键、仓库链接都按平台区分；`blog_github_projects` 增加 `platform` 列。同步器的客户端换成按平台分派的客户端，新增 Gitee HTTP 客户端，锁、公开规则与 GitHub 共用。前端根据响应里的 `platform` 显示标签和失败文案。

**Tech Stack:** Go + Gin + GORM（MySQL 生产 / SQLite 测试）、testify；Vue 3 + TS + Element Plus、vitest。

**Spec:** `docs/superpowers/specs/2026-12-17-blog-gitee-projects-design.md`

## Global Constraints

- 平台值只有 `github`、`gitee`；列默认 `github`，非空。
- 唯一键 `full_name_key`：GitHub 仍为 `lower(owner/repo)`（已有数据不迁移），Gitee 为 `gitee:` + `lower(owner/repo)`。
- 列宽不变（`owner` 39、`repo` 100、`full_name_key` 140）：Gitee 的 owner 规则 `^[A-Za-z0-9][A-Za-z0-9._-]{0,38}$`，repo 规则 `^[A-Za-z0-9._-]{1,94}$`（留出 `gitee:` 6 个字符）；repo 不能为 `.` 或 `..`。【计划中的判断：不改已有列宽，避免线上改列】
- 只写 `owner/repo` 仍按 GitHub 解析。
- Gitee 接受：`https://gitee.com/…`、`https://www.gitee.com/…`、`gitee.com/…`、`www.gitee.com/…`，可带结尾 `/` 或 `.git`；与 GitHub 一样拒绝 http、`?#@`、空白。
- 解析失败文案：`仓库地址格式无效，请填写 github.com 或 gitee.com 的仓库地址`。
- Gitee 接口：`GET {base}/repos/{owner}/{repo}`，`DefaultGiteeAPIBaseURL = "https://gitee.com/api/v5"`；10 秒超时、1 MiB 上限、简介 500 字截断、主页只保留 https，与 GitHub 相同。
- 不保存任何令牌；不支持私有仓库。
- 后台说明：`填写自己的 GitHub 或 Gitee 仓库，Star、语言等数据每 6 小时自动同步一次。`；空状态：`还没有项目，点击「新增项目」添加第一个仓库。`；表单占位：`https://github.com/用户名/仓库名 或 https://gitee.com/用户名/仓库名`；简介占位 `留空则使用仓库平台上的简介`。
- 失败文案：`rate_limited` → `{平台} 限流`，`forbidden` → `{平台} 拒绝访问`，平台名为 `GitHub` / `Gitee`；`network`、`bad_response` 不带平台名。
- 只能用 `GOFLAGS=-mod=mod` 跑 Go 命令，之后 `git checkout server/go.mod`，不提交 go.mod / go.sum / `web/src/pathInfo.json`。

## Review Focus

- 已有 GitHub 项目升级后：`platform` 为默认值 `github`，链接、唯一键、公开状态不变 → Task 1 测试 `TestExistingRowsDefaultToGitHub`。
- 同名仓库分属两个平台：两者都能添加，互不报「仓库已存在」；同平台大小写不同仍算重复 → Task 1 `TestSaveAllowsSameNameOnBothPlatforms`。
- 编辑时把 GitHub 地址改成同名 Gitee 地址：视为换了仓库，清空同步数据并重新同步 → Task 1 `TestSaveSwitchingPlatformResetsSyncData`。
- Gitee 限流以 403 + 响应体返回：识别为 `rate_limited`，而不是 `forbidden` → Task 2 `TestGiteeFetchErrorMapping`。
- 同步时客户端按项目平台分派，一个平台失败不影响另一个平台的项目 → Task 2 `TestSyncAllRoutesByPlatform`。

---

### Task 1: 平台感知的地址解析、数据列与响应字段

**Files:**
- Modify: `server/service/blog/github_repository.go`、`server/model/blog/github_project.go`、`server/service/blog/github_project.go`、`server/service/blog/github_project_sync.go`（仅构造 ref 处）、`server/model/blog/response/blog.go`
- Test: `server/service/blog/github_repository_test.go`、`server/service/blog/github_project_test.go`

**Interfaces:**
- Produces:
  - `type Platform string`；`const PlatformGitHub Platform = "github"`、`PlatformGitee Platform = "gitee"`（`service/blog`）。
  - `RepositoryRef{Platform Platform; Owner, Repo string}`；`Key()`、`URL()` 按平台；零值 Platform 视为 GitHub。
  - `func refOf(project blog.GitHubProject) RepositoryRef`（`github_project.go`），同步与响应统一用它构造 ref。
  - 模型字段 `Platform string \`gorm:"size:16;not null;default:'github';index"\``。
  - 响应 `PublicGitHubProject.Platform string \`json:"platform"\``（Admin 继承）。

- [ ] **Step 1: 写失败测试**（`github_repository_test.go`）
  - `TestParseRepositoryGitee`：`https://gitee.com/Owner/Repo.git`、`gitee.com/Owner/Repo/`、`https://www.gitee.com/a_b/c.d` 解析为 Platform `gitee`、保留大小写；`ref.Key()` == `gitee:owner/repo`；`ref.URL()` == `https://gitee.com/Owner/Repo`。
  - `TestParseRepositoryGiteeRejects`：`http://gitee.com/a/b`、`https://gitee.com/a`、`https://gitee.com/a/b?x=1`、`gitee.com/a/` + 95 个 `x`、`https://gitee.com/a/..` 都返回上方失败文案。
  - `TestParseRepositoryBareStaysGitHub`：`owner/repo` → Platform `github`、Key `owner/repo`、URL `https://github.com/owner/repo`。
  - 把已有 GitHub 失败用例的期望文案改为新文案。
- [ ] **Step 2: 写失败测试**（`github_project_test.go`）
  - `TestSaveAllowsSameNameOnBothPlatforms`：先存 `owner/repo`，再存 `https://gitee.com/owner/repo` 成功；再存 `gitee.com/OWNER/REPO` → `仓库已存在`；两条记录 `platform` 分别为 `github`、`gitee`，Admin 响应 `url` 分别指向两个平台、`platform` 字段正确。
  - `TestSaveSwitchingPlatformResetsSyncData`：已同步（stars 5、synced_at 非空）的 `owner/repo` 改为 `gitee.com/owner/repo`，`changed == true`，stars 0、syncStatus `pending`。
  - `TestExistingRowsDefaultToGitHub`：用 `db.Exec` 插入一行不带 platform 的旧数据，`ListAdmin` 返回 `platform == "github"`、`url == "https://github.com/..."`。
- [ ] **Step 3: 跑测试确认失败**：`cd server && GOFLAGS=-mod=mod go test ./service/blog -run 'ParseRepository|BothPlatforms|SwitchingPlatform|DefaultToGitHub' ; git checkout go.mod` → FAIL（未定义 / 文案不符）。
- [ ] **Step 4: 实现**：`ParseRepository` 先判断 gitee 前缀（四种写法，大小写不敏感），其余沿用 GitHub 逻辑；按平台选 owner/repo 正则。`Save` 写入 `project.Platform`，`changed` 比较的 `FullNameKey` 已包含平台前缀，无需额外判断。`toPublicGitHubProject` 与 `syncProject` 用 `refOf`。
- [ ] **Step 5: 跑 `go test ./service/blog ./api/v1/blog ./router/blog ./initialize`** → PASS。
- [ ] **Step 6: 提交** `server/service/blog/github_repository.go: Parse Gitee repository URLs.`

### Task 2: Gitee 客户端与按平台分派

**Files:**
- Create: `server/service/blog/gitee_client.go`
- Modify: `server/service/blog/github_client.go`（抽出共用的读取/截断辅助函数，如已共用则不动）、`server/service/blog/github_project_sync.go`（`GitHubProjectSyncerFor` 接线）
- Test: `server/service/blog/gitee_client_test.go`、`server/service/blog/github_project_sync_test.go`

**Interfaces:**
- Consumes: Task 1 的 `RepositoryRef.Platform`、`refOf`。
- Produces:
  - `const DefaultGiteeAPIBaseURL = "https://gitee.com/api/v5"`。
  - `func NewGiteeHTTPClient(baseURL string, client *http.Client) GitHubClient`。
  - `func NewPlatformClient(github, gitee GitHubClient) GitHubClient`：按 `ref.Platform` 分派，零值走 github。
  - `GitHubProjectSyncerFor` 使用 `NewPlatformClient(NewGitHubHTTPClient(DefaultGitHubAPIBaseURL, nil), NewGiteeHTTPClient(DefaultGiteeAPIBaseURL, nil))`。

- [ ] **Step 1: 写失败测试**（`gitee_client_test.go`，用 `httptest.Server`）
  - `TestGiteeFetchMapsFields`：请求路径为 `/repos/Owner/Repo`；响应含 `description`、`language`、`homepage`（`https://x.example.com`）、`stargazers_count` 12、`forks_count` 3、`pushed_at` `2026-12-01T08:00:00+08:00` → Info 对应字段，`PushedAt` 等于 UTC `2026-12-01T00:00:00Z`，Topics 为空切片或 nil（同步写入 `[]`）。
  - `TestGiteeFetchErrorMapping`：404 → `NotFound`；429 → `rate_limited`；403 + 体 `{"message":"Rate Limit Exceeded"}` → `rate_limited`；403 + 体 `{"message":"Forbidden"}` → `forbidden`；500 → `bad_response`；非 JSON 200 → `bad_response`；超过 1 MiB → `bad_response`。
  - `TestGiteeFetchDropsUnsafeHomepage`：`homepage` 为 `http://x` 或 `javascript:...` → 空串。
- [ ] **Step 2: 写失败测试**（`github_project_sync_test.go`）
  - `TestSyncAllRoutesByPlatform`：一个 GitHub 项目、一个 Gitee 项目；GitHub 假客户端返回 `okInfo(1)`，Gitee 假客户端返回 `rate_limited`；`SyncAll` 后 GitHub 项目 `ok`，Gitee 项目 `failed`/`rate_limited`，两个假客户端各被调用一次，且只收到本平台的 ref。
- [ ] **Step 3: 确认失败**：`GOFLAGS=-mod=mod go test ./service/blog -run 'Gitee|RoutesByPlatform'` → FAIL（未定义）。
- [ ] **Step 4: 实现**：Gitee 负载结构 `description/language/homepage *string`、`stargazers_count/forks_count int`、`pushed_at *time.Time`。403 时读取（受 1 MiB 限制的）响应体，`message` 小写后含 `rate limit` 视为限流。错误不带 URL 或远端原文，与 GitHub 客户端一致。
- [ ] **Step 5: 跑 `go test ./service/blog ./api/v1/blog ./router/blog ./initialize` 与 `go test -race ./service/blog`** → PASS。
- [ ] **Step 6: 提交** `server/service/blog/gitee_client.go: Sync Gitee repositories.`

### Task 3: 前端平台标签与文案

**Files:**
- Modify: `web/src/types/blog.ts`、`web/src/utils/githubProjects.ts`、`web/src/components/public/ProjectCard.vue`、`web/src/view/blog/projects/index.vue`、`web/src/view/blog/components/ProjectFormDialog.vue`、`web/src/style/public.scss`（如需标签样式）
- Test: `web/src/utils/githubProjects.test.ts`

**Interfaces:**
- Consumes: 响应字段 `platform: 'github' | 'gitee'`（Task 1）。
- Produces:
  - `type RepoPlatform = 'github' | 'gitee'`；`PublicGitHubProject.platform: RepoPlatform`。
  - `platformLabel(platform: string): string` → `GitHub` / `Gitee`（未知值按 GitHub）。
  - `syncStatusLabel(status: string, error: string, platform?: string): string`。

- [ ] **Step 1: 写失败测试**
  - `isLikelyRepositoryUrl` 接受 `https://gitee.com/a/b`、`gitee.com/a/b`、`www.gitee.com/a/b`，拒绝 `http://gitee.com/a/b`、`https://gitlab.com/a/b`。
  - `platformLabel('gitee') === 'Gitee'`、`platformLabel('github') === 'GitHub'`。
  - `syncStatusLabel('failed','rate_limited','gitee') === '同步失败：Gitee 限流'`、`('failed','forbidden','gitee') === '同步失败：Gitee 拒绝访问'`、`('failed','network','gitee') === '同步失败：网络错误'`、不传 platform 时与现有 GitHub 文案相同。
- [ ] **Step 2: 确认失败**：`cd web && npx vitest run src/utils/githubProjects.test.ts` → FAIL。
- [ ] **Step 3: 实现** utils；卡片标题旁、后台列表仓库名旁显示 `platformLabel(item.platform)` 小标签（后台用 `el-tag size="small" type="info"`，前台沿用卡片现有徽标样式）；后台说明、空状态、表单占位、表单校验提示、简介占位按 Global Constraints 改；行内失败标签与「立即同步」提示传入 `row.platform`。
- [ ] **Step 4: 跑** `npx vitest run`、`npx vue-tsc --noEmit -p tsconfig.json`、`npm run lint`、`npm run build` → 全部通过（lint 0 error），之后 `git checkout src/pathInfo.json`。
- [ ] **Step 5: 提交** `web/src/view/blog/projects/index.vue: Show and accept Gitee repositories.`

### Task 4: 文档、Swagger 与端到端检查

**Files:**
- Modify: `server/docs/*`（swag 重新生成，只保留本次相关变动）、`aiDoc/frontend-backend/blog-public-admin-contract.md`、`docs/operations/blog-provision.md`、`aiDoc/memory/business/demand-index.md`
- Create: `aiDoc/memory/business/2026-12-17-blog-gitee-projects.md`

- [ ] **Step 1**：`swag init`（scratchpad 中的 swag），确认 diff 只多出 `platform` 字段；混入的无关变更剔除。
- [ ] **Step 2**：契约文档写明 `platform` 字段、地址写法、唯一键规则、失败文案；上线文档写明服务器需能访问 `gitee.com`、需重新运行 `blog-provision --migrate`（或依赖启动时自动升级）以新增 `platform` 列；业务记忆与需求索引各加一条。
- [ ] **Step 3**：本地 SQLite 端到端：后台新增 `https://gitee.com/用户名/仓库名`，列表与公开页（若已同步）显示「Gitee」标签、链接指向 gitee.com；沙箱连不上 Gitee 时确认失败状态文案合理且不影响 GitHub 项目。截图。
- [ ] **Step 4**：提交 `aiDoc/frontend-backend/blog-public-admin-contract.md: Document Gitee repositories.`

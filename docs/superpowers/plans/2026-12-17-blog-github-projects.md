# 博客「开源项目」展示 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 在个人品牌博客中新增「开源项目」：后台维护自己的 GitHub 仓库清单，服务端定时从 GitHub 同步活跃度数据，前台 `/projects` 页面与首页精选展示。

**Architecture:** 新表 `blog_github_projects` 分开存放管理员字段与同步字段；`service/blog` 新增仓库地址解析、GitHub 客户端、项目 CRUD、同步服务四个文件，同步只写同步列；API/Router 按现有 case_study 模式扩展，菜单与权限由既有 provision 清单补齐；前端沿用公开页 `ContentState` 与卡片组件、后台 Element Plus 列表。

**Tech Stack:** Go 1.x + Gin + GORM（测试用 glebarez/sqlite、testify、httptest）；Vue 3 + TypeScript + Element Plus + Vitest。

**Spec:** `docs/superpowers/specs/2026-12-17-blog-github-projects-design.md`

## Global Constraints

- 分层 `Router -> API -> Service -> Model`；Service 不依赖 `gin.Context`。
- 响应 `{ code, data, msg }`；分页 `{ list, total, page, pageSize }`；pageSize 上限 100。
- 公开接口仅 GET，`Cache-Control: no-store`；公开 DTO 不含 ID、isPublic、同步状态与时间。
- 最多 30 个项目；customDescription ≤ 300 字符单行；githubDescription 截断 500 字符；topics 最多 5 个；sortOrder ∈ [-100000, 100000]。
- 同步：`GET https://api.github.com/repos/{owner}/{repo}`，`Accept: application/vnd.github+json`，User-Agent 固定为 `blog-project-sync`，超时 10 秒，响应上限 1 MiB；定时任务每 6 小时，串行间隔 1 秒。
- syncStatus ∈ `pending | ok | not_found | failed`；syncError ∈ `"" | rate_limited | network | bad_response`。错误文本不含 URL 或远端响应正文。
- 公开条件：`is_public = true AND sync_status <> 'not_found' AND synced_at IS NOT NULL`；排序 `sort_order ASC, stars DESC, id ASC`。
- 不保存 GitHub 令牌；删除为硬删除（`Unscoped`）。
- Go 用 `gofmt`；前端 Prettier：2 空格、无分号、单引号。
- 提交信息格式 `[File Name]: Info about commit.`，结尾附 Co-Authored-By 与 Claude-Session 两行。

## Review Focus

1. 仓库在 GitHub 上被删除或转为私有（404）后，公开页应隐藏该项目，后台显示「未找到」，旧数据仍保留——Task 4 `TestSyncNotFoundHidesFromPublicButKeepsData`。
2. GitHub 限流（403/429）或网络超时时，上次成功的 Star/语言不被清空，公开页照常展示——Task 4 `TestSyncFailureKeepsPreviousData`。
3. 管理员正在编辑时同步完成，不应覆盖 customDescription/sortOrder/isPublic/featured——Task 4 `TestSyncWritesOnlySyncColumns`。
4. 同一仓库用不同大小写或 `.git` 后缀重复添加，应报「仓库已存在」而不是数据库唯一键错误——Task 3 `TestSaveRejectsDuplicateRepositoryCaseInsensitive`。
5. GitHub 返回的 homepage 为 `http://` 或 `javascript:` 时不得出现在公开页链接中——Task 2 `TestFetchDropsUnsafeHomepage`。

---

## File Structure

后端（`server/`）：

| 文件 | 职责 |
| --- | --- |
| Create `model/blog/github_project.go` | `GitHubProject` 模型、同步状态常量 |
| Modify `model/blog/request/blog.go` | `SaveGitHubProjectReq`、`AdminProjectListReq` |
| Modify `model/blog/response/blog.go` | `PublicGitHubProject`、`AdminGitHubProject`、`SyncAllResult` |
| Create `service/blog/github_repository.go` | 仓库地址解析 `ParseRepository` |
| Create `service/blog/github_client.go` | 请求 GitHub、映射结果 |
| Create `service/blog/github_project.go` | 项目 CRUD、公开列表、DTO 映射 |
| Create `service/blog/github_project_sync.go` | 单项/全部同步、进程内锁、定时入口 |
| Modify `service/blog/enter.go`、`schema.go`、`provision.go` | 注册服务、表结构检查、迁移、API/菜单/公开路径清单 |
| Modify `initialize/gorm_biz.go`、`initialize/ensure_tables.go`、`initialize/timer.go` | 自动迁移、建表检查、6 小时定时任务 |
| Create `api/v1/blog/github_project.go`；Modify `api/v1/blog/enter.go` | HTTP 处理与 Swagger 注释 |
| Create `router/blog/github_project.go`；Modify `router/blog/enter.go` | 路由注册 |

前端（`web/src/`）：

| 文件 | 职责 |
| --- | --- |
| Modify `types/blog.ts`、`api/blog/public.ts`、`api/blog/admin.ts` | 类型与接口 |
| Create `utils/githubProjects.ts` (+ `.test.ts`) | 数字格式化、日期格式化、地址预校验 |
| Create `components/public/ProjectCard.vue`、`ProjectGallery.vue` | 公开卡片与网格 |
| Create `view/public/projects/index.vue`；Modify `router/index.ts`、`view/public/layout/index.vue`、`view/public/home/index.vue` | 公开页、路由、导航、首页区块 |
| Create `view/blog/projects/index.vue`、`view/blog/components/ProjectFormDialog.vue` | 后台管理页 |

文档：`aiDoc/frontend-backend/blog-public-admin-contract.md`、`docs/operations/blog-provision.md`。

---

### Task 1: 模型、仓库地址解析与表结构注册

**Files:**
- Create: `server/model/blog/github_project.go`
- Create: `server/service/blog/github_repository.go`
- Modify: `server/service/blog/schema.go`、`server/service/blog/provision.go`（`Migrate`）、`server/initialize/gorm_biz.go`、`server/initialize/ensure_tables.go`（两处列表）
- Test: `server/service/blog/github_repository_test.go`、`server/service/blog/provision_test.go`

**Interfaces:**
- Produces:
  - `type GitHubProject struct`（`global.GVA_MODEL` + 字段如下），`TableName() = "blog_github_projects"`
    - `Owner string gorm:"size:39;not null"`、`Repo string gorm:"size:100;not null"`、`FullNameKey string gorm:"size:140;not null;uniqueIndex"`
    - `CustomDescription string gorm:"size:300;not null;default:''"`、`SortOrder int gorm:"not null;default:0;index"`、`IsPublic bool gorm:"not null;default:false;index"`、`Featured bool gorm:"not null;default:false;index"`
    - `GitHubDescription string gorm:"size:500;not null;default:''"`、`Language string gorm:"size:64;not null;default:''"`、`Stars int`、`Forks int`、`TopicsJSON LongText gorm:"not null;default:('[]')"`、`HomepageURL string gorm:"size:1024;not null;default:''"`、`Archived bool`、`PushedAt *time.Time`
    - `SyncStatus string gorm:"size:16;not null;default:pending;index"`、`SyncError string gorm:"size:32;not null;default:''"`、`SyncedAt *time.Time`、`LastAttemptAt *time.Time`
  - 常量 `SyncStatusPending/OK/NotFound/Failed = "pending"/"ok"/"not_found"/"failed"`；`SyncErrorRateLimited/Network/BadResponse = "rate_limited"/"network"/"bad_response"`
  - `type RepositoryRef struct{ Owner, Repo string }`；`func (r RepositoryRef) Key() string`（小写 `owner/repo`）；`func (r RepositoryRef) URL() string`（`https://github.com/owner/repo`，保留原大小写）
  - `func ParseRepository(input string) (RepositoryRef, error)` —— 错误为 `invalid("仓库地址格式无效，请填写 github.com/用户名/仓库名")`

- [ ] **Step 1: 写失败测试** `TestParseRepository`（表驱动）

```go
ok := map[string]RepositoryRef{
    "owner/repo":                          {"owner", "repo"},
    "github.com/Owner/Repo.js":            {"Owner", "Repo.js"},
    "https://github.com/a-b/c_d/":         {"a-b", "c_d"},
    "https://github.com/a/b.git":          {"a", "b"},
    "  https://www.github.com/a/b  ":      {"a", "b"},
}
bad := []string{"", "a", "a/b/c", "https://gitlab.com/a/b", "http://github.com/a/b",
    "https://user@github.com/a/b", "a/..", "a/.", "-a/b", "a--b/c?x=1", "https://github.com/a/b#x",
    strings.Repeat("a", 40) + "/b", "a/" + strings.Repeat("b", 101)}
```
另加 `TestRepositoryRefKeyAndURL`：`{"Owner","Repo"}.Key() == "owner/repo"`，`.URL() == "https://github.com/Owner/Repo"`。

- [ ] **Step 2: 运行确认失败** —— `cd server && go test ./service/blog -run 'TestParseRepository|TestRepositoryRef' -v`，预期编译失败 `undefined: ParseRepository`。

- [ ] **Step 3: 实现模型与 `ParseRepository`**
  规则：TrimSpace；可选前缀 `https://github.com/` 或 `https://www.github.com/` 或 `github.com/`（显式 `http://`、其他主机、带用户信息、带 query/fragment 一律拒绝）；去掉末尾 `/` 与 `.git`；必须恰好两段。owner：`^[A-Za-z0-9](?:[A-Za-z0-9]|-(?:[A-Za-z0-9])){0,38}$`；repo：`^[A-Za-z0-9._-]{1,100}$` 且不为 `.`/`..`。

- [ ] **Step 4: 注册表** —— 在 `MissingBlogSchema`、`Provisioner.Migrate`、`gorm_biz.go`、`ensure_tables.go` 两个列表中加入 `GitHubProject`。修改 `provision_test.go` 中 `TestProvisionerMigrateCreatesOnlyBlogTables` 的期望表清单加入 `blog_github_projects`。

- [ ] **Step 5: 运行通过** —— `go test ./service/blog ./initialize -v -run 'Parse|RepositoryRef|Provisioner|Schema'`，预期 PASS。

- [ ] **Step 6: 提交** —— `git add` 上述文件；`git commit -m "server/model/blog/github_project.go: Add GitHub project model and repository parser."`

---

### Task 2: GitHub 仓库客户端

**Files:**
- Create: `server/service/blog/github_client.go`
- Test: `server/service/blog/github_client_test.go`

**Interfaces:**
- Consumes: `RepositoryRef`、`SyncError*` 常量（Task 1）
- Produces:
  - `type GitHubRepoInfo struct{ Description, Language, HomepageURL string; Stars, Forks int; Topics []string; Archived bool; PushedAt *time.Time }`
  - `type GitHubFetchError struct{ NotFound bool; Code string }`，`Error()` 返回 `"github fetch " + Code`（NotFound 时 `"github fetch not_found"`）
  - `type GitHubClient interface{ FetchRepository(ctx context.Context, ref RepositoryRef) (GitHubRepoInfo, error) }`
  - `func NewGitHubHTTPClient(baseURL string, client *http.Client) GitHubClient`；`const DefaultGitHubAPIBaseURL = "https://api.github.com"`

- [ ] **Step 1: 写失败测试**（`httptest.NewServer`）
  - `TestFetchMapsRepository`：服务端断言路径 `/repos/Owner/Repo`、`Accept: application/vnd.github+json`、`User-Agent: blog-project-sync`；返回 `{"description":"d","language":"Go","stargazers_count":12,"forks_count":3,"topics":["a","b","c","d","e","f"],"homepage":"https://demo.example.com","archived":true,"pushed_at":"2026-12-01T08:00:00Z"}`；断言 `Stars==12, Forks==3, len(Topics)==5, Archived, PushedAt` 为该时间、`HomepageURL=="https://demo.example.com"`。
  - `TestFetchTruncatesDescription`：description 为 600 个「字」，结果 `utf8.RuneCountInString == 500`。
  - `TestFetchDropsUnsafeHomepage`：`http://x.com`、`javascript:alert(1)`、`https://u:p@x.com`、`"   "` → `HomepageURL == ""`。
  - `TestFetchErrorMapping`：404 → `NotFound==true`；403、429 → `Code=="rate_limited"`；500 → `"bad_response"`；200 非 JSON → `"bad_response"`；服务端关闭（`srv.Close()` 后请求）→ `"network"`。所有错误 `err.Error()` 不包含服务端 URL。
  - `TestFetchRejectsOversizedBody`：返回 1 MiB + 1 字节 → `"bad_response"`。

- [ ] **Step 2: 运行确认失败** —— `go test ./service/blog -run TestFetch -v`，预期 `undefined: NewGitHubHTTPClient`。

- [ ] **Step 3: 实现** —— `http.NewRequestWithContext` + `context.WithTimeout(10s)`，`io.LimitReader(body, 1<<20+1)` 判断超限；owner/repo 用 `url.PathEscape`；不复用 `connectors/transport`（其 `Accept` 固定为 `application/json`、超时 30 秒），但遵循同样的“不回传 URL/正文”原则。homepage 校验可复用 `helpers.go` 中已有的 HTTPS URL 校验（若无，私有函数 `safeHTTPSURL(string) string`）。

- [ ] **Step 4: 运行通过** —— `go test ./service/blog -run TestFetch -v`，PASS。

- [ ] **Step 5: 提交** —— `git commit -m "server/service/blog/github_client.go: Fetch repository metadata from GitHub."`

---

### Task 3: 项目 CRUD 与公开列表

**Files:**
- Modify: `server/model/blog/request/blog.go`、`server/model/blog/response/blog.go`
- Create: `server/service/blog/github_project.go`
- Modify: `server/service/blog/enter.go`（`GitHubProjectService GitHubProjectService`）
- Test: `server/service/blog/github_project_test.go`

**Interfaces:**
- Consumes: Task 1 模型与 `ParseRepository`
- Produces:
  - `SaveGitHubProjectReq{ ID uint json:"id" swaggerignore:"true"; RepositoryURL string json:"repositoryUrl"; CustomDescription string json:"customDescription"; SortOrder int json:"sortOrder"; IsPublic bool json:"isPublic"; Featured bool json:"featured" }`
  - `AdminProjectListReq{ commonReq.PageInfo }`（列表默认 pageSize 沿用 `pagination`）
  - `PublicGitHubProject{ Owner, Name, URL, Description, Language string; Stars, Forks int; Topics []string; HomepageURL string; Archived bool; PushedAt *time.Time; Featured bool }`，JSON：`owner,name,url,description,language,stars,forks,topics,homepageUrl,archived,pushedAt,featured`
  - `AdminGitHubProject` 内嵌 `PublicGitHubProject` 并加 `ID uint json:"id"; RepositoryURL json:"repositoryUrl"; CustomDescription; GitHubDescription json:"githubDescription"; SortOrder; IsPublic; SyncStatus; SyncError; SyncedAt; LastAttemptAt; CreatedAt; UpdatedAt`
  - `SyncAllResult{ Started bool json:"started" }`
  - `type GitHubProjectService struct{ db *gorm.DB }`；`NewGitHubProjectService(db *gorm.DB) *GitHubProjectService`
  - `(s) Save(req SaveGitHubProjectReq) (AdminGitHubProject, repositoryChanged bool, err error)`
  - `(s) Delete(id uint) error`（`Unscoped().Delete`）
  - `(s) FindAdminByID(id uint) (AdminGitHubProject, error)`
  - `(s) ListAdmin(req AdminProjectListReq) (commonRes.PageResult, error)`（排序同公开排序）
  - `(s) ListPublic(req PublicListReq) (commonRes.PageResult, error)`
  - 常量 `MaxGitHubProjects = 30`；校验错误消息：`"仓库已存在"`、`"开源项目最多 30 个"`、`"自定义简介超出长度限制"`、`"自定义简介不能换行"`、`"排序超出范围"`（均用 `invalid(...)`）

- [ ] **Step 1: 写失败测试**（sqlite 内存库，参照 `case_study_test.go` 的建库辅助）
  - `TestSaveCreatesPendingProject`：新建后 `SyncStatus=="pending"`、`RepositoryURL=="https://github.com/owner/repo"`、`repositoryChanged==true`。
  - `TestSaveForcesFeaturedOffWhenNotPublic`：`IsPublic=false, Featured=true` → 保存后 `Featured==false`。
  - `TestSaveRejectsDuplicateRepositoryCaseInsensitive`：先存 `owner/repo`，再存 `https://github.com/OWNER/repo.git` → 错误 `"仓库已存在"`；更新自身同一仓库不报错。
  - `TestSaveRejectsThirtyFirstProject`：插入 30 条后再建 → `"开源项目最多 30 个"`；更新已有不受限。
  - `TestSaveValidatesDescriptionAndSortOrder`：301 字符、含 `\n`、sortOrder 100001 分别报对应消息。
  - `TestUpdateChangingRepositoryResetsSyncData`：更新为另一个仓库 → `repositoryChanged==true`，同步列清空（Stars=0、GitHubDescription=""、TopicsJSON="[]"、SyncedAt=nil）、`SyncStatus="pending"`；只改简介 → `repositoryChanged==false` 且同步列保留。
  - `TestListPublicFiltersAndOrders`：构造公开已同步、未公开、not_found、从未同步、failed 但曾成功同步 五条 → 只返回第一与最后一条；按 `sort_order ASC, stars DESC, id ASC`；`featured=true` 只返回精选。
  - `TestPublicProjectDescriptionFallback`：customDescription 非空用它，否则用 githubDescription。
  - `TestPublicProjectJSONHasNoPrivateFields`：`json.Marshal` 结果不含 `id`、`isPublic`、`syncStatus`、`syncedAt` 键。
  - `TestDeleteAllowsReAdd`：删除后再次添加同一仓库成功。

- [ ] **Step 2: 运行确认失败** —— `go test ./service/blog -run 'TestSave|TestUpdateChanging|TestListPublic|TestPublicProject|TestDeleteAllows' -v`

- [ ] **Step 3: 实现** —— `Save` 在事务内：解析地址 → 校验 → 计数（新建时）→ 查重（`full_name_key = ? AND id <> ?`）→ 赋值 → 地址变化时重置同步列 → `tx.Save`。唯一键冲突兜底也映射为 `"仓库已存在"`。

- [ ] **Step 4: 运行通过**，同上命令 PASS。

- [ ] **Step 5: 提交** —— `git commit -m "server/service/blog/github_project.go: Add GitHub project management and public listing."`

---

### Task 4: 同步服务与定时任务

**Files:**
- Create: `server/service/blog/github_project_sync.go`
- Modify: `server/initialize/timer.go`
- Test: `server/service/blog/github_project_sync_test.go`

**Interfaces:**
- Consumes: `GitHubClient`、`GitHubFetchError`（Task 2）；`GitHubProjectService.FindAdminByID`（Task 3）
- Produces:
  - `type GitHubProjectSyncer struct{ db *gorm.DB; client GitHubClient; now func() time.Time; pause time.Duration }`
  - `NewGitHubProjectSyncer(db *gorm.DB, client GitHubClient) *GitHubProjectSyncer`（`pause` 默认 1 秒，测试可置 0）
  - `(s) SyncOne(ctx context.Context, id uint) (AdminGitHubProject, error)` —— 同一 id 正在同步时返回 `invalid("该项目正在同步，请稍后")`
  - `(s) SyncAll(ctx context.Context) error` —— 串行；全局运行中返回 `ErrSyncAllRunning = invalid("全部同步正在进行，请稍后刷新")`
  - `(s) StartSyncAll() error` —— 已运行返回 `ErrSyncAllRunning`，否则 `go SyncAll(context.Background())` 并返回 nil
  - 包级 `var DefaultGitHubProjectSyncer` 惰性构造函数 `GitHubProjectSyncerFor(db *gorm.DB) *GitHubProjectSyncer`，保证 API 与定时任务共用一把锁
  - `initialize/timer.go`：任务名 `const blogProjectSyncCron = "BlogGitHubProjectSync"`，cron `"0 0 */6 * * *"`，注册前 `global.GVA_Timer.Clear(blogProjectSyncCron)`，`GVA_DB == nil` 时跳过

- [ ] **Step 1: 写失败测试**（fake `GitHubClient`）
  - `TestSyncOneSuccessUpdatesSyncColumns`：状态 `ok`、`SyncError==""`、Stars/Language/Topics/PushedAt 写入、`SyncedAt` 与 `LastAttemptAt` 等于注入的 `now`。
  - `TestSyncWritesOnlySyncColumns`：fake 客户端在返回前用另一 db 句柄把 customDescription 改为 `"edited"`、sortOrder 改为 9 → 同步后两者仍为新值。
  - `TestSyncFailureKeepsPreviousData`：先成功一次（Stars=12），再返回 `GitHubFetchError{Code:"rate_limited"}` → 状态 `failed`、`SyncError=="rate_limited"`、Stars 仍 12、`SyncedAt` 不变、`LastAttemptAt` 更新。
  - `TestSyncNotFoundHidesFromPublicButKeepsData`：先成功后返回 NotFound → 状态 `not_found`，`ListPublic` 不再包含，Stars 保留。
  - `TestSyncOneRejectsConcurrentRunForSameProject`：fake 客户端阻塞在 channel，第二次 `SyncOne` 同 id 返回 `"该项目正在同步，请稍后"`。
  - `TestStartSyncAllRejectsWhileRunning`：阻塞期间第二次 `StartSyncAll` 返回 `ErrSyncAllRunning`；放行后全部项目被调用一次。
  - `TestSyncAllContinuesAfterOneFailure`：三条项目中间一条失败，其余两条为 `ok`。

- [ ] **Step 2: 运行确认失败** —— `go test ./service/blog -run 'TestSync|TestStartSyncAll' -v`

- [ ] **Step 3: 实现** —— 写库使用 `db.Model(&GitHubProject{}).Where("id = ?", id).Select(<同步列>).Updates(...)`，同步列为 `github_description, language, stars, forks, topics_json, homepage_url, archived, pushed_at, sync_status, sync_error, synced_at, last_attempt_at`；失败时只更新 `sync_status, sync_error, last_attempt_at`。项目锁用 `sync.Map` 存 id；全部同步用 `atomic.Bool`。非 `GitHubFetchError` 错误归为 `network`，并以 `zap` 记录（不含 URL）。

- [ ] **Step 4: 注册定时任务** —— `timer.go` 的 `Timer()` 中加入，调用 `blogService.GitHubProjectSyncerFor(global.GVA_DB).SyncAll(context.Background())`，`ErrSyncAllRunning` 时静默跳过，其余错误 `global.GVA_LOG.Error("开源项目同步失败", zap.Error(err))`。

- [ ] **Step 5: 运行通过** —— `go test ./service/blog ./initialize -v -run 'TestSync|TestStartSyncAll'` PASS；`go build ./...` 成功。

- [ ] **Step 6: 提交** —— `git commit -m "server/service/blog/github_project_sync.go: Sync GitHub project metadata on demand and every six hours."`

---

### Task 5: API、路由、菜单与权限清单

**Files:**
- Create: `server/api/v1/blog/github_project.go`；Modify: `server/api/v1/blog/enter.go`
- Create: `server/router/blog/github_project.go`；Modify: `server/router/blog/enter.go`
- Modify: `server/service/blog/provision.go`
- Modify tests: `server/router/blog/router_test.go`、`server/router/blog/swagger_test.go`、`server/service/blog/provision_test.go`；Create `server/api/v1/blog/github_project_test.go`
- Regenerate: `server/docs/`（`swag init`）

**Interfaces:**
- Consumes: `GitHubProjectService`（Task 3）、`GitHubProjectSyncerFor`（Task 4）
- Produces（路由，供前端 Task 6/7 使用）：
  - 公开 `GET /public/projects`（`noStore`）→ `PageResult<PublicGitHubProject>`
  - 私有 `GET /blog/projects`、`POST /blog/projects`、`GET /blog/projects/:id`、`PUT /blog/projects/:id`、`DELETE /blog/projects/:id`、`POST /blog/projects/:id/sync`、`POST /blog/projects/sync`
  - `POST`/`PUT` 成功后调用 `SyncOne(ctx, id)`（仅 `repositoryChanged` 时），同步失败不影响保存，返回同步后的最新 `AdminGitHubProject`；`POST /blog/projects/sync` 返回 `SyncAllResult{Started:true}`，消息 `"已开始同步"`
  - `BlogAPIs` 新增 7 条（`ApiGroup: "个人品牌站"`，描述：获取开源项目列表 / 新增开源项目 / 获取开源项目详情 / 更新开源项目 / 删除开源项目 / 同步开源项目 / 同步全部开源项目）
  - `BlogMenus` 追加 `{MenuLevel:1, Path:"projects", Name:"blogProject", Component:"view/blog/projects/index.vue", Sort:4, Meta:{Title:"开源项目", Icon:"link"}}`
  - `blogPublicGETPaths` 追加 `"/public/projects"`

- [ ] **Step 1: 更新失败测试**
  - `router_test.go`：`expectedPublic` 加 `"GET /public/projects"`；建库时 AutoMigrate 加 `GitHubProject`；新增断言 7 条私有路由存在。
  - `swagger_test.go`：按现有方式加入新路由。
  - `provision_test.go` `TestProvisionerManifestContainsOnlyPrivateBlogMetadata`：期望包含新 API 与菜单 `blogProject`。
  - `github_project_test.go`：`TestCreateProjectRejectsBodyID`（body 带 id → `"创建请求不能包含 ID"`）；`TestCreateProjectReturnsValidationMessage`（非法地址 → `msg` 等于 Task 1 错误文案）；`TestCreateProjectSyncFailureStillSaves`（注入失败的 fake 客户端，`code==0`、`data.syncStatus=="failed"`）；`TestPublicProjectsSetsNoStore`。
  为便于注入，API 结构体持有可替换的 `syncer func() *blogService.GitHubProjectSyncer`，默认 `GitHubProjectSyncerFor(global.GVA_DB)`。

- [ ] **Step 2: 运行确认失败** —— `go test ./router/blog ./api/v1/blog ./service/blog -v`

- [ ] **Step 3: 实现** API（参照 `case_study.go` 的 Swagger 注释与 `failPrivateError` / `failPublicError` 用法；`ErrSyncAllRunning` 等是 validationError，可直接透传）、路由（写操作走 `OperationRecordWithoutBody`）、清单。

- [ ] **Step 4: 运行通过并重新生成 Swagger** —— `go test ./...` 全部 PASS；`swag init` 后 `git diff --stat server/docs` 只出现新接口相关变化；`gofmt -l .` 无输出。

- [ ] **Step 5: 提交** —— 分两次：`server/api/v1/blog/github_project.go: Expose GitHub project admin and public endpoints.`（代码 + 测试 + 清单），`server/docs: Regenerate swagger for GitHub project endpoints.`

---

### Task 6: 前台公开页、首页精选与导航

**Files:**
- Modify: `web/src/types/blog.ts`、`web/src/api/blog/public.ts`
- Create: `web/src/utils/githubProjects.ts`、`web/src/utils/githubProjects.test.ts`
- Create: `web/src/components/public/ProjectCard.vue`、`web/src/components/public/ProjectGallery.vue`
- Create: `web/src/view/public/projects/index.vue`
- Modify: `web/src/router/index.ts`、`web/src/router/public-routes.test.ts`、`web/src/view/public/layout/index.vue`、`web/src/view/public/home/index.vue`

**Interfaces:**
- Consumes: `GET /public/projects`
- Produces:
  - `export interface PublicGitHubProject { owner: string; name: string; url: string; description: string; language: string; stars: number; forks: number; topics: string[]; homepageUrl: string; archived: boolean; pushedAt: string | null; featured: boolean }`
  - `export const getPublicProjects = (params: PublicListParams = {}) => request<ApiResponse<PageResult<PublicGitHubProject>>>({ ...config, url: '/public/projects', params })`
  - `utils/githubProjects.ts`：`formatCount(n: number): string`（`<1000` 原样；`1234 → '1.2k'`；`12000 → '12k'`）、`formatUpdatedDate(iso: string | null): string`（Asia/Shanghai `YYYY-MM-DD`，空返回 `''`）
  - 路由 `{ path: 'projects', name: 'PublicProjects', meta: { public: true, title: '开源项目' }, component: () => import('@/view/public/projects/index.vue') }`

- [ ] **Step 1: 写失败测试**
  - `githubProjects.test.ts`：`formatCount(999)=='999'`、`formatCount(1234)=='1.2k'`、`formatCount(12000)=='12k'`；`formatUpdatedDate('2026-12-16T17:30:00Z')=='2026-12-17'`；`formatUpdatedDate(null)==''`。
  - `public-routes.test.ts`：`routeByPath('/projects').name === 'PublicProjects'` 且 `meta.public === true`。

- [ ] **Step 2: 运行确认失败** —— `cd web && npx vitest run src/utils/githubProjects.test.ts src/router/public-routes.test.ts`

- [ ] **Step 3: 实现**
  - `ProjectCard.vue`：整卡 `<a :href="item.url" target="_blank" rel="noopener noreferrer">`，内容：`owner/name`、description、language、`★ formatCount(stars)`、`Fork formatCount(forks)`、`更新于 {date}`（无日期不显示）、topics 标签、`archived` 时「已归档」标记；`homepageUrl` 非空时卡片底部独立链接「在线演示」（不嵌套在外层 `<a>` 内：外层改用卡片容器 + 标题链接覆盖层）。全部用插值渲染，不用 `v-html`。样式沿用 `CaseCard.vue`/`CertificationCard.vue` 的卡片变量并支持深色模式。
  - `ProjectGallery.vue`：`props: { items: PublicGitHubProject[] }` 响应式网格。
  - `view/public/projects/index.vue`：结构照 `certifications/index.vue`：eyebrow `OPEN SOURCE`、标题「开源项目」、副标题「公开维护的工具与实践代码。」；加载/错误（可重试）/空状态「项目整理中」/「公开的开源项目将在这里展示。」；请求 `pageSize: 100`。
  - 导航：`/certifications` 之后加 `<RouterLink to="/projects" active-class="current">开源项目</RouterLink>`（含移动端菜单，若有）。
  - 首页：认证区块之后加区块，请求 `getPublicProjects({ featured: true, pageSize: 3 })`；无数据或请求失败时整块隐藏；标题「开源项目」，链接「查看全部项目」→ `/projects`。

- [ ] **Step 4: 验证** —— `npx vitest run` 全部 PASS；`npm run lint` 无错误；`npm run build` 成功。

- [ ] **Step 5: 提交** —— `git commit -m "web/src/view/public/projects: Add public open source projects page and homepage section."`

---

### Task 7: 后台「开源项目」管理页

**Files:**
- Modify: `web/src/types/blog.ts`、`web/src/api/blog/admin.ts`
- Create: `web/src/view/blog/projects/index.vue`、`web/src/view/blog/components/ProjectFormDialog.vue`
- Modify: `web/src/utils/githubProjects.ts`、`web/src/utils/githubProjects.test.ts`

**Interfaces:**
- Consumes: Task 5 私有路由
- Produces:
  - `export type GitHubSyncStatus = 'pending' | 'ok' | 'not_found' | 'failed'`
  - `export interface AdminGitHubProject extends PublicGitHubProject { id: number; repositoryUrl: string; customDescription: string; githubDescription: string; sortOrder: number; isPublic: boolean; syncStatus: GitHubSyncStatus; syncError: string; syncedAt: string | null; lastAttemptAt: string | null; createdAt: string; updatedAt: string }`
  - `export interface SaveGitHubProjectPayload { repositoryUrl: string; customDescription: string; sortOrder: number; isPublic: boolean; featured: boolean }`
  - admin API：`getAdminProjects(params)`、`getAdminProject(id)`、`createProject(data)`、`updateProject(id, data)`、`deleteProject(id)`、`syncProject(id)`、`syncAllProjects()`
  - `utils/githubProjects.ts` 追加：`isLikelyRepositoryUrl(input: string): boolean`（前端预校验，与 Task 1 合法/非法样例一致）、`syncStatusLabel(status, error): string`：`ok→'同步成功'`、`pending→'待同步'`、`not_found→'未找到仓库'`、`failed`+`rate_limited→'同步失败：GitHub 限流'`、`network→'同步失败：网络错误'`、`bad_response→'同步失败：响应异常'`

- [ ] **Step 1: 写失败测试** —— `githubProjects.test.ts` 追加 `isLikelyRepositoryUrl` 对 Task 1 中 `ok`/`bad` 样例的断言，以及 `syncStatusLabel` 六种组合。

- [ ] **Step 2: 运行确认失败** —— `npx vitest run src/utils/githubProjects.test.ts`

- [ ] **Step 3: 实现**
  - 列表（`el-table`，`pageSize: 100`，不分页显示）：仓库（外链）、简介（customDescription || githubDescription，单行省略）、Star、语言、公开、精选、排序、同步状态（`el-tag`：成功 success / 待同步 info / 未找到 warning / 失败 danger，悬停显示 `lastAttemptAt`）、最近成功同步、操作（编辑、立即同步 loading 态、删除二次确认）。
  - 顶部：「新增项目」（≥30 条时禁用并提示上限）、「全部同步」（成功后 `ElMessage.success('已开始同步，请稍后刷新')`）、「刷新」。
  - `ProjectFormDialog.vue`：仓库地址（`isLikelyRepositoryUrl` 预校验，编辑时可改）、自定义简介（`maxlength 300`、单行、占位显示 githubDescription）、排序（`el-input-number` -100000~100000）、「允许在公开网站展示」、「首页精选」（未公开时禁用并自动取消）。提示文字「保存后立即影响公开网站；修改仓库地址会重新同步。」提交防重复点击，服务端错误原样展示 `msg`。
  - `defineOptions({ name: 'BlogProject' })` 与菜单 `Name: "blogProject"` 对应 keep-alive。

- [ ] **Step 4: 验证** —— `npx vitest run`、`npm run lint`、`npm run build` 全部通过。

- [ ] **Step 5: 提交** —— `git commit -m "web/src/view/blog/projects: Add open source project management page."`

---

### Task 8: 文档与端到端核对

**Files:**
- Modify: `aiDoc/frontend-backend/blog-public-admin-contract.md`、`docs/operations/blog-provision.md`、`aiDoc/memory/business/2026-12-17-blog-github-projects.md`、`docs/superpowers/specs/2026-12-17-blog-github-projects-design.md`（状态改为“已实现”）

- [ ] **Step 1: 更新契约文档** —— 匿名接口表加 `GET /public/projects` 及字段与公开条件、排序；管理接口表加 7 条；新增「开源项目同步」小节（状态与错误枚举、6 小时周期、失败保留旧数据）。

- [ ] **Step 2: 更新运维文档** —— 新增「开源项目升级」小节：`go run ./cmd/blog-provision --migrate --provision --authority=888 --apply`、重启 API、确认服务器可访问 `api.github.com`（`curl -sS -o /dev/null -w '%{http_code}' https://api.github.com/repos/<自己的仓库>` 应为 200）、发布前端；说明未认证限额 60 次/小时、30 个项目每 6 小时同步不会触及。

- [ ] **Step 3: 端到端冒烟** —— 本地 sqlite/开发库启动 `go run main.go` 与 `npm run dev`，后台新增一个公开仓库并勾选公开精选，确认 `/projects` 与首页出现卡片；GitHub 不可达时（本环境若无外网）确认后台显示「同步失败：网络错误」且公开页不显示该项目。截图附 PR。

- [ ] **Step 4: 全量检查** —— `cd server && go test ./... && gofmt -l .`；`cd web && npx vitest run && npm run lint && npm run build`。全部通过。

- [ ] **Step 5: 提交** —— `git commit -m "aiDoc/frontend-backend/blog-public-admin-contract.md: Document GitHub project endpoints and rollout."`

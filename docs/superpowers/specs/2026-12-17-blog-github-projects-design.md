# 博客「开源项目」展示设计

日期：2026-12-17。

状态：用户已确认；已实现，待独立审阅与合并。

## 目的

在现有个人品牌博客中展示博主**自己的 GitHub 仓库**，作为作品集，与项目案例、认证资质一起向潜在客户和 ERP 技术同行证明技术能力。访客看到项目简介和活跃度（Star、语言、最近更新），点击跳转到 GitHub。

## 目标

- 公开页 `/projects`，导航新增「开源项目」；首页增加精选项目区（最多 3 个）。
- 后台「个人品牌站 → 开源项目」维护仓库清单：填仓库地址，控制公开、精选、排序，可改写简介。
- Star、Fork、语言、最近推送时间等从 GitHub 自动同步，无需手工维护。

## 非目标

- 不展示别人的项目或资源导航，不做分类、标签筛选、搜索。
- 不渲染 README，不做提交图、贡献日历、语言占比图。
- 不支持私有仓库，不保存任何 GitHub 令牌或账号凭据。
- 不自动导入账号下的全部仓库（只展示手工挑选的）。

## 反目标（技术上能用但算失败）

- 访客打开页面时由服务器或浏览器实时请求 GitHub（受限流、加载慢、数据闪动）。
- GitHub 不可用或限流时公开页报错或项目消失。
- 同步覆盖管理员手工填写的内容。

## 约束

- 沿用 `Router -> API -> Service -> Model`、统一响应 `{ code, data, msg }` 与分页 `{ list, total, page, pageSize }`。
- 线上 `disable-auto-migrate: true`：新表必须纳入 `cmd/blog-provision --migrate` 和启动表结构检查 `MissingBlogSchema`。
- 未认证 GitHub API 每 IP 每小时 60 次；部署服务器需能访问 `api.github.com`。
- 公开接口只读、`Cache-Control: no-store`，不暴露数据库 ID、同步状态与错误。

## 方案比较

| 方案 | 说明 | 取舍 |
| --- | --- | --- |
| **A. 独立项目表（已选）** | 新表 `blog_github_projects`，管理员字段与同步字段分列 | 同步只更新同步列，不与编辑冲突；每个仓库有独立同步状态。需要新增 CRUD、菜单与权限 |
| B. 存入站点资料 JSON | 仿照认证资质，存在 `blog_site_profiles` | 改动最小，但定时同步需重写整份资料，与后台保存互相覆盖；难以显示单仓库同步状态 |
| C. 纯手工录入 | 不接 GitHub | 最简单，但活跃度数据很快过时，失去展示意义 |

用户选择 A：自动同步是核心价值，独立表让同步与编辑互不干扰。浏览器直连 GitHub 的做法因访客限流、数据闪动和访问暴露被排除。

## 数据模型

表 `blog_github_projects`（`global.GVA_MODEL`，删除为**硬删除**，以便删除后可重新添加同一仓库）：

管理员维护字段：

| 字段 | 规则 |
| --- | --- |
| owner | GitHub 用户/组织名，1–39 字符，`[A-Za-z0-9-]` |
| repo | 仓库名，1–100 字符，`[A-Za-z0-9._-]`，不可为 `.`/`..` |
| fullNameKey | `lower(owner/repo)`，唯一索引，防重复 |
| customDescription | 可空，最多 300 字符，单行纯文本；非空时覆盖 GitHub 简介 |
| sortOrder | -100000 至 100000，默认 0 |
| isPublic | 默认 false |
| featured | 默认 false；保存时若未公开则强制为 false |

同步字段（仅同步写入）：

| 字段 | 说明 |
| --- | --- |
| githubDescription | GitHub 简介，截断至 500 字符 |
| language | 主要语言，可空 |
| stars / forks | 整数 |
| topics | JSON 数组，最多保留 5 个 |
| homepageUrl | 仅保留 HTTPS 且无用户信息的地址，否则置空 |
| archived | 是否归档 |
| pushedAt | 最近推送时间，可空 |
| syncStatus | `pending` / `ok` / `not_found` / `failed` |
| syncError | 简短错误类别（如 `rate_limited`、`network`、`bad_response`），不含远端响应正文或 URL |
| syncedAt | 最近一次**成功**同步时间 |
| lastAttemptAt | 最近一次尝试时间 |

最多 30 条项目，超过时新增返回业务错误。

## 仓库地址输入

后台只有一个「仓库地址」输入框，接受 `https://github.com/owner/repo`、`github.com/owner/repo`、`owner/repo`，允许末尾 `/` 或 `.git`；其余主机、路径段数或非法字符报错。服务端解析拆分为 owner/repo。不限制 owner 必须是同一账号（博主可能在组织下维护仓库），由管理员自行把关。

## 同步

- 请求 `GET https://api.github.com/repos/{owner}/{repo}`，`Accept: application/vnd.github+json`，固定通用 User-Agent，超时 10 秒，响应上限 1 MiB。复用 `connectors/transport` 的安全请求方式或同等实现，错误文本不含 URL 与远端正文。
- 结果处理：200 更新同步列并置 `ok`；404 置 `not_found`（仓库删除、改名未跟随或私有）；403/429 置 `failed/rate_limited`；其他置 `failed`。失败时**保留上次成功的数据**。
- GitHub 返回的 owner/repo 大小写或改名重定向后的新名字不回写管理员字段（避免悄悄改变唯一键）；改名仓库由管理员手工更新地址。
- 触发时机：
  1. 新增或修改仓库地址后，保存成功即同步一次（同步失败不影响保存，结果体现在同步状态）。
  2. 后台每行「立即同步」，以及列表上方「全部同步」。
  3. 定时任务每 6 小时同步全部项目，串行执行、每次请求间隔 1 秒；数据库未初始化时跳过。注册方式与 `initialize/timer.go` 现有任务一致，重复 `Timer()` 不产生重复任务。
- 同一项目同一时间只运行一次同步（进程内锁），「全部同步」运行中再次点击返回提示。
- 同步写入只更新同步列（`Select` 指定列），不触碰管理员字段。

## 公开展示

公开条件：`isPublic=true` 且 `syncStatus != not_found` 且至少成功同步过一次（`syncedAt` 非空）。从未成功同步的项目不公开，避免空卡片。

排序：`sortOrder ASC, stars DESC, id ASC`。

接口 `GET /public/projects`：沿用分页结构，`pageSize` 上限 100，支持 `featured=true`。条目字段：

`owner, name, url, description, language, stars, forks, topics, homepageUrl, archived, pushedAt, featured`

- `url` 由服务端拼成 `https://github.com/{owner}/{repo}`。
- `description` = customDescription 非空则用它，否则 githubDescription。
- 不返回 ID、公开标志、同步状态与时间。

页面：

- `/projects`（`meta.public`）：标题「开源项目」，卡片网格。卡片显示仓库名、简介、主要语言、Star/Fork、「更新于 YYYY-MM-DD」、最多 5 个 topic，归档仓库显示「已归档」标记；整卡链接到 GitHub，新标签打开并带 `rel="noopener noreferrer"`；有 homepageUrl 时额外显示「在线演示」链接。空数据显示「项目整理中」，请求失败可重试。
- 首页：「专业认证」之后增加「开源项目」区，最多 3 个精选，附「查看全部项目」；无精选时隐藏。
- 公共布局导航在「认证资质」之后加「开源项目」。
- 所有文本纯文本渲染；视觉沿用现有公共卡片样式与深色模式。

## 后台管理

菜单「个人品牌站 → 开源项目」（`view/blog/projects/index.vue`，Sort 4）。

列表列：仓库（链接）、简介、Star、语言、公开、精选、排序、同步状态（成功 / 未找到 / 失败 + 原因 / 待同步）、最近成功同步时间、操作（编辑、立即同步、删除）。顶部「新增项目」「全部同步」。

新增/编辑弹窗：仓库地址、自定义简介（占位显示 GitHub 简介）、排序、允许公开、首页精选（未公开时禁用）。提示「保存后立即影响公开网站」。

管理接口（JWT + Casbin，写操作使用 `OperationRecordWithoutBody`）：

| 方法及路径 | 说明 |
| --- | --- |
| `GET /blog/projects` | 分页列表，含全部字段 |
| `POST /blog/projects` | `{ repositoryUrl, customDescription, sortOrder, isPublic, featured }`，保存后同步一次 |
| `GET /blog/projects/:id` | 详情 |
| `PUT /blog/projects/:id` | 同创建字段；地址变化时同步一次 |
| `DELETE /blog/projects/:id` | 硬删除 |
| `POST /blog/projects/:id/sync` | 立即同步该项目，返回最新记录 |
| `POST /blog/projects/sync` | 在后台启动全部同步并立即返回（30 个仓库串行可能耗时数分钟，不能阻塞请求）；已在运行时返回业务提示。前端提示「已开始同步」，稍后刷新列表查看各行状态 |

管理 DTO = 公开字段 + `id, repositoryUrl, customDescription, githubDescription, sortOrder, isPublic, syncStatus, syncError, syncedAt, lastAttemptAt, createdAt, updatedAt`。

## 权限、迁移与部署

- 新 API、菜单加入 `BlogAPIs`、`BlogMenus`、`blogPublicGETPaths`，由既有初始化器与 `cmd/blog-provision --provision` 补齐，策略随 `BlogPolicies` 生成。
- 模型加入 provision 迁移与 `MissingBlogSchema`。
- 更新 `docs/operations/blog-provision.md`（升级步骤：`--migrate --provision --authority=888 --apply`、重启、确认服务器能访问 `api.github.com`）、`aiDoc/frontend-backend/blog-public-admin-contract.md`、业务记忆与需求索引。

## 测试

- 后端：地址解析（各种合法/非法输入）、字段校验、精选需公开、30 条上限、唯一性；同步结果映射（200/404/403/429/超时/坏 JSON，用 `httptest`），失败保留旧数据、只写同步列；公开查询过滤与排序、DTO 不泄露字段；路由注册（公开仅 GET）与 Swagger 一致性测试同步更新。
- 前端：`npm run lint`、`npm run build`，现有 vitest 测试补充公开路由与卡片描述回退逻辑。

## 交给实现者的判断（已作为设计默认值，可调整）

- 同步间隔 6 小时、请求间隔 1 秒、上限 30 条。
- 语言显示为文字（不做 GitHub 语言色点）。
- 后台仪表盘博客概览暂不加入项目统计。

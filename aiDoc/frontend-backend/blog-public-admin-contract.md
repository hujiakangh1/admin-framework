# 博客公开与管理接口契约

所有路径均相对既有 API 前缀。响应为 `{ code, data, msg }`；成功 `code=0`，业务失败 `code=7`。分页为 `{ list, total, page, pageSize }`，客户端按 `list ?? []` 读取。列表支持 `page`、`pageSize`；页码至少 1，每页 1–100（缺省 10）；公开列表可传 `featured=true`。

## 匿名接口

| 方法及路径 | data 字段 |
| --- | --- |
| `GET /public/articles` | 分页；条目只包含 `title, slug, summary, coverImageUrl, publishedAt, featured` |
| `GET /public/articles/:slug` | 文章列表条目加 `contentMarkdown, seoDescription` |
| `GET /public/cases` | 分页；条目只包含 `title, slug, scenario, resultSummary, myRole, coverImageUrl, featured`；`myRole` 可为空，为空时前端不显示 |
| `GET /public/cases/:slug` | 案例条目加 `painPoints, solution, technicalImplementation, resultMetrics, technologyStack, publishedAt` |
| `GET /public/projects` | 分页；条目只包含 `owner, name, url, description, language, stars, forks, topics, homepageUrl, archived, pushedAt, featured`；支持 `featured=true` |
| `GET /public/site-profile` | `brandName, roleDescription, heroTitle, heroSummary, avatarUrl, brandLogoUrl, capabilities, biography, professionalFocus, collaborationApproach, contactChannels, certifications` |

唯一的匿名写接口是 `POST /public/visits`，见下方「访客记录」。

以下三个匿名地址返回网页或 XML，不使用上面的 JSON 结构，由 IIS 以站点根路径对外提供：

| 后端路径 | 对外地址 | 内容 |
| --- | --- | --- |
| `GET /public/pages/articles/:slug` | `/articles/<slug>` | 同一版本的 `web/index.html`，头部换成本篇标题、描述、图片 |
| `GET /public/pages/cases/:slug` | `/cases/<slug>` | 同上；描述用 `resultSummary`，空则 `scenario` |
| `GET /public/sitemap.xml` | `/sitemap.xml` | 公开栏目与全部已发布文章、案例 |

公开 DTO 不包含数据库 ID、发布状态、创建/更新时间。联系渠道 `{ kind, label, value, isPublic }` 仅返回明确 `isPublic=true` 的条目；前端再次过滤。资料未初始化时使用统一不存在响应，不由匿名 GET 创建记录；初始化命令或后台资料读取负责建立单例。

文章与案例查询在 SQL 中限制 `status=published`，自动排除软删除。不存在、草稿、下线、删除详情均返回 HTTP 200 和 `{ code: 7, data: {}, msg: '内容不存在' }`；前端在原链接中呈现统一公开 404。其他公开错误不返回数据库信息。

文章排序：`published_at DESC, id DESC`。案例排序：`sort_order ASC, published_at DESC, id DESC`。首页最多展示三个精选案例、六篇最新文章。公开接口发送 `Cache-Control: no-store`，避免下线后客户端继续复用接口缓存。

## 管理接口

管理读取和写入均在现有 JWT + Casbin private group 内；博客审计隐藏请求和响应正文。

| 方法及路径 | 说明 / 请求 |
| --- | --- |
| `GET /blog/articles` | 文章管理分页，可按 `status=draft/published` 筛选 |
| `POST /blog/articles` | 保存新草稿：`title, slug, summary, contentMarkdown, coverImageUrl, seoDescription, featured` |
| `GET /blog/articles/:id` | 管理详情 |
| `PUT /blog/articles/:id` | 同创建字段，更新正文与精选 |
| `DELETE /blog/articles/:id` | 软删除，保留 Slug 占用 |
| `POST /blog/articles/:id/publish` | `{ publishedAt?: RFC3339 }`，默认当前 UTC 时间 |
| `POST /blog/articles/:id/offline` | 无请求正文，恢复草稿 |
| `GET /blog/cases` | 案例管理分页，可按状态筛选 |
| `POST /blog/cases` | 保存新草稿：`title, slug, scenario, resultSummary, myRole, painPoints, solution, technicalImplementation, resultMetrics, technologyStack, coverImageUrl, sortOrder, featured`；`myRole` 可选，纯文本，去首尾空格，最多 300 字 |
| `GET /blog/cases/:id` | 管理详情 |
| `PUT /blog/cases/:id` | 同创建字段，更新案例、排序和精选 |
| `DELETE /blog/cases/:id` | 软删除，保留 Slug 占用 |
| `POST /blog/cases/:id/publish` | `{ publishedAt?: RFC3339 }` |
| `POST /blog/cases/:id/offline` | 无请求正文，恢复草稿 |
| `GET /blog/site-profile` | ID=1 单例管理详情，包含私人渠道 |
| `PUT /blog/site-profile` | 上方公开资料字段集合，允许传入未公开渠道 |
| `GET /blog/projects` | 开源项目管理分页（最多 30 条，新增在进程内串行执行，并发新增不会超限；仅覆盖单个 API 进程）；`data` 额外带 `syncAllRunning`，表示全部同步（含定时任务）是否仍在进行 |
| `POST /blog/projects` | `{ repositoryUrl, customDescription, sortOrder, isPublic, featured }`；保存后立即同步一次，同步失败不影响保存 |
| `GET /blog/projects/:id` | 管理详情 |
| `PUT /blog/projects/:id` | 同创建字段；仓库地址变化时清空旧同步数据并重新同步。若该项目正被全部同步或定时任务同步，会等那次同步结束（旧仓库的结果被丢弃）再同步新仓库，最多等 30 秒 |
| `DELETE /blog/projects/:id` | 硬删除，可重新添加同一仓库 |
| `POST /blog/projects/:id/sync` | 立即同步该项目，返回最新记录；同一项目同步中返回业务提示 |
| `POST /blog/projects/sync` | 后台启动全部同步并立即返回 `{ started: true }`；运行中返回业务提示 |
| `GET /blog/visits` | 访客记录分页，最新在前；可按 `linkId` 筛选 |
| `GET /blog/visits/summary` | `{ today, last7Days, last30Days, popular }`；前三项为 `{ visitors, views }`，`popular` 为近 30 天最多 10 篇文章和案例 `{ path, title, views }` |
| `GET /blog/visitor-links` | 全部专属链接 `{ list }`，不分页 |
| `POST /blog/visitor-links` | 新建：`{ name }`，1–50 字、单行；最多 200 个 |
| `PUT /blog/visitor-links/:id` | 改名：`{ name }`；代码不变，返回内容不含访问统计 |
| `DELETE /blog/visitor-links/:id` | 软删除；代码不再识别，已有记录仍显示名字 |

管理内容 DTO 在公开详情字段基础上增加 `id, status, createdAt, updatedAt`，案例另含 `sortOrder`；单例另含 `id=1, createdAt, updatedAt`。未发布内容的 `publishedAt=null`，前端类型如实保留空值。请求正文不能指定 ID 或发布状态，ID 只取正整数路径参数。

新建和普通保存不改变发布状态。已发布内容保存时会校验完整性并立即更新公开版本；如需私下编辑，先下线。发布时间不是预约任务，发布立即生效。Slug 在文章与案例之间全局唯一，首次发布后不可修改。

## 开源项目

表 `blog_github_projects` 分开存放管理员字段（仓库、自定义简介、排序、公开、精选）与同步字段（GitHub 简介、语言、Star、Fork、topics、主页、归档、最近推送、同步状态）。同步只写同步字段，且以仓库键为条件，避免覆盖同步期间的后台编辑。

- 支持 GitHub 与 Gitee 两个平台，混放在同一清单，共用排序、精选与 30 个上限。列 `platform`：`github | gitee`（默认 `github`，旧数据即 GitHub）；公开与后台 DTO 都带 `platform`，`url` 由服务端按平台生成。
- 仓库地址：`owner/repo`（按 GitHub）、`github.com/…`、`www.github.com/…`、`https://(www.)github.com/…`；`gitee.com/…`、`www.gitee.com/…`、`https://(www.)gitee.com/…`；可带末尾 `/` 或 `.git`。Gitee 的 owner 最长 39、仓库名最长 94（沿用列宽）。查重键：GitHub 为小写 `owner/repo`，Gitee 为 `gitee:` + 小写 `owner/repo`，同名仓库可分别存在于两个平台。前端 `isLikelyRepositoryUrl` 与服务端 `ParseRepository` 规则一致，服务端为准。
- 自定义简介最多 300 字符、单行；排序 -100000 至 100000；未公开时精选强制为 false。
- 同步按平台请求：GitHub `GET https://api.github.com/repos/{owner}/{repo}`；Gitee `GET https://gitee.com/api/v5/repos/{owner}/{repo}`（`topics` 为 null，话题取自 `project_labels[].name`，与 GitHub 一样去空白、最多 5 个；「已归档」只认 `archived: true`，不读 `status`——`status` 的「开始 / 暂停 / 关闭」是项目管理状态，仍在维护的仓库也常为「关闭」）。均未认证、不保存令牌，10 秒超时，1 MiB 响应上限。`syncStatus`：`pending | ok | not_found | failed`；`syncError`：`rate_limited | forbidden | network | bad_response`。429，或带 `X-RateLimit-Remaining: 0` / `Retry-After` 的 403 记为 `rate_limited`；其他 403（如仓库被 GitHub 封禁）记为 `forbidden`；Gitee 的 429，或带 `X-RateLimit-Remaining: 0`（Gitee 与 GitHub 同名响应头，未认证每小时 60 次）/ 响应 `message` 含 `rate limit` 的 403 记为 `rate_limited`，其他 403 记为 `forbidden`。前端文案：`rate_limited` / `forbidden` 带平台名（「Gitee 限流」「GitHub 拒绝访问」），`network` / `bad_response` 不带。失败保留上次成功数据，`syncedAt` 仅记录成功时间，`lastAttemptAt` 记录每次尝试。
- 定时任务 `BlogGitHubProjectSync` 每 6 小时串行同步全部项目，间隔 1 秒；与后台「全部同步」共用一把锁；数据库重新初始化后新建的同步器沿用旧同步器的锁，仍在进行的同步继续阻止重复的全部同步和同一项目的并发同步。
- 后台点「全部同步」后，前端每 3 秒静默刷新列表，`syncAllRunning` 变为 `false` 时提示「全部同步完成：N 个成功，M 个失败」（非 `ok` 状态都算失败）；轮询最长 15 分钟，离开页面即停止。打开页面时若定时任务正在同步，也会轮询刷新，但不弹结果提示。
- 公开条件：`isPublic` 且 `syncStatus != not_found` 且曾成功同步。排序 `sort_order ASC, stars DESC, id ASC`。`description` 取自定义简介，否则取 GitHub 简介；`homepageUrl` 保留带主机、不含用户信息的 `https://` / `http://` 链接；不带协议的域名（如 `demo.example.com`、`owner.gitee.io/repo`）补成 `https://`；其他协议（`javascript:`、`data:`、`ftp:` 等）与无法识别的值一律丢弃。同步时与公开输出时都按此规则处理。
- 前端：公开页 `/projects`（`PublicProjects`），首页「开源项目」最多 3 个精选、无数据或失败时隐藏；后台菜单「个人品牌站 → 开源项目」（`view/blog/projects/index.vue`，`blogProject`）。

## 访客记录

表：`blog_visitor_links`（名字、代码）、`blog_visits`（一次访问一行）、`blog_visit_pages`（每次浏览一行）。

- 上报 `POST /public/visits`：`{ visitorId, path, referrer, ref }`。无论是否记录都返回 HTTP 200 和 `{ code: 0, data: {}, msg: '操作成功' }`。
  - 不记录：爬虫；`visitorId` 不是小写 UUID；页面不是固定栏目（`visit.go` 的 `fixedPageTitles`）或已发布的文章、案例；正文超过 4 KB；同一 IP 每分钟超过 60 次的部分。
  - `ref` 不存在或已删除时当作没有。
- 同一 `visitorId` 距上次操作不超过 30 分钟算同一次访问；带另一个有效 `ref` 时算新访问。没有带 `ref` 的新访问沿用这个浏览器上一次的专属链接。连续相同页面只记一次；一次访问最多 200 页。
- `GET /blog/visits` 的条目：`{ id, startedAt, lastSeenAt, source, linkId, linkName, region, ip, device, browser, pages: [{ path, title, viewedAt }] }`。`linkId=0` 表示没有专属链接；`region` 可为空（IPv6 或查不到）。`source` 是显示用文字：已知网站名、来源域名、应用名（微信、飞书等）或「直接打开」。标题在读取时查，改名后显示新标题。
- 专属链接条目：`{ id, name, code, visits, lastVisitAt, createdAt }`；`visits` 只含仍保留的记录，`lastVisitAt` 可为 `null`。前端拼成 `<站点>/?ref=<code>`，也可加在任意公开页面地址后面。
- 日期按北京时间划分。`blog_visits`、`blog_visit_pages` 保留 180 天，由每日清理任务删除。
- 来源 IP 取 `c.ClientIP()`；地区由本机的 `server/resource/ip2region/ip2region_v4.xdb` 查询，文件缺失时留空。
- 前端 `web/src/utils/visitReport.ts`：访客编号存 `localStorage` 的 `blog-visitor`；有后台登录状态的浏览器写入 `blog-visit-ignore`，之后一直不上报；`referrer` 只传其他网站的域名，且只在打开网站后的第一次上报时传；失败不提示、不重试。
- 后台菜单「个人品牌站 → 访客记录」（`view/blog/visits/index.vue`，`blogVisit`）。

## 前端与媒体

### 认证资料

站点资料增加 `certifications` 数组，最多 50 条。后台每项为 `{ name, issuer, certificateNumber, issuedOn, expiresOn, imageUrl, verificationUrl, sortOrder, isPublic, featured }`；公共项仅返回 `isPublic=true` 的记录，并移除 `isPublic` 字段。公开数组按 `sortOrder` 升序排列，相同排序保持录入顺序。无记录返回 `[]`。

证书编号 `certificateNumber` 可选，保存时去除首尾空白，最多 100 字符，须为单行文本（不含换行或制表符）；旧数据缺少该字段时按空字符串处理，无需迁移。公开卡片仅在编号非空时展示。编号会随公开认证对匿名访客可见，不得填写身份证号等个人敏感信息。

名称、发证机构各最多 200 字符，验证链接最多 1024 字符，仅允许 HTTPS 且不含 URL 用户信息；显式端口须在 0–65535 之间。日期可以为空，非空须为真实的 `YYYY-MM-DD`，有效期不得早于获证日期；排序为 -100000 至 100000 的整数。公开项需要名称、机构，以及可信证书图片或验证链接至少之一。非公开项允许暂缺内容，但不跳过已填字段的格式校验。

`PUT /blog/site-profile` 请求省略 `certifications` 或传 `null` 时保留数据库已有值；传 `[]` 才清空。管理响应返回所有认证，公共响应在服务端过滤私有认证。保持原有 JWT/Casbin 和正文审计脱敏规则。

公开 `/certifications` 不依赖后台登录；首页展示最多四条公开精选认证；关于页提供入口。未填写认证时兼容空数组；截止日当天仍有效，次日起按 Asia/Shanghai 日历日显示已过期。此展示不代表站点自动向发证机构核验。

- 类型：`web/src/types/blog.ts`；公开、管理 API 分别位于 `web/src/api/blog/`。
- 公开路由使用 `meta.public` 并优先通过守卫，不复用 `meta.client`。`/admin` 为受保护入口，动态菜单仍挂在 `/layout`。
- 路由使用 history 模式（无 `#`），依赖服务器把非文件请求回退到 `index.html`（IIS 见 `deploy/iis/web.config`，nginx 见 `try_files`）。旧的 hash 链接（如 `/#/login`）在路由创建前由 `web/src/utils/legacyHashUrl.ts` 用 `replaceState` 改写为 `/login`，不新增历史记录；仅处理根路径上以 `#/` 开头的 hash，普通锚点和指向其他站点的路径不改写。
- 初始化动态菜单后按路径重新解析深层链接，避免旧的 fallback 名称导致刷新卡住。未知后台路径进入受保护 `/layout/404`。
- 公开 API 使用请求工具的 `publicRequest` 模式：不附加管理令牌，不触发后台加载遮罩或后台错误弹窗。
- 图片只能由管理员通过已有受保护媒体库上传/选择；保存时核验媒体库记录和图片扩展名。公开页仅消费持久化受控 URL，无上传入口。
- Markdown 唯一 HTML 输出组件为 `MarkdownArticle.vue`，由 `web/src/utils/blogMarkdown.ts` 统一使用 DOMPurify 白名单清理。仅保留高亮需要的安全 span/class 与经校验的 `<img>`，不允许 SVG、内联事件、样式或危险协议。标题目录由清理后的纯文本生成。
- 正文图片只允许媒体库图片，且必须以媒体库相对路径引用（如 `![说明](uploads/file/a.png)`，行内或引用式均可）。
  - 后端：文章 `contentMarkdown` 与案例四个正文段落保存时，由 `server/service/blog/markdown_images.go` 提取代码块/行内代码以外的所有图片地址，逐个按封面同样规则（`validateMedia`：存在且 `is_server_uploaded` 的媒体记录、栅格扩展名）核验；外链、绝对路径、未登记图片或原始 HTML `<img>` 一律拒绝保存。提示会写出第一张不符合的图片地址（超过 120 字截断）和不符合总数，并区分“只能插入媒体库中的图片，请先上传到媒体库再用工具栏插入”（外链、绝对路径）与“图片不在媒体库中（可能已删除，或不是通过上传加入媒体库）”（相对路径但无 `is_server_uploaded` 记录）。
  - 前端：只渲染 Markdown 语法产生、地址为相对媒体库路径的图片，经 `getUrl` 解析后由 `safeBlogImage` 再校验（JPG/PNG/GIF/WebP/AVIF，拒绝 `data:`、SVG、`.`/`..` 含 `%2e`）；外链、绝对路径以及原始 HTML `<img>`（以每次渲染的随机标记区分）一律移除，旧内容中的外链图片也不会显示。后台预览（`MarkdownArticle` 的 `flag-blocked-images`）在被移除的位置显示橙色提示和图片地址，便于定位；公开页仍静默移除。
  - 限制：仅适用于本地存储（`oss-type: local`，媒体库地址为相对路径）。若改用对象存储，媒体库地址为绝对 URL，需要同步调整前后端规则。
- 案例 `painPoints / solution / technicalImplementation / resultMetrics` 按 Markdown 渲染（`breaks: true`，单个换行保留为换行，兼容旧的纯文本内容）；文章正文 `contentMarkdown` 仍按标准 Markdown（单换行不换行）。接口字段与类型不变。
- 地址校验 `safeBlogImage` / `sanitizeBlogHref` 在 `web/src/utils/blogSafeUrl.ts`，不得引用 `blogMarkdown.ts`，否则首页等无正文页面会重新下载正文渲染包。代码高亮统一从 `web/src/utils/highlight.ts` 引入（常用语言加 PowerShell、Dockerfile、Nginx），需要新语言在此登记。
- 公开页返回：`web/src/composables/usePublicVisits.ts` 为每次打开的页面分配编号，布局用 `KeepAlive` 保留最近 10 个非详情页；浏览器后退 / 前进恢复内容与滚动位置，从链接重新进入则重新请求。详情页跟随路由参数，不能被保留（组件名 `PublicArticleDetail`、`PublicCaseDetail` 已排除），新增详情类页面时同样要排除。文章内的锚点用 `jumpToAnchor` 处理，不新增历史记录。
- 站点描述与分享信息写在 `web/index.html`，收录规则和站点地图地址在 `web/public/robots.txt`，默认分享图为 `web/public/share-cover.png`。`config.blogDescription` 须与 `index.html` 的描述一致（有测试核对）。
- 文章、案例页的头部由 `server/service/blog/page.go` 填写：只替换 `index.html` 中 `page-meta:start` 与 `page-meta:end` 两个注释之间的内容，注释不能删，标题、描述和 `og:` 单篇信息必须放在里面。不存在、草稿、已下线返回完全相同的页面（标题“页面不存在”、`noindex`、状态码 200）。读取内容失败时返回未修改的页面。站内跳转后由 `usePageDescription` 更新描述；不写 `canonical`，否则手机分享会取到最先打开的那一篇。
- 后台编辑文章、案例时，未保存内容暂存在浏览器 `localStorage` 的 `blog-draft:<用户 uuid>:<article|case>:<id|new>`，保存或确认放弃后删除，不上传服务器；恢复时已发布过的内容保留服务器上的 Slug。逻辑在 `web/src/view/blog/components/useDraftGuard.ts`。
- 后台正文编辑器 `web/src/view/blog/components/MarkdownEditor.vue`：工具栏支持标题、加粗、斜体、删除线、行内代码、引用、列表、编号、代码块、链接、表格、图片、分割线，Ctrl/⌘+B、Ctrl/⌘+I 快捷键；文本变换逻辑在 `markdownToolbar.ts`。

发布顺序：后端 → 博客迁移与初始化 → 重启服务加载策略 → API 验证 → 前端。见 `docs/operations/blog-provision.md`。

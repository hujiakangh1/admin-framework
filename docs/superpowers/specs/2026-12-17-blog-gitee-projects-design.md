# 博客「开源项目」支持 Gitee 仓库 设计

日期：2026-12-17。状态：已确认（方案与设计均由用户确认「混在一起放，可以」）。

前置：`2026-12-17-blog-github-projects-design.md`（GitHub 开源项目，已上线 master）。

## 意图

博主的部分代码放在 Gitee。希望 Gitee 仓库与 GitHub 仓库一起出现在「开源项目」里，访客能看到同样的卡片信息（Star、Fork、语言、更新日期），并跳转到对应平台。

## 目标

- 同一份项目清单里混放 GitHub 与 Gitee 仓库，共用排序、公开、精选与 30 个上限。
- 后台粘贴仓库地址即可，平台自动识别：
  - `https://gitee.com/用户名/仓库名`、`gitee.com/用户名/仓库名`、`https://www.gitee.com/…` → Gitee；
  - 现有 GitHub 写法保持不变；只写 `用户名/仓库名` 仍按 GitHub 处理。
- 前台卡片与后台列表在仓库名旁显示平台标签「GitHub」/「Gitee」，链接指向对应平台的仓库页。
- 同步规则与 GitHub 一致：保存后立即同步，之后每 6 小时；失败保留上次数据；仓库不存在时从公开页隐藏。
- 失败提示带平台名，例如「同步失败：Gitee 限流」「同步失败：Gitee 拒绝访问」。
- 后台说明文字改为「填写自己的 GitHub 或 Gitee 仓库」，表单占位与校验提示同时提到两种地址。

## 非目标

- 不支持私有仓库，不保存任何 Gitee / GitHub 令牌。
- 不支持其他平台（GitLab、Coding 等）、自建 Gitee 企业版域名。
- 不做平台筛选或分组展示。

## 反目标

- 已有 GitHub 项目的数据、链接、公开状态不能因升级而改变或丢失。
- 一个平台出问题（限流、网络不通）不能影响另一个平台的项目展示。

## 约束

- 服务器需能访问 `gitee.com`；开发沙箱访问不到 Gitee，Gitee 同步只能用模拟响应测试，真实效果待部署后确认。
- Gitee 未认证接口有频率限制；30 个项目每 6 小时同步远低于常见限额。
- Gitee 仓库接口未必返回话题标签；拿不到时卡片不显示标签。
- 新增数据库字段：线上关闭自动迁移时需重新运行 `cmd/blog-provision --migrate`（或依赖 #51 的启动时只增不减自动升级）。

## 方案

1. **在现有项目表加「平台」字段，同步时按平台调用对应接口（已选）**：改动集中、排序与上限天然共用；同步、锁、公开规则全部复用。
2. 另建 Gitee 项目表与页面：两套数据要在前台合并排序、共用上限，重复代码多，不选。
3. 只把平台写进仓库地址、不加字段：每处都要解析地址才能知道平台，容易出错，不选。

选择方案 1（我的判断，用户已确认整体设计）。

## 设计要点

- **数据**：`blog_github_projects` 新增 `platform`（`github` | `gitee`，默认 `github`，非空）。
  - 唯一键沿用 `full_name_key`：GitHub 保持 `owner/repo`（已有数据不迁移），Gitee 为 `gitee:owner/repo`。
  - 同名仓库在两个平台上视为两个项目，可同时添加。
- **地址解析**：返回平台 + owner + repo；Gitee 的 owner/repo 规则与 GitHub 相同（允许字母、数字、`-`、`_`、`.`），同样拒绝 http、用户名密码、查询参数、片段、空白。
  - 错误提示：「仓库地址格式无效，请填写 github.com 或 gitee.com 的仓库地址」。
- **同步**：同步器按项目平台选择客户端。
  - Gitee 客户端请求 `GET https://gitee.com/api/v5/repos/{owner}/{repo}`，字段映射为：
    - `description`、`language`、`stargazers_count`、`forks_count`、`homepage`、`pushed_at`；
    - 若有 `archived` 则使用；若无话题字段，则 topics 为空。
  - 超时、1 MiB 响应上限、主页仅保留 https 的规则与 GitHub 相同。
  - 错误分类：
    - 404 → 未找到；
    - 429 或明确的限流信号 → `rate_limited`；
    - 其他 403 → `forbidden`；
    - 网络或格式错误 → `network` / `bad_response`。
- **接口**：公开与后台响应新增 `platform` 字段；`url` 由服务端按平台生成（`https://gitee.com/owner/repo`），前端不拼地址。
  - `githubDescription` 字段名保持不变以兼容，含义为「平台上的简介」。
  - 保存接口不变，平台由地址识别。
- **前端**：
  - 卡片、后台列表显示平台标签；后台说明、空状态、占位文字改为两平台通用。
  - 地址的前端预校验接受 gitee.com；失败文案按 `platform` 拼出「GitHub …」或「Gitee …」。
- **文档**：更新契约文档 `aiDoc/frontend-backend/blog-public-admin-contract.md`、上线文档 `docs/operations/blog-provision.md`（新增 `gitee.com` 访问要求）与业务记忆。

## 留给实现者

- Gitee 限流的具体信号（状态码、响应头或响应体），以 Gitee OpenAPI 文档为准实现与测试。
- 平台标签的具体样式，沿用现有标签风格。

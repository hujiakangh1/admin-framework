# Blog 部署初始化

## 适用范围

本流程为已部署环境安全创建 Blog 表、管理端 API 元数据、菜单、权限策略和站点资料单例。命令不接受数据库凭据；只使用部署环境已批准的配置与环境变量。

## 发布步骤

1. 使用组织现有运维流程备份当前数据库。不要将备份文件放入 Git。
2. 先部署兼容的后端代码；在路由和 API 冒烟测试通过前，不要发布前端。
3. 当 `DisableAutoMigrate=true` 时，在 `server/` 目录并使用已批准的部署配置环境执行：

   ```bash
   go run ./cmd/blog-provision --migrate --provision --authority=888 --apply
   ```

4. 当干净安装启用自动迁移时，普通启动会创建 Blog 表；执行以下命令只补充元数据、菜单和策略：

   ```bash
   go run ./cmd/blog-provision --provision --authority=888 --apply
   ```

5. 以权限组 `888` 登录，确认三个 Blog 子菜单、一个 Blog 私有 `GET` 接口可用，且预先存在的非 Blog 菜单和策略未丢失。
6. 匿名验证 `GET /public/site-profile` 和一个已发布详情；再确认草稿详情返回统一的公开未找到响应。

## 命令保护

命令必须带 `--apply` 才会改变数据库。省略该参数时，命令只输出计划动作并以非零状态退出。`--migrate` 与 `--provision` 可单独或组合使用；默认权限组是 `888`，其他权限组会在输出中明确标识。

## Public UI acceptance

Vue Test Utils is not available in the existing frontend dependencies, so public
portal verification is performed with the browser acceptance scenarios below
alongside the existing unit, typecheck, lint, and production-build commands.

1. Open `/` at desktop width and confirm the public header, solution-system
   hero, capability section (when configured), selected public cases, latest
   public articles, and public-only contact channels render without admin
   navigation or private content.
2. Open `/articles` and `/cases`; confirm empty, network-error retry, and
   paginated loading states are professional and do not expose raw errors.
3. Open published article and case slugs. Confirm article Markdown renders,
   the generated table of contents links to headings, case headings are
   `业务痛点`, `解决方案`, `技术实现`, and `成果`, and technology tags are text.
4. Request missing or unpublished public detail slugs. Confirm the uniform
   public response redirects to the public 404 and that its home, article, and
   case links work.
5. At 375px, confirm the menu button changes `aria-expanded`, navigation can
   be opened and closed, cards stack into one column, and each public contact
   option remains visible. Enable reduced motion to confirm no essential
   interaction depends on animation.

## 回滚

如需回滚，按既有发布流程常规回滚应用代码。不要自动删除 Blog 表，也不要广泛删除策略；仅可通过独立、审批通过且明确核验 Blog 记录的迁移移除数据。

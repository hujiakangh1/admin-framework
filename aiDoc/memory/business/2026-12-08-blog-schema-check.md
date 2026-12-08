# 博客表结构启动检查与缺字段提示

- 日期：2026-12-08
- 背景：线上 `disable-auto-migrate: true`，发布不会改表结构。`blog_site_profiles.certifications_json`（认证展示功能新增）没有迁移，保存站点资料时 MySQL 报 `Error 1054 Unknown column`，前端只看到“操作失败”，需要翻日志才能定位。线上已手动补列修复。
- 改动：
  - 新增通用的只读检查 `utils.MissingSchema(db, models...)`，返回缺少的表或 `table.column`；先 Ping 数据库，避免把连接失败误判为缺表。附件检查 `MissingManagedFileSchema` 改为复用它。
  - 新增 `service/blog.MissingBlogSchema`，覆盖文章、案例、站点资料、slug 预留四张表。
  - 禁用 AutoMigrate 时，启动除附件检查外再做博客检查，缺失时记录 `blog schema is out of date` 和 `missing`，不修改数据库。
  - 博客私有接口遇到未识别的错误时，如果检测到表结构缺失，就提示“博客数据表结构未升级，请联系管理员执行数据库迁移”，并记录缺少的字段；其余情况仍是“操作失败”。返回信息不包含字段名或 SQL。
- 运维：发布新增模型字段的版本后，检查启动日志中的 `attachment schema is out of date` / `blog schema is out of date`；出现时按 `docs/operations/local-attachments.md` 做受控迁移。

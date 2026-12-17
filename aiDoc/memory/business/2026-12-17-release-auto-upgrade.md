# 发版自动升级（只增不减）

- 日期：2026-12-17
- 用户需求：问“补权限”怎么做、Jenkins 是否会自动，随后“全部自动可以做到吗”；确认方向“可以，按这个方向推进”。
- 设计：`docs/superpowers/specs/2026-12-17-release-auto-upgrade-design.md`；计划：`docs/superpowers/plans/2026-12-17-release-auto-upgrade.md`。
- 背景：生产 `disable-auto-migrate: true`，普通发版不建表；新增模块的权限要手动编译运行 `integration-provision` / `blog-provision`。PR #48 文档曾误称生产会自动建 `kdlx_schedules`。
- 范围：
  - 后端启动时在 `RegisterTables()` 之后执行 `initialize.AutoUpgrade`；失败则日志“自动升级失败，服务不会启动”并退出，交给部署健康检查自动回滚。
  - 补结构（仅 `disable-auto-migrate: true` 时）：新建缺少的表和多对多关联表、补缺少的字段和索引；从不修改或删除。模型清单 `systemModels()` + `bizModels()`，并纳入 `casbin_rule`（否则从未用过权限的库登记会失败）。
  - 登记权限：系统集成、个人品牌站两套清单（接口、菜单、角色 888 策略，博客含公开路径）取 SHA-256 指纹，与 `sys_upgrade_records` 比较，变化时才执行对应登记程序，成功后记录；角色 888 不存在则 Warn 并跳过。
  - 只读结构检查（附件、博客）改到自动升级之后执行，避免误报。
  - 开关 `system.disable-auto-upgrade`，默认 false（开启）。
- 不在本次：修改字段类型、删除字段或表、旧菜单清理、其他角色授权、Jenkins/deploy.ps1 改动。
- 部署：合并后的下一次发版自动建 `kdlx_schedules`、`sys_upgrade_records`，并登记集成与博客权限；无需再手动执行建表 SQL 或 provision 命令。
- 审查后补充：拒绝给已有表补没有默认值的 NOT NULL 字段（回滚安全）；权限指纹只取登记程序写入的字段；`sys_upgrade_records` 不软删除；定时任务在自动升级后启动；查询不用 MySQL 专属反引号，兼容 PostgreSQL / SQL Server。
- 限制：模块清单一旦变化，会整体重新登记该模块的菜单和 888 权限（后台删掉的会加回，标题图标排序恢复）；`Reload()` 后 Casbin 绑定旧连接的原有问题已于 2026-12-17 另行修复（`utils.GetCasbin` 随 `global.GVA_DB` 更换重建）。

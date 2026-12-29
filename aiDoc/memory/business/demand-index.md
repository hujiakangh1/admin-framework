# Demand Index

| Date | Demand | File |
| --- | --- | --- |
| 2026-07-26 | Refactor and upgrade GVA 2.4.4 according to HRMS project planning | `2026-07-26-hrms-gva244-upgrade.md` |
| 2026-08-09 | Productize Feishu approval integration with Kingdee for repeatable Xianyu customer delivery | `2026-08-09-lark-kingdee-approval-product.md` |
| 2026-08-19 | Synchronize sales orders and warehouses between Kingdee Cloud Starry Sky and Lingxing ERP | `2026-08-19-kingdee-lingxing-sync.md` |
| 2026-08-23 | Install backend SDK dependencies for DingTalk and WeCom while keeping existing Feishu SDK | `2026-08-23-platform-sdk-dependencies.md` |
| 2026-10-18 | 按模块继续前端源码与 Vue 脚本 TypeScript 迁移，修复类型和引用并区分模板、第三方及产物 | `2026-10-18-frontend-typescript-migration.md` |
| 2026-10-20 | 完成金蝶与领星真实连接认证和安全配置 | `2026-10-20-real-integration-connections.md` |
| 2026-10-21 | 建设金蝶云星空 ERP 工程师个人品牌博客，展示项目成果与技术经验 | `2026-10-21-kingdee-erp-engineer-blog.md` |

| 2026-12-07 | 参照 swyx.io 风格改版公开个人博客；后按用户反馈恢复原设计，仅保留深色模式与文章搜索 | `2026-12-07-blog-swyx-style-redesign.md` |
| 2026-12-07 | 拆分后台与博客品牌名称（博客仅为后台模块），并优化管理后台外壳与仪表盘设计 | `2026-12-07-admin-brand-split-and-ui-refresh.md` |
| 2026-12-07 | 权限管理越权校验与数据一致性加固：严格模式下角色树范围校验、父角色防环、API 权限事务化写入、拷贝角色事务化 | `2026-12-07-authority-strict-auth-hardening.md` |
| 2026-12-08 | 权限管理页面交互修复：未保存修改的保存 / 放弃确认、失败时保留表单与勾选、防重复提交、删除提示修正 | `2026-12-08-authority-page-interaction.md` |
| 2026-12-08 | 博客表结构启动检查与缺字段提示：禁用自动迁移时启动检查博客表，保存遇到缺字段时提示“数据表结构未升级” | `2026-12-08-blog-schema-check.md` |
| 2026-12-14 | 下线编程辅助、插件系统、示例文件、服务器状态菜单（只去菜单、保留代码；媒体库移到超级管理员下；提供已有库清理命令） | `2026-12-14-retire-dev-menus.md` |
| 2026-12-14 | 按企业级中后台设计规范重做登录页：左右分栏、亮 / 暗色令牌、44px 表单控件、聚焦 / 报错 / 加载 / 禁用态、大写锁定与验证码有效期、卡片内错误归因 | `2026-12-14-login-page-redesign.md` |
| 2026-12-14 | 完善系统集成对接能力：金蝶↔领星手动同步/重试/日志查询真实可用，修复游标跳过失败记录，提供菜单权限登记命令和连接配置、映射、同步中心三个页面 | `2026-12-14-integration-operability.md` |
| 2026-12-15 | 实现金蝶 / 领星连接器拉单写单接口：领星亚马逊已发货订单写入金蝶销售订单，金蝶仓库匹配领星仓库，金蝶物料推送领星本地产品 | `2026-12-15-kingdee-lingxing-connector-calls.md` |
| 2026-12-16 | 金蝶↔领星定时自动同步：同步中心按项开关、选频率（默认全部关闭），每分钟派发到期项，失败记录自动重试 | `2026-12-16-kingdee-lingxing-scheduled-sync.md` |
| 2026-12-17 | 博客新增「开源项目」：展示自己的 GitHub 仓库，后台维护清单，服务端定时同步 Star / 语言等数据，公开页与首页精选 | `2026-12-17-blog-github-projects.md` |
| 2026-12-17 | 发版自动升级：后端启动时只增不减地补齐缺表、缺字段、缺索引，并按清单指纹登记集成/博客模块权限，生产发版无需手动建表和补权限 | `2026-12-17-release-auto-upgrade.md` |
| 2026-12-17 | 博客文章 / 案例正文编辑支持 Markdown 工具栏：插入媒体库图片、表格、标题、列表、代码块等；公开页安全渲染正文图片（仅限媒体库，后端保存时核验），案例段落改为 Markdown 渲染 | `2026-12-17-blog-markdown-toolbar.md` |
| 2026-12-17 | 博客「开源项目」支持 Gitee：与 GitHub 仓库混放，地址自动识别平台，按平台同步 Star / 语言等数据，前后台显示平台标签 | `2026-12-17-blog-gitee-projects.md` |
| 2026-12-19 | 公开博客文案按求职场景调整：保持中性口吻，首页 / 关于我 / 联系区 / 案例详情去掉“项目合作”等客户导向用语，关于我改为工作经历 / 技术能力 / 工作方式 | `2026-12-19-blog-job-seeking-copy.md` |
| 2026-12-22 | 公开博客精简完善：案例新增可选“我的角色”，首页代表项目前移、能力卡片去箭头，关于我显示头像并紧凑排版技术能力 | `2026-12-22-blog-lean-refinement.md` |
| 2026-12-25 | 金蝶云星空 9.1 业务落地与系统集成方案（仅设计）：ECN / 多版本 BOM / 标准成本、研发项目与工时、L2C 替换销帮帮、北森 HR 集成 | `2026-12-25-kingdee-business-integration-solution.md` |
| 2026-12-25 | 修正物料同步：金蝶物料修改后重新推送到领星，未改动的跳过；销售订单、仓库不变 | `2026-12-25-kingdee-material-update-sync.md` |
| 2026-12-25 | 阶段 1 详细设计（已确认），1A 连接器与只读对照工具已实现、待测试环境验证，1B-1 通用层已实现，部门、岗位、员工（含任岗和离职）流程已按暂定值实现、默认关闭：北森部门、岗位、员工、任岗同步到金蝶，离职停用保护，首次上线对照 | `2026-12-25-beisen-hr-sync.md` |
| 2026-12-25 | 修复领星同步记录卡在“处理中”：进程中断超过 10 分钟的记录自动改为“处理中断”，可重试 | `2026-12-25-kingdee-interrupted-records.md` |
| 2026-12-25 | 阶段 0 详细设计（已确认），0A 已实现、待测试账套验证，0B、0C 已实现：金蝶通用保存 / 提交 / 审核方法与联调工具、集成平台流程任务通用层、“流程任务”页面 | `2026-12-25-integration-hub-phase0.md` |
| 2026-12-25 | 博客第一批体验优化：文章 / 案例编辑防丢稿与本机草稿、返回列表保留位置、首页瘦身、全站描述与分享信息、`robots.txt` | `2026-12-25-blog-first-batch-polish.md` |
| 2026-12-25 | 博客第二批：文章 / 案例单独的分享标题、描述和图片，站点地图，默认分享图；品牌标志生效、页脚去掉后台入口、404 标题 | `2026-12-25-blog-second-batch-sharing.md` |
| 2026-12-25 | 修复仪表盘四项问题：快捷入口按权限显示、页面加载失败时恢复侧栏高亮、公告改读真实数据、首页不再加载图表库 | `2026-12-25-dashboard-fixes.md` |
| 2026-12-25 | 登录页可用性修复：矮窗口可滚动、验证码加载失败可重试、登录未完成时清除登录状态、只在提交时校验、自动聚焦外圈、按失败类型显示中英文提示 | `2026-12-25-login-page-usability-fixes.md` |
| 2026-12-25 | 修复反向代理后来源 IP 记成 `127.0.0.1` 或可被伪造：去掉 IIS 附带的端口，只采信本机和已配置的代理 | `2026-12-25-client-ip-behind-proxy.md` |
| 2026-12-25 | 飞书报销、付款审批通过后自动生成金蝶费用报销单和付款申请单（三部分都已开发，未连过真实系统，联调第 10 步通过后才能启用）；办公平台确定用飞书 | `2026-12-25-feishu-approval-kingdee.md` |
| 2026-12-28 | 集成流程异常推送到飞书群：自定义机器人、同一问题不重复发、恢复通知（已开发，默认关闭，未连过真实飞书群） | `2026-12-28-feishu-group-alerts.md` |
| 2026-12-28 | 后台查看谁访问了博客：访客记录（人数、来源、地区、设备、看过的页面）和专属链接（认出是哪份简历带来的访问） | `2026-12-28-blog-visitor-records.md` |
| 2026-12-29 | 每日对账：飞书、北森、领星与金蝶每天核对一次，只列出差异，不自动修改（已开发，默认关闭，未连过真实系统） | `2026-12-29-daily-reconciliation.md` |

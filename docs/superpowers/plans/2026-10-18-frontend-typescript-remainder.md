# 剩余前端脚本 TypeScript 迁移实施记录

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [x]`) syntax for tracking.

**Goal:** 将剩余第一方前端 JS 与 Vue 脚本迁为可通过 strict 检查的 TypeScript，修复真实 API 契约与引用，不改变页面业务流程。

**Architecture:** 沿用既有请求封装、Pinia、路由和组件边界。API 共享类型位于 `web/src/types/`；大型代码生成和 AI 工作流页面使用局部类型文件描述编辑器状态，外部 JSON 按 unknown 收窄。

**Tech Stack:** Vue 3.5、Vite 6、TypeScript 5.7、vue-tsc 2.2、Element Plus 2.13。

## Global Constraints

- 不读取 `node_modules/`。
- 保留已有未提交改动，不提交、推送或覆盖其他工作。
- 不关闭 strict，不添加 `@ts-nocheck`、`@ts-ignore` 或泛化 any。
- 后端生成模板、第三方静态资源和 dist 不纳入源码迁移。
- 保持原 URL、请求方法、存储键、生成代码字符串与授权/品牌文本。

---

### Task 1：盘点与基线

- [x] 阅读 `AGENT.MD`、`aiDoc/README.md` 和既有迁移设计。
- [x] 盘点剩余 11 个第一方 JS 与 12 个未启用 TS 的 Vue 文件。
- [x] 运行 `npm --prefix web run typecheck`，基线 59 条错误。
- [x] 运行 `npm --prefix web run lint`，基线 0 errors / 35 warnings。

### Task 2：基础设施

**Files:** `web/src/core/` 四模块、`directive/` 两模块、`i18n/` 三模块、`pinia/index`、`router/index`、`App.vue`、`main.ts`、`pinia/modules/router.ts`。

- [x] 迁移 11 个 JS，修正 App、Directive、DOM 事件、图标、日志与路由类型。
- [x] 保留翻译重复 key 最终生效值，移除编译冲突。
- [x] 将本地显式 `.js` 引用改为无后缀导入。
- [x] 核查本模块 typecheck 与 lint。

### Task 3：代码生成与 AI 工作流

**Files:** `web/src/view/systemTools/autoCode/{index,picture,mcpTest}.vue`、`autoCode/component/fieldDialog.vue`、`autoCode/types.ts`、`aiWrokflow/index.vue`、`aiWrokflow/types.ts`、`api/autoCode.ts`、`types/autoCode.ts`。

- [x] 启用 TS 后捕获本模块诊断，补齐字段、表单、组件引用、消息、会话与流式回调类型。
- [x] 根据后端真实返回定义数据库、字段、模板、MCP 状态与工具结果类型。
- [x] 删除重复 API 响应断言，复用共享类型。
- [x] 验证本模块 typecheck 与 lint，不更改生成代码字符串。

### Task 4：管理与系统工具页面

**Files:** `superAdmin/api/api.vue`、`systemTools/{version,system,formCreate,skills,exportTemplate}` 页面及专属 API；现有 `autoCodeAdmin`、`autoPkg`、`installPlugin`、`pubPlug`、`sysError` 页面；公告表单列表、菜单与操作日志。

- [x] 修复已有 59 条基线错误，包括附件 uid、空数组推断和组件模型。
- [x] 以具体表格行、表单、组件实例、处理函数和返回体完成迁移。
- [x] 将字典列表恢复为后端实际直接数组，而非错误分页声明；同步消费方。
- [x] 验证本模块 typecheck 与 lint。

### Task 5：汇总验收

- [x] 重新盘点第一方 JS 和 Vue 顶层脚本，区分字符串内生成代码。
- [x] 执行全量 `npm --prefix web run typecheck` 和 `npm --prefix web run lint`。
- [x] 执行生产构建；如输出目录受保护，使用独立临时输出目录，不删除原 dist。
- [x] 检查 `git diff --check`，审查接口契约与迁移前运行逻辑差异。
- [x] 更新业务需求记忆，报告未覆盖的运行时验证，不宣称静态检查等于完整联调。

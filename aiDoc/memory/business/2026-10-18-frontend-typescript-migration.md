# 前端剩余源码 TypeScript 迁移

- 日期：2026-10-18
- 需求：继续处理剩余前端源码和 Vue 页面的脚本，先盘点、再按模块迁移；不仅增加 `lang="ts"`，还需要修正类型错误和引用关系。
- 范围：第一方 `web/src/` 业务脚本及 Vue SFC 脚本，沿用现有 Vue 3、TypeScript strict、统一请求与响应约定。
- 排除：后端代码生成模板、第三方资源、`node_modules/`、构建产物独立分类，不因扩展名统计而批量修改。
- 约束：保留已有未提交迁移改动，不提交或推送；不通过关闭 strict、添加 `@ts-nocheck` 或泛化 `any` 来掩盖错误。
- 验收：模块级检查后执行完整 `npm run typecheck`、`npm run lint` 和生产构建，并核查重命名后的显式脚本引用。

## 本轮实施结果

- 盘点基线：11 个第一方 JS、12 个未启用 TS 的 Vue 脚本；已有迁移页面的全量类型检查仍有 59 条错误。lint 基线 0 errors / 35 warnings。
- 已按基础设施、代码生成/AI 工作流、管理及系统工具模块完成源码迁移，补齐表单、列表、组件引用、DOM 事件和 API 数据类型；修复基线类型问题。
- 顶层 SFC 解析器核查：`web/src/` 排除 assets/vendor 后 108 个 Vue 文件、108 个脚本全部为 TS，第一方 JS 为 0；无 `@ts-ignore` / `@ts-nocheck`，无迁移目标残留 `.js` 导入（外部包 `highlight.js` 不属于本地路径）。
- 依据 Go handler/service 修正字典列表为直接数组；补充 API、插件、数据库元数据、MCP、版本、技能、导出模板等契约，显式处理后端 nil 集合序列化为 null 的情况。
- 生成器字符串内的 JS 保持原样；后端 `*.js.tpl` / `*.vue.tpl` 不属于源码迁移对象，未修改。`web/uno.config.js`、`web/vitePlugin/*.js` 与 ESLint 配置为独立构建工具，未混入业务源码迁移。
- 全量 typecheck 已通过；全量 lint 0 errors / 20 既有 warnings。最终生产构建成功（2832 modules，约 1m27s），保留既有大 chunk 警告。原 dist 未清空；构建使用独立临时目录，产物不进入版本控制。
- 从迁移后的实际函数提取执行空响应 fixture，验证 API groups、数据库 dbs/dbList、表列表、字段列表及插件 API 集合为 null 时归一为空数组；检查 191 个源脚本与 828 个 import/export 引用，无迁移目标残留 `.js` 后缀。生成表单 JS 模板运行时内容与 HEAD 相同（正确处理 Git CRLF/LF 差异）。定向类型检查、lint 和 diff 检查均通过。
- 保留原有未提交改动；没有提交或推送。未执行需要真实后端登录、动态菜单及业务写入的浏览器联调。
- 已补充跨栈契约记录：`aiDoc/frontend-backend/frontend-system-tools-contract.md`；实施记录：`docs/superpowers/plans/2026-10-18-frontend-typescript-remainder.md`。
- 收尾复验：全量 typecheck 通过，lint 0 errors / 20 warnings；重新隔离生产构建成功（2832 modules，1m26s），仍有大 chunk 提示。再次解析确认 108 个 Vue 顶层脚本全部为 TS、第一方 JS 为 0、828 个 import/export 引用无本地 `.js` 后缀残留。最后的只读差异审查未发现可确认的新增运行时回归；该结论不替代浏览器端到端验收。

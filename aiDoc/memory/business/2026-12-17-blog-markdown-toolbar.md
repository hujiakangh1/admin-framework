# 博客文章 / 案例正文编辑工具栏

- 日期：2026-12-17
- 需求：博客文章、项目案例编辑正文时，可以插入图片、表格等内容。
- 方案（用户选定 Markdown 工具栏方案，未采用 wangEditor 富文本）：保持 Markdown 存储，后台新增 `MarkdownEditor.vue` 工具栏（标题、加粗、斜体、删除线、行内代码、引用、列表、编号、代码块、链接、表格、媒体库图片、分割线）；`blogMarkdown.ts` 放行经 `safeBlogImage` 校验的 `<img>`；案例四个正文段落改为 Markdown 编辑与渲染（`breaks: true` 兼容旧纯文本）。
- 追加（同日）：用户要求正文图片只允许媒体库。后端保存时逐张核验正文图片为媒体库记录（`markdown_images.go`），前端只渲染相对媒体库路径的 Markdown 图片，外链与原始 HTML `<img>` 均拒绝/移除。仅支持本地存储。
- 不变：后端接口、字段、数据库结构；文章封面与媒体库选择方式。
- 契约说明：`aiDoc/frontend-backend/blog-public-admin-contract.md`。

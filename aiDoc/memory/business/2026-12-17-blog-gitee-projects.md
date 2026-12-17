# 博客「开源项目」支持 Gitee 仓库

- 日期：2026-12-17
- 需求：博主部分代码在 Gitee，希望 Gitee 仓库与 GitHub 仓库混放在「开源项目」中展示。
- 方案：项目表新增 `platform` 列；地址自动识别平台（只写 `owner/repo` 仍为 GitHub）；按平台同步（Gitee OpenAPI v5，未认证）；前后台显示「GitHub」/「Gitee」标签，失败提示带平台名。
- 明确排除：私有仓库、保存令牌、其他平台、自建 Gitee 企业版域名、平台筛选。
- 设计规格：`docs/superpowers/specs/2026-12-17-blog-gitee-projects-design.md`。

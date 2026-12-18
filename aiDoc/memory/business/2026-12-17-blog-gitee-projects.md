# 博客「开源项目」支持 Gitee 仓库

- 日期：2026-12-17
- 需求：博主部分代码在 Gitee，希望 Gitee 仓库与 GitHub 仓库混放在「开源项目」中展示。
- 方案：项目表新增 `platform` 列；地址自动识别平台（只写 `owner/repo` 仍为 GitHub）；按平台同步（Gitee OpenAPI v5，未认证）；前后台显示「GitHub」/「Gitee」标签，失败提示带平台名。
- 明确排除：私有仓库、保存令牌、其他平台、自建 Gitee 企业版域名、平台筛选。
- 设计规格：`docs/superpowers/specs/2026-12-17-blog-gitee-projects-design.md`。

## 2026-12-18 审查修复

- Gitee 话题读 `project_labels[].name`（`topics` 恒为 null），最多 5 个。
- 「已归档」只认 Gitee 的 `archived: true`；`status`（开始/暂停/关闭）不当作归档，实测 mindspore/mindspore、openharmony/docs 都是「关闭」但仍在维护。
- 去掉 `platform` 列上没用到的索引（已建过的旧库保留无害），删除未用的 `RepositoryRef.PlatformName()`。

## 2026-12-18 主页链接放宽

- 「在线演示」不再只认 https：`http://` 链接原样保留，不带协议的域名补成 `https://`，其他协议仍丢弃（`safeHomepageURL`）。GitHub 与 Gitee 共用。已同步过的项目下次同步（每 6 小时或「全部同步」）后才会补上主页。

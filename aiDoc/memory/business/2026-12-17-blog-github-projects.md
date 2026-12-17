# 博客「开源项目」展示

- 日期：2026-12-17
- 需求：在个人品牌博客中展示博主自己的 GitHub 仓库，作为作品集。
- 方案：独立表 `blog_github_projects`；后台「个人品牌站 → 开源项目」填仓库地址并控制公开、精选、排序、自定义简介；服务端定时（6 小时）及手动从 GitHub 公开 API 同步 Star、Fork、语言、topic、最近推送时间，失败保留旧数据；公开页 `/projects` 与首页最多 3 个精选。
- 明确排除：推荐他人项目、分类筛选、README 渲染、私有仓库、保存 GitHub 令牌、自动导入全部仓库。
- 设计规格：`docs/superpowers/specs/2026-12-17-blog-github-projects-design.md`。

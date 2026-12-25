# 博客第二批实施计划

设计：`docs/superpowers/specs/2026-12-25-blog-second-batch-sharing-design.md`。每步先写失败的测试，再实现，单独提交。

- [ ] 1. 后端：`service/blog/page.go`（头部替换、图片与网站地址、站点地图数据），`api/v1/blog/page.go`，`router/blog/page.go`，公开路由清单，Swagger 重新生成。
- [ ] 2. IIS：两条转发规则；Go 测试读取 `deploy/iis/web.config`，核对规则顺序、匹配范围和后端路由。
- [ ] 3. 前端：`index.html` 标记与默认分享图、`robots.txt`、离开文章后恢复全站描述。
- [ ] 4. 小修：404 标题、品牌标志、页脚。
- [ ] 5. 验收：真实后端 + 构建产物 + 模拟 IIS 转发，跑通分享信息、草稿不泄露、站点地图；原有浏览器验收。
- [ ] 6. 文档：接口契约、运维检查步骤、需求记录。

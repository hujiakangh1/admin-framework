# 博客访客记录与专属链接

- 日期：2026-12-28
- 需求：“我在后台查看谁访问了我的博客网站，帮我开发一个这个功能”；确认“带专属链接一起做”。
- 目的：博客链接放在简历里，想知道谁打开了、看了哪些内容，并认出是哪份简历带来的。
- 设计与计划：`docs/superpowers/specs/2026-12-28-blog-visitor-records-design.md`、`docs/superpowers/plans/2026-12-28-blog-visitor-records.md`。接口见 `aiDoc/frontend-backend/blog-public-admin-contract.md` 的「访客记录」一节。

## 已确认的规则

- 后台「个人品牌站 → 访客记录」：今日 / 近 7 天 / 近 30 天的人数和浏览次数，近 30 天热门内容，访问列表，专属链接。
- 同一个浏览器算一个人，超过 30 分钟没有操作后再来算一次新访问。
- 登录过后台的浏览器不计入，退出登录后也不计入；常见爬虫不计入。
- 地区在自己的服务器上查，访客 IP 不发给第三方；不接入百度统计。
- 访问记录保留 180 天；专属链接不自动删除。
- 公开页脚写明「本站会记录访问情况」。
- 第一版不做停留时长、访问提醒、导出和手动删除访问记录。

## 实现位置

- 上报：`web/src/utils/visitReport.ts`，由公开布局在切换页面时调用。
- 记录与统计：`server/service/blog/visit.go`；专属链接 `visitor_link.go`；来源、设备、爬虫名单 `visit_client.go`；地区 `visit_region.go`，数据在 `server/resource/ip2region/`。
- 清理：`server/task/clearTable.go`。

## 注意

- `POST /public/visits` 是唯一的匿名写接口，路由测试只放行它。新增公开栏目时，要在 `visit.go` 的 `fixedPageTitles` 登记，否则那个栏目的访问不会被记录。
- 专属链接参数是 `?ref=`，不要改成 `from`：微信转发会自动加 `from=…`。
- 每分钟次数限制和写入排队只在单个后端进程内有效，与现有部署一致；以后多进程部署时要重做。
- IPv6 访客不显示地区；城市只是大概。清除浏览器数据、换设备、无痕窗口都会算成新访客；专属链接被转发后仍算在原来的名字下。

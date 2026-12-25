# 反向代理后的来源 IP

- 日期：2026-12-25
- 需求：修复登录日志来源 IP 不准的问题。操作日志、验证码失败计数用的是同一个取值，一并修正。
- 问题：
  - IIS（ARR）在 `X-Forwarded-For` 里带端口（`203.0.113.7:51234`）时，Gin 认为格式不对，记成代理自己的地址 `127.0.0.1`。
  - Gin 默认信任任何来源的 `X-Forwarded-For` 和 `X-Real-IP`，访问者自带这两个请求头就能伪造来源 IP。
- 改动：`server/initialize/client_ip.go`。去掉端口；只采信本机和 `system.trusted-proxies` 中的代理；只看 `X-Forwarded-For`，从右往左取第一个不是代理的地址；不再使用 `X-Real-IP`。
- 配置：`system.trusted-proxies` 填本机以外的代理地址（IP 或 CIDR），默认空。生产的 IIS 与后端同机，不用填；Docker 部署填 nginx 容器地址。填错时只信任本机，并写错误日志。
- 取来源 IP 一律用 `c.ClientIP()`，不要自己读请求头。
- 不受影响：历史日志里已经记错的 IP 无法还原。
- 未处理：没有按账号锁定，IP 限流代码未启用。

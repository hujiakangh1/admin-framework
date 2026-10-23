## 1. 配置与凭据

- [x] 1.1 增加配置安全回归测试：URL/JSON 校验、脱敏编辑、系统类型不可切换、缺失部署密钥与解密失败；运行测试确认失败。
- [x] 1.2 实现环境密钥加载、配置校验、凭据保留及安全列表响应；运行 `go test ./service/integration`。

## 2. 真实认证

- [x] 2.1 增加 HTTP 协议测试：金蝶两种登录、领星令牌、远端拒绝、非 JSON、HTTP 错误、取消与重定向；确认占位实现不能通过。
- [x] 2.2 实现两个真实认证客户端与公共有界 HTTP 传输，接入配置解密和请求 context；运行 `go test ./service/integration/...`。

## 3. 管理 API 与审计

- [x] 3.1 接通环境配置服务与 API，增加 API 认证闭环、数据库缺失和请求错误测试。
- [x] 3.2 配置保存路由使用不记录正文的审计方式，测试成功及非法请求不泄露凭据且保留操作元数据；运行 `go test ./api/v1/integration ./middleware ./router/integration`。

## 4. 文档与验证

- [x] 4.1 更新配置使用、旧密文处理、API 契约及模块状态文档，提供占位配置示例与官方协议来源。
- [x] 4.2 格式化修改的 Go 文件，执行 `go test ./...`、`git diff --check` 和 `openspec validate enable-real-integration-connections --strict`，记录所有限制及失败；对最终差异检查凭据泄露。

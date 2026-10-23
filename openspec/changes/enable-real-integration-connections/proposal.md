## Why

金蝶与领星已有配置存储和同步服务，但连接测试没有接入真实认证，配置 API 使用固定加密密钥，操作日志还会记录凭据请求体。先完成真实连接与配置，使后续同步建立在可验证的连接基础上。

## What Changes

- 金蝶连接测试调用 K3Cloud 登录接口；领星连接测试调用 access_token 接口，只有认证成功才返回成功。
- 连接测试从保存的配置解密凭据，设置请求超时并返回不包含凭据或远端原始响应的错误。
- 从部署环境读取加密密钥，缺失或错误时明确失败；现有密文不自动重写，提供重新配置说明。
- 校验连接地址和认证选项，保证编辑配置时脱敏占位值不会覆盖原凭据。
- 配置保存的操作审计保留操作元数据，屏蔽敏感请求体。
- 补充协议测试、服务/API 测试和部署配置说明。

## Capabilities

### New Capabilities
- `integration-connections`: 保存、编辑和验证金蝶、领星连接配置及安全处理凭据。

### Modified Capabilities

无。

## Impact

- Backend: integration 配置服务、连接器、配置 API 和相关路由审计。
- API: 保留现有路径与 `{code,data,msg}` / `{ok,message}` 结构；配置无效、缺少运行密钥或认证失败不再被当作成功。
- Database: 沿用配置表及 v1 密文格式，不增加业务表。
- Configuration: 新增环境变量 `INTEGRATION_SECRET_KEY`；不将密钥加入可读取的系统配置响应。
- Frontend: 本阶段使用现有管理 API，不新增页面。
- Swagger: 仅在接口契约或注解变化时重新生成相关产物。
- Dependencies: 优先使用 Go 标准库，无新增 SDK。
- Scope: 不接入订单/仓库/物料同步、调度、重试派发；真实客户环境验收需要用户在本地配置凭据。

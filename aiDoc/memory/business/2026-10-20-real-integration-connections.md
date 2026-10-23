# 真实连接与配置

- 用户选择先完成金蝶、领星真实连接与配置，作为后续同步业务的第一阶段。
- OpenSpec: `openspec/changes/enable-real-integration-connections/`。
- 后端范围：保存与编辑配置、部署环境密钥、真实认证测试、超时/取消/重定向防护、凭据审计保护。
- 不在本阶段：业务单据同步、调度重试派发、配置页面、持久化登录会话及令牌续期。
- 金蝶支持应用与密码认证；领星使用 multipart 令牌接口并接受数字/字符串 200 状态码。认证成功不等于业务接口授权完成。
- 配置密钥从 `INTEGRATION_SECRET_KEY` 读取，无固定值回退。旧密文需重新配置，操作步骤见 `docs/integration-connections.md`。
- 真实客户环境尚未联调；自动验证使用本地 HTTP 测试服务器和 SQLite 内存数据库。

## 验证记录

- `go test ./service/integration/... ./api/v1/integration ./middleware ./router/integration -count=1 -timeout 60s` 通过。
- `go test -mod=mod ./... -timeout 90s`：本次相关包及其他执行到的包通过；`utils/ast` 的 `TestPluginGenModel_Injection` 因既有 `server/plugin/gva/gen/main.go` 样例缺失而 panic，与 `deploy/ci/test-exclusions.txt` 中记录一致。未修改该遗留测试。
- `openspec validate enable-real-integration-connections --strict` 和 `git diff --check` 通过；修改的 Go 文件已 gofmt。
- Go 环境的依赖校验记录需通过 `-mod=mod` 补齐；`go.sum` 按仓库现有规则忽略，`go.mod` 没有变化。
- 本阶段未修改前端，未执行前端构建或浏览器联调；接口与 Swagger 类型不变，未修改注解或重新生成 Swagger。
- 独立代码审查未发现阻塞性问题；已修正旧密钥丢失时迁移说明中无法直接停用旧记录的描述。

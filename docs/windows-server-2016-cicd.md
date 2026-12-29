# Windows Server 2016 类 CI/CD 部署说明

本文档描述 GVA（Go + Gin / Vue 3 + Vite）项目在单台 Windows Server 2016 上的
自动化构建、发布、健康检查与回滚体系。**不使用 Docker，不使用 Redis。**

测试环境不用这套流水线，见 `docs/operations/test-environment.md`。**不要把 Jenkins 任务指向 `dev`**：
Jenkinsfile 只会发布到正式环境。

---

## 1. 架构总览

```
GitHub master 提交（Gitee 仅为镜像，不触发发版）
   │
   │  Jenkins SCM Poll（H/5 * * * *，仅 Commit 变化时构建）
   ▼
Jenkins（本机，仅监听 127.0.0.1:8080）
   ├─ Checkout                 拉取精确 Commit，校验工作区干净
   ├─ Backend Dependency/Test  go mod download + go test ./...
   ├─ Frontend Lint/Build      pnpm install --frozen-lockfile + lint + typecheck + build
   ├─ Backend Build            go build -trimpath（windows/amd64）
   ├─ Package Artifact         生成不可变 release 包 + build-info.json
   ├─ Production Deployment    备份数据库 → 落盘 → 停服 → 切换 current → 启服
   ├─ Health Check             分层健康校验
   └─ Rollback（失败路径）      自动切回上一版本
   ▼
D:\gva\app\current  ──(junction)──►  D:\gva\releases\<version>
   ├─ server\gva-server.exe    Windows 服务 gva-server（WinSW）
   └─ web\                     IIS 站点 gva-production 静态根目录
   ▼
IIS ── 443 (HTTPS) ──► 静态 SPA
    └─ /api/*  ──反向代理──►  http://127.0.0.1:8888  (Go 后端)
```

---

## 2. 目录结构

```
D:\gva\
├─ app\current\            指向当前发布版本的 junction
├─ releases\<version>\     不可变发布目录，版本号 YYYYMMDD-HHMMSS-<Build>-<ShortSHA>
├─ artifacts\records\      发布审计记录（JSON，不含任何密钥）
├─ workspace\              Jenkins 工作区、构建缓存、pnpm store
├─ data\
│  ├─ config\              生产配置（svc-gva 只读）
│  ├─ uploads\             用户上传（持久化，不随发布切换）
│  ├─ private-uploads\     私有附件（持久化，位于公开上传目录之外）
│  ├─ logs\                应用与 MySQL 日志
│  ├─ mysql\               MySQL 数据目录
│  └─ backups\
│     ├─ mysql\            数据库备份 *.sql.gz
│     └─ releases\         发布备份
├─ scripts\                deploy / rollback / health-check / backup-mysql / cleanup-releases
├─ service\                WinSW 包装器与 XML
├─ tools\                  go / jdk / pnpm（不加入系统 PATH）
└─ .secrets\               凭据文件（仅 Administrators + SYSTEM；见下）
```

**关键约束**：`uploads`、`private-uploads`、`logs`、`config`、`mysql` 位于 `data\` 下，**不会**因发布切换被覆盖或删除。
release 包内不含上述任何内容，也不含密码、密钥、`node_modules`、Git 历史。

---

## 3. 账户与权限

| 账户 | 用途 | 权限 |
| --- | --- | --- |
| `CLOUDSVR\svc-jenkins` | Jenkins 服务运行身份 | 非管理员；releases/artifacts/workspace 修改，app 修改（切换 junction），scripts/service/tools 读取 |
| `CLOUDSVR\svc-gva` | gva-server 服务运行身份 | 非管理员；releases/app 读取执行，uploads/private-uploads/logs 修改，config 只读 |
| `NT SERVICE\MySQL84` | MySQL 服务运行身份 | 受限虚拟账户；仅数据目录与 MySQL 日志目录 |
| `gva_app@localhost` | 应用连接数据库 | 仅 `gva_framework_prod.*` 的 DML/DDL，仅本机 |
| `gva_backup@localhost` | mysqldump 备份 | 仅 `SELECT, LOCK TABLES, SHOW VIEW, EVENT, TRIGGER` + 全局 `SHOW_ROUTINE` |
| `IIS AppPool\gva-production` | IIS 匿名访问静态资源 | 仅 releases/app 只读执行 |

**凭据文件**（`D:\gva\.secrets\`，ACL：Administrators + SYSTEM 完全控制）：

| 文件 | 内容 | 额外可读 |
| --- | --- | --- |
| `mysql-root.cnf` | MySQL root（仅运维） | 无 |
| `mysql-app.cnf` | `gva_app` 连接凭据 | svc-jenkins 只读 |
| `mysql-backup.cnf` | `gva_backup` 备份凭据 | svc-jenkins 只读 |
| `mysql-app.json` | 应用账号元数据（用于生成生产配置） | svc-jenkins 只读 |
| `ssh\gitee_deploy_ed25519` | Gitee Deploy Key 私钥（发版已不再使用） | 无（导入 Jenkins Credentials 后应轮换） |
| `bootstrap-credentials.txt` | svc-jenkins / svc-gva 初始密码 | 无 |

> **运维要求**：`bootstrap-credentials.txt` 中的密码在 Jenkins 与 Windows 服务配置完成后应立即轮换，
> 并删除该文件。所有凭据文件均不得提交到 Git、粘贴到工单或写入发布报告。

---

## 4. 生产配置

配置文件：`D:\gva\data\config\config.production.yaml`（由 `deploy/config/config.production.yaml.template` 生成）

配置加载优先级（`server/core/viper.go`）：
`-c <路径>` 命令行参数 **>** `GVA_CONFIG` 环境变量 **>** Gin 模式默认文件名。

本部署通过 WinSW 启动参数显式传入 `-c`，不依赖当前工作目录或环境变量。

强制项：

| 键 | 值 | 原因 |
| --- | --- | --- |
| `system.enable-initdb` | `false` | 生产禁止自动初始化 |
| `system.disable-auto-migrate` | `true` | 生产禁止自动迁移（不改已有表结构） |
| `system.disable-auto-upgrade` | `false` | 保持开启：启动时只增不减地补齐表结构和模块权限，见 §9 |
| `system.enable-swagger` | `false` | 不暴露接口文档 |
| `system.enable-cors` | `false` | 前后端同源，无需跨域 |
| `system.use-redis` | `false` | 本环境未安装 Redis |
| `system.use-multipoint` | `false` | 不启用多点登录 |
| `mysql.path` / `port` | `127.0.0.1` / `3306` | 仅本机 |
| `mysql.username` | `gva_app` | 不使用 root |
| `local.path` | `uploads` | 公开文件 URL 前缀，经 IIS 访问为 `/api/uploads/...`，不能填磁盘路径 |
| `local.store-path` | `uploads` | 相对服务工作目录，通过 release 内的 uploads junction 指向持久公开目录 |
| `local.private-path` | `D:/gva/data/private-uploads` | 显式持久私有目录，位于公开 uploads 根目录之外 |
| `zap.director` | `D:/gva/data/logs/app` | 持久化日志 |
| `zap.retention-day` | `30` | 日志保留期，避免无限增长 |

旧配置曾把 `local.path` 写成磁盘路径。应用的 `LocalPublicPath` 兼容逻辑仅在
`local.path` 是盘符路径、且 `local.store-path` 是有效相对 URL 前缀时回退使用后者。
新配置应直接使用上表中的 `uploads`。URL 前缀需通过校验，不能含盘符、冒号、
通配符或目录穿越片段；磁盘根目录只配置在 `store-path` / `private-path`。

发布脚本继续创建 `<release>\server\uploads` 到持久公开目录的 junction。
不要省略 `private-path`：默认同级私有目录会按 release 内的词法路径推导，
无法保证随公开 junction 一起持久化，旧 release 清理可能删除其中的文件。
私有目录及其缩略图应独立纳入备份与恢复演练。分片临时目录目前按
`store-path` 的父目录推导；使用 release 内的相对公开路径时，不保证未完成上传
能够跨发布续传，不能将其视为已随私有目录持久化。

现有环境升级时，先备份数据库、公开目录及实际使用过的私有目录，在停止写入的
受控窗口迁移已有私有文件（保留对象键与相对目录），再由运维审核并应用配置和
`common.ps1` / `install-service.ps1` 的更新。安装脚本的内容 ACL 步骤会创建
持久私有目录并向后端服务账号 SID 授予 Modify；新授权失败会立即报错。
`-SkipAcl` 会跳过创建与授权，使用前必须自行完成等效配置。私有目录不应授予
IIS 应用池读取权限，也不应通过扩大整个 `data` 目录权限解决访问错误；核对继承
和已有显式 ACL，移除不必要的访问。确认实际服务登录身份与获授权账号一致。
仓库模板修改不会更新服务器上已有配置；不要重新生成或覆盖包含生产密钥的
配置文件。脚本与配置仅由运维在受控窗口应用，普通发布不自动迁移私有目录。

---

## 5. 数据库

- 版本：MySQL 8.4 LTS（社区版）
- 数据目录：`D:\gva\data\mysql`
- 监听：`127.0.0.1:3306`（不对公网开放）
- 库：`gva_framework_prod`，`utf8mb4` / `utf8mb4_general_ci`，InnoDB
- 首次建表：空库用 `init-schema.ps1` 一次性建表（见 §9）；之后每次发版由后端启动时自动补齐新增的表、字段和索引

### 备份

```
scripts\backup-mysql.ps1 -Reason daily
scripts\backup-mysql.ps1 -Reason predeploy
```

- 全量逻辑备份，`--single-transaction --routines --triggers --events`
- 输出 `D:\gva\data\backups\mysql\<db>_<yyyyMMdd-HHmmss>_<reason>.sql.gz`
- 校验：返回码 0 + 文件存在 + 非空 + gzip 可重新打开并读出字节
- 保留：日备 30 天、周备 12 份、部署前备份 20 份（且至少保留 5 份）

### 恢复

```powershell
# 1) 解压
$in  = [IO.File]::OpenRead('D:\gva\data\backups\mysql\<file>.sql.gz')
$out = [IO.File]::Create('D:\gva\_restore.sql')
$gz  = New-Object IO.Compression.GZipStream($in, [IO.Compression.CompressionMode]::Decompress)
$gz.CopyTo($out); $gz.Dispose(); $out.Dispose(); $in.Dispose()

# 2) 导入（先停服，避免写入冲突）
Stop-Service gva-server
& 'C:\Program Files\MySQL\MySQL Server 8.4\bin\mysql.exe' --defaults-extra-file=D:\gva\.secrets\mysql-root.cnf gva_framework_prod < D:\gva\_restore.sql
Start-Service gva-server
```

> 生产环境不允许由普通发布自动执行数据库迁移。如需迁移，必须先备份、先说明兼容性、先获得确认。

---

## 6. IIS

| 项目 | 值 |
| --- | --- |
| 站点 | `gva-production`（站点 ID 3） |
| 应用池 | `gva-production`，无托管代码，`AlwaysRunning`，无空闲超时、无定期回收 |
| 物理路径 | `D:\gva\app\current\web` |
| 绑定 | `http/*:80:go.antcycle.co`、`https/*:443:go.antcycle.co`（SNI） |
| 匿名身份 | 应用池标识（`userName` 为空），不使用共享的 IUSR |
| 目录浏览 | 关闭 |

`web.config` 规则顺序：

1. `ACME-Exempt` — 放行 `/.well-known/acme-challenge/`，不参与跳转
2. `HTTP-to-HTTPS` — 301 跳转
3. `Api-Proxy` — `/api/(.*)` → `http://127.0.0.1:8888/{R:1}`，并注入
   `X-Forwarded-Host`、`X-Forwarded-Proto`（`X-Forwarded-For` 由 ARR 自动添加）
4. `Blog-Pages` — GET `/articles/<slug>`、`/cases/<slug>` 转给后端，返回带本篇标题、描述和图片的页面
5. `Blog-Sitemap` — GET `/sitemap.xml` 转给后端
6. `SPA-Fallback` — 非文件、非目录、非 `/api` 请求回退到 `/index.html`

首页不经过后端：健康检查会逐字比对 `GET /` 与发布目录中的 `index.html`。

出站规则：`/assets/*` 设置 `Cache-Control: public, max-age=31536000, immutable`；
HTML 入口设置 `no-cache, no-store, must-revalidate`。

### 关于 ARR 全局配置（重要设计决策）

本机的 `system.webServer/proxy` 节在 applicationHost 级别被锁定，且与既有站点
`EKSBASE`、`CSD` 共用。因此**未修改全局 ARR 配置**（包括 `preserveHostHeader`），
以保证既有站点行为零变化。原始 Host 与协议改为通过 `X-Forwarded-Host` /
`X-Forwarded-Proto` 传递给后端。

后端只采信本机 IIS 转发的 `X-Forwarded-For`，并去掉 ARR 可能附带的端口，所以登录日志、操作日志
记录的是访问者 IP，ARR 的 “Include TCP port from client IP” 开或关都可以。

如果以后在 IIS 前面加 CDN、WAF 或负载均衡，日志会变成那一层的地址，需要把它们的 IP 或网段填到
`config.production.yaml` 的 `system.trusted-proxies`，再重启 `gva-server`。

---

## 7. Go 服务

- 服务名：`gva-server`
- 包装器：WinSW 2.12.0（`D:\gva\service\gva-server-service.exe`）
- 可执行文件：`D:\gva\app\current\server\gva-server.exe`（经 junction，随发布切换）
- 启动参数：`-c "D:\gva\data\config\config.production.yaml"`
- 工作目录：`D:\gva\app\current\server`
- 日志：应用 `D:\gva\data\logs\app`；包装器 `D:\gva\data\logs\service`
- 启动类型：自动；失败重启 3 次（10s / 20s / 30s，1 小时无故障后重置计数）
- 服务身份：`CLOUDSVR\svc-gva`

> XML 中**故意不含** `<serviceaccount>`，避免密码落入可读文件；服务身份在安装后单独设置。
> 重新执行 `gva-server-service.exe install` 会把身份重置为 LocalSystem，因此必须通过
> `scripts/install-service.ps1` 安装。

---

## 8. Jenkins

| 项目 | 值 |
| --- | --- |
| 访问入口 | `http://127.0.0.1:8080/`（仅本机） |
| 服务身份 | `CLOUDSVR\svc-jenkins` |
| Job 名称 | `gva-production` |
| 源码地址 | `https://github.com/hujiakangh1/admin-framework.git`（公开仓库，无需凭据；浅克隆，深度 1） |
| SCM Poll | `H/5 * * * *`（仅 Commit 变化时构建，默认 `ACTION=deploy`，即合入 `master` 就会自动发版） |
| 发布分支 | `master` |
| 并发 | `disableConcurrentBuilds()`，同环境仅 1 条流水线 |
| 构建保留 | 最近 30 次 / 90 天 |
| 工具路径 | Go `D:\gva\tools\go\bin`、pnpm `D:\gva\tools\pnpm`、Git `C:\Program Files\Git\cmd` |

轮询由 Jenkinsfile 中的 `pollSCM` 登记，流水线每次运行都会重新写入；只在 Jenkins 页面上关闭轮询，下次运行后会恢复。
已经用 `build-only` 构建过的 Commit 不会再被轮询触发，需要手动以 `ACTION=deploy` 构建才能上线。

### Credentials（仅名称，值不入库）

| ID | 类型 | 用途 |
| --- | --- | --- |
| `gitee-ssh-deploy-key` | SSH Username with private key | 原用于从 Gitee 拉取仓库；2026-12-29 起改用 GitHub，任务不再引用 |
| `svc-gva-password` | Secret text | 服务身份（安装时使用） |
| `smtp-notify` | Username with password | 构建通知（待提供） |

### 手动回滚入口

参数化构建：

```
ACTION          = rollback
TARGET_VERSION  = <release 版本号>   # 留空则回滚到上一版本
```

### 后端测试门禁与豁免

流水线使用 `go test` 作为门禁，但**逐包豁免**而非整体关闭：

- 豁免清单：`deploy/ci/test-exclusions.txt`
- 格式：`<包路径> # <原因> # review-by <YYYY-MM-DD>`
- 每次构建都会打印被豁免的包；超过 `review-by` 日期会打印 `OVERDUE` 提示
- 若全部包都被豁免，流水线**主动失败**，避免门禁形同虚设

当前豁免项：`server/utils/ast`（仓库既有的 `Import.Injection` panic，与部署无关）。

---

## 9. 首次建表（一次性）

生产配置固定 `enable-initdb: false` 与 `disable-auto-migrate: true`，因此正常发布不会做全量迁移，也不会修改已有表结构。
空库的首次建表通过一次性受控脚本完成：

```powershell
D:\gva\scripts\init-schema.ps1 `
  -ServerExe D:\gva\workspace\build\bin\gva-server.exe `
  -WorkingDirectory D:\gva\workspace\build\server
```

脚本行为：

1. 读取现有表清单；若已有表则**拒绝执行**（除非显式 `-Force`）
2. 先做一次全量数据库备份，失败即中止
3. 在**临时配置副本**中把 `disable-auto-migrate` 改为 `false`，该副本 ACL 仅 Administrators 可读
4. 用该副本启动后端，限定时间窗口让迁移完成，然后结束进程
5. 删除临时配置（生产配置**始终未被修改**，脚本末尾会再次断言这一点）
6. 校验实际建表数量，并写入审计记录

> 这是部署计划中的"方案 B"。仅可在空库或刻意重建时执行。

### 之后的发版：启动时自动升级（只增不减）

首次建表之后，新版本需要的表结构和模块权限由后端在**每次启动时**自动补齐，不需要再登录服务器手动执行任何命令。

自动做的（只增不减）：

- 新建缺少的表（含多对多关联表）；
- 给已有的表补缺少的字段和索引；
- 系统集成、个人品牌站两个模块的接口、菜单和超级管理员（角色 888）权限：只在模块清单变化时登记一次（含启用本功能后的第一次发版），记录在 `sys_upgrade_records`。清单不变的发版不会动权限；清单一旦变化，该模块的接口、菜单和 888 的权限会整体重新登记：后台删掉的菜单或权限会被加回，菜单标题、图标、排序也会恢复为代码中的值。

不会自动做的，仍需手动处理：

- 修改字段类型或长度、删除字段、删除表；
- 删除旧菜单、旧权限之类的清理（例如 `cmd/menu-prune`）；
- 其他角色的权限分配。

执行时机与失败表现：

- 在 `RegisterTables()` 之后执行，使用应用账号 `gva_app`（本来就有本库的 DDL 权限）；
- 启动日志里会写一行摘要：`自动升级完成：新建表 …；补字段 N 个（…）；补索引 N 个（…）；登记 integration-access`，什么都不用做时写 `自动升级：无需升级`；
- 角色 888 不存在时只跳过权限登记，写一条 Warn，服务照常启动；
- 任何一步失败（例如给已有重复数据的列补唯一索引），日志写 `自动升级失败，服务不会启动` 和原因，进程退出。`deploy.ps1` 的健康检查随后判定失败并自动回滚到上一版本；发布前的整库备份照常执行。

**写模型代码时的规则**（回滚只换程序、不回滚数据库，旧版本要能在新表结构上继续运行）：

- 给已有表新增的字段必须允许为空，或带默认值（`default:`）。没有默认值的 `not null` 字段会被自动升级拒绝，服务不启动，日志会写明是哪张表的哪个字段。
- 不要给已有数据的表新增唯一索引的字段；需要时先另行补齐数据。否则补索引会失败，发版会被回滚。
- 改字段类型、长度或删除字段，仍按受控迁移手动处理。

开关：`system.disable-auto-upgrade`，默认 `false`（开启）。需要临时关闭时设为 `true` 并重启服务；关闭期间要按 `docs/integration-connections.md`、`docs/operations/blog-provision.md` 中的手动步骤执行。

---

## 9. 发布与回滚

### 发布

```powershell
D:\gva\scripts\deploy.ps1 `
  -ReleaseVersion 20261017-013000-42-abc12345 `
  -ArtifactDir   D:\gva\workspace\stage\20261017-013000-42-abc12345 `
  -BuildNumber 42 -GitCommit <sha> -GitBranch master
```

失败时脚本自动回滚到上一版本并返回非零退出码。

### 回滚

```powershell
# 回滚到上一版本
D:\gva\scripts\rollback.ps1 -UsePrevious

# 回滚到指定版本
D:\gva\scripts\rollback.ps1 -TargetVersion 20261016-120000-40-deadbeef
```

版本先后顺序按 `D:\gva\releases` 下目录的创建时间判定（每次发布只新建一个目录）。

### 保留策略

```powershell
D:\gva\scripts\cleanup-releases.ps1 -KeepReleases 8
```

**永不删除**：当前版本、上一版本、最近 8 个版本。

---

## 10. 健康检查

```powershell
D:\gva\scripts\health-check.ps1 -ExpectedVersion <version> -PublicHostName go.antcycle.co
```

分层校验（任一层失败即视为不健康，退出码 1）：

| 层 | 检查 |
| --- | --- |
| 服务 | `gva-server` 状态为 Running |
| 端口 | `127.0.0.1:8888` 正在监听 |
| 后端 | `GET http://127.0.0.1:8888/health` 返回 200 且响应体为 `ok` |
| 进程 | 运行中的 `gva-server.exe` 属于当前 release |
| IIS 静态 | `GET /`（Host: go.antcycle.co）返回 200 且为 SPA 页面 |
| 反向代理 | `GET /api/health` 返回 200 且响应体为 `ok` |
| 数据库 | `3306` 可达，且应用账号可执行 `SELECT 1` |
| 版本 | `build-info.json` 与流水线版本一致 |

**HTTP 404 一律判定为不健康**，不会误判为通过。

---

## 11. 已知偏差与待办

| 项 | 状态 | 说明 |
| --- | --- | --- |
| TLS 证书 | **待替换** | 当前为临时自签名证书，上线前必须替换为 `go.antcycle.co` 的正式证书 |
| 仓库 `server/go.sum` | 缺失 | 仓库未跟踪 `go.sum`；流水线在构建副本中生成，不修改检出的工作区 |
| MySQL 8.0 | 已改为 8.4 LTS | 需求原指定 8.0，但 8.0 已于 2026-04 EOL |
| Node.js 20 | 已改为 24 LTS | Node 20 已于 2026-04-30 EOL |
| Jenkins JDK | Temurin 21 | 原 Java 17 已不被当前 Jenkins LTS 支持 |
| 邮件通知 | 待配置 | 需提供 SMTP 服务器、端口、发件账号与加密方式 |
| 首次建表 | 已确定 | 空库用 `init-schema.ps1`；之后发版由启动时自动升级补齐新增表结构和模块权限（只增不减，见 §9） |

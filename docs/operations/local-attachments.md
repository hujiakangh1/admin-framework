# 本地图片与附件存储

项目无需 OSS 即可使用本地附件。默认公开文件位于 `uploads/file`，私有文件位于同级 `uploads/private`。私有目录必须位于公开目录之外。Compose 已挂载整个 `uploads` 父目录；分片、私有文件和缩略图均应位于此持久卷内。

`local.path` 是公开访问的 URL 前缀，`local.store-path` 是公开文件的磁盘根目录，`local.private-path` 是私有文件的磁盘根目录。URL 前缀必须通过校验，不能含盘符、冒号、通配符或目录穿越片段。旧配置将 `local.path` 填成盘符路径时，`LocalPublicPath` 仅在 `store-path` 是有效的相对 URL 前缀时回退使用后者；应逐步改成明确的 URL 前缀，不应把兼容回退当作新配置格式。

可在部署配置中覆盖以下非敏感选项；未配置时使用默认值。大小以字节计，图片宽高最多8192，总像素最多4000万；单文件配置上限为100 MiB。修改大小时同步调整代理上限。

```yaml
local:
  path: uploads/file
  store-path: uploads/file
  private-path: uploads/private
upload:
  image:
    max-size: 5242880
    max-width: 8192
    max-height: 8192
  richtext:
    max-size: 10485760
  attachment:
    max-size: 20971520
```

Windows 按 release 发布且使用 uploads junction 时，使用以下显式配置：

```yaml
local:
  path: uploads
  store-path: uploads
  private-path: D:/gva/data/private-uploads
```

公开目录由 `<release>\server\uploads` junction 指向持久数据目录。省略 `private-path` 时，默认私有目录按相对公开路径的同级位置推导，可能落在 `<release>\server` 内，不能因公开 uploads 是 junction 就认为私有目录也已持久化。清理旧 release 前须盘点旧的私有目录；新目录必须在公开 uploads 目录之外，并独立备份。

## 上传及访问

- `POST /fileUploadAndDownload/upload`，multipart 字段 `file`、`scene`、`visibility`、`temporary`、`classId`。
- `scene=image` 默认 5 MiB，`richtext` 默认 10 MiB，`attachment` 默认 20 MiB。后端检查实际字节、文件签名和图片尺寸。附件 MIME 列表包含 `application/vnd.ms-excel`，用于兼容 Windows 浏览器上报的 `.csv`；`.xls/.doc/.ppt` 仍不支持。普通附件默认 private，图片默认 public。
- 返回 `data.file` 包含 `ID` / `fileId`、名称、大小、实际 MIME、存储类型、所有者、状态、URL 和可用缩略图。业务集成应保存文件 ID。
- `GET /fileUploadAndDownload/policy` 返回后端实际策略。前端校验只是提示，不能替代服务端校验。
- 私有文件通过 `GET /fileUploadAndDownload/download/:id` 下载；`thumbnail=1` 读取缩略图。请求需携带登录凭证，当前权限为仅上传者可访问。没有业务授权的其他公告读者不能下载私有附件。公告附件上传组件（`SelectFile visibility="public"`）因此改为上传公开附件；改动前已上传的私有公告附件仍只有上传者能下载，需要时由上传者重新上传。
- 新私有文件没有静态访问路径。不要将 private 或分片目录配置为 Nginx alias，也不要把整个 uploads 父目录作为公开静态目录。
- 本地新文件使用日期 / UUID 路径。旧公开文件仍通过原 URL 访问，升级不会自动把它们改为私有。
- SVG、HTML、脚本和可执行文件不在普通上传允许列表中。图片压缩不作用于文档原件。缩略图独立于原文件保存。

## 生命周期与业务集成

所有成功上传均登记数据库，旧参数 `noSave=1` 改为创建临时记录。临时有效期为 24 小时；保留时清空过期时间。

公告在业务事务中关联 `attachments[].fileId` 和正文引用的已登记图片。保存失败则不会提交关联；删除或替换公告附件会解除旧关联。记录已关联的私有附件在其他编辑者保存时会保留；新增他人的私有附件仍会被拒绝。仍被引用的附件不能从媒体库直接删除。文章封面、正文、案例和网站资料中的历史 URL 也会在删除前检查。

其他业务模块接入时，在保存业务记录的同一数据库事务中调用 `ReplaceAttachmentReferences(tx, businessType, businessID, fileIDs, userID)`，删除业务记录时删除对应引用。不要仅在浏览器上传成功后立即把临时文件保留为永久文件。

`POST /fileUploadAndDownload/commit` 接受 `{ "fileIds": [123] }`，用于明确要求长期保留的上传者文件；不代表已关联具体业务。`POST /fileUploadAndDownload/release` 接受相同结构，只释放本人未引用的临时文件，活动文件不受影响。

每小时清理过期未引用记录、24小时无活动的分片会话，并重试待删除记录。清理仅针对已登记文件/会话，不会扫描并自动删除历史未知对象。磁盘写入、文件登记和删除失败应结合日志检查；数据库与磁盘不是同一事务。

## 部署、迁移与备份

1. 部署前同时备份数据库、整个 uploads 卷及任何单独配置的私有目录。停止写入或使用一致的数据库快照/文件快照，记录两者的备份时间。
2. 如果开启 AutoMigrate，应用启动时新增文件元数据列、附件引用表和分片会话列。禁用 AutoMigrate 但保持自动升级开启（`system.disable-auto-upgrade: false`，生产默认）时，启动时会自动新建缺少的表、补缺少的字段和索引，不修改已有字段，无需下面的受控迁移；只有关闭了自动升级，或需要修改已有字段类型时，才必须先在受控迁移窗口执行相同模型迁移：在停止对外流量并完成备份后，将部署配置 `system.disable-auto-migrate` 临时设为 `false`，启动一次新版本，确认表迁移成功后恢复为 `true`，再开放流量。该开关会检查项目全部注册模型，应先在预发布环境验证。不要只更新前端。
   - 已有表时也可用 `scripts/init-schema.ps1 -Force` 完成同样的受控迁移：脚本会先备份数据库，再用临时配置启动一次后端执行迁移，生产配置不会被修改。该脚本只核对表的数量，不核对字段，迁移后必须按下一条检查启动日志。
   - 禁用 AutoMigrate 时，后端启动会只读检查附件相关表和字段（自动升级开启时，在自动升级之后检查）。缺失时记录错误日志 `attachment schema is out of date`，并在 `missing` 中列出缺少的表或字段，不会修改数据库。迁移完成后重启，该日志应不再出现。
   - 同一启动检查也覆盖博客表（文章、案例、站点资料、slug 预留）。缺失时记录 `blog schema is out of date` 并列出 `missing`。未迁移时，博客后台保存会提示“博客数据表结构未升级，请联系管理员执行数据库迁移”，不再只显示“操作失败”。
   - 未迁移时，上传和附件列表接口会提示“附件数据表结构未升级，请联系管理员执行数据库迁移”。存储写入失败才会提示检查存储配置。
3. 历史文件记录保持 public / active。历史未保存记录的 noSave 文件不能推断所有权，不能自动清理；人工盘点并确认业务引用后再决定迁移。
4. 将 Nginx `client_max_body_size` 与最大单文件策略加 multipart 开销对齐，默认 `21m`。代理读写超时为 300 秒。分片走单片请求，合并文件总上限由分片服务单独限制。
5. 服务进程需要读写公开和私有目录权限。不要把数据库文件、应用配置、日志或密钥放进公开目录。配置私有路径时确保位于持久存储且不与公开路径嵌套。Windows 的 `install-service.ps1` 内容 ACL 步骤创建 `common.ps1` 定义的持久私有目录，并仅向指定后端服务账号 SID 新增 Modify 授权；新授权的 icacls 非零退出码会中止安装。`-SkipAcl` 会跳过此步骤。不要给 IIS 应用池私有目录读取权限或扩大整个 data 目录权限，核查并收紧已有继承和显式授权，核对实际服务登录身份。
6. 验证旧公开图片、本人私有下载、他人拒绝、超限/伪造文件拒绝、公告保存后的删除保护及临时清理。
7. 在空白测试环境恢复数据库、uploads 和单独的私有目录，抽查文件哈希、文件 ID 下载、旧 URL 和引用保护。备份任务成功不能代替恢复演练。

已有 Windows 部署须由运维审核更新后的脚本与配置，在停止写入的受控窗口把旧私有目录中的对象按原相对路径迁入持久私有目录，再调整现有配置中的路径字段并检查权限。仓库模板不会更新已有生产配置，不要覆盖其中的密钥，也不要通过重复生成配置来完成迁移。普通发布不会自动迁移旧私有目录；确认新旧文件下载及备份恢复正常后，才处理旧目录。

Jenkins 后端测试阶段会独立执行 `go test ./initialize -run '^TestProductionUploadStartupSmoke$' -count=1`。此检查用临时目录和隔离的内存配置调用真实 `Routers()`，覆盖旧盘符配置、修正后的生产配置、独立绝对磁盘目录三种形态，并验证健康端点、公开文件读取及私有目录不能静态访问；不连接生产数据库或占用固定端口。

切换存储后，新记录按其 `storage` 字段选择删除后端；历史没有该字段的记录使用当前配置作为兼容回退。后端类型不包含历史凭证或桶配置，变更凭证/桶之前应先规划迁移。当前私有访问只实现本地存储，配置其他后端时私有上传会明确拒绝。

回滚时保留新增列和文件目录，回滚应用版本即可。不要通过回滚数据库或删除 uploads 卷来撤销界面变更。

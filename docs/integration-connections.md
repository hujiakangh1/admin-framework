# 金蝶、领星真实连接配置

后台“系统集成”菜单提供连接配置、基础资料映射与同步中心三个页面。认证成功表示所配置凭据被外部系统接受，不表示订单、仓库或物料接口权限已经验证。手动同步、重试和结果查询已经可用，金蝶、领星的业务接口已接通：领星亚马逊已发货订单写入金蝶销售订单、金蝶仓库匹配领星仓库、金蝶物料推送为领星本地产品（详见“业务参数与同步说明”）。这些接口尚未在真实账套联调，上线前按文末复核清单核对。定时同步与自动重试派发属于后续阶段。

## 部署密钥

在运行后端的进程环境中设置 `INTEGRATION_SECRET_KEY`，长度为 16、24 或 32 字节，建议使用随机生成的 32 个 ASCII 字符。密钥只从环境读取，不进入系统设置 API。Windows 服务应在服务自身的环境中配置并重启；只在交互终端设置不会自动传给已经运行的服务。Docker 使用部署环境或未纳入版本控制的 env 文件注入。

PowerShell 开发环境可在同一终端生成并启动（不输出密钥）：

```powershell
$integrationKeyBytes = New-Object byte[] 24
$integrationRandom = [System.Security.Cryptography.RandomNumberGenerator]::Create()
$integrationRandom.GetBytes($integrationKeyBytes)
$integrationRandom.Dispose()
$env:INTEGRATION_SECRET_KEY = [Convert]::ToBase64String($integrationKeyBytes)
go run main.go
```

在 `server/` 执行。这是临时开发用法；需要重启后继续使用保存的凭据时，应把同一密钥保存到部署的受保护秘密存储，不能每次启动重新生成。缺失或长度错误时，保存配置和测试连接会明确失败；列表仍可查看脱敏配置。

### 已有配置升级

旧版本配置 API 使用固定开发密钥。本版本没有旧密钥回退，也不会自动改写数据库。

1. 备份配置数据库；保存部署环境的密钥。
2. 配置新的随机部署密钥。
3. 编辑旧记录时重新填写所有原来已保存的 `appSecret`、`username`、`password` 字段；空字符串和响应中的掩码都不会保留凭据。仅在当前部署密钥仍能解密旧记录且不变更地址时，才可使用 `preserveSecrets: true` 保留旧密文；密钥迁移不能使用此选项。
4. 若无法重新填写全部字段，创建一条新的连接配置并将其设为默认，旧记录不再作为默认连接使用。旧记录继续保留；停用或编辑它仍需恢复匹配密钥或重新填写原来已保存的凭据。
5. 逐个测试连接。回滚必须配套恢复应用、数据库与对应密钥。

历史操作日志可能包含旧版本保存过的明文凭据。本次只防止新增泄露，不自动清除历史审计记录；部署前应按实际使用情况处理历史记录并轮换相关凭据。

## 开通菜单与权限

新装系统初始化时自动写入集成接口、“系统集成”菜单和超级管理员（888）权限。已有部署在发版后由后端启动时自动补齐：缺少的集成表、字段和索引会被创建，集成清单变化时会登记一次接口、菜单和角色 888 的权限，不需要手动执行命令（见 `docs/windows-server-2016-cicd.md` 中「之后的发版：启动时自动升级（只增不减）」一节）。启动日志中出现“登记 integration-access”即表示已登记。

只有关闭了自动升级（`system.disable-auto-upgrade: true`），或要给 888 以外的角色开通时，才需要在 `server/` 目录手动执行（不加 `--apply` 只打印将执行的操作，不访问数据库）：

```bash
go run ./cmd/integration-provision --provision --authority=888 --apply
```

可用 `-c` 指定配置文件，`--authority` 指定其他角色。命令只追加集成相关的接口、菜单和策略，不改动其他权限；执行后重启后端服务以加载新策略。

## 页面使用

1. **连接配置**：分别为金蝶、领星、北森、飞书新建连接，填写后“测试连接”，再“设为默认”。同步只使用启用且默认的连接。编辑时默认保留已保存凭据；修改接口地址后必须重新填写全部凭据。
2. **基础资料映射**：维护客户、币别、组织、物料、仓库、计量单位、物料分类等编码对应关系。缺少必需映射的单据会以“缺少映射”失败。不再使用的映射关闭“启用”即可。
3. **同步中心**：点击“立即同步”执行一次（销售订单可选时间范围，仓库/物料可选全量）。同一类同步正在运行时再次触发会被拒绝。下方“同步记录”可按状态、类型、来源单号查询，点“详情”看错误原因与请求摘要；失败记录可单条重试，“运行日志”可重试整批失败，也可以一键重试所有已到期的失败记录。重试不会清零重试次数。

失败的单据会一直留在同步进度之后，补齐映射或排除问题后重新同步或重试即可再次处理，不会被后续成功的单据“跳过”。


沿用 JWT/Casbin 管理权限及前缀 `/integration/kingdeeLingxing`，如服务配置了总 API 前缀，需要一并加上。

| 操作 | 方法与路径 |
| --- | --- |
| 新建配置 | `POST /config` |
| 编辑配置 | `PUT /config`，带 `id` |
| 查询列表 | `GET /configList?page=1&pageSize=10&systemType=kingdee` |
| 设置默认 | `POST /config/setDefault`，`{"id":1,"systemType":"kingdee"}` |
| 测试认证 | `POST /config/testConnection`，`{"id":1,"systemType":"kingdee"}` |

保存可接受尚未填写全部凭据的草稿；实际测试前必须补齐当前认证方式所需的字段。`isActive` 与 `isDefault` 不影响手动认证检查。测试只使用指定 ID 对应的已保存配置，`systemType` 可省略，提供时必须匹配记录。

编辑接口是完整配置提交：保留名称、地址、账套、选项等普通字段。保存过凭据的记录如需保留现有 `appSecret`、`username`、`password`，须在请求中提交 `preserveSecrets: true`，且不能同时提交任一凭据字段；默认更新必须重新填写所有已保存的私密凭据。变更 `baseUrl` 时始终必须重新填写这些凭据，不能使用 `preserveSecrets`。响应中的 `****` 是只读掩码；如需修改凭据，直接提交新值（即使该值包含星号）而不是 `preserveSecrets`。不能通过编辑修改 `systemType`，应创建新连接。

列表中的凭据仅显示掩码。旧数据中不合法的地址和不支持的扩展 JSON 不回显，需重新填写。配置保存审计保留操作者、路径、状态、耗时，省略请求正文、响应正文和私有错误内容。

## 金蝶 K3Cloud

`baseUrl` 必须包含实际部署的站点路径，例如 `https://erp.example.com/K3Cloud`；程序不会猜测或自动补站点路径。支持 HTTP 私有部署，优先使用 HTTPS；保留证书校验，不跟随认证重定向。

应用认证配置示例（全部为占位值）：

```json
{
  "name": "金蝶测试账套",
  "systemType": "kingdee",
  "baseUrl": "https://erp.example.com/K3Cloud",
  "accountId": "<数据中心ID>",
  "appKey": "<第三方应用ID>",
  "appSecret": "<第三方应用密钥>",
  "username": "<授权集成用户>",
  "extraConfigJson": "{\"authMode\":\"app\",\"lcid\":2052}",
  "isActive": true,
  "isDefault": false
}
```

应用模式调用 `AuthService.LoginByAppSecret.common.kdsvc`。若使用账号密码模式，将 `authMode` 设为 `password`，提供 `accountId`、`username`、`password`，调用 `AuthService.ValidateUser.common.kdsvc`。省略模式时，有 AppKey 则选应用模式，否则选密码模式；推荐显式设置，避免旧配置残留 AppKey 影响选择。

`lcid` 默认 2052，可按账套语言设置。只接受 `LoginResultType=1`；例如 `-5` 表示仍需处理，不能仅据此宣布认证成功。业务同步在一次运行内复用登录会话（`kdservice-sessionid`），会话失效时只重登并重试一次。

参考：[金蝶登录接口说明](https://vip.kingdee.com/article/490771221039228672?productLineId=1)、[官方应用授权配置说明](https://open.kingdee.com/K3Cloud/Open/ApiCenterReportDetail.aspx)。

## 领星 ERP

```json
{
  "name": "领星测试连接",
  "systemType": "lingxing",
  "baseUrl": "https://openapi.lingxing.com",
  "appKey": "<AppID>",
  "appSecret": "<AppSecret>",
  "extraConfigJson": "{}",
  "isActive": true,
  "isDefault": false
}
```

通过 `multipart/form-data` 请求 `POST /api/auth-server/oauth/access-token`。要求响应 `code` 为数字或字符串形式的 200 且 `data.access_token` 非空；此接口与业务接口成功码不同。令牌只用于本次认证判断，不返回到前端、审计或数据库。

需在领星开放平台设置后端服务器出口 IP 白名单。参考：[获取令牌协议](https://apidoc.lingxing.com/new/api-docs/Authorization/GetToken/)、[AppID 与白名单配置](https://apidoc.lingxing.com/new/guides/app-id/)。

## 北森 HR

```json
{
  "name": "北森测试租户",
  "systemType": "beisen",
  "baseUrl": "https://openapi.italent.cn",
  "appKey": "<App Key>",
  "appSecret": "<App Secret>",
  "extraConfigJson": "{\"rootOrgId\":900100000,\"employTypes\":[0,2]}",
  "isActive": true,
  "isDefault": false
}
```

- `rootOrgId`：必填，同步范围的根组织 ID，一般是 900 加租户 ID。
- `employTypes`：雇佣类型，默认 `[0,2]`（内部员工、实习生）。公开资料的取值不一致，以 `hr-check --probe` 第 3 步列出的全部类型为准。
- 服务器要能访问 `openapi.italent.cn`。
- “测试连接”会取一次令牌，再读取根组织。提示 `beisen organization … does not exist` 时，检查根组织 ID 和接口账号的权限。
- **保存北森连接不会触发同步。** “流程任务”页面的“北森部门同步”和“北森岗位同步”默认关闭，它们用的金蝶字段还没有在测试账套核对，完成 `docs/integration-joint-test.md` 第 9 步之前不要开启。开启条件见 `aiDoc/modules/beisen-hr-sync.md`。

## 飞书

```json
{
  "name": "飞书正式",
  "systemType": "feishu",
  "baseUrl": "https://open.feishu.cn",
  "appKey": "<App ID>",
  "appSecret": "<App Secret>",
  "extraConfigJson": "{}",
  "isActive": true,
  "isDefault": true
}
```

**在飞书开放平台准备：**

1. 新建“企业自建应用”，在“凭证与基础信息”取得 App ID 和 App Secret。App Secret 只填在连接配置里，不要发在聊天或文档中。
2. 开通下面的应用身份权限：

   | 权限 | 用途 |
   |---|---|
   | `approval:approval:readonly` | 读取审批内容和表单栏位 |
   | `approval:approval.list:readonly` | 查询已通过的审批 |
   | `contact:contact.base:readonly`、`contact:user.employee_number:read` | 读取员工工号 |
   | `contact:department.base:readonly` | 读取部门名称，表单有部门栏位时才需要 |

3. 应用的通讯录权限范围要包含所有会发起审批的员工，以及表单的部门栏位可能选到的部门。
4. 发布应用版本，并由企业管理员审核通过。权限改动后也要重新发布。

**填写和测试：**

- 接口地址只填域名，不带 `/open-apis`。服务器要能访问 `open.feishu.cn`。
- 飞书没有扩展配置，`extraConfigJson` 只能为空或 `{}`。
- **“测试连接”只检查 App ID 和 App Secret**，不检查权限。
- 提示 `feishu rejected the app` 时，检查 App ID、App Secret、应用是否已启用，以及是否开启了 IP 白名单。括号里的 `code` 可以在飞书的[通用错误码](https://open.feishu.cn/document/ukTMukTMukTM/ugjM14COyUjL4ITN)中查到。
- **保存飞书连接不会生成任何金蝶单据。** 审批生成金蝶单据的功能还没有开发，进度见 `aiDoc/modules/feishu-approval.md`。

## 业务参数与同步说明

`extraConfigJson` 在“连接配置”弹窗中填写，未知字段会被拒绝。

金蝶：

| 字段 | 说明 | 默认 |
| --- | --- | --- |
| `externalOrderNoField` | 金蝶销售订单上存领星单号的文本字段标识（需先在 BOS 中新增，如 `F_ABC_LxOrderNo`），用于按单号防止重复建单 | 同步销售订单时必填；须以 F 开头，只含字母、数字、下划线 |
| `salesOrderBillType` | 销售订单单据类型编码 | `XSDD01_SYS` |
| `salerNumber`、`saleDeptNumber` | 销售员、销售部门编码 | 留空不传 |
| `taxRate` | 分录税率（%） | 0 |
| `useOrgNumber` | 查询仓库、物料时限定的使用组织 | 留空查全部组织，同编码取最近修改的一条 |
| `beisenIdField` | 金蝶部门、岗位、员工、任岗表单上保存北森 ID 的自定义字段标识，四个表单须相同，如 `F_ABC_BeisenId`；不同步北森时不填 | 无 |
| `dailyCallLimit` | 金蝶每天允许的调用次数，达到 70% 时在“流程任务”页面提醒，并每小时写一次服务日志，不会停止调用；集成平台有流程后才会写日志 | 默认 100000 |

领星：`initialLookbackHours`（1–720，默认 24），没有同步进度且未指定时间范围时第一次拉单往前看的小时数。

同步行为：

- **销售订单（领星 → 金蝶）**：只接亚马逊订单。按领星订单修改时间（北京时间）增量拉取“已发货”订单，跳过多渠道配送订单，时间范围超过 7 天分段拉取；单价、金额取自订单详情（单价为 0 时按金额 ÷ 数量计算）；取不到详情的订单不会以 0 价建单，而是记为失败，稍后重试。分页按修改时间推进，避免拉取过程中订单被修改导致漏单。金蝶中只**保存**销售订单，不提交、不审核。建单前按领星单号字段查询，已存在则回填成功而不重复建单。
- **店铺维度映射**：亚马逊订单没有客户、组织、仓库字段，统一以领星**店铺名**作为来源编码。请在“基础资料映射”中为每个店铺配置客户、组织（销售组织与结算组织）、仓库映射，并按币种配置币别映射；明细物料用领星本地 SKU 映射金蝶物料：物料同步会同时写入“金蝶编码→领星 SKU”和“领星 SKU→金蝶编码”两条映射；领星里不是由本系统推送的 SKU 需手工补“领星→金蝶”的物料映射。领星商品未配对本地 SKU 时该单以“缺少映射”失败。
- **仓库（金蝶 → 领星）**：同步启用、已审核、仓库属性为“普通仓库”的金蝶仓库。领星开放接口不能新建仓库，因此按**名称全等**匹配领星已有的本地仓或海外仓并写入仓库映射；找不到时提示先在领星创建同名仓库，同名多个时提示改名。
- **物料（金蝶 → 领星）**：同步启用、已审核、可销售、物料属性为外购或自制的物料，以金蝶物料编码作为领星 SKU 新增或更新本地产品；毛重按千克换算为克。已同步过的物料在金蝶修改后会再次推送，**以金蝶为准覆盖**领星中的名称、单位、型号、分类、描述和毛重；没有改动的物料跳过。在金蝶清空的字段不会清空领星中的旧值。旧版本不会推送修改，升级后请对物料做一次全量同步补齐。
- 领星接口按开放平台规则签名，`access_token` 在一次运行内复用，过期时刷新一次。被限流时同一请求按 1、2、4 秒最多再试 3 次；仍被限流时，订单/仓库列表请求会让整次运行失败（没有单据可重试，需稍后重新同步），单个产品推送则记为该条失败，由重试处理。

联调复核清单（接口细节依据公开 SDK 编写，首次上线前请在测试账套核对；逐步操作和记录表见 `docs/integration-joint-test.md`）：

- 金蝶字段标识：销售订单分录仓库 `FSOStockId`，物料 `FBARCODE`、`FGROSSWEIGHT`、`FVOLUME`，仓库属性 `FStockProperty` 与物料属性 `FErpClsID` 的取值。
- 领星：订单详情字段名、产品分类/品牌按名称是否自动创建、分页与日期范围上限、起止时间是否含端点。
- 领星签名的 URL 编码：当前对 `sign` 做一次 URL 编码；参考 SDK 可能编码两次。请用含 `+` 的签名实测，若出现“签名错误”则改为两次编码。
- 重量单位：金蝶毛重单位是否为千克。
- 领星出口 IP 白名单已包含部署服务器。

## 流程任务页面的权限

升级后，“流程任务”菜单和接口只会自动授权给超级管理员。其他角色需要在“角色管理”中勾选菜单和接口。页面用法见 `aiDoc/modules/integration-hub.md`。

## 自动同步

“同步中心”顶部的“自动同步”可以对销售订单、仓库、物料、失败重试四项分别开关并选择频率（每 5、10、30 分钟、每小时、每天）。修改后立即生效，不需要重启。

- **默认全部关闭。** 升级或新装后系统不会自动同步，必须由实施人员逐项打开。
- 打开“销售订单”或“失败重试”前会弹出确认框：两者都会自动在金蝶创建销售订单（只保存、不审核）。失败重试在重试销售订单时会重新运行整个销售订单拉取，也会带入新订单，即使“销售订单”自动同步是关闭的。
- 打开后下一分钟就运行一次；之后按频率在整分钟运行。修改频率只会让下次运行提前，不会推迟。“每天”是从上次运行起往后推 24 小时，不指定具体时刻。
- 后台每分钟检查一次哪些项目到期。同一项目即使被重复触发也只运行一次；单次运行最长 30 分钟。
- 自动运行的同步在运行日志中记为“定时”；失败重试项记为“重试”。“查看日志”会按这两种方式筛选。

**开启前请确认：**

1. 金蝶和领星的默认连接都已启用并测试通过。
2. 按店铺配置了客户、组织、仓库映射，按币种配置了币别映射，并已同步过物料。
3. 金蝶连接配置里已填写“领星单号字段”。
4. 已在测试账套完成一次手动同步并核对结果（见上一节复核清单）。

**上次运行的结果：**

| 显示 | 含义 |
|---|---|
| 成功 | 运行完成且没有失败记录 |
| 部分失败 | 运行完成但有失败记录，到“同步记录”中筛选失败项查看原因 |
| 失败 | 运行出错，说明里给出原因，运行日志中有该次运行 |
| 跳过：同类同步正在运行 | 与手动同步或其他自动运行撞上，下次到期照常运行 |
| 跳过：未配置连接 | 缺少启用的默认连接或部署密钥 `INTEGRATION_SECRET_KEY`；不写运行日志，后台日志只在首次出现时提示一次 |
| 无到期失败记录 | 失败重试项本次没有需要重试的记录 |

同步过程中如果断电或服务被强制结束，正在处理的记录会停在“处理中”。服务恢复后，超过 10 分钟的会自动改为“失败”，原因显示“处理中断”，下次同步或失败重试时会接着处理，也可以在“同步记录”中手动重试。这一步不受自动同步开关影响。重试销售订单前会先按领星单号在金蝶查找，不会重复建单。

发版后，自动同步计划表 `kdlx_schedules` 以及“获取自动同步计划”“修改自动同步计划”两个接口的权限由启动时自动升级补齐；关闭了自动升级时，按“开通菜单与权限”中的手动命令执行并重启后端。服务关闭时会停止派发并取消正在进行的自动同步。

## 错误与验收

配置接口保留 `{code,data,msg}`；测试结果检查 `data.ok`，不能只看 HTTP 200 或外层 `code=0`。

- `configuration_error` 或字段校验错误：补齐账套、应用、用户等必要字段，检查地址及 `extraConfigJson`。
- `credential decryption failed`：检查部署密钥或重新填写已保存凭据。
- `auth_failed`：保留外部数字结果码并给出检查方向，不回显远端原始错误消息。
- `network_error` / `network_timeout`：检查服务地址、网络、证书及出口白名单。
- `remote_error`：检查 HTTP 状态、站点路径、网关配置；重定向不会自动跟随。
- `invalid_response`：响应不是预期 JSON、缺少成功标志或令牌，或响应超过大小上限（认证 1 MiB，业务接口 8 MiB）。
- `rate_limited`：领星限流且有限次重试后仍失败；列表请求失败时整次运行失败，稍后重新同步。
- `not_found` / `conflict`：领星中没有或有多个同名仓库。
- 业务接口失败时，错误中只附带对方业务提示的前 200 字，不包含原始报文。

认证请求最长 30 秒，并响应客户端取消。自动测试使用本机 HTTP 测试服务器验证协议、数据库与 API 链路，不会连接客户系统。上线验收应在客户环境保存配置、分别测试两个系统、故意使用无效凭据确认失败反馈，再恢复正确配置；不要把真实凭据粘贴到源码、文档或聊天中。

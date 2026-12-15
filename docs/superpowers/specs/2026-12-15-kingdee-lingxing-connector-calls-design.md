# 金蝶 / 领星连接器拉单写单接口设计

日期：2026-12-15
状态：已获用户认可（“可以，先只接亚马逊订单”）

## 1. 意图

上一轮（`2026-12-14-integration-operability-design.md`）已把同步编排、幂等、重试、查询、菜单和页面做成真实可用，但连接器业务方法仍返回 `connector_not_ready`，同步中心跑不出真实数据。本次把 7 个连接器方法写成真实的金蝶 WebAPI / 领星 OpenAPI 调用，让三条同步链路能在真实账套上跑通：

- 领星亚马逊订单 → 金蝶销售订单
- 金蝶仓库 → 领星仓库（改为“匹配已有仓库并建映射”，见 §4.3）
- 金蝶物料 → 领星本地产品

## 2. 目标 / 非目标 / 反目标

目标

- 实现 `kingdee.HTTPClient` 的 `ListEnabledOrdinaryWarehouses`、`ListSellableOrdinaryMaterials`、`FindSalesOrderByExternalNo`、`CreateSalesOrder`。
- 实现 `lingxing.HTTPClient` 的 `ListShippedOrCompletedSalesOrders`、`UpsertWarehouse`、`UpsertProductSKU`。
- 连接配置增加业务参数（金蝶销售订单默认值、领星单号字段等），后端校验、前端可填。
- 全部用本地模拟服务（`httptest`）测试，包括签名、分页、会话失效重登、错误码。

非目标

- 领星非亚马逊平台（多平台订单 `/pb/mp/order/...`）订单。
- 金蝶销售订单的提交、审核；出库、应收、退货、换货、多渠道（MCF）订单。
- 定时调度（仍为后续阶段）。
- 在领星新建仓库（领星 OpenAPI 未提供该接口）。

反目标（即使能跑也算失败）

- 同一亚马逊订单在金蝶生成两张销售订单。
- 外部系统原始报文、凭据、token、签名出现在错误信息、日志或接口响应里。
- 会话/token 失效时无限重登或并发风暴。
- 拼接未转义的外部输入到金蝶 `FilterString`。

## 3. 约束与已核实的事实

- 本环境无法访问领星官方文档（`apidoc.lingxing.com` 不可解析）。领星接口路径、签名、字段来自公开 PyPI 包 `lingxingapi` 2.1.8 源码；金蝶接口来自金蝶官方 PyPI 包 `kingdee.cdp.webapi.sdk` 8.2.0 与现有登录实现。真实字段需在联调时复核，复核点列在 §8。
- 领星签名（`lingxingapi/utils.generate_sign`）：公共参数 `app_key`、`access_token`、`timestamp`（秒）与业务 body 参数合并；按 key ASCII 升序；丢弃 `null` 与空字符串；对象/数组值序列化为按 key 排序的紧凑 JSON；`key=value` 用 `&` 连接；MD5 大写十六进制；以 AppID 字节为密钥做 AES-ECB + PKCS#5 填充；Base64；作为 `sign` 查询参数（URL 编码）。公共参数放查询串，业务参数为 JSON body，POST。
- 领星成功码为 `0` 或 `"200"`；`2001003` token 过期；`3001008`、`103` 限流；其余非零为业务错误。
- 领星 token：`POST /api/auth-server/oauth/access-token`（已实现）；刷新 `POST /api/auth-server/oauth/refresh`（`appId`、`refreshToken`）。
- 金蝶：登录（已实现的 `LoginByAppSecret` / `ValidateUser`）返回 `kdservice-sessionid` cookie；业务调用 `Kingdee.BOS.WebApi.ServicesStub.DynamicFormService.ExecuteBillQuery.common.kdsvc` 与 `...Save.common.kdsvc`，请求体 `{"data": ...}` / `{"formid": ..., "data": ...}`。
- 金蝶时间字段（`FModifyDate`）与领星 `gmt_modified`（`date_type=2`）都是北京时间，无时区后缀，按 `+08:00` 解析。
- 现有 `transport.Post` 只允许 1 MiB 响应、错误文案写死为“authentication”，需要泛化。
- 上层同步服务、幂等、游标、重试不改；连接器方法签名与类型尽量不改。

## 4. 方案

### 4.0 选定的做法

用户已认可的方向：直接在现有 `connectors/kingdee`、`connectors/lingxing` 的 `HTTPClient` 上实现，传输层泛化一个带查询参数、可调响应上限、带 cookie 的请求函数；不引入第三方 SDK（Go 侧无官方 SDK，且要守住“错误不回显报文”的规则）。

考虑过但不采用：

- 金蝶官方的“签名头免登录”模式（`X-Api-Signature`、`X-Kd-Signature`）：需要额外的 ClientID/ClientSecret 配置，现有连接配置与测试连接都是登录会话模式，换模式等于重做连接配置。
- 领星多平台订单接口：用户明确先只接亚马逊。

### 4.1 传输层

- 新增 `transport.Do(ctx, client, Request) ([]byte, error)`：`Request{Method, BaseURL, Endpoint, Query url.Values, ContentType, Body, MaxBytes, Operation}`。保持：禁止重定向、30s 超时、远端报文不进错误；错误文案用 `Operation`（如 “kingdee bill query”）代替写死的 “authentication”。`Post` 改为 `Do` 的薄封装，现有测试不变。
- 业务调用响应上限 8 MiB（订单页、物料页可能超过 1 MiB）。
- 新增 `transport.Truncate(msg, n)`：把对方业务错误提示（金蝶 `Errors[].Message`、领星 `msg`）截断到 200 字符后放进错误，便于实施排查；这是对方给出的业务提示，不是原始报文。（我的取舍，见 §7）

### 4.2 连接配置新增参数（`extraConfigJson`）

`transport.ParseOptions` 扩展字段，仍拒绝未知字段：

金蝶：

| 字段 | 说明 | 默认 / 规则 |
|---|---|---|
| `authMode`、`lcid` | 已有 | 不变 |
| `externalOrderNoField` | 销售订单上存领星单号的字段标识（BOS 中新增的文本字段，如 `F_ABC_LxOrderNo`） | 同步销售订单时必填；须匹配 `^F[A-Za-z0-9_]{1,63}$` |
| `salesOrderBillType` | 销售订单单据类型编码 | `XSDD01_SYS`（标准销售订单） |
| `salerNumber` | 销售员编码 | 可空；为空时不传 |
| `saleDeptNumber` | 销售部门编码 | 可空 |
| `taxRate` | 分录税率（%） | `0`；0–100 |
| `useOrgNumber` | 查询仓库/物料时限定的使用组织编码 | 可空；为空时不过滤，按编码去重取最新 |

领星：

| 字段 | 说明 | 默认 |
|---|---|---|
| `initialLookbackHours` | 没有游标且没给时间范围时，首次拉单往前看的小时数 | `24`；1–720 |

前端“连接配置”弹窗按系统类型增加这些字段（金蝶放在“销售订单”分组里），`connectionForm.ts` 的 `parseOptions`/`toPayload` 同步扩展并加单测。缺 `externalOrderNoField` 时保存允许（仓库/物料同步不需要），销售订单同步在建单前以 `configuration_error` 失败并说明要配哪个字段。

### 4.3 领星侧

会话：`HTTPClient` 首次业务调用时取 token 并缓存在实例上（运行时每次同步新建客户端，即每次运行登录一次）；收到 `2001003` 时用 refresh token 刷新一次（失败则重新取 token 一次），重试原请求一次；仍失败即返回错误。限流码返回 `rate_limited:` 错误，不在连接器内自旋重试（记录失败后由现有退避重试接管）。

`ListShippedOrCompletedSalesOrders(updatedAfter, start, end)`：

- 接口 `POST /erp/sc/data/mws/orders`，`date_type=2`（领星订单修改时间，北京时间），`order_status=["Shipped"]`，`sort_desc_by_date_type=2`（升序），`offset`/`length=1000` 翻页直到取完。
- 时间窗：给了 `start/end` 用之；否则 `start=updatedAfter`，无游标时 `now-initialLookbackHours`；`end=now`。窗口超过 7 天时按 7 天切片顺序拉取。
- 过滤：`is_mcf_order=1` 的跳过。
- 价格：列表无单价，按 200 个一批调 `POST /erp/sc/data/mws/orderDetail`（`order_id` 逗号分隔）补齐明细。
- 字段映射到 `lingxing.SalesOrder`：
  - `OrderNo` ← `amazon_order_id`
  - `UpdatedAt` ← `gmt_modified`；`BillDate` ← `purchase_date_local`（解析失败退回 `UpdatedAt`）
  - `CustomerCode`、`SaleOrgCode`、`SettleOrgCode` ← 店铺名 `seller_name`（实施在“基础资料映射”里按店铺配客户与组织）
  - `CurrencyCode` ← `order_total_currency_code`
  - `StoreName` ← `seller_name`；`PlatformName` ← `sales_channel`；`Remark` ← `fulfillment_channel`
  - 明细 `SKU` ← 本地 SKU `sku`（明细接口）/ `local_sku`；为空时保留空串，由上层报“映射缺失”
  - 明细 `WarehouseCode` ← 店铺名 `seller_name`（亚马逊订单没有本地仓；实施按店铺把 FBA/发货仓映射到金蝶仓库）
  - `Quantity` ← `quantity_shipped`（为 0 时用 `quantity_ordered`）；`UnitPrice` ← `unit_price_amount`；`Amount` ← `item_price_amount`

`UpsertWarehouse(payload)`（匹配而非新建）：

- 首次调用时 `POST /erp/sc/data/local_inventory/warehouse` 拉取 `type=1`（本地仓）与 `type=3`（海外仓）、`is_deleted=0` 的全部仓库，缓存在实例上。
- 按名称（去首尾空格、全等）匹配 `payload.Name`；唯一命中返回 `WarehouseResult{WarehouseID: wid, WarehouseCode: wid}`，上层据此写仓库映射。
- 未命中返回 `not_found: 领星中没有名为“X”的仓库，请先在领星创建同名仓库`；多条同名返回 `conflict:` 错误。上层已把错误记为失败记录，可在同步中心重试。

`UpsertProductSKU(payload)`：

- `POST /erp/sc/routing/storage/product/set`，`sku`=金蝶物料编码，`product_name`，`unit`、`model`(规格)、`category`(分类名称取编码)、`brand`、`description`(备注)、毛重 `cg_product_gross_weight`；新增或按 SKU 更新。
- 返回 `ProductSKUResult{ProductID: product_id, SKUID: product_id, SKUCode: sku}`。

### 4.4 金蝶侧

会话：首次业务调用时用现有登录逻辑登录，取 `kdservice-sessionid`（Set-Cookie 或响应体 `KDSVCSessionId`）缓存在实例；业务响应表明会话失效（`MsgCode=1` 或登录态丢失提示）时重登一次并重试一次。`TestConnection` 复用同一登录函数。

`ExecuteBillQuery` 封装：`FormId`、`FieldKeys`、`FilterString`、`OrderString`、`StartRow`、`Limit=2000`，翻页至返回行数小于 `Limit`。成功返回二维数组；失败返回 `[[{"Result":{"ResponseStatus":...}}]]`，解析出错误提示。字符串常量进 `FilterString` 前单引号转义为两个单引号；字段标识只来自代码常量或通过正则校验的配置。

- 仓库 `BD_STOCK`：`FNumber,FName,FUseOrgId.FNumber,FStockProperty,FAddress,FDescription,FModifyDate`；过滤 `FForbidStatus='A' AND FDocumentStatus='C' AND FStockProperty='1'`（普通仓库）；有游标加 `FModifyDate > 'yyyy-MM-dd HH:mm:ss'`；有 `useOrgNumber` 加组织条件。
- 物料 `BD_MATERIAL`：`FNumber,FName,FBaseUnitId.FNumber,FMaterialGroup.FNumber,FSpecification,FBARCODE,FGROSSWEIGHT,FVOLUME,FDescription,FModifyDate,FUseOrgId.FNumber`；过滤 `FForbidStatus='A' AND FDocumentStatus='C' AND FIsSale='1' AND FErpClsID IN ('1','2')`（外购、自制视为普通物料）；同上增量与组织条件。品牌金蝶无标准字段，留空。
- 多组织同编码去重：按 `FNumber` 保留 `FModifyDate` 最新一条。
- `FindSalesOrderByExternalNo`：`SAL_SaleOrder`，`FID,FBillNo`，过滤 `<externalOrderNoField> = '<转义单号>'`，`Limit=1`；有行返回 `{BillID, BillNo}`，无行返回 `nil`。
- `CreateSalesOrder`：`Save`，`IsAutoSubmitAndAudit=false`、`IsVerifyBaseDataField=true`，`Model`：
  - `FBillTypeID{FNUMBER}`、`FDate`、`FSaleOrgId{FNumber}`、`FCustId{FNumber}`、可选 `FSalerId{FNumber}`、`FSaleDeptId{FNumber}`
  - `<externalOrderNoField>` = 领星单号；`FNote` = 平台/店铺/备注拼接（截断 255）
  - `FSaleOrderFinance{FSettleCurrId{FNumber}, FIsIncludedTax: true}`
  - `FSaleOrderEntry[]`：`FMaterialId{FNumber}`、`FQty`、`FTaxPrice`、`FEntryTaxRate`、`FDeliveryDate`、`FSettleOrgIds{FNumber}`、`FSOStockId{FNumber}`（仓库）
  - 成功取 `Result.Id`、`Result.Number`；`IsSuccess=false` 返回 `remote_error:` + 截断后的 `Errors[].Message`。

### 4.5 防重复建单

上层已在建单前调用 `FindSalesOrderByExternalNo`，金蝶侧字段为配置的领星单号字段，所以“金蝶已建单但本地标记成功失败”的情况重跑时会回填而不重复建。`Save` 网络超时（结果未知）同样走这条路：记失败、重试时先查。

## 5. 测试

- 传输层：查询参数、响应上限、错误文案不含报文与 URL。
- 领星：签名与 `lingxingapi` 算法的固定向量对拍（测试里写死一组参数与 AppID，期望 sign 由该算法离线算出并写入测试）；token 缓存、`2001003` 刷新重试一次、限流码；订单翻页、7 天切片、MCF 过滤、明细补价、字段映射；仓库匹配命中 / 未命中 / 重名；产品 set 请求体与结果。
- 金蝶：登录取 cookie 并带上；会话失效重登一次且只一次；`ExecuteBillQuery` 翻页、错误数组解析、过滤串转义；仓库/物料字段解析与去重；按单号查到 / 查不到；保存成功 / 失败错误提示截断；缺 `externalOrderNoField` 报配置错误。
- `ParseOptions` 新字段校验；`connectors/not_ready_test.go` 删除（不再有未就绪方法），改为断言错误不含 `connector_not_ready`。
- 前端 `connectionForm.test.ts` 覆盖新字段读写。
- 后端 `go test ./...`；前端 typecheck、vitest、lint、build。

## 6. 文档

- 更新 `docs/integration-connections.md`（新参数、亚马逊订单字段映射、店铺维度映射、仓库需先在领星建同名仓、金蝶需新增领星单号字段）。
- 更新 `aiDoc/modules/kingdee-lingxing-sync.md`、`aiDoc/frontend-backend/kingdee-lingxing-sync-contract.md`。
- 新增 `aiDoc/memory/business/2026-12-15-kingdee-lingxing-connector-calls.md` 并登记 `demand-index.md`。

## 7. 我替用户做的取舍（可改）

- 店铺名作为客户、组织、仓库映射的来源编码（亚马逊订单没有这些字段）。
- 销售订单只保存，不提交、不审核。
- 对方业务错误提示截断 200 字符后显示给管理员。
- 物料“普通”= 外购 + 自制；仓库“普通”= 仓库属性为普通仓库。
- 领星仓库按名称全等匹配；首次拉单默认回看 24 小时；超过 7 天的时间范围切片。
- 会话 / token 只在一次同步运行内复用。

## 8. 留给联调复核

- 金蝶字段标识：`FSOStockId`、`FBARCODE`、`FGROSSWEIGHT`、`FVOLUME`、`FStockProperty` 取值、`FErpClsID` 取值。
- 领星 `sign` 的 URL 编码次数（当前一次；参考 SDK 可能两次），用含 `+` 的签名实测。
- 领星：`orderDetail` 字段名、`product/set` 的分类/品牌按名称是否自动创建、`length` 上限、日期范围上限。
- 重量单位：领星 `cg_product_gross_weight` 为克，金蝶毛重单位按账套设置（常见为千克）；默认按千克 ×1000 换算，联调确认。
- 真实环境需开通领星出口 IP 白名单，并在本会话网络或部署环境放行两边域名。

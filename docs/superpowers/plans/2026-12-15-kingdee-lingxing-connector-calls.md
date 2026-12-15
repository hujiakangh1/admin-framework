# 金蝶 / 领星连接器拉单写单 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 把 `connectors/kingdee`、`connectors/lingxing` 中 7 个返回 `connector_not_ready` 的方法实现为真实的金蝶 WebAPI / 领星 OpenAPI 调用，并让连接配置能填写所需业务参数。

**Architecture:** 传输层泛化出 `transport.Do`（查询参数、cookie、响应上限、按操作命名的安全错误）。领星客户端加签名与 token 会话，金蝶客户端加登录会话与 `ExecuteBillQuery`/`Save` 封装；会话都缓存在 `HTTPClient` 实例上（运行时每次同步新建客户端）。上层同步服务、类型和接口签名不变。

**Tech Stack:** Go 1.x 标准库（`net/http`、`crypto/aes`、`crypto/md5`、`net/http/httptest`）、testify；Vue 3 + TS（连接配置弹窗）、vitest。

**Spec:** `docs/superpowers/specs/2026-12-15-kingdee-lingxing-connector-calls-design.md`

## Global Constraints

- 错误信息中不得出现：对方原始响应体、请求 URL、凭据、token、sign、session id。对方给出的业务提示只能经 `transport.Truncate(msg, 200)` 后拼入。
- 错误前缀沿用现有分类：`configuration_error:`、`auth_failed:`、`network_error:`、`network_timeout:`、`request_canceled:`、`remote_error:`、`invalid_response:`、`rate_limited:`、`not_found:`、`conflict:`。
- 禁止重定向、单请求 30s 超时；业务调用响应上限 8 MiB（`transport.BusinessMaxBytes = 8 << 20`），登录仍 1 MiB。
- 时间：金蝶 `FModifyDate` 与领星 `gmt_modified` 按北京时间 `time.FixedZone("CST", 8*3600)` 解析，格式 `2006-01-02 15:04:05`（金蝶可能带 `T` 与小数秒，解析器两者都接受）；发往两边的时间用同一格式、同一时区。
- 会话 / token 失效只重登（或刷新）一次并重试一次；限流不自旋重试。
- `FilterString` 中字符串值单引号转义为 `''`；字段标识只能是代码常量或通过 `^F[A-Za-z0-9_]{1,63}$` 校验的配置值。
- 签名参与的 body 不含浮点数：领星重量以整数克发送。
- Go 用 `gofmt`；后端测试命令 `cd server && go test -mod=mod ./service/integration/... -count=1`，提交前 `git checkout -- server/go.mod`（`-mod=mod` 会改它，不提交）。
- 提交信息格式 `[File Name]: Info about commit.`，结尾两行：
  `Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>` 与 `Claude-Session: https://claude.ai/code/session_019yhbe852BvoZre4fsWRZbi`。

## Review Focus

1. 领星返回 `code` 为字符串 `"200"` 与数字 `0` 都算成功；`2001003` 后只刷新一次 —— Task 2 的 `TestCallRefreshesTokenOnceOnExpiry`。
2. 领星单号含单引号或金蝶字段配置被注入（`F_X' OR '1'='1`） —— Task 1 的 `TestParseOptionsRejectsUnsafeFieldKey`、Task 6 的 `TestFindSalesOrderEscapesQuote`。
3. 亚马逊订单明细本地 SKU 为空（未配对 MSKU） —— Task 3 的 `TestListOrdersKeepsEmptySKUForMappingError`，上层会报映射缺失而不是崩溃。
4. 同一物料在多个使用组织各有一行 —— Task 5 的 `TestListMaterialsDedupesByNumberKeepingLatest`。
5. 金蝶 `Save` 返回 `IsSuccess=false` 且错误提示很长或含报文片段 —— Task 6 的 `TestCreateSalesOrderTruncatesKingdeeErrors`。

---

### Task 1: 传输层泛化与连接参数

**Files:**
- Modify: `server/service/integration/connectors/transport/http.go`
- Modify: `server/service/integration/connectors/transport/config.go`
- Create: `server/service/integration/connectors/transport/http_test.go`
- Create: `server/service/integration/connectors/transport/config_test.go`

**Interfaces:**
- Produces:
  - `type Request struct { Method, BaseURL, Endpoint string; Query url.Values; ContentType string; Body io.Reader; Cookies []*http.Cookie; MaxBytes int64; Operation string }`
  - `type Response struct { Body []byte; Cookies []*http.Cookie }`
  - `func Do(ctx context.Context, client *http.Client, req Request) (Response, error)` —— `MaxBytes<=0` 时用 1 MiB；`Operation` 空时用 `"authentication"`。
  - `func Post(...)` 签名不变，改为调用 `Do`（错误文案保持现有 “authentication …” 原样，现有测试不改）。
  - `const BusinessMaxBytes int64 = 8 << 20`
  - `func Truncate(msg string, n int) string` —— 按 rune 截断，超出加 `…`，并把换行替换为空格。
  - `var ChinaTime = time.FixedZone("CST", 8*3600)`；`const TimeLayout = "2006-01-02 15:04:05"`；`func ParseChinaTime(s string) (time.Time, error)`（接受 `TimeLayout`、`2006-01-02T15:04:05`、带小数秒的两种）。
  - `AuthOptions` 增加字段：`ExternalOrderNoField string \`json:"externalOrderNoField,omitempty"\``、`SalesOrderBillType string \`json:"salesOrderBillType,omitempty"\``、`SalerNumber string \`json:"salerNumber,omitempty"\``、`SaleDeptNumber string \`json:"saleDeptNumber,omitempty"\``、`TaxRate *float64 \`json:"taxRate,omitempty"\``、`UseOrgNumber string \`json:"useOrgNumber,omitempty"\``、`InitialLookbackHours int \`json:"initialLookbackHours,omitempty"\``。
  - `ParseOptions` 默认值：金蝶 `SalesOrderBillType="XSDD01_SYS"`、`TaxRate` 为 nil 时视为 0（保留 nil，取值用 `func (o AuthOptions) EffectiveTaxRate() float64`）；领星 `InitialLookbackHours=24`。`rejectUnsupportedOptionCasing` 的白名单改为按系统类型的字段集合。

- [ ] **Step 1: 写失败测试 `http_test.go`**

```go
func TestDoSendsQueryAndCookiesAndReturnsCookies(t *testing.T)
// 服务端断言 r.URL.Query().Get("a")=="1"、r.Cookie("kdservice-sessionid").Value=="s1"；
// 回写 Set-Cookie: kdservice-sessionid=s2；断言 resp.Cookies 含 s2、resp.Body=="ok"
func TestDoErrorNamesOperationAndHidesBody(t *testing.T)
// 服务端 500 + body "secret-token"；Operation:"lingxing order list"
// require.EqualError(err, "remote_error: lingxing order list endpoint returned HTTP 500")
func TestDoRespectsMaxBytes(t *testing.T)
// MaxBytes:10，body 11 字节 → err 以 "invalid_response:" 开头且含 "exceeds size limit"
func TestDoRefusesRedirect(t *testing.T)
// 302 → err 以 "remote_error:" 开头
func TestTruncate(t *testing.T)
// Truncate("一二三四", 2)=="一二…"；Truncate("a\nb", 10)=="a b"
func TestParseChinaTime(t *testing.T)
// "2026-12-01 08:00:00" 与 "2026-12-01T08:00:00.123" 都解析为 UTC 2026-12-01 00:00:00(后者含 .123)
```

- [ ] **Step 2: 写失败测试 `config_test.go`**

```go
func TestParseOptionsKingdeeDefaults(t *testing.T)
// ParseOptions("kingdee","{}") → SalesOrderBillType=="XSDD01_SYS", LCID==2052, EffectiveTaxRate()==0
func TestParseOptionsKingdeeSalesFields(t *testing.T)
// {"externalOrderNoField":"F_ABC_LxOrderNo","taxRate":13,"salerNumber":"S01","saleDeptNumber":"D01","useOrgNumber":"100"} 全部读回
func TestParseOptionsRejectsUnsafeFieldKey(t *testing.T)
// "F_X' OR '1'='1"、"FBillNo;" 、"Name" 均报错，错误含 "externalOrderNoField"
func TestParseOptionsRejectsTaxRateOutOfRange(t *testing.T) // -1、101 报错
func TestParseOptionsLingxingLookback(t *testing.T)
// "{}" → 24；{"initialLookbackHours":48} → 48；0 视为默认 24；721 报错
func TestParseOptionsRejectsCrossSystemFields(t *testing.T)
// lingxing 带 externalOrderNoField 报错；kingdee 带 initialLookbackHours 报错；lingxing 带 authMode 仍报错
```

- [ ] **Step 3: 运行，确认失败**

Run: `cd server && go test -mod=mod ./service/integration/connectors/transport/ -count=1`
Expected: 编译失败（`Do`、`Truncate`、`ParseChinaTime` 未定义）。

- [ ] **Step 4: 实现上述 Interfaces**

`Do` 的错误文案模板：`request_canceled: <op> canceled`、`network_timeout: <op> timed out`、`network_error: <op> request failed; check the address, network and TLS certificate`、`remote_error: <op> endpoint returned HTTP %d`、`network_error: <op> response could not be read`、`invalid_response: <op> response exceeds size limit`。`Post` 传 `Operation:"authentication"` 以保持旧文案（旧文案的 “authentication check …/authentication request …/authentication endpoint …” 要逐字保留：在 `Do` 中对 `"authentication"` 套用旧句式，或让 `Post` 自带旧句式；以现有测试不改为准）。

- [ ] **Step 5: 运行 transport 与整个 integration 包测试通过**

Run: `cd server && go test -mod=mod ./service/integration/... -count=1`
Expected: PASS（含原有连接测试与 `not_ready_test.go`）。

- [ ] **Step 6: gofmt、还原 go.mod、提交**

```bash
cd server && gofmt -l service/integration/connectors && git checkout -- go.mod
git add service/integration/connectors/transport
git commit -m "server/service/integration/connectors/transport: Add generic request and sync options."
```

---

### Task 2: 领星签名与 token 会话

**Files:**
- Create: `server/service/integration/connectors/lingxing/sign.go`
- Create: `server/service/integration/connectors/lingxing/session.go`
- Modify: `server/service/integration/connectors/lingxing/client.go`（`HTTPClient` 增字段；`TestConnection` 改用 `fetchToken`）
- Test: `server/service/integration/connectors/lingxing/sign_test.go`、`session_test.go`

**Interfaces:**
- Consumes: Task 1 `transport.Do`、`transport.Request`、`transport.BusinessMaxBytes`、`transport.Truncate`。
- Produces:
  - `func sign(params map[string]any, appID string) (string, error)` —— 返回未 URL 编码的 Base64（放进 `url.Values` 由 `Encode` 编码一次）。
  - `HTTPClient` 新字段：`accessToken, refreshToken string`、`now func() time.Time`（默认 `time.Now`，测试可替换）、`warehouses []lxWarehouse`（Task 4 用）。
  - `func (c *HTTPClient) fetchToken(ctx) error`、`func (c *HTTPClient) refresh(ctx) error`（`POST api/auth-server/oauth/refresh`，multipart `appId`、`refreshToken`；失败则回退 `fetchToken`）。
  - `func (c *HTTPClient) call(ctx context.Context, endpoint, operation string, body map[string]any, out any) error` —— 惰性取 token；公共参数 `app_key`、`access_token`、`timestamp`（`c.now().Unix()`）+ `sign` 放查询串；body JSON（`SetEscapeHTML(false)`）；解析 `{"code","msg","data",...}` 到 `out`（`out` 接收整个响应对象，调用方自定义结构）。
  - 码处理：`0`/`"200"`/`200` 成功；`2001003` → `refresh` 后重试一次；`3001008`、`103` → `rate_limited: lingxing <operation> was rate limited`；其他 → `remote_error: lingxing <operation> rejected (code N): <Truncate(msg,200)>`。

签名算法（spec §3，必须逐字遵守）：

```
合并公共参数与 body → 丢弃 nil 与 "" → key 升序
值：string 原样；整数十进制；bool "true"/"false"；map/slice → json（key 排序、紧凑、不转义 HTML）
canonical = k1=v1&k2=v2...
md5 = strings.ToUpper(hex(md5(canonical)))
cipher = AES-ECB(key=[]byte(appID), PKCS#5(md5))   // appID 长度非 16/24/32 → configuration_error
sign = base64.StdEncoding(cipher)
```

- [ ] **Step 1: 写失败测试**

```go
func TestSignMatchesReferenceVector(t *testing.T) {
	got, err := sign(map[string]any{
		"app_key": "ak_test12345678x", "access_token": "tok-1", "timestamp": int64(1700000000),
		"offset": 0, "length": 1000, "order_status": []string{"Shipped"}, "date_type": 2,
		"start_date": "2026-12-01 00:00:00", "end_date": "2026-12-02 00:00:00",
		"sid_list": nil, "note": "",
	}, "ak_test12345678x")
	require.NoError(t, err)
	// 由 lingxingapi 2.1.8 generate_sign 同算法离线计算（canonical MD5 = 1283ACF3A6971817EFCFC158A120846D）
	require.Equal(t, "HckjBnVwI9SuNpIO4O8bbJfMvkSnODaNVb/cawRqHgQ70PBBp35hx+4opVyb4Hac", got)
}
func TestSignRejectsBadAppIDLength(t *testing.T) // appID "short" → err 以 "configuration_error:" 开头
func TestCallSendsSignedQueryAndJSONBody(t *testing.T)
// httptest：token 端点回 {"code":"200","data":{"access_token":"t1","refresh_token":"r1"}}；
// 业务端点断言 query 有 app_key/access_token=t1/timestamp/sign，且 sign 等于用同参数本地 sign() 的结果；body 是 JSON；
// 回 {"code":0,"data":[1,2]} → out 解出 data
func TestCallRefreshesTokenOnceOnExpiry(t *testing.T)
// 业务端点第 1 次回 {"code":2001003}，刷新端点回新 token t2，第 2 次（access_token=t2）回 {"code":0}；
// 断言 token 端点调用 1 次、refresh 1 次、业务 2 次；若第 2 次仍 2001003 → 返回 err 且业务端点只被调 2 次
func TestCallReportsRateLimit(t *testing.T) // {"code":3001008} → "rate_limited:" 前缀
func TestCallErrorTruncatesMsgAndHidesSecrets(t *testing.T)
// {"code":500,"msg":"<300 个字符>"} → err 含 "code 500"，长度受限；不含 access_token 值、sign、URL
func TestCallReusesTokenAcrossCalls(t *testing.T) // 两次 call，token 端点只调 1 次
```

- [ ] **Step 2: 运行确认失败**

Run: `cd server && go test -mod=mod ./service/integration/connectors/lingxing/ -count=1`
Expected: 编译失败（`sign`、`call` 未定义）。

- [ ] **Step 3: 实现 `sign.go`、`session.go`，`TestConnection` 改为调用 `fetchToken`（错误文案保持现有测试通过）**

- [ ] **Step 4: 运行通过**

Run: `cd server && go test -mod=mod ./service/integration/connectors/... -count=1`
Expected: PASS（`not_ready_test.go` 仍通过，因业务方法尚未改）。

- [ ] **Step 5: gofmt、还原 go.mod、提交**

```bash
git add server/service/integration/connectors/lingxing
git commit -m "server/service/integration/connectors/lingxing: Add request signing and token session."
```

---

### Task 3: 领星亚马逊订单拉取

**Files:**
- Create: `server/service/integration/connectors/lingxing/orders.go`
- Modify: `server/service/integration/connectors/lingxing/client.go`（删除 `ListShippedOrCompletedSalesOrders` 桩）
- Test: `server/service/integration/connectors/lingxing/orders_test.go`

**Interfaces:**
- Consumes: Task 2 `call`、`c.now`；Task 1 `transport.ParseOptions`、`transport.ParseChinaTime`、`transport.TimeLayout`、`transport.ChinaTime`。
- Produces: `func (c *HTTPClient) ListShippedOrCompletedSalesOrders(ctx, updatedAfter, startTime, endTime *time.Time) ([]SalesOrder, error)`（签名不变）。

规则（spec §4.3）：

- 端点 `erp/sc/data/mws/orders`，body：`start_date`、`end_date`（`TimeLayout`、北京时间）、`date_type: 2`、`sort_desc_by_date_type: 2`、`order_status: ["Shipped"]`、`offset`、`length: 1000`；响应 `{"code","msg","total","data":[...]}`；`offset += len(data)` 直到 `offset >= total` 或本页为空。
- 窗口：`startTime/endTime` 都给 → 用之；否则 start = `updatedAfter`，nil 时 `now - InitialLookbackHours`；end = `now`。按 7 天切片顺序拉取。
- 跳过 `is_mcf_order == 1`。按 `amazon_order_id` 去重（切片边界）。
- 明细：端点 `erp/sc/data/mws/orderDetail`，body `{"order_id": "id1,id2,..."}`，每批 ≤200；响应 `data[]` 每个元素含 `amazon_order_id` 与 `item_list[]`（`sku`、`seller_sku`、`quantity_ordered`、`quantity_shipped`、`unit_price_amount`、`item_price_amount`）。明细里没有的订单退回列表的 `item_list`（`local_sku`、`quantity_ordered`，价格 0）。
- 数值字段可能是数字或字符串：用 `json.Number` 或自定义 `flexFloat` 解析，空串视为 0。
- 字段映射照 spec §4.3 表；`gmt_modified` 解析失败 → `invalid_response: lingxing order <id> has an invalid update time`，整批返回错误。

- [ ] **Step 1: 写失败测试**

```go
func TestListOrdersPagesAndMapsFields(t *testing.T)
// total=3，第一页 2 条第二页 1 条；断言 offset 0 与 2 各请求一次、length=1000、date_type=2、order_status=["Shipped"]、sort_desc_by_date_type=2
// 断言订单字段：OrderNo、UpdatedAt(=gmt_modified 北京时间转换)、BillDate(=purchase_date_local)、
// CustomerCode=SaleOrgCode=SettleOrgCode=StoreName=seller_name、CurrencyCode、PlatformName=sales_channel、Remark=fulfillment_channel
func TestListOrdersFillsPricesFromDetail(t *testing.T)
// 明细 unit_price_amount "12.50"、item_price_amount 25、quantity_shipped 2 → Line{SKU:"LSKU-1",WarehouseCode:seller_name,Quantity:2,UnitPrice:12.5,Amount:25}
func TestListOrdersBatchesDetailBy200(t *testing.T) // 201 个订单 → 明细端点 2 次，第一次 200 个 id
func TestListOrdersSkipsMCF(t *testing.T)
func TestListOrdersKeepsEmptySKUForMappingError(t *testing.T) // 明细 sku "" → Line.SKU == ""
func TestListOrdersWindowDefaultsAndSlicing(t *testing.T)
// c.now 固定；updatedAfter=nil、选项 {} → start_date = now-24h；
// startTime=now-15d,endTime=now → 3 个切片（7d,7d,1d），首片 start_date 等于 startTime
func TestListOrdersDedupesAcrossSlices(t *testing.T)
```

- [ ] **Step 2: 运行确认失败**（`not_ready_test.go` 中领星订单断言此时会失败——在本任务中删除该断言行）

- [ ] **Step 3: 实现 `orders.go`**

- [ ] **Step 4: 运行通过**

Run: `cd server && go test -mod=mod ./service/integration/... -count=1`
Expected: PASS

- [ ] **Step 5: 提交**

```bash
git commit -m "server/service/integration/connectors/lingxing: Pull shipped Amazon orders with item prices."
```

---

### Task 4: 领星仓库匹配与产品推送

**Files:**
- Create: `server/service/integration/connectors/lingxing/masterdata.go`
- Modify: `server/service/integration/connectors/lingxing/client.go`（删两个桩）、`server/service/integration/connectors/not_ready_test.go`（删两行领星断言）
- Test: `server/service/integration/connectors/lingxing/masterdata_test.go`

**Interfaces:**
- Consumes: Task 2 `call`。
- Produces: `UpsertWarehouse(ctx, WarehousePayload) (WarehouseResult, error)`、`UpsertProductSKU(ctx, ProductSKUPayload) (ProductSKUResult, error)`（签名不变）。

规则：

- 仓库：首次调用拉 `erp/sc/data/local_inventory/warehouse`，body `{"type":1,"is_deleted":0,"offset":..,"length":1000}` 与 `type:3` 各翻页至取完，缓存到 `c.warehouses`；按 `strings.TrimSpace(name)` 与 `strings.TrimSpace(payload.Name)` 全等匹配。
  - 唯一命中 → `WarehouseResult{WarehouseID: wid, WarehouseCode: wid}`（`wid` 转十进制字符串）
  - 0 条 → `not_found: 领星中没有名为“<name>”的仓库，请先在领星创建同名仓库`
  - 多条 → `conflict: 领星中有多个名为“<name>”的仓库，请改名后重试`
- 产品：`erp/sc/routing/storage/product/set`，body：`sku`=`SKUCode`（空则 `ExternalCode`）、`product_name`=`Name`、`unit`=`BaseUnitCode`、`model`=`Specification`、`category`=`CategoryCode`、`brand`=`BrandCode`、`description`=`Remark`、`cg_product_gross_weight`=`int64(math.Round(Weight*1000))`（仅 >0 时发送）；空字符串字段不发送。响应 `data:{product_id, sku}` → `ProductSKUResult{ProductID, SKUID: ProductID, SKUCode: sku}`；`product_id` 缺失 → `invalid_response:`。

- [ ] **Step 1: 写失败测试**

```go
func TestUpsertWarehouseMatchesByTrimmedName(t *testing.T)   // " 深圳仓 " 命中 wid 12 → {WarehouseID:"12",WarehouseCode:"12"}
func TestUpsertWarehouseListsOnceAndCoversTypes1And3(t *testing.T) // 两次 Upsert，仓库端点每种 type 各请求一次
func TestUpsertWarehouseNotFound(t *testing.T) // err 以 "not_found:" 开头且含仓库名
func TestUpsertWarehouseDuplicateName(t *testing.T) // "conflict:"
func TestUpsertProductSKUSendsBody(t *testing.T)
// payload{SKUCode:"M001",Name:"杯子",BaseUnitCode:"Pcs",Specification:"500ml",CategoryCode:"CUP",Weight:0.35,Remark:""}
// body: sku=M001、product_name、unit、model、category、cg_product_gross_weight==350；无 description、无 brand
// 响应 product_id 99 → {ProductID:"99",SKUID:"99",SKUCode:"M001"}
func TestUpsertProductSKUMissingProductID(t *testing.T) // "invalid_response:"
```

- [ ] **Step 2: 运行确认失败**
- [ ] **Step 3: 实现 `masterdata.go`**
- [ ] **Step 4: 运行通过** `cd server && go test -mod=mod ./service/integration/... -count=1` → PASS
- [ ] **Step 5: 提交**

```bash
git commit -m "server/service/integration/connectors/lingxing: Match warehouses and upsert product SKUs."
```

---

### Task 5: 金蝶会话、单据查询、仓库与物料

**Files:**
- Create: `server/service/integration/connectors/kingdee/session.go`
- Create: `server/service/integration/connectors/kingdee/query.go`
- Create: `server/service/integration/connectors/kingdee/masterdata.go`
- Modify: `server/service/integration/connectors/kingdee/client.go`（登录逻辑抽到 `login`；`TestConnection` 调 `login`；删两个桩）、`connectors/not_ready_test.go`（删两行）
- Test: `session_test.go`、`query_test.go`、`masterdata_test.go`（同目录）

**Interfaces:**
- Consumes: Task 1 `transport.Do`、`Truncate`、`ParseOptions`、`ParseChinaTime`、`TimeLayout`、`ChinaTime`、`BusinessMaxBytes`。
- Produces（Task 6 使用）：
  - `HTTPClient` 新字段 `cookies []*http.Cookie`、`options transport.AuthOptions`（懒解析）。
  - `func (c *HTTPClient) login(ctx) error` —— 现有 `TestConnection` 逻辑；成功后保存 `Response.Cookies`；若无 cookie 但响应体有 `KDSVCSessionId`，合成 `kdservice-sessionid` cookie。
  - `func (c *HTTPClient) invoke(ctx context.Context, service, operation string, payload any) ([]byte, error)` —— 惰性登录；POST `Kingdee.BOS.WebApi.ServicesStub.DynamicFormService.<service>.common.kdsvc`，带 cookies；若响应表示会话失效（`isSessionLost(body)`：JSON 中任意 `ResponseStatus.MsgCode == 1`）则重新 `login` 并重试一次。
  - `type billQuery struct { FormID, FieldKeys, FilterString, OrderString string; Limit int }`
  - `func (c *HTTPClient) queryAll(ctx, q billQuery, operation string) ([][]any, error)` —— `ExecuteBillQuery`，body `{"data":{"FormId","FieldKeys","FilterString","OrderString","TopRowCount":0,"StartRow":n,"Limit":2000}}`；成功体是 `[][]any`；失败体形如 `[[{"Result":{"ResponseStatus":{"IsSuccess":false,"Errors":[{"Message":".."}]}}}]]` → `remote_error: kingdee <operation> failed: <Truncate(join(messages,"; "),200)>`；翻页直到本页行数 < Limit。
  - `func quote(s string) string` —— `"'" + strings.ReplaceAll(s, "'", "''") + "'"`。
  - `func modifiedAfter(t *time.Time) string` —— nil → `""`；否则 `" AND FModifyDate > '<t 转北京时间 TimeLayout>'"`。

过滤与字段（spec §4.4）：

- 仓库 `BD_STOCK`，FieldKeys `FNumber,FName,FUseOrgId.FNumber,FStockProperty,FAddress,FDescription,FModifyDate`，Filter `FForbidStatus='A' AND FDocumentStatus='C' AND FStockProperty='1'` + `modifiedAfter` + 有 `UseOrgNumber` 时 ` AND FUseOrgId.FNumber=<quote>`，Order `FModifyDate ASC`。映射：`Code,Name,OrganizationCode,WarehouseType(=FStockProperty),Address,Remark,UpdatedAt`。
- 物料 `BD_MATERIAL`，FieldKeys `FNumber,FName,FBaseUnitId.FNumber,FMaterialGroup.FNumber,FSpecification,FBARCODE,FGROSSWEIGHT,FVOLUME,FDescription,FModifyDate,FUseOrgId.FNumber`，Filter `FForbidStatus='A' AND FDocumentStatus='C' AND FIsSale='1' AND FErpClsID IN ('1','2')` + 同上。`BrandCode` 留空。
- 两者按 `Code` 去重，保留 `UpdatedAt` 最新；结果按 `UpdatedAt` 升序。单元格可能为 `null`、数字或字符串：用 `cellString`/`cellFloat` 辅助函数。

- [ ] **Step 1: 写失败测试**

```go
// session_test.go
func TestInvokeLogsInOnceAndSendsCookie(t *testing.T)
// 登录端点回 Set-Cookie kdservice-sessionid=s1 与 {"LoginResultType":1}；两次 invoke 只登录一次，业务请求带 s1
func TestInvokeUsesBodySessionIDWhenNoCookie(t *testing.T) // {"LoginResultType":1,"KDSVCSessionId":"s9"} → 业务请求 cookie s9
func TestInvokeReloginsOnceOnSessionLost(t *testing.T)
// 业务第 1 次回 [[{"Result":{"ResponseStatus":{"IsSuccess":false,"MsgCode":1}}}]]，重登后成功；
// 若一直会话失效 → 返回 err，登录 2 次、业务 2 次
// query_test.go
func TestQueryAllPagesUntilShortPage(t *testing.T) // Limit 2 → 行数 2,2,1 → StartRow 0,2,4
func TestQueryAllParsesErrorArray(t *testing.T) // err 以 "remote_error: kingdee" 开头、含对方 Message、长度 ≤ 前缀+201 rune
func TestQuoteEscapes(t *testing.T) // quote("A'B") == "'A''B'"
// masterdata_test.go
func TestListWarehousesFilterAndMapping(t *testing.T)
// 断言 FormId BD_STOCK、FilterString 含 "FStockProperty='1'"、updatedAfter=2026-12-01T00:00:00Z → 含 "FModifyDate > '2026-12-01 08:00:00'"
// useOrgNumber "100" → 含 "FUseOrgId.FNumber='100'"；行解析为 Warehouse 各字段
func TestListMaterialsDedupesByNumberKeepingLatest(t *testing.T)
// 同 FNumber 两行（org 100 早、org 200 晚）→ 1 条，Remark/UpdatedAt 取晚的
func TestListMaterialsHandlesNullCells(t *testing.T) // FBARCODE null、FGROSSWEIGHT "0.35" → Barcode "", Weight 0.35
```

- [ ] **Step 2: 运行确认失败**
- [ ] **Step 3: 实现三个文件；保持 `client_test.go` 现有测试通过**
- [ ] **Step 4: 运行通过** `cd server && go test -mod=mod ./service/integration/... -count=1` → PASS
- [ ] **Step 5: 提交**

```bash
git commit -m "server/service/integration/connectors/kingdee: Add session, bill query and master data reads."
```

---

### Task 6: 金蝶销售订单查询与保存

**Files:**
- Create: `server/service/integration/connectors/kingdee/sales_order.go`
- Modify: `server/service/integration/connectors/kingdee/client.go`（删两个桩）
- Delete: `server/service/integration/connectors/not_ready_test.go`（此时已无未就绪方法）
- Test: `server/service/integration/connectors/kingdee/sales_order_test.go`

**Interfaces:**
- Consumes: Task 5 `invoke`、`queryAll`、`quote`、`c.options`；Task 1 `AuthOptions` 新字段、`EffectiveTaxRate`、`Truncate`。
- Produces: `FindSalesOrderByExternalNo`、`CreateSalesOrder`（签名不变）。

规则：

- 两个方法开头校验 `ExternalOrderNoField` 非空，否则 `configuration_error: 未配置金蝶销售订单的领星单号字段（externalOrderNoField），请在连接配置中填写`。
- 查找：`SAL_SaleOrder`，FieldKeys `FID,FBillNo`，Filter `<field> = <quote(no)>`，Limit 1，只取第一页第一行；空 → `nil, nil`。
- 保存：`Save`，body `{"formid":"SAL_SaleOrder","data":{"IsAutoSubmitAndAudit":false,"IsVerifyBaseDataField":true,"Model":{...}}}`，Model：
  - `FBillTypeID:{FNUMBER: SalesOrderBillType}`、`FDate`(TimeLayout 北京时间)、`FSaleOrgId:{FNumber}`、`FCustId:{FNumber}`、`FSalerId`/`FSaleDeptId` 仅非空时、`<field>: ExternalOrderNo`、`FNote: Truncate(join([PlatformName, StoreName, Remark] 非空项, " / "),255)`
  - `FSaleOrderFinance:{FSettleCurrId:{FNumber: CurrencyCode}, FIsIncludedTax: true}`
  - `FSaleOrderEntry[]`：`FMaterialId:{FNumber}`、`FQty`、`FTaxPrice: UnitPrice`、`FEntryTaxRate: EffectiveTaxRate()`、`FDeliveryDate: FDate`、`FSettleOrgIds:{FNumber: SettleOrgCode}`、`FSOStockId:{FNumber: WarehouseCode}`
- 响应 `{"Result":{"ResponseStatus":{"IsSuccess":bool,"Errors":[{"Message"}]},"Id":any,"Number":string}}`；成功 → `SalesOrderResult{BillNo: Number, BillID: fmt.Sprint(Id)}`；失败 → `remote_error: kingdee sales order save failed: <Truncate(messages,200)>`；`Number` 为空 → `invalid_response:`。

- [ ] **Step 1: 写失败测试**

```go
func TestFindSalesOrderRequiresField(t *testing.T) // 未配置 → "configuration_error:" 且未发出业务请求
func TestFindSalesOrderEscapesQuote(t *testing.T)  // 单号 "111-2'3" → FilterString == "F_ABC_LxOrderNo = '111-2''3'"
func TestFindSalesOrderFoundAndMissing(t *testing.T) // [[100001,"XSDD0001"]] → {BillID:"100001",BillNo:"XSDD0001"}；[] → nil
func TestCreateSalesOrderBuildsModel(t *testing.T)
// 解析请求 JSON 断言：formid、IsAutoSubmitAndAudit false、FBillTypeID.FNUMBER "XSDD01_SYS"、FDate "2026-12-01 08:00:00"(输入 UTC 00:00)、
// F_ABC_LxOrderNo、FNote "Amazon.com / Store-A / AFN"、无 FSalerId（未配置）、FSaleOrderFinance、分录 FSOStockId/FTaxPrice/FEntryTaxRate 13
func TestCreateSalesOrderReturnsIDs(t *testing.T) // {"Result":{"ResponseStatus":{"IsSuccess":true},"Id":100002,"Number":"XSDD0002"}}
func TestCreateSalesOrderTruncatesKingdeeErrors(t *testing.T)
// IsSuccess false，Errors 两条各 150 字 → "remote_error: kingdee sales order save failed: " 后 ≤201 rune，含第一条开头
```

- [ ] **Step 2: 运行确认失败**
- [ ] **Step 3: 实现 `sales_order.go`，删除 `not_ready_test.go`；确认 `transport.ErrNotImplemented` 仍被 `kingdee_lingxing_runtime` / API 层引用（保留定义）**
- [ ] **Step 4: 运行整个后端**

Run: `cd server && go test -mod=mod ./... -count=1 2>&1 | grep -v "^ok" | head -30`
Expected: 仅 `utils/ast TestPluginGenModel_Injection`（`deploy/ci/test-exclusions.txt` 中已登记的旧问题）失败。

- [ ] **Step 5: 提交**

```bash
git commit -m "server/service/integration/connectors/kingdee: Look up and save sales orders."
```

---

### Task 7: 连接配置弹窗增加业务参数

**Files:**
- Modify: `web/src/view/integration/connections/connectionForm.ts`
- Modify: `web/src/view/integration/connections/ConnectionDialog.vue`
- Test: `web/src/view/integration/connections/connectionForm.test.ts`

**Interfaces:**
- Produces: `ConnectionForm` 新字段 `externalOrderNoField: string`、`salesOrderBillType: string`、`salerNumber: string`、`saleDeptNumber: string`、`taxRate?: number`、`useOrgNumber: string`、`initialLookbackHours?: number`；`parseOptions` 读、`toPayload` 写（空串 / undefined 不写入；领星只写 `initialLookbackHours`）。
- `validateForm` 新增：`externalOrderNoField` 非空时须匹配 `/^F[A-Za-z0-9_]{1,63}$/`，否则 `'领星单号字段标识须以 F 开头，只含字母、数字、下划线'`；`taxRate` 须 0–100；`initialLookbackHours` 须 1–720 的整数。

UI（金蝶）：在现有字段后加分组标题“销售订单”，依次：领星单号字段（占位 `如 F_ABC_LxOrderNo`，提示“在金蝶销售订单上新增的文本字段标识，用于防止重复建单”）、单据类型（占位 `XSDD01_SYS`）、销售员编码、销售部门编码、税率(%)（`el-input-number` 0–100）；再加“基础资料”分组：使用组织编码（提示“留空则查全部组织，同编码取最近修改的一条”）。领星：首次回看小时数（`el-input-number` 1–720，占位 24）。

- [ ] **Step 1: 写失败测试**

```ts
it('round-trips kingdee sales order options', ...)
// formFromConfig({extraConfigJson:'{"authMode":"app","externalOrderNoField":"F_ABC_LxOrderNo","taxRate":13,"useOrgNumber":"100"}'})
// → toPayload().extraConfigJson 解析后等于 {authMode:'app',externalOrderNoField:'F_ABC_LxOrderNo',taxRate:13,useOrgNumber:'100'}
it('omits empty kingdee options', ...) // 新建金蝶表单 toPayload → {"authMode":"app"}
it('writes lingxing lookback only', ...) // initialLookbackHours 48 → '{"initialLookbackHours":48}'；未填 → '{}'
it('rejects unsafe field key', ...) // "F_X' OR" → 返回提示文案
it('rejects out-of-range tax rate and lookback', ...)
```

- [ ] **Step 2: 运行确认失败** `cd web && npx vitest run src/view/integration` → FAIL
- [ ] **Step 3: 实现**
- [ ] **Step 4: 前端检查**

Run: `cd web && npx vitest run && npm run typecheck && npm run lint && npm run build`
Expected: 测试全过；typecheck 0；lint 0 errors（既有 warnings 不变）；build 成功。若 vite 改写了 `web/src/pathInfo.json`，`git checkout -- web/src/pathInfo.json`。

- [ ] **Step 5: 提交**

```bash
git commit -m "web/src/view/integration/connections: Add sales order and lookback options."
```

---

### Task 8: 文档与收尾

**Files:**
- Modify: `docs/integration-connections.md`、`aiDoc/modules/kingdee-lingxing-sync.md`、`aiDoc/frontend-backend/kingdee-lingxing-sync-contract.md`

- [ ] **Step 1: 更新文档**：新参数表（spec §4.2）；亚马逊订单字段映射与“按店铺名配置客户/组织/仓库映射”；仓库需先在领星建同名仓；金蝶需在销售订单上新增领星单号文本字段；销售订单只保存不审核；联调复核清单（spec §8）；去掉“连接器未就绪”的现状描述（保留该错误码说明）。
- [ ] **Step 2: 全量验证**

Run: `cd server && go test -mod=mod ./... -count=1`；`gofmt -l service/integration`；`git checkout -- go.mod`；`git diff origin/dev --stat`；对 diff 做密钥扫描 `git diff origin/dev | grep -iE "secret|token|password|BEGIN .*KEY" | grep "^+" | grep -v "_test.go"` 并人工确认均为字段名/文案。
Expected: 仅已登记的旧失败；gofmt 无输出；无真实凭据。

- [ ] **Step 3: 提交、推送、开 draft PR 到 `dev`**

```bash
git commit -m "docs/integration-connections.md: Document live Kingdee and Lingxing connector calls."
git push -u origin claude/upbeat-franklin-bf090n
```

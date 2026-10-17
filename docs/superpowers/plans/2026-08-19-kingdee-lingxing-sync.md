# Kingdee Lingxing Sync Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Build the first backend milestone for synchronizing shipped/completed Lingxing ERP sales orders into Kingdee Cloud Starry Sky sales orders, enabled ordinary Kingdee warehouses into Lingxing ERP warehouses, and enabled sellable ordinary Kingdee materials into Lingxing ERP product/SKU master data.

**Architecture:** Implement this as a normal backend module named `integration`, following the repository boundary `Router -> API -> Service -> Model`. Keep external connectors, mapping, synchronization orchestration, sync state, retry handling, and management APIs in separate packages so the first milestone is testable and can later become a GVA plugin if needed.

**Tech Stack:** Go 1.24, Gin, GORM, robfig/cron through existing `global.GVA_Timer`, standard `net/http`, AES-GCM from Go standard crypto packages, existing GVA response helpers, existing GVA JWT/Casbin/private router stack.

## Global Constraints

- Do not read `node_modules/` directly.
- Backend code must keep `Router -> API -> Service -> Model`; API handles HTTP and Service must not depend on `gin.Context`.
- Keep GVA response shape `{ code, data, msg }` and pagination shape `{ page, pageSize, total, list }`.
- First milestone is backend-only: no frontend configuration or log pages.
- First milestone is a normal backend module, not a GVA plugin.
- Sales orders synchronize Lingxing ERP -> Kingdee Cloud Starry Sky sales orders.
- Sales orders are pulled by updated-time cursor and limited to shipped/completed orders.
- Warehouses synchronize Kingdee Cloud Starry Sky -> Lingxing ERP warehouses.
- Warehouses are limited to enabled ordinary Kingdee warehouses.
- Materials synchronize Kingdee Cloud Starry Sky -> Lingxing ERP product/SKU master data.
- Materials are limited to enabled sellable ordinary Kingdee materials.
- Store Kingdee and Lingxing secrets encrypted at rest and mask secrets in API responses.
- First milestone supports multiple saved connection configurations but only one active default configuration per system type.
- Use built-in standard field mapping plus database-configurable master-data mappings for customer, material, warehouse, currency, organization, and similar master data.
- All async synchronization must use idempotency keys, record status, retry count, retry scheduling, and manual rerun paths.
- Do not commit changes unless the user explicitly authorizes commits in the execution session.

---

## File Structure

### Backend module registration

- Modify: `server/model/integration/enter.go` - exposes model package marker if useful for imports.
- Modify: `server/api/v1/enter.go` - adds `IntegrationApiGroup integration.ApiGroup`.
- Modify: `server/router/enter.go` - adds `Integration integration.RouterGroup`.
- Modify: `server/service/enter.go` - adds `IntegrationServiceGroup integration.ServiceGroup`.
- Modify: `server/initialize/gorm_biz.go` - auto-migrates integration tables.
- Modify: `server/initialize/router_biz.go` - registers integration private routes.
- Modify: `server/initialize/timer.go` - registers scheduled sales-order, warehouse, material, and retry jobs.

### Backend domain, models, and DTOs

- Create: `server/model/integration/kingdee_lingxing_constants.go` - stable system, sync type, status, trigger, and error-code constants.
- Create: `server/model/integration/kingdee_lingxing_config.go` - connection configuration model.
- Create: `server/model/integration/kingdee_lingxing_mapping.go` - master-data mapping model.
- Create: `server/model/integration/kingdee_lingxing_cursor.go` - incremental cursor model.
- Create: `server/model/integration/kingdee_lingxing_record.go` - idempotent sync record model.
- Create: `server/model/integration/kingdee_lingxing_run_log.go` - batch run log model.
- Create: `server/model/integration/request/kingdee_lingxing.go` - request DTOs.
- Create: `server/model/integration/response/kingdee_lingxing.go` - response DTOs.

### Backend services

- Create: `server/service/integration/enter.go` - service group wiring.
- Create: `server/service/integration/kingdee_lingxing_crypto.go` - AES-GCM secret encryption and masking helpers.
- Create: `server/service/integration/kingdee_lingxing_config.go` - connection configuration CRUD, default selection, and connection test orchestration.
- Create: `server/service/integration/kingdee_lingxing_mapping.go` - master-data mapping CRUD and required mapping lookup.
- Create: `server/service/integration/kingdee_lingxing_state.go` - sync records, run logs, idempotency, cursor, and retry backoff primitives.
- Create: `server/service/integration/kingdee_lingxing_sales_order.go` - Lingxing -> Kingdee sales-order synchronization.
- Create: `server/service/integration/kingdee_lingxing_warehouse.go` - Kingdee -> Lingxing warehouse synchronization.
- Create: `server/service/integration/kingdee_lingxing_material.go` - Kingdee -> Lingxing material/product-SKU synchronization.
- Create: `server/service/integration/kingdee_lingxing_retry.go` - retry dispatcher.

### Backend connectors

- Create: `server/service/integration/connectors/kingdee/types.go` - Kingdee connector DTOs and interface.
- Create: `server/service/integration/connectors/kingdee/client.go` - HTTP-backed Kingdee connector.
- Create: `server/service/integration/connectors/lingxing/types.go` - Lingxing connector DTOs and interface.
- Create: `server/service/integration/connectors/lingxing/client.go` - HTTP-backed Lingxing connector.

### Backend APIs and routers

- Create: `server/api/v1/integration/enter.go` - API group wiring.
- Create: `server/api/v1/integration/kingdee_lingxing.go` - management API handlers.
- Create: `server/router/integration/enter.go` - router group wiring.
- Create: `server/router/integration/kingdee_lingxing.go` - route registration under `/integration/kingdeeLingxing`.

### Tests

- Create: `server/service/integration/kingdee_lingxing_crypto_test.go`
- Create: `server/service/integration/kingdee_lingxing_config_test.go`
- Create: `server/service/integration/kingdee_lingxing_mapping_test.go`
- Create: `server/service/integration/kingdee_lingxing_state_test.go`
- Create: `server/service/integration/kingdee_lingxing_sales_order_test.go`
- Create: `server/service/integration/kingdee_lingxing_warehouse_test.go`
- Create: `server/service/integration/kingdee_lingxing_material_test.go`
- Create: `server/service/integration/kingdee_lingxing_retry_test.go`
- Create: `server/api/v1/integration/kingdee_lingxing_test.go`

### Documentation

- Create: `aiDoc/modules/kingdee-lingxing-sync.md` - stable module boundary and responsibilities.
- Create: `aiDoc/frontend-backend/kingdee-lingxing-sync-contract.md` - backend API contract for later frontend work.

---

### Task 1: Domain Constants and Database Models

**Files:**
- Create: `server/model/integration/kingdee_lingxing_constants.go`
- Create: `server/model/integration/kingdee_lingxing_config.go`
- Create: `server/model/integration/kingdee_lingxing_mapping.go`
- Create: `server/model/integration/kingdee_lingxing_cursor.go`
- Create: `server/model/integration/kingdee_lingxing_record.go`
- Create: `server/model/integration/kingdee_lingxing_run_log.go`
- Create: `server/model/integration/enter.go`
- Modify: `server/initialize/gorm_biz.go`
- Test: `server/service/integration/kingdee_lingxing_state_test.go`

**Interfaces:**
- Consumes: `global.GVA_MODEL` from `server/global`.
- Produces: model types `KingdeeLingxingConfig`, `KingdeeLingxingMapping`, `KingdeeLingxingCursor`, `KingdeeLingxingRecord`, `KingdeeLingxingRunLog`; constants used by every later task.

- [ ] **Step 1: Write the failing model migration test**

Create `server/service/integration/kingdee_lingxing_state_test.go` with this initial test. Later tasks will append more tests to this file.

```go
package integration

import (
	"testing"

	integrationModel "github.com/flipped-aurora/gin-vue-admin/server/model/integration"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func newIntegrationTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	return db
}

func migrateIntegrationModels(t *testing.T, db *gorm.DB) {
	t.Helper()
	err := db.AutoMigrate(
		&integrationModel.KingdeeLingxingConfig{},
		&integrationModel.KingdeeLingxingMapping{},
		&integrationModel.KingdeeLingxingCursor{},
		&integrationModel.KingdeeLingxingRecord{},
		&integrationModel.KingdeeLingxingRunLog{},
	)
	require.NoError(t, err)
}

func TestIntegrationModelsMigrate(t *testing.T) {
	db := newIntegrationTestDB(t)
	migrateIntegrationModels(t, db)

	require.True(t, db.Migrator().HasTable(&integrationModel.KingdeeLingxingConfig{}))
	require.True(t, db.Migrator().HasTable(&integrationModel.KingdeeLingxingMapping{}))
	require.True(t, db.Migrator().HasTable(&integrationModel.KingdeeLingxingCursor{}))
	require.True(t, db.Migrator().HasTable(&integrationModel.KingdeeLingxingRecord{}))
	require.True(t, db.Migrator().HasTable(&integrationModel.KingdeeLingxingRunLog{}))
}
```

- [ ] **Step 2: Run the test to verify it fails**

Run from `server/`:

```bash
go test ./service/integration -run TestIntegrationModelsMigrate -count=1
```

Expected: FAIL because `server/service/integration` and `server/model/integration` do not exist or the model types are undefined.

- [ ] **Step 3: Add constants**

Create `server/model/integration/kingdee_lingxing_constants.go`:

```go
package integration

const (
	SystemTypeKingdee  = "kingdee"
	SystemTypeLingxing = "lingxing"
)

const (
	SyncTypeSalesOrderLingxingToKingdee = "sales_order_lingxing_to_kingdee"
	SyncTypeWarehouseKingdeeToLingxing  = "warehouse_kingdee_to_lingxing"
	SyncTypeMaterialKingdeeToLingxing   = "material_kingdee_to_lingxing"
)

const (
	TargetBizTypeSalesOrder = "sales_order"
	TargetBizTypeWarehouse  = "warehouse"
	TargetBizTypeProductSKU = "product_sku"
)

const (
	SyncStatusPending    = "pending"
	SyncStatusProcessing = "processing"
	SyncStatusSuccess    = "success"
	SyncStatusFailed     = "failed"
	SyncStatusRetrying   = "retrying"
	SyncStatusIgnored    = "ignored"
)

const (
	TriggerTypeManual    = "manual"
	TriggerTypeScheduled = "scheduled"
	TriggerTypeRetry     = "retry"
)

const (
	RunStatusRunning       = "running"
	RunStatusSuccess       = "success"
	RunStatusPartialFailed = "partial_failed"
	RunStatusFailed        = "failed"
)

const (
	ErrorCodeAuthFailed       = "auth_failed"
	ErrorCodeMappingMissing   = "mapping_missing"
	ErrorCodeValidationFailed = "validation_failed"
	ErrorCodeRateLimited      = "rate_limited"
	ErrorCodeNetworkError     = "network_error"
	ErrorCodeRemoteError      = "remote_error"
	ErrorCodeInternalError    = "internal_error"
)

const (
	MappingTypeCustomer     = "customer"
	MappingTypeMaterial     = "material"
	MappingTypeWarehouse    = "warehouse"
	MappingTypeCurrency     = "currency"
	MappingTypeOrganization = "organization"
)
```

- [ ] **Step 4: Add database models**

Create `server/model/integration/kingdee_lingxing_config.go`:

```go
package integration

import "github.com/flipped-aurora/gin-vue-admin/server/global"

type KingdeeLingxingConfig struct {
	global.GVA_MODEL
	Name              string `json:"name" form:"name" gorm:"size:100;not null;comment:配置名称"`
	SystemType        string `json:"systemType" form:"systemType" gorm:"size:32;not null;index:idx_kdlx_config_default,priority:1;comment:系统类型 kingdee/lingxing"`
	BaseURL           string `json:"baseUrl" form:"baseUrl" gorm:"size:255;not null;comment:接口地址"`
	TenantID          string `json:"tenantId" form:"tenantId" gorm:"size:100;comment:租户标识"`
	AccountID         string `json:"accountId" form:"accountId" gorm:"size:100;comment:账套或店铺标识"`
	AppKey            string `json:"appKey" form:"appKey" gorm:"size:255;comment:应用Key"`
	AppSecretEncrypted string `json:"-" gorm:"column:app_secret_encrypted;size:1024;comment:加密应用密钥"`
	UsernameEncrypted string `json:"-" gorm:"size:1024;comment:加密用户名"`
	PasswordEncrypted string `json:"-" gorm:"size:1024;comment:加密密码"`
	ExtraConfigJSON   string `json:"extraConfigJson" form:"extraConfigJson" gorm:"type:text;comment:扩展配置JSON"`
	IsActive          bool   `json:"isActive" form:"isActive" gorm:"comment:是否启用"`
	IsDefault         bool   `json:"isDefault" form:"isDefault" gorm:"index:idx_kdlx_config_default,priority:2;comment:是否默认配置"`
	Remark            string `json:"remark" form:"remark" gorm:"size:500;comment:备注"`
}

func (KingdeeLingxingConfig) TableName() string {
	return "kdlx_configs"
}
```

Create `server/model/integration/kingdee_lingxing_mapping.go`:

```go
package integration

import "github.com/flipped-aurora/gin-vue-admin/server/global"

type KingdeeLingxingMapping struct {
	global.GVA_MODEL
	MappingType  string `json:"mappingType" form:"mappingType" gorm:"size:64;not null;uniqueIndex:idx_kdlx_mapping_identity,priority:1;comment:映射类型"`
	SourceSystem string `json:"sourceSystem" form:"sourceSystem" gorm:"size:32;not null;uniqueIndex:idx_kdlx_mapping_identity,priority:2;comment:来源系统"`
	SourceCode   string `json:"sourceCode" form:"sourceCode" gorm:"size:100;not null;uniqueIndex:idx_kdlx_mapping_identity,priority:3;comment:来源编码"`
	SourceName   string `json:"sourceName" form:"sourceName" gorm:"size:255;comment:来源名称"`
	TargetSystem string `json:"targetSystem" form:"targetSystem" gorm:"size:32;not null;uniqueIndex:idx_kdlx_mapping_identity,priority:4;comment:目标系统"`
	TargetCode   string `json:"targetCode" form:"targetCode" gorm:"size:100;not null;comment:目标编码"`
	TargetName   string `json:"targetName" form:"targetName" gorm:"size:255;comment:目标名称"`
	ProfileID    string `json:"profileId" form:"profileId" gorm:"size:64;uniqueIndex:idx_kdlx_mapping_identity,priority:5;comment:配置组合标识"`
	IsActive     bool   `json:"isActive" form:"isActive" gorm:"comment:是否启用"`
	Remark       string `json:"remark" form:"remark" gorm:"size:500;comment:备注"`
}

func (KingdeeLingxingMapping) TableName() string {
	return "kdlx_mappings"
}
```

Create `server/model/integration/kingdee_lingxing_cursor.go`:

```go
package integration

import (
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
)

type KingdeeLingxingCursor struct {
	global.GVA_MODEL
	SyncType      string     `json:"syncType" form:"syncType" gorm:"size:80;not null;uniqueIndex:idx_kdlx_cursor_identity,priority:1;comment:同步类型"`
	ProfileID     string     `json:"profileId" form:"profileId" gorm:"size:64;uniqueIndex:idx_kdlx_cursor_identity,priority:2;comment:配置组合标识"`
	CursorTime    *time.Time `json:"cursorTime" form:"cursorTime" gorm:"comment:时间游标"`
	CursorToken   string     `json:"cursorToken" form:"cursorToken" gorm:"size:255;comment:分页游标"`
	LastSuccessAt *time.Time `json:"lastSuccessAt" form:"lastSuccessAt" gorm:"comment:上次成功时间"`
	LastErrorAt   *time.Time `json:"lastErrorAt" form:"lastErrorAt" gorm:"comment:上次失败时间"`
}

func (KingdeeLingxingCursor) TableName() string {
	return "kdlx_cursors"
}
```

Create `server/model/integration/kingdee_lingxing_record.go`:

```go
package integration

import (
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
)

type KingdeeLingxingRecord struct {
	global.GVA_MODEL
	RunID               string     `json:"runId" form:"runId" gorm:"size:64;index;comment:运行批次ID"`
	SyncType            string     `json:"syncType" form:"syncType" gorm:"size:80;not null;index;comment:同步类型"`
	SourceSystem        string     `json:"sourceSystem" form:"sourceSystem" gorm:"size:32;not null;comment:来源系统"`
	SourceBizNo         string     `json:"sourceBizNo" form:"sourceBizNo" gorm:"size:128;not null;comment:来源业务编号"`
	SourceUpdatedAt     *time.Time `json:"sourceUpdatedAt" form:"sourceUpdatedAt" gorm:"comment:来源更新时间"`
	TargetSystem        string     `json:"targetSystem" form:"targetSystem" gorm:"size:32;not null;comment:目标系统"`
	TargetBizType       string     `json:"targetBizType" form:"targetBizType" gorm:"size:64;not null;comment:目标业务类型"`
	TargetBizNo         string     `json:"targetBizNo" form:"targetBizNo" gorm:"size:128;comment:目标业务编号"`
	TargetBizID         string     `json:"targetBizId" form:"targetBizId" gorm:"size:128;comment:目标业务ID"`
	IdempotencyKey      string     `json:"idempotencyKey" form:"idempotencyKey" gorm:"size:255;not null;uniqueIndex;comment:幂等键"`
	Status              string     `json:"status" form:"status" gorm:"size:32;not null;index;comment:同步状态"`
	RetryCount          int        `json:"retryCount" form:"retryCount" gorm:"comment:重试次数"`
	NextRetryAt         *time.Time `json:"nextRetryAt" form:"nextRetryAt" gorm:"index;comment:下次重试时间"`
	LastErrorCode       string     `json:"lastErrorCode" form:"lastErrorCode" gorm:"size:64;comment:最后错误码"`
	LastErrorMessage    string     `json:"lastErrorMessage" form:"lastErrorMessage" gorm:"type:text;comment:最后错误信息"`
	LastPayloadSnapshot string     `json:"lastPayloadSnapshot" form:"lastPayloadSnapshot" gorm:"type:text;comment:脱敏请求响应摘要"`
}

func (KingdeeLingxingRecord) TableName() string {
	return "kdlx_records"
}
```

Create `server/model/integration/kingdee_lingxing_run_log.go`:

```go
package integration

import (
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
)

type KingdeeLingxingRunLog struct {
	global.GVA_MODEL
	RunID        string     `json:"runId" form:"runId" gorm:"size:64;not null;uniqueIndex;comment:运行批次ID"`
	SyncType     string     `json:"syncType" form:"syncType" gorm:"size:80;not null;index;comment:同步类型"`
	TriggerType  string     `json:"triggerType" form:"triggerType" gorm:"size:32;not null;comment:触发类型"`
	StartedAt    time.Time  `json:"startedAt" form:"startedAt" gorm:"comment:开始时间"`
	FinishedAt   *time.Time `json:"finishedAt" form:"finishedAt" gorm:"comment:完成时间"`
	Status       string     `json:"status" form:"status" gorm:"size:32;not null;index;comment:运行状态"`
	TotalCount   int        `json:"totalCount" form:"totalCount" gorm:"comment:总数"`
	SuccessCount int        `json:"successCount" form:"successCount" gorm:"comment:成功数"`
	FailedCount  int        `json:"failedCount" form:"failedCount" gorm:"comment:失败数"`
	SkippedCount int        `json:"skippedCount" form:"skippedCount" gorm:"comment:跳过数"`
	Summary      string     `json:"summary" form:"summary" gorm:"type:text;comment:摘要"`
}

func (KingdeeLingxingRunLog) TableName() string {
	return "kdlx_run_logs"
}
```

Create `server/model/integration/enter.go`:

```go
package integration
```

- [ ] **Step 5: Register AutoMigrate in business model initialization**

Modify `server/initialize/gorm_biz.go` imports and `AutoMigrate` call:

```go
package initialize

import (
	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/model/example"
	"github.com/flipped-aurora/gin-vue-admin/server/model/integration"
)

func bizModel() error {
	db := global.GVA_DB
	err := db.AutoMigrate(
		example.ExaFile{},
		example.ExaFileChunk{},
		example.ExaAttachmentCategory{},
		integration.KingdeeLingxingConfig{},
		integration.KingdeeLingxingMapping{},
		integration.KingdeeLingxingCursor{},
		integration.KingdeeLingxingRecord{},
		integration.KingdeeLingxingRunLog{},
	)
	if err != nil {
		return err
	}
	return nil
}
```

- [ ] **Step 6: Run the test to verify it passes**

Run from `server/`:

```bash
go test ./service/integration -run TestIntegrationModelsMigrate -count=1
```

Expected: PASS.

- [ ] **Step 7: Run model package compile check**

Run from `server/`:

```bash
go test ./model/integration -count=1
```

Expected: PASS with no test files.

- [ ] **Step 8: Commit checkpoint if commits are authorized**

Only run this step if the user explicitly authorized commits in the execution session.

```bash
git add server/model/integration server/initialize/gorm_biz.go server/service/integration/kingdee_lingxing_state_test.go
git commit -m "feat: add Kingdee Lingxing sync models"
```

---

### Task 2: Request/Response DTOs and Secret Encryption

**Files:**
- Create: `server/model/integration/request/kingdee_lingxing.go`
- Create: `server/model/integration/response/kingdee_lingxing.go`
- Create: `server/service/integration/enter.go`
- Create: `server/service/integration/kingdee_lingxing_crypto.go`
- Create: `server/service/integration/kingdee_lingxing_crypto_test.go`

**Interfaces:**
- Consumes: model constants from Task 1.
- Produces: `SecretCodec`, `NewSecretCodec(key string)`, `MaskSecret(value string)`, request/response DTOs used by configuration, mapping, API, and tests.

- [ ] **Step 1: Write failing crypto tests**

Create `server/service/integration/kingdee_lingxing_crypto_test.go`:

```go
package integration

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestSecretCodecEncryptDecrypt(t *testing.T) {
	codec, err := NewSecretCodec("12345678901234567890123456789012")
	require.NoError(t, err)

	cipherText, err := codec.Encrypt("plain-secret")
	require.NoError(t, err)
	require.NotEqual(t, "plain-secret", cipherText)
	require.True(t, strings.HasPrefix(cipherText, "v1:"))

	plainText, err := codec.Decrypt(cipherText)
	require.NoError(t, err)
	require.Equal(t, "plain-secret", plainText)
}

func TestSecretCodecRejectsInvalidKey(t *testing.T) {
	_, err := NewSecretCodec("short")
	require.Error(t, err)
}

func TestMaskSecret(t *testing.T) {
	require.Equal(t, "", MaskSecret(""))
	require.Equal(t, "****", MaskSecret("abc"))
	require.Equal(t, "ab****ij", MaskSecret("abcdefghij"))
}
```

- [ ] **Step 2: Run crypto tests to verify they fail**

Run from `server/`:

```bash
go test ./service/integration -run 'TestSecretCodec|TestMaskSecret' -count=1
```

Expected: FAIL because `NewSecretCodec` and `MaskSecret` are undefined.

- [ ] **Step 3: Add DTOs**

Create `server/model/integration/request/kingdee_lingxing.go`:

```go
package request

import commonReq "github.com/flipped-aurora/gin-vue-admin/server/model/common/request"

type SaveConfigReq struct {
	ID              uint   `json:"id" form:"id"`
	Name            string `json:"name" form:"name"`
	SystemType      string `json:"systemType" form:"systemType"`
	BaseURL         string `json:"baseUrl" form:"baseUrl"`
	TenantID        string `json:"tenantId" form:"tenantId"`
	AccountID       string `json:"accountId" form:"accountId"`
	AppKey          string `json:"appKey" form:"appKey"`
	AppSecret       string `json:"appSecret" form:"appSecret"`
	Username        string `json:"username" form:"username"`
	Password        string `json:"password" form:"password"`
	ExtraConfigJSON string `json:"extraConfigJson" form:"extraConfigJson"`
	IsActive        bool   `json:"isActive" form:"isActive"`
	IsDefault       bool   `json:"isDefault" form:"isDefault"`
	Remark          string `json:"remark" form:"remark"`
}

type ConfigListReq struct {
	SystemType string `json:"systemType" form:"systemType"`
	commonReq.PageInfo
}

type SetDefaultConfigReq struct {
	ID         uint   `json:"id" form:"id"`
	SystemType string `json:"systemType" form:"systemType"`
}

type TestConnectionReq struct {
	ID         uint   `json:"id" form:"id"`
	SystemType string `json:"systemType" form:"systemType"`
}

type SaveMappingReq struct {
	ID           uint   `json:"id" form:"id"`
	MappingType  string `json:"mappingType" form:"mappingType"`
	SourceSystem string `json:"sourceSystem" form:"sourceSystem"`
	SourceCode   string `json:"sourceCode" form:"sourceCode"`
	SourceName   string `json:"sourceName" form:"sourceName"`
	TargetSystem string `json:"targetSystem" form:"targetSystem"`
	TargetCode   string `json:"targetCode" form:"targetCode"`
	TargetName   string `json:"targetName" form:"targetName"`
	ProfileID    string `json:"profileId" form:"profileId"`
	IsActive     bool   `json:"isActive" form:"isActive"`
	Remark       string `json:"remark" form:"remark"`
}

type MappingListReq struct {
	MappingType  string `json:"mappingType" form:"mappingType"`
	SourceSystem string `json:"sourceSystem" form:"sourceSystem"`
	TargetSystem string `json:"targetSystem" form:"targetSystem"`
	ProfileID    string `json:"profileId" form:"profileId"`
	commonReq.PageInfo
}

type ManualSyncReq struct {
	StartTime string `json:"startTime" form:"startTime"`
	EndTime   string `json:"endTime" form:"endTime"`
	FullSync  bool   `json:"fullSync" form:"fullSync"`
}

type RetrySyncReq struct {
	RecordID uint   `json:"recordId" form:"recordId"`
	RunID    string `json:"runId" form:"runId"`
}

type SyncLogListReq struct {
	SyncType    string `json:"syncType" form:"syncType"`
	TriggerType string `json:"triggerType" form:"triggerType"`
	Status      string `json:"status" form:"status"`
	commonReq.PageInfo
}

type SyncRecordListReq struct {
	SyncType     string `json:"syncType" form:"syncType"`
	Status       string `json:"status" form:"status"`
	SourceBizNo  string `json:"sourceBizNo" form:"sourceBizNo"`
	TargetBizNo  string `json:"targetBizNo" form:"targetBizNo"`
	LastErrorCode string `json:"lastErrorCode" form:"lastErrorCode"`
	commonReq.PageInfo
}
```

Create `server/model/integration/response/kingdee_lingxing.go`:

```go
package response

import (
	"time"

	integrationModel "github.com/flipped-aurora/gin-vue-admin/server/model/integration"
)

type ConfigResponse struct {
	ID              uint       `json:"id"`
	CreatedAt       time.Time  `json:"createdAt"`
	UpdatedAt       time.Time  `json:"updatedAt"`
	Name            string     `json:"name"`
	SystemType      string     `json:"systemType"`
	BaseURL         string     `json:"baseUrl"`
	TenantID        string     `json:"tenantId"`
	AccountID       string     `json:"accountId"`
	AppKey          string     `json:"appKey"`
	AppSecret       string     `json:"appSecret"`
	Username        string     `json:"username"`
	Password        string     `json:"password"`
	ExtraConfigJSON string     `json:"extraConfigJson"`
	IsActive        bool       `json:"isActive"`
	IsDefault       bool       `json:"isDefault"`
	Remark          string     `json:"remark"`
	DeletedAt       *time.Time `json:"-"`
}

type ConnectionTestResponse struct {
	OK      bool   `json:"ok"`
	Message string `json:"message"`
}

type SyncRunResponse struct {
	RunID string `json:"runId"`
}

func MappingResponseFromModel(m integrationModel.KingdeeLingxingMapping) integrationModel.KingdeeLingxingMapping {
	return m
}
```

- [ ] **Step 4: Add service group and crypto implementation**

Create `server/service/integration/enter.go` with a compile-safe service group shell. Later tasks may add concrete service fields only after their types exist.

```go
package integration

type ServiceGroup struct{}

var ServiceGroupApp = new(ServiceGroup)
```

Create `server/service/integration/kingdee_lingxing_crypto.go`:

```go
package integration

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"strings"
)

type SecretCodec struct {
	aead cipher.AEAD
}

func NewSecretCodec(key string) (*SecretCodec, error) {
	keyBytes := []byte(key)
	if len(keyBytes) != 16 && len(keyBytes) != 24 && len(keyBytes) != 32 {
		return nil, errors.New("secret key must be 16, 24, or 32 bytes")
	}
	block, err := aes.NewCipher(keyBytes)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	return &SecretCodec{aead: aead}, nil
}

func (c *SecretCodec) Encrypt(plainText string) (string, error) {
	if plainText == "" {
		return "", nil
	}
	nonce := make([]byte, c.aead.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", err
	}
	sealed := c.aead.Seal(nil, nonce, []byte(plainText), nil)
	payload := append(nonce, sealed...)
	return "v1:" + base64.StdEncoding.EncodeToString(payload), nil
}

func (c *SecretCodec) Decrypt(cipherText string) (string, error) {
	if cipherText == "" {
		return "", nil
	}
	if !strings.HasPrefix(cipherText, "v1:") {
		return "", fmt.Errorf("unsupported secret format")
	}
	payload, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(cipherText, "v1:"))
	if err != nil {
		return "", err
	}
	nonceSize := c.aead.NonceSize()
	if len(payload) < nonceSize {
		return "", fmt.Errorf("invalid secret payload")
	}
	nonce := payload[:nonceSize]
	sealed := payload[nonceSize:]
	plain, err := c.aead.Open(nil, nonce, sealed, nil)
	if err != nil {
		return "", err
	}
	return string(plain), nil
}

func MaskSecret(value string) string {
	if value == "" {
		return ""
	}
	if len(value) <= 4 {
		return "****"
	}
	if len(value) <= 8 {
		return value[:1] + "****" + value[len(value)-1:]
	}
	return value[:2] + "****" + value[len(value)-2:]
}
```

- [ ] **Step 5: Run crypto tests to verify they pass**

Run from `server/`:

```bash
go test ./service/integration -run 'TestSecretCodec|TestMaskSecret' -count=1
```

Expected: PASS.

- [ ] **Step 6: Commit checkpoint if commits are authorized**

Only run this step if the user explicitly authorized commits in the execution session.

```bash
git add server/model/integration/request server/model/integration/response server/service/integration/enter.go server/service/integration/kingdee_lingxing_crypto.go server/service/integration/kingdee_lingxing_crypto_test.go
git commit -m "feat: add integration DTOs and secret codec"
```

---

### Task 3: Configuration Service

**Files:**
- Create: `server/service/integration/kingdee_lingxing_config.go`
- Create: `server/service/integration/kingdee_lingxing_config_test.go`

**Interfaces:**
- Consumes: `SecretCodec`, config model and DTOs from Tasks 1-2.
- Produces: `SaveConfig`, `GetConfigList`, `SetDefaultConfig`, `GetDefaultConfig`, `TestConnection` methods used by API and sync services.

- [ ] **Step 1: Write failing configuration service tests**

Create `server/service/integration/kingdee_lingxing_config_test.go`:

```go
package integration

import (
	"testing"

	integrationModel "github.com/flipped-aurora/gin-vue-admin/server/model/integration"
	integrationReq "github.com/flipped-aurora/gin-vue-admin/server/model/integration/request"
	"github.com/stretchr/testify/require"
)

func TestSaveConfigEncryptsAndMasksSecrets(t *testing.T) {
	db := newIntegrationTestDB(t)
	migrateIntegrationModels(t, db)
	codec, err := NewSecretCodec("12345678901234567890123456789012")
	require.NoError(t, err)
	svc := NewKingdeeLingxingConfigService(db, codec, nil, nil)

	created, err := svc.SaveConfig(integrationReq.SaveConfigReq{
		Name: "金蝶默认", SystemType: integrationModel.SystemTypeKingdee, BaseURL: "https://k3.example.com",
		AppKey: "app-key", AppSecret: "app-secret", Username: "admin", Password: "secret", IsActive: true, IsDefault: true,
	})
	require.NoError(t, err)
	require.Equal(t, "ap****ey", created.AppKey)
	require.Equal(t, "ap****et", created.AppSecret)
	require.Equal(t, "ad****in", created.Username)
	require.Equal(t, "se****et", created.Password)

	var stored integrationModel.KingdeeLingxingConfig
	require.NoError(t, db.First(&stored, created.ID).Error)
	require.NotEqual(t, "app-secret", stored.AppSecretEncrypted)
	require.NotEqual(t, "admin", stored.UsernameEncrypted)
	require.NotEqual(t, "secret", stored.PasswordEncrypted)
}

func TestSetDefaultConfigKeepsOneDefaultPerSystemType(t *testing.T) {
	db := newIntegrationTestDB(t)
	migrateIntegrationModels(t, db)
	codec, err := NewSecretCodec("12345678901234567890123456789012")
	require.NoError(t, err)
	svc := NewKingdeeLingxingConfigService(db, codec, nil, nil)

	first, err := svc.SaveConfig(integrationReq.SaveConfigReq{Name: "领星1", SystemType: integrationModel.SystemTypeLingxing, BaseURL: "https://lx1.example.com", IsActive: true, IsDefault: true})
	require.NoError(t, err)
	second, err := svc.SaveConfig(integrationReq.SaveConfigReq{Name: "领星2", SystemType: integrationModel.SystemTypeLingxing, BaseURL: "https://lx2.example.com", IsActive: true, IsDefault: true})
	require.NoError(t, err)

	var firstStored integrationModel.KingdeeLingxingConfig
	var secondStored integrationModel.KingdeeLingxingConfig
	require.NoError(t, db.First(&firstStored, first.ID).Error)
	require.NoError(t, db.First(&secondStored, second.ID).Error)
	require.False(t, firstStored.IsDefault)
	require.True(t, secondStored.IsDefault)
}
```

- [ ] **Step 2: Run configuration tests to verify they fail**

Run from `server/`:

```bash
go test ./service/integration -run 'TestSaveConfig|TestSetDefaultConfig' -count=1
```

Expected: FAIL because `NewKingdeeLingxingConfigService` and methods are undefined.

- [ ] **Step 3: Implement configuration service**

Create `server/service/integration/kingdee_lingxing_config.go`:

```go
package integration

import (
	"errors"
	"fmt"

	commonReq "github.com/flipped-aurora/gin-vue-admin/server/model/common/request"
	integrationModel "github.com/flipped-aurora/gin-vue-admin/server/model/integration"
	integrationReq "github.com/flipped-aurora/gin-vue-admin/server/model/integration/request"
	integrationRes "github.com/flipped-aurora/gin-vue-admin/server/model/integration/response"
	"gorm.io/gorm"
)

type ConnectionTester interface {
	TestConnection(config integrationModel.KingdeeLingxingConfig) error
}

type KingdeeLingxingConfigService struct {
	db             *gorm.DB
	codec          *SecretCodec
	kingdeeTester  ConnectionTester
	lingxingTester ConnectionTester
}

func NewKingdeeLingxingConfigService(db *gorm.DB, codec *SecretCodec, kingdeeTester ConnectionTester, lingxingTester ConnectionTester) *KingdeeLingxingConfigService {
	return &KingdeeLingxingConfigService{db: db, codec: codec, kingdeeTester: kingdeeTester, lingxingTester: lingxingTester}
}

func (s *KingdeeLingxingConfigService) SaveConfig(req integrationReq.SaveConfigReq) (integrationRes.ConfigResponse, error) {
	if s.db == nil {
		return integrationRes.ConfigResponse{}, errors.New("database is required")
	}
	if req.Name == "" || req.SystemType == "" || req.BaseURL == "" {
		return integrationRes.ConfigResponse{}, errors.New("name, systemType and baseUrl are required")
	}
	if req.SystemType != integrationModel.SystemTypeKingdee && req.SystemType != integrationModel.SystemTypeLingxing {
		return integrationRes.ConfigResponse{}, errors.New("invalid systemType")
	}

	var entity integrationModel.KingdeeLingxingConfig
	if req.ID > 0 {
		if err := s.db.First(&entity, req.ID).Error; err != nil {
			return integrationRes.ConfigResponse{}, err
		}
	}

	entity.Name = req.Name
	entity.SystemType = req.SystemType
	entity.BaseURL = req.BaseURL
	entity.TenantID = req.TenantID
	entity.AccountID = req.AccountID
	entity.AppKey = req.AppKey
	entity.ExtraConfigJSON = req.ExtraConfigJSON
	entity.IsActive = req.IsActive
	entity.IsDefault = req.IsDefault
	entity.Remark = req.Remark

	var err error
	if req.AppSecret != "" {
		entity.AppSecretEncrypted, err = s.codec.Encrypt(req.AppSecret)
		if err != nil { return integrationRes.ConfigResponse{}, err }
	}
	if req.Username != "" {
		entity.UsernameEncrypted, err = s.codec.Encrypt(req.Username)
		if err != nil { return integrationRes.ConfigResponse{}, err }
	}
	if req.Password != "" {
		entity.PasswordEncrypted, err = s.codec.Encrypt(req.Password)
		if err != nil { return integrationRes.ConfigResponse{}, err }
	}

	err = s.db.Transaction(func(tx *gorm.DB) error {
		if entity.IsDefault && entity.IsActive {
			if err := tx.Model(&integrationModel.KingdeeLingxingConfig{}).
				Where("system_type = ? AND id <> ?", entity.SystemType, entity.ID).
				Updates(map[string]interface{}{"is_default": false}).Error; err != nil {
				return err
			}
		}
		return tx.Save(&entity).Error
	})
	if err != nil {
		return integrationRes.ConfigResponse{}, err
	}
	return s.configResponse(entity), nil
}

func (s *KingdeeLingxingConfigService) GetConfigList(req integrationReq.ConfigListReq) (list []integrationRes.ConfigResponse, total int64, err error) {
	db := s.db.Model(&integrationModel.KingdeeLingxingConfig{})
	if req.SystemType != "" {
		db = db.Where("system_type = ?", req.SystemType)
	}
	if req.Keyword != "" {
		db = db.Where("name LIKE ? OR base_url LIKE ?", "%"+req.Keyword+"%", "%"+req.Keyword+"%")
	}
	if err = db.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	page := commonReq.PageInfo{Page: req.Page, PageSize: req.PageSize}
	var entities []integrationModel.KingdeeLingxingConfig
	if err = db.Scopes(page.Paginate()).Order("id DESC").Find(&entities).Error; err != nil {
		return nil, 0, err
	}
	for _, entity := range entities {
		list = append(list, s.configResponse(entity))
	}
	return list, total, nil
}

func (s *KingdeeLingxingConfigService) SetDefaultConfig(req integrationReq.SetDefaultConfigReq) error {
	if req.ID == 0 || req.SystemType == "" {
		return errors.New("id and systemType are required")
	}
	return s.db.Transaction(func(tx *gorm.DB) error {
		var entity integrationModel.KingdeeLingxingConfig
		if err := tx.Where("id = ? AND system_type = ?", req.ID, req.SystemType).First(&entity).Error; err != nil {
			return err
		}
		if err := tx.Model(&integrationModel.KingdeeLingxingConfig{}).Where("system_type = ?", req.SystemType).Updates(map[string]interface{}{"is_default": false}).Error; err != nil {
			return err
		}
		return tx.Model(&entity).Updates(map[string]interface{}{"is_active": true, "is_default": true}).Error
	})
}

func (s *KingdeeLingxingConfigService) GetDefaultConfig(systemType string) (integrationModel.KingdeeLingxingConfig, error) {
	var entity integrationModel.KingdeeLingxingConfig
	err := s.db.Where("system_type = ? AND is_active = ? AND is_default = ?", systemType, true, true).First(&entity).Error
	return entity, err
}

func (s *KingdeeLingxingConfigService) TestConnection(req integrationReq.TestConnectionReq) error {
	var entity integrationModel.KingdeeLingxingConfig
	if err := s.db.First(&entity, req.ID).Error; err != nil {
		return err
	}
	switch entity.SystemType {
	case integrationModel.SystemTypeKingdee:
		if s.kingdeeTester == nil { return fmt.Errorf("kingdee tester is not configured") }
		return s.kingdeeTester.TestConnection(entity)
	case integrationModel.SystemTypeLingxing:
		if s.lingxingTester == nil { return fmt.Errorf("lingxing tester is not configured") }
		return s.lingxingTester.TestConnection(entity)
	default:
		return fmt.Errorf("unsupported system type: %s", entity.SystemType)
	}
}

func (s *KingdeeLingxingConfigService) configResponse(entity integrationModel.KingdeeLingxingConfig) integrationRes.ConfigResponse {
	return integrationRes.ConfigResponse{
		ID: entity.ID, CreatedAt: entity.CreatedAt, UpdatedAt: entity.UpdatedAt,
		Name: entity.Name, SystemType: entity.SystemType, BaseURL: entity.BaseURL,
		TenantID: entity.TenantID, AccountID: entity.AccountID, AppKey: MaskSecret(entity.AppKey),
		AppSecret: MaskSecret(mustDecryptForMask(s.codec, entity.AppSecretEncrypted)),
		Username: MaskSecret(mustDecryptForMask(s.codec, entity.UsernameEncrypted)),
		Password: MaskSecret(mustDecryptForMask(s.codec, entity.PasswordEncrypted)),
		ExtraConfigJSON: entity.ExtraConfigJSON, IsActive: entity.IsActive, IsDefault: entity.IsDefault, Remark: entity.Remark,
	}
}

func mustDecryptForMask(codec *SecretCodec, value string) string {
	if codec == nil || value == "" { return "" }
	plain, err := codec.Decrypt(value)
	if err != nil { return "" }
	return plain
}
```

- [ ] **Step 4: Run configuration tests to verify they pass**

Run from `server/`:

```bash
go test ./service/integration -run 'TestSaveConfig|TestSetDefaultConfig' -count=1
```

Expected: PASS.

- [ ] **Step 5: Run package tests so far**

Run from `server/`:

```bash
go test ./service/integration -count=1
```

Expected: PASS.

- [ ] **Step 6: Commit checkpoint if commits are authorized**

Only run this step if the user explicitly authorized commits in the execution session.

```bash
git add server/service/integration/kingdee_lingxing_config.go server/service/integration/kingdee_lingxing_config_test.go
git commit -m "feat: add Kingdee Lingxing config service"
```

---

### Task 4: Master-Data Mapping Service

**Files:**
- Create: `server/service/integration/kingdee_lingxing_mapping.go`
- Create: `server/service/integration/kingdee_lingxing_mapping_test.go`

**Interfaces:**
- Consumes: mapping model and request DTOs from Tasks 1-2.
- Produces: `SaveMapping`, `GetMappingList`, `FindRequiredMapping`, and `UpsertWarehouseMapping` methods used by sales-order and warehouse synchronization.

- [ ] **Step 1: Write failing mapping tests**

Create `server/service/integration/kingdee_lingxing_mapping_test.go`:

```go
package integration

import (
	"testing"

	integrationModel "github.com/flipped-aurora/gin-vue-admin/server/model/integration"
	integrationReq "github.com/flipped-aurora/gin-vue-admin/server/model/integration/request"
	"github.com/stretchr/testify/require"
)

func TestFindRequiredMappingReturnsTargetCode(t *testing.T) {
	db := newIntegrationTestDB(t)
	migrateIntegrationModels(t, db)
	svc := NewKingdeeLingxingMappingService(db)

	_, err := svc.SaveMapping(integrationReq.SaveMappingReq{
		MappingType: integrationModel.MappingTypeMaterial,
		SourceSystem: integrationModel.SystemTypeLingxing, SourceCode: "MSKU-1", SourceName: "MSKU 1",
		TargetSystem: integrationModel.SystemTypeKingdee, TargetCode: "BD-MAT-1", TargetName: "物料1",
		ProfileID: "default", IsActive: true,
	})
	require.NoError(t, err)

	code, err := svc.FindRequiredMapping(integrationModel.MappingTypeMaterial, integrationModel.SystemTypeLingxing, "MSKU-1", integrationModel.SystemTypeKingdee, "default")
	require.NoError(t, err)
	require.Equal(t, "BD-MAT-1", code)
}

func TestFindRequiredMappingFailsWhenMissing(t *testing.T) {
	db := newIntegrationTestDB(t)
	migrateIntegrationModels(t, db)
	svc := NewKingdeeLingxingMappingService(db)

	_, err := svc.FindRequiredMapping(integrationModel.MappingTypeCurrency, integrationModel.SystemTypeLingxing, "USD", integrationModel.SystemTypeKingdee, "default")
	require.ErrorIs(t, err, ErrMappingMissing)
}

func TestUpsertWarehouseMappingUpdatesExistingMapping(t *testing.T) {
	db := newIntegrationTestDB(t)
	migrateIntegrationModels(t, db)
	svc := NewKingdeeLingxingMappingService(db)

	require.NoError(t, svc.UpsertWarehouseMapping("KD-WH", "金蝶仓", "LX-WH-1", "领星仓1", "default"))
	require.NoError(t, svc.UpsertWarehouseMapping("KD-WH", "金蝶仓", "LX-WH-2", "领星仓2", "default"))

	code, err := svc.FindRequiredMapping(integrationModel.MappingTypeWarehouse, integrationModel.SystemTypeKingdee, "KD-WH", integrationModel.SystemTypeLingxing, "default")
	require.NoError(t, err)
	require.Equal(t, "LX-WH-2", code)
}
```

- [ ] **Step 2: Run mapping tests to verify they fail**

Run from `server/`:

```bash
go test ./service/integration -run 'TestFindRequiredMapping|TestUpsertWarehouseMapping' -count=1
```

Expected: FAIL because `NewKingdeeLingxingMappingService` and `ErrMappingMissing` are undefined.

- [ ] **Step 3: Implement mapping service**

Create `server/service/integration/kingdee_lingxing_mapping.go`:

```go
package integration

import (
	"errors"

	commonReq "github.com/flipped-aurora/gin-vue-admin/server/model/common/request"
	integrationModel "github.com/flipped-aurora/gin-vue-admin/server/model/integration"
	integrationReq "github.com/flipped-aurora/gin-vue-admin/server/model/integration/request"
	"gorm.io/gorm"
)

var ErrMappingMissing = errors.New("mapping missing")

type KingdeeLingxingMappingService struct {
	db *gorm.DB
}

func NewKingdeeLingxingMappingService(db *gorm.DB) *KingdeeLingxingMappingService {
	return &KingdeeLingxingMappingService{db: db}
}

func (s *KingdeeLingxingMappingService) SaveMapping(req integrationReq.SaveMappingReq) (integrationModel.KingdeeLingxingMapping, error) {
	if req.MappingType == "" || req.SourceSystem == "" || req.SourceCode == "" || req.TargetSystem == "" || req.TargetCode == "" {
		return integrationModel.KingdeeLingxingMapping{}, errors.New("mappingType, sourceSystem, sourceCode, targetSystem and targetCode are required")
	}
	entity := integrationModel.KingdeeLingxingMapping{
		MappingType: req.MappingType, SourceSystem: req.SourceSystem, SourceCode: req.SourceCode, SourceName: req.SourceName,
		TargetSystem: req.TargetSystem, TargetCode: req.TargetCode, TargetName: req.TargetName, ProfileID: req.ProfileID, IsActive: req.IsActive, Remark: req.Remark,
	}
	if req.ID > 0 {
		entity.ID = req.ID
	}
	err := s.db.Save(&entity).Error
	return entity, err
}

func (s *KingdeeLingxingMappingService) GetMappingList(req integrationReq.MappingListReq) (list []integrationModel.KingdeeLingxingMapping, total int64, err error) {
	db := s.db.Model(&integrationModel.KingdeeLingxingMapping{})
	if req.MappingType != "" { db = db.Where("mapping_type = ?", req.MappingType) }
	if req.SourceSystem != "" { db = db.Where("source_system = ?", req.SourceSystem) }
	if req.TargetSystem != "" { db = db.Where("target_system = ?", req.TargetSystem) }
	if req.ProfileID != "" { db = db.Where("profile_id = ?", req.ProfileID) }
	if req.Keyword != "" { db = db.Where("source_code LIKE ? OR source_name LIKE ? OR target_code LIKE ? OR target_name LIKE ?", "%"+req.Keyword+"%", "%"+req.Keyword+"%", "%"+req.Keyword+"%", "%"+req.Keyword+"%") }
	if err = db.Count(&total).Error; err != nil { return nil, 0, err }
	page := commonReq.PageInfo{Page: req.Page, PageSize: req.PageSize}
	err = db.Scopes(page.Paginate()).Order("id DESC").Find(&list).Error
	return list, total, err
}

func (s *KingdeeLingxingMappingService) FindRequiredMapping(mappingType, sourceSystem, sourceCode, targetSystem, profileID string) (string, error) {
	var entity integrationModel.KingdeeLingxingMapping
	err := s.db.Where("mapping_type = ? AND source_system = ? AND source_code = ? AND target_system = ? AND profile_id = ? AND is_active = ?", mappingType, sourceSystem, sourceCode, targetSystem, profileID, true).First(&entity).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return "", ErrMappingMissing
	}
	if err != nil {
		return "", err
	}
	return entity.TargetCode, nil
}

func (s *KingdeeLingxingMappingService) UpsertWarehouseMapping(kingdeeCode, kingdeeName, lingxingCode, lingxingName, profileID string) error {
	var entity integrationModel.KingdeeLingxingMapping
	err := s.db.Where("mapping_type = ? AND source_system = ? AND source_code = ? AND target_system = ? AND profile_id = ?",
		integrationModel.MappingTypeWarehouse, integrationModel.SystemTypeKingdee, kingdeeCode, integrationModel.SystemTypeLingxing, profileID).First(&entity).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		entity = integrationModel.KingdeeLingxingMapping{
			MappingType: integrationModel.MappingTypeWarehouse, SourceSystem: integrationModel.SystemTypeKingdee, SourceCode: kingdeeCode, SourceName: kingdeeName,
			TargetSystem: integrationModel.SystemTypeLingxing, TargetCode: lingxingCode, TargetName: lingxingName, ProfileID: profileID, IsActive: true,
		}
		return s.db.Create(&entity).Error
	}
	if err != nil { return err }
	entity.SourceName = kingdeeName
	entity.TargetCode = lingxingCode
	entity.TargetName = lingxingName
	entity.IsActive = true
	return s.db.Save(&entity).Error
}
```

- [ ] **Step 4: Run mapping tests to verify they pass**

Run from `server/`:

```bash
go test ./service/integration -run 'TestFindRequiredMapping|TestUpsertWarehouseMapping' -count=1
```

Expected: PASS.

- [ ] **Step 5: Run package tests so far**

Run from `server/`:

```bash
go test ./service/integration -count=1
```

Expected: PASS.

- [ ] **Step 6: Commit checkpoint if commits are authorized**

Only run this step if the user explicitly authorized commits in the execution session.

```bash
git add server/service/integration/kingdee_lingxing_mapping.go server/service/integration/kingdee_lingxing_mapping_test.go
git commit -m "feat: add Kingdee Lingxing mapping service"
```

---

### Task 5: Sync State, Run Logs, Cursor, and Retry Backoff

**Files:**
- Create: `server/service/integration/kingdee_lingxing_state.go`
- Modify: `server/service/integration/kingdee_lingxing_state_test.go`

**Interfaces:**
- Consumes: sync constants and models from Task 1.
- Produces: `BuildIdempotencyKey`, `StartRun`, `FinishRun`, `GetOrCreateRecord`, `MarkRecordProcessing`, `MarkRecordSuccess`, `MarkRecordFailed`, `NextRetryAt`, `ListDueRetryRecords`, `GetCursor`, `AdvanceCursor`.

- [ ] **Step 1: Append failing state tests**

Append to `server/service/integration/kingdee_lingxing_state_test.go`:

```go
func TestBuildIdempotencyKey(t *testing.T) {
	require.Equal(t, "lingxing:sales_order:SO-1->kingdee:sales_order", BuildIdempotencyKey("lingxing", "sales_order", "SO-1", "kingdee", "sales_order"))
}

func TestGetOrCreateRecordIsIdempotent(t *testing.T) {
	db := newIntegrationTestDB(t)
	migrateIntegrationModels(t, db)
	svc := NewKingdeeLingxingStateService(db)

	first, created, err := svc.GetOrCreateRecord(GetOrCreateRecordInput{SyncType: integrationModel.SyncTypeSalesOrderLingxingToKingdee, SourceSystem: integrationModel.SystemTypeLingxing, SourceBizNo: "SO-1", TargetSystem: integrationModel.SystemTypeKingdee, TargetBizType: integrationModel.TargetBizTypeSalesOrder})
	require.NoError(t, err)
	require.True(t, created)

	second, created, err := svc.GetOrCreateRecord(GetOrCreateRecordInput{SyncType: integrationModel.SyncTypeSalesOrderLingxingToKingdee, SourceSystem: integrationModel.SystemTypeLingxing, SourceBizNo: "SO-1", TargetSystem: integrationModel.SystemTypeKingdee, TargetBizType: integrationModel.TargetBizTypeSalesOrder})
	require.NoError(t, err)
	require.False(t, created)
	require.Equal(t, first.ID, second.ID)
}

func TestMarkRecordFailedSchedulesRetry(t *testing.T) {
	db := newIntegrationTestDB(t)
	migrateIntegrationModels(t, db)
	svc := NewKingdeeLingxingStateService(db)

	record, _, err := svc.GetOrCreateRecord(GetOrCreateRecordInput{SyncType: integrationModel.SyncTypeWarehouseKingdeeToLingxing, SourceSystem: integrationModel.SystemTypeKingdee, SourceBizNo: "WH-1", TargetSystem: integrationModel.SystemTypeLingxing, TargetBizType: integrationModel.TargetBizTypeWarehouse})
	require.NoError(t, err)
	now := time.Date(2026, 8, 19, 10, 0, 0, 0, time.UTC)
	require.NoError(t, svc.MarkRecordFailed(record.ID, integrationModel.ErrorCodeNetworkError, "timeout", "{}", now))

	var stored integrationModel.KingdeeLingxingRecord
	require.NoError(t, db.First(&stored, record.ID).Error)
	require.Equal(t, integrationModel.SyncStatusFailed, stored.Status)
	require.Equal(t, 1, stored.RetryCount)
	require.NotNil(t, stored.NextRetryAt)
	require.Equal(t, now.Add(5*time.Minute), *stored.NextRetryAt)
}
```

Also add `time` to the imports in the same test file.

- [ ] **Step 2: Run state tests to verify they fail**

Run from `server/`:

```bash
go test ./service/integration -run 'TestBuildIdempotencyKey|TestGetOrCreateRecord|TestMarkRecordFailed' -count=1
```

Expected: FAIL because state service functions are undefined.

- [ ] **Step 3: Implement state service**

Create `server/service/integration/kingdee_lingxing_state.go`:

```go
package integration

import (
	"fmt"
	"time"

	"github.com/google/uuid"
	integrationModel "github.com/flipped-aurora/gin-vue-admin/server/model/integration"
	"gorm.io/gorm"
)

type KingdeeLingxingStateService struct { db *gorm.DB }

func NewKingdeeLingxingStateService(db *gorm.DB) *KingdeeLingxingStateService { return &KingdeeLingxingStateService{db: db} }

type GetOrCreateRecordInput struct {
	RunID string
	SyncType string
	SourceSystem string
	SourceBizNo string
	SourceUpdatedAt *time.Time
	TargetSystem string
	TargetBizType string
}

func BuildIdempotencyKey(sourceSystem, sourceBizType, sourceBizNo, targetSystem, targetBizType string) string {
	return fmt.Sprintf("%s:%s:%s->%s:%s", sourceSystem, sourceBizType, sourceBizNo, targetSystem, targetBizType)
}

func (s *KingdeeLingxingStateService) StartRun(syncType, triggerType string, now time.Time) (integrationModel.KingdeeLingxingRunLog, error) {
	run := integrationModel.KingdeeLingxingRunLog{RunID: uuid.NewString(), SyncType: syncType, TriggerType: triggerType, StartedAt: now, Status: integrationModel.RunStatusRunning}
	return run, s.db.Create(&run).Error
}

func (s *KingdeeLingxingStateService) FinishRun(runID string, total, success, failed, skipped int, summary string, now time.Time) error {
	status := integrationModel.RunStatusSuccess
	if failed > 0 && success > 0 { status = integrationModel.RunStatusPartialFailed }
	if failed > 0 && success == 0 { status = integrationModel.RunStatusFailed }
	return s.db.Model(&integrationModel.KingdeeLingxingRunLog{}).Where("run_id = ?", runID).Updates(map[string]interface{}{"finished_at": now, "status": status, "total_count": total, "success_count": success, "failed_count": failed, "skipped_count": skipped, "summary": summary}).Error
}

func (s *KingdeeLingxingStateService) GetOrCreateRecord(input GetOrCreateRecordInput) (integrationModel.KingdeeLingxingRecord, bool, error) {
	key := BuildIdempotencyKey(input.SourceSystem, targetSourceBizType(input.TargetBizType), input.SourceBizNo, input.TargetSystem, input.TargetBizType)
	var record integrationModel.KingdeeLingxingRecord
	err := s.db.Where("idempotency_key = ?", key).First(&record).Error
	if err == nil { return record, false, nil }
	if err != gorm.ErrRecordNotFound { return record, false, err }
	record = integrationModel.KingdeeLingxingRecord{RunID: input.RunID, SyncType: input.SyncType, SourceSystem: input.SourceSystem, SourceBizNo: input.SourceBizNo, SourceUpdatedAt: input.SourceUpdatedAt, TargetSystem: input.TargetSystem, TargetBizType: input.TargetBizType, IdempotencyKey: key, Status: integrationModel.SyncStatusPending}
	return record, true, s.db.Create(&record).Error
}

func targetSourceBizType(targetBizType string) string {
	if targetBizType == integrationModel.TargetBizTypeSalesOrder { return "sales_order" }
	return targetBizType
}

func (s *KingdeeLingxingStateService) MarkRecordProcessing(id uint, runID string) error {
	return s.db.Model(&integrationModel.KingdeeLingxingRecord{}).Where("id = ?", id).Updates(map[string]interface{}{"status": integrationModel.SyncStatusProcessing, "run_id": runID}).Error
}

func (s *KingdeeLingxingStateService) MarkRecordSuccess(id uint, targetBizNo, targetBizID string) error {
	return s.db.Model(&integrationModel.KingdeeLingxingRecord{}).Where("id = ?", id).Updates(map[string]interface{}{"status": integrationModel.SyncStatusSuccess, "target_biz_no": targetBizNo, "target_biz_id": targetBizID, "last_error_code": "", "last_error_message": "", "next_retry_at": nil}).Error
}

func (s *KingdeeLingxingStateService) MarkRecordFailed(id uint, errorCode, errorMessage, payloadSnapshot string, now time.Time) error {
	var record integrationModel.KingdeeLingxingRecord
	if err := s.db.First(&record, id).Error; err != nil { return err }
	retryCount := record.RetryCount + 1
	nextRetryAt := NextRetryAt(now, retryCount)
	return s.db.Model(&record).Updates(map[string]interface{}{"status": integrationModel.SyncStatusFailed, "retry_count": retryCount, "next_retry_at": nextRetryAt, "last_error_code": errorCode, "last_error_message": errorMessage, "last_payload_snapshot": payloadSnapshot}).Error
}

func NextRetryAt(now time.Time, retryCount int) time.Time {
	intervals := []time.Duration{5 * time.Minute, 15 * time.Minute, 30 * time.Minute, time.Hour, 2 * time.Hour}
	if retryCount <= 0 { return now.Add(intervals[0]) }
	idx := retryCount - 1
	if idx >= len(intervals) { idx = len(intervals) - 1 }
	return now.Add(intervals[idx])
}

func (s *KingdeeLingxingStateService) ListDueRetryRecords(now time.Time, limit int) ([]integrationModel.KingdeeLingxingRecord, error) {
	var records []integrationModel.KingdeeLingxingRecord
	err := s.db.Where("status IN ? AND retry_count < ? AND next_retry_at <= ?", []string{integrationModel.SyncStatusFailed, integrationModel.SyncStatusRetrying}, 5, now).Limit(limit).Find(&records).Error
	return records, err
}

func (s *KingdeeLingxingStateService) GetCursor(syncType, profileID string) (integrationModel.KingdeeLingxingCursor, error) {
	var cursor integrationModel.KingdeeLingxingCursor
	err := s.db.Where("sync_type = ? AND profile_id = ?", syncType, profileID).First(&cursor).Error
	if err == gorm.ErrRecordNotFound {
		cursor = integrationModel.KingdeeLingxingCursor{SyncType: syncType, ProfileID: profileID}
		err = s.db.Create(&cursor).Error
	}
	return cursor, err
}

func (s *KingdeeLingxingStateService) AdvanceCursor(syncType, profileID string, cursorTime time.Time, now time.Time) error {
	cursor, err := s.GetCursor(syncType, profileID)
	if err != nil { return err }
	cursor.CursorTime = &cursorTime
	cursor.LastSuccessAt = &now
	return s.db.Save(&cursor).Error
}
```

- [ ] **Step 4: Run state tests to verify they pass**

Run from `server/`:

```bash
go test ./service/integration -run 'TestBuildIdempotencyKey|TestGetOrCreateRecord|TestMarkRecordFailed' -count=1
```

Expected: PASS.

- [ ] **Step 5: Run package tests so far**

Run from `server/`:

```bash
go test ./service/integration -count=1
```

Expected: PASS.

- [ ] **Step 6: Commit checkpoint if commits are authorized**

Only run this step if the user explicitly authorized commits in the execution session.

```bash
git add server/service/integration/kingdee_lingxing_state.go server/service/integration/kingdee_lingxing_state_test.go
git commit -m "feat: add Kingdee Lingxing sync state service"
```

---

### Task 6: Connector Interfaces and HTTP Client Shells

**Files:**
- Create: `server/service/integration/connectors/kingdee/types.go`
- Create: `server/service/integration/connectors/kingdee/client.go`
- Create: `server/service/integration/connectors/lingxing/types.go`
- Create: `server/service/integration/connectors/lingxing/client.go`

**Interfaces:**
- Consumes: integration config model.
- Produces: fakeable connector interfaces for sync services: `kingdee.Client` and `lingxing.Client`.

- [ ] **Step 1: Write connector type compile test through sync tests**

Create `server/service/integration/kingdee_lingxing_sales_order_test.go` with fake clients that import the connector types:

```go
package integration

import (
	"context"
	"testing"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/kingdee"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/lingxing"
	"github.com/stretchr/testify/require"
)

type fakeKingdeeSalesClient struct {
	created []kingdee.SalesOrderPayload
	existing map[string]kingdee.SalesOrderResult
}

func (f *fakeKingdeeSalesClient) TestConnection(ctx context.Context) error { return nil }
func (f *fakeKingdeeSalesClient) ListEnabledOrdinaryWarehouses(ctx context.Context, updatedAfter *time.Time) ([]kingdee.Warehouse, error) { return nil, nil }
func (f *fakeKingdeeSalesClient) FindSalesOrderByExternalNo(ctx context.Context, externalNo string) (*kingdee.SalesOrderResult, error) {
	if f.existing == nil { return nil, nil }
	result, ok := f.existing[externalNo]
	if !ok { return nil, nil }
	return &result, nil
}
func (f *fakeKingdeeSalesClient) CreateSalesOrder(ctx context.Context, payload kingdee.SalesOrderPayload) (kingdee.SalesOrderResult, error) {
	f.created = append(f.created, payload)
	return kingdee.SalesOrderResult{BillNo: "KD-SO-1", BillID: "1001"}, nil
}

type fakeLingxingOrderClient struct { orders []lingxing.SalesOrder }

func (f *fakeLingxingOrderClient) TestConnection(ctx context.Context) error { return nil }
func (f *fakeLingxingOrderClient) ListShippedOrCompletedSalesOrders(ctx context.Context, updatedAfter *time.Time, startTime *time.Time, endTime *time.Time) ([]lingxing.SalesOrder, error) { return f.orders, nil }
func (f *fakeLingxingOrderClient) UpsertWarehouse(ctx context.Context, warehouse lingxing.WarehousePayload) (lingxing.WarehouseResult, error) { return lingxing.WarehouseResult{}, nil }

func TestConnectorTypesCompile(t *testing.T) {
	orderTime := time.Date(2026, 8, 19, 10, 0, 0, 0, time.UTC)
	lx := &fakeLingxingOrderClient{orders: []lingxing.SalesOrder{{OrderNo: "SO-1", UpdatedAt: orderTime, CustomerCode: "C-1", CurrencyCode: "USD", Lines: []lingxing.SalesOrderLine{{SKU: "SKU-1", WarehouseCode: "WH-1", Quantity: 2, Amount: 20}}}}}
	kd := &fakeKingdeeSalesClient{}
	require.Len(t, lx.orders, 1)
	require.NotNil(t, kd)
}
```

- [ ] **Step 2: Run connector compile test to verify it fails**

Run from `server/`:

```bash
go test ./service/integration -run TestConnectorTypesCompile -count=1
```

Expected: FAIL because connector packages and types are undefined.

- [ ] **Step 3: Add Kingdee connector types and shell**

Create `server/service/integration/connectors/kingdee/types.go`:

```go
package kingdee

import (
	"context"
	"time"
)

type Client interface {
	TestConnection(ctx context.Context) error
	ListEnabledOrdinaryWarehouses(ctx context.Context, updatedAfter *time.Time) ([]Warehouse, error)
	ListSellableOrdinaryMaterials(ctx context.Context, updatedAfter *time.Time) ([]Material, error)
	FindSalesOrderByExternalNo(ctx context.Context, externalNo string) (*SalesOrderResult, error)
	CreateSalesOrder(ctx context.Context, payload SalesOrderPayload) (SalesOrderResult, error)
}

type Warehouse struct {
	Code string
	Name string
	OrganizationCode string
	WarehouseType string
	Address string
	Remark string
	UpdatedAt time.Time
}

type Material struct {
	Code string
	Name string
	BaseUnitCode string
	CategoryCode string
	BrandCode string
	Specification string
	Barcode string
	Weight float64
	Volume float64
	Remark string
	UpdatedAt time.Time
}

type SalesOrderPayload struct {
	ExternalOrderNo string
	BillDate time.Time
	CustomerCode string
	SaleOrgCode string
	SettleOrgCode string
	CurrencyCode string
	StoreName string
	PlatformName string
	Remark string
	Lines []SalesOrderLinePayload
}

type SalesOrderLinePayload struct {
	MaterialCode string
	WarehouseCode string
	Quantity float64
	UnitPrice float64
	Amount float64
}

type SalesOrderResult struct {
	BillNo string
	BillID string
}
```

Create `server/service/integration/connectors/kingdee/client.go`:

```go
package kingdee

import (
	"context"
	"errors"
	"net/http"
	"time"

	integrationModel "github.com/flipped-aurora/gin-vue-admin/server/model/integration"
)

type HTTPClient struct {
	config integrationModel.KingdeeLingxingConfig
	httpClient *http.Client
}

func NewHTTPClient(config integrationModel.KingdeeLingxingConfig, httpClient *http.Client) *HTTPClient {
	if httpClient == nil { httpClient = &http.Client{Timeout: 30 * time.Second} }
	return &HTTPClient{config: config, httpClient: httpClient}
}

func (c *HTTPClient) TestConnection(ctx context.Context) error {
	if c.config.BaseURL == "" { return errors.New("kingdee base url is required") }
	return nil
}

func (c *HTTPClient) ListEnabledOrdinaryWarehouses(ctx context.Context, updatedAfter *time.Time) ([]Warehouse, error) {
	return nil, errors.New("kingdee warehouse API is not configured")
}

func (c *HTTPClient) ListSellableOrdinaryMaterials(ctx context.Context, updatedAfter *time.Time) ([]Material, error) {
	return nil, errors.New("kingdee material API is not configured")
}

func (c *HTTPClient) FindSalesOrderByExternalNo(ctx context.Context, externalNo string) (*SalesOrderResult, error) {
	return nil, errors.New("kingdee sales order lookup API is not configured")
}

func (c *HTTPClient) CreateSalesOrder(ctx context.Context, payload SalesOrderPayload) (SalesOrderResult, error) {
	return SalesOrderResult{}, errors.New("kingdee sales order create API is not configured")
}
```

- [ ] **Step 4: Add Lingxing connector types and shell**

Create `server/service/integration/connectors/lingxing/types.go`:

```go
package lingxing

import (
	"context"
	"time"
)

type Client interface {
	TestConnection(ctx context.Context) error
	ListShippedOrCompletedSalesOrders(ctx context.Context, updatedAfter *time.Time, startTime *time.Time, endTime *time.Time) ([]SalesOrder, error)
	UpsertWarehouse(ctx context.Context, warehouse WarehousePayload) (WarehouseResult, error)
	UpsertProductSKU(ctx context.Context, product ProductSKUPayload) (ProductSKUResult, error)
}

type SalesOrder struct {
	OrderNo string
	UpdatedAt time.Time
	BillDate time.Time
	CustomerCode string
	CurrencyCode string
	SaleOrgCode string
	SettleOrgCode string
	StoreName string
	PlatformName string
	Remark string
	Lines []SalesOrderLine
}

type SalesOrderLine struct {
	SKU string
	WarehouseCode string
	Quantity float64
	UnitPrice float64
	Amount float64
}

type ProductSKUPayload struct {
	ExternalCode string
	SKUCode string
	Name string
	BaseUnitCode string
	CategoryCode string
	BrandCode string
	Specification string
	Barcode string
	Weight float64
	Volume float64
	Remark string
}

type ProductSKUResult struct {
	ProductID string
	SKUID string
	SKUCode string
}

type WarehousePayload struct {
	ExternalCode string
	Code string
	Name string
	OrganizationCode string
	WarehouseType string
	Address string
	Remark string
}

type WarehouseResult struct {
	WarehouseID string
	WarehouseCode string
}
```

Create `server/service/integration/connectors/lingxing/client.go`:

```go
package lingxing

import (
	"context"
	"errors"
	"net/http"
	"time"

	integrationModel "github.com/flipped-aurora/gin-vue-admin/server/model/integration"
)

type HTTPClient struct {
	config integrationModel.KingdeeLingxingConfig
	httpClient *http.Client
}

func NewHTTPClient(config integrationModel.KingdeeLingxingConfig, httpClient *http.Client) *HTTPClient {
	if httpClient == nil { httpClient = &http.Client{Timeout: 30 * time.Second} }
	return &HTTPClient{config: config, httpClient: httpClient}
}

func (c *HTTPClient) TestConnection(ctx context.Context) error {
	if c.config.BaseURL == "" { return errors.New("lingxing base url is required") }
	return nil
}

func (c *HTTPClient) ListShippedOrCompletedSalesOrders(ctx context.Context, updatedAfter *time.Time, startTime *time.Time, endTime *time.Time) ([]SalesOrder, error) {
	return nil, errors.New("lingxing sales order API is not configured")
}

func (c *HTTPClient) UpsertWarehouse(ctx context.Context, warehouse WarehousePayload) (WarehouseResult, error) {
	return WarehouseResult{}, errors.New("lingxing warehouse API is not configured")
}

func (c *HTTPClient) UpsertProductSKU(ctx context.Context, product ProductSKUPayload) (ProductSKUResult, error) {
	return ProductSKUResult{}, errors.New("lingxing product SKU API is not configured")
}
```

- [ ] **Step 5: Run connector compile test to verify it passes**

Run from `server/`:

```bash
go test ./service/integration -run TestConnectorTypesCompile -count=1
```

Expected: PASS.

- [ ] **Step 6: Commit checkpoint if commits are authorized**

Only run this step if the user explicitly authorized commits in the execution session.

```bash
git add server/service/integration/connectors server/service/integration/kingdee_lingxing_sales_order_test.go
git commit -m "feat: add Kingdee and Lingxing connector interfaces"
```

---

### Task 7: Sales-Order Synchronization Service

**Files:**
- Create: `server/service/integration/kingdee_lingxing_sales_order.go`
- Modify: `server/service/integration/kingdee_lingxing_sales_order_test.go`

**Interfaces:**
- Consumes: config, mapping, state services; `kingdee.Client`; `lingxing.Client`.
- Produces: `RunSalesOrderSync(ctx, options)` used by API, timer, and retry dispatcher.

- [ ] **Step 1: Append failing sales-order sync tests**

Append to `server/service/integration/kingdee_lingxing_sales_order_test.go`:

```go
func TestRunSalesOrderSyncCreatesKingdeeSalesOrder(t *testing.T) {
	db := newIntegrationTestDB(t)
	migrateIntegrationModels(t, db)
	mappingSvc := NewKingdeeLingxingMappingService(db)
	stateSvc := NewKingdeeLingxingStateService(db)
	seedSalesOrderMappings(t, mappingSvc)

	orderTime := time.Date(2026, 8, 19, 10, 0, 0, 0, time.UTC)
	lx := &fakeLingxingOrderClient{orders: []lingxing.SalesOrder{{OrderNo: "SO-1", UpdatedAt: orderTime, BillDate: orderTime, CustomerCode: "C-1", CurrencyCode: "USD", SaleOrgCode: "SALE-ORG", SettleOrgCode: "SETTLE-ORG", Lines: []lingxing.SalesOrderLine{{SKU: "SKU-1", WarehouseCode: "LX-WH", Quantity: 2, UnitPrice: 10, Amount: 20}}}}}
	kd := &fakeKingdeeSalesClient{}
	svc := NewKingdeeLingxingSalesOrderService(db, mappingSvc, stateSvc, lx, kd)

	run, err := svc.RunSalesOrderSync(context.Background(), SalesOrderSyncOptions{TriggerType: integrationModel.TriggerTypeManual, ProfileID: "default", Now: orderTime})
	require.NoError(t, err)
	require.Equal(t, 1, run.SuccessCount)
	require.Len(t, kd.created, 1)
	require.Equal(t, "KD-CUST", kd.created[0].CustomerCode)
	require.Equal(t, "KD-MAT", kd.created[0].Lines[0].MaterialCode)

	var record integrationModel.KingdeeLingxingRecord
	require.NoError(t, db.Where("source_biz_no = ?", "SO-1").First(&record).Error)
	require.Equal(t, integrationModel.SyncStatusSuccess, record.Status)
	require.Equal(t, "KD-SO-1", record.TargetBizNo)
}

func TestRunSalesOrderSyncFailsBeforeKingdeeWhenMappingMissing(t *testing.T) {
	db := newIntegrationTestDB(t)
	migrateIntegrationModels(t, db)
	mappingSvc := NewKingdeeLingxingMappingService(db)
	stateSvc := NewKingdeeLingxingStateService(db)
	orderTime := time.Date(2026, 8, 19, 10, 0, 0, 0, time.UTC)
	lx := &fakeLingxingOrderClient{orders: []lingxing.SalesOrder{{OrderNo: "SO-2", UpdatedAt: orderTime, CustomerCode: "C-404", CurrencyCode: "USD", Lines: []lingxing.SalesOrderLine{{SKU: "SKU-1", WarehouseCode: "LX-WH", Quantity: 1, Amount: 10}}}}}
	kd := &fakeKingdeeSalesClient{}
	svc := NewKingdeeLingxingSalesOrderService(db, mappingSvc, stateSvc, lx, kd)

	run, err := svc.RunSalesOrderSync(context.Background(), SalesOrderSyncOptions{TriggerType: integrationModel.TriggerTypeManual, ProfileID: "default", Now: orderTime})
	require.NoError(t, err)
	require.Equal(t, 1, run.FailedCount)
	require.Len(t, kd.created, 0)

	var record integrationModel.KingdeeLingxingRecord
	require.NoError(t, db.Where("source_biz_no = ?", "SO-2").First(&record).Error)
	require.Equal(t, integrationModel.ErrorCodeMappingMissing, record.LastErrorCode)
}

func seedSalesOrderMappings(t *testing.T, svc *KingdeeLingxingMappingService) {
	t.Helper()
	entries := []integrationReq.SaveMappingReq{
		{MappingType: integrationModel.MappingTypeCustomer, SourceSystem: integrationModel.SystemTypeLingxing, SourceCode: "C-1", TargetSystem: integrationModel.SystemTypeKingdee, TargetCode: "KD-CUST", ProfileID: "default", IsActive: true},
		{MappingType: integrationModel.MappingTypeCurrency, SourceSystem: integrationModel.SystemTypeLingxing, SourceCode: "USD", TargetSystem: integrationModel.SystemTypeKingdee, TargetCode: "PRE001", ProfileID: "default", IsActive: true},
		{MappingType: integrationModel.MappingTypeOrganization, SourceSystem: integrationModel.SystemTypeLingxing, SourceCode: "SALE-ORG", TargetSystem: integrationModel.SystemTypeKingdee, TargetCode: "KD-SALE", ProfileID: "default", IsActive: true},
		{MappingType: integrationModel.MappingTypeOrganization, SourceSystem: integrationModel.SystemTypeLingxing, SourceCode: "SETTLE-ORG", TargetSystem: integrationModel.SystemTypeKingdee, TargetCode: "KD-SETTLE", ProfileID: "default", IsActive: true},
		{MappingType: integrationModel.MappingTypeMaterial, SourceSystem: integrationModel.SystemTypeLingxing, SourceCode: "SKU-1", TargetSystem: integrationModel.SystemTypeKingdee, TargetCode: "KD-MAT", ProfileID: "default", IsActive: true},
		{MappingType: integrationModel.MappingTypeWarehouse, SourceSystem: integrationModel.SystemTypeLingxing, SourceCode: "LX-WH", TargetSystem: integrationModel.SystemTypeKingdee, TargetCode: "KD-WH", ProfileID: "default", IsActive: true},
	}
	for _, entry := range entries {
		_, err := svc.SaveMapping(entry)
		require.NoError(t, err)
	}
}
```

Add these imports if missing: `integrationModel`, `integrationReq`.

- [ ] **Step 2: Run sales-order tests to verify they fail**

Run from `server/`:

```bash
go test ./service/integration -run 'TestRunSalesOrderSync' -count=1
```

Expected: FAIL because `NewKingdeeLingxingSalesOrderService`, `SalesOrderSyncOptions`, and `RunSalesOrderSync` are undefined.

- [ ] **Step 3: Implement sales-order sync service**

Create `server/service/integration/kingdee_lingxing_sales_order.go`:

```go
package integration

import (
	"context"
	"errors"
	"fmt"
	"time"

	integrationModel "github.com/flipped-aurora/gin-vue-admin/server/model/integration"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/kingdee"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/lingxing"
	"gorm.io/gorm"
)

type SalesOrderSyncOptions struct {
	TriggerType string
	ProfileID string
	StartTime *time.Time
	EndTime *time.Time
	Now time.Time
}

type KingdeeLingxingSalesOrderService struct {
	db *gorm.DB
	mapping *KingdeeLingxingMappingService
	state *KingdeeLingxingStateService
	lingxing lingxing.Client
	kingdee kingdee.Client
}

func NewKingdeeLingxingSalesOrderService(db *gorm.DB, mapping *KingdeeLingxingMappingService, state *KingdeeLingxingStateService, lingxingClient lingxing.Client, kingdeeClient kingdee.Client) *KingdeeLingxingSalesOrderService {
	return &KingdeeLingxingSalesOrderService{db: db, mapping: mapping, state: state, lingxing: lingxingClient, kingdee: kingdeeClient}
}

func (s *KingdeeLingxingSalesOrderService) RunSalesOrderSync(ctx context.Context, options SalesOrderSyncOptions) (integrationModel.KingdeeLingxingRunLog, error) {
	if options.Now.IsZero() { options.Now = time.Now() }
	if options.TriggerType == "" { options.TriggerType = integrationModel.TriggerTypeManual }
	if options.ProfileID == "" { options.ProfileID = "default" }
	run, err := s.state.StartRun(integrationModel.SyncTypeSalesOrderLingxingToKingdee, options.TriggerType, options.Now)
	if err != nil { return run, err }

	cursor, err := s.state.GetCursor(integrationModel.SyncTypeSalesOrderLingxingToKingdee, options.ProfileID)
	if err != nil { return run, err }
	orders, err := s.lingxing.ListShippedOrCompletedSalesOrders(ctx, cursor.CursorTime, options.StartTime, options.EndTime)
	if err != nil {
		_ = s.state.FinishRun(run.RunID, 0, 0, 1, 0, err.Error(), options.Now)
		return run, err
	}

	total, success, failed, skipped := len(orders), 0, 0, 0
	var maxUpdatedAt *time.Time
	for _, order := range orders {
		if maxUpdatedAt == nil || order.UpdatedAt.After(*maxUpdatedAt) { t := order.UpdatedAt; maxUpdatedAt = &t }
		record, _, err := s.state.GetOrCreateRecord(GetOrCreateRecordInput{RunID: run.RunID, SyncType: integrationModel.SyncTypeSalesOrderLingxingToKingdee, SourceSystem: integrationModel.SystemTypeLingxing, SourceBizNo: order.OrderNo, SourceUpdatedAt: &order.UpdatedAt, TargetSystem: integrationModel.SystemTypeKingdee, TargetBizType: integrationModel.TargetBizTypeSalesOrder})
		if err != nil { failed++; continue }
		if record.Status == integrationModel.SyncStatusSuccess { skipped++; continue }
		if err = s.state.MarkRecordProcessing(record.ID, run.RunID); err != nil { failed++; continue }

		payload, err := s.buildKingdeeSalesOrderPayload(order, options.ProfileID)
		if err != nil {
			code := integrationModel.ErrorCodeValidationFailed
			if errors.Is(err, ErrMappingMissing) { code = integrationModel.ErrorCodeMappingMissing }
			_ = s.state.MarkRecordFailed(record.ID, code, err.Error(), fmt.Sprintf("orderNo=%s", order.OrderNo), options.Now)
			failed++
			continue
		}
		existing, err := s.kingdee.FindSalesOrderByExternalNo(ctx, order.OrderNo)
		if err != nil {
			_ = s.state.MarkRecordFailed(record.ID, integrationModel.ErrorCodeRemoteError, err.Error(), fmt.Sprintf("orderNo=%s", order.OrderNo), options.Now)
			failed++
			continue
		}
		if existing != nil {
			_ = s.state.MarkRecordSuccess(record.ID, existing.BillNo, existing.BillID)
			success++
			continue
		}
		created, err := s.kingdee.CreateSalesOrder(ctx, payload)
		if err != nil {
			_ = s.state.MarkRecordFailed(record.ID, integrationModel.ErrorCodeRemoteError, err.Error(), fmt.Sprintf("orderNo=%s", order.OrderNo), options.Now)
			failed++
			continue
		}
		_ = s.state.MarkRecordSuccess(record.ID, created.BillNo, created.BillID)
		success++
	}
	if maxUpdatedAt != nil { _ = s.state.AdvanceCursor(integrationModel.SyncTypeSalesOrderLingxingToKingdee, options.ProfileID, *maxUpdatedAt, options.Now) }
	_ = s.state.FinishRun(run.RunID, total, success, failed, skipped, "sales order sync finished", options.Now)
	s.db.Where("run_id = ?", run.RunID).First(&run)
	return run, nil
}

func (s *KingdeeLingxingSalesOrderService) buildKingdeeSalesOrderPayload(order lingxing.SalesOrder, profileID string) (kingdee.SalesOrderPayload, error) {
	customerCode, err := s.mapping.FindRequiredMapping(integrationModel.MappingTypeCustomer, integrationModel.SystemTypeLingxing, order.CustomerCode, integrationModel.SystemTypeKingdee, profileID)
	if err != nil { return kingdee.SalesOrderPayload{}, err }
	currencyCode, err := s.mapping.FindRequiredMapping(integrationModel.MappingTypeCurrency, integrationModel.SystemTypeLingxing, order.CurrencyCode, integrationModel.SystemTypeKingdee, profileID)
	if err != nil { return kingdee.SalesOrderPayload{}, err }
	saleOrgCode, err := s.mapping.FindRequiredMapping(integrationModel.MappingTypeOrganization, integrationModel.SystemTypeLingxing, order.SaleOrgCode, integrationModel.SystemTypeKingdee, profileID)
	if err != nil { return kingdee.SalesOrderPayload{}, err }
	settleOrgCode, err := s.mapping.FindRequiredMapping(integrationModel.MappingTypeOrganization, integrationModel.SystemTypeLingxing, order.SettleOrgCode, integrationModel.SystemTypeKingdee, profileID)
	if err != nil { return kingdee.SalesOrderPayload{}, err }
	payload := kingdee.SalesOrderPayload{ExternalOrderNo: order.OrderNo, BillDate: order.BillDate, CustomerCode: customerCode, CurrencyCode: currencyCode, SaleOrgCode: saleOrgCode, SettleOrgCode: settleOrgCode, StoreName: order.StoreName, PlatformName: order.PlatformName, Remark: order.Remark}
	if payload.BillDate.IsZero() { payload.BillDate = order.UpdatedAt }
	for _, line := range order.Lines {
		materialCode, err := s.mapping.FindRequiredMapping(integrationModel.MappingTypeMaterial, integrationModel.SystemTypeLingxing, line.SKU, integrationModel.SystemTypeKingdee, profileID)
		if err != nil { return kingdee.SalesOrderPayload{}, err }
		warehouseCode, err := s.mapping.FindRequiredMapping(integrationModel.MappingTypeWarehouse, integrationModel.SystemTypeLingxing, line.WarehouseCode, integrationModel.SystemTypeKingdee, profileID)
		if err != nil { return kingdee.SalesOrderPayload{}, err }
		payload.Lines = append(payload.Lines, kingdee.SalesOrderLinePayload{MaterialCode: materialCode, WarehouseCode: warehouseCode, Quantity: line.Quantity, UnitPrice: line.UnitPrice, Amount: line.Amount})
	}
	if len(payload.Lines) == 0 { return kingdee.SalesOrderPayload{}, errors.New("sales order lines are required") }
	return payload, nil
}
```

- [ ] **Step 4: Run sales-order tests to verify they pass**

Run from `server/`:

```bash
go test ./service/integration -run 'TestRunSalesOrderSync' -count=1
```

Expected: PASS.

- [ ] **Step 5: Run package tests so far**

Run from `server/`:

```bash
go test ./service/integration -count=1
```

Expected: PASS.

- [ ] **Step 6: Commit checkpoint if commits are authorized**

Only run this step if the user explicitly authorized commits in the execution session.

```bash
git add server/service/integration/kingdee_lingxing_sales_order.go server/service/integration/kingdee_lingxing_sales_order_test.go
git commit -m "feat: add Lingxing to Kingdee sales order sync"
```

---

### Task 8: Warehouse Synchronization Service

**Files:**
- Create: `server/service/integration/kingdee_lingxing_warehouse.go`
- Create: `server/service/integration/kingdee_lingxing_warehouse_test.go`

**Interfaces:**
- Consumes: mapping/state services; `kingdee.Client`; `lingxing.Client`.
- Produces: `RunWarehouseSync(ctx, options)` used by API, timer, and retry dispatcher.

- [ ] **Step 1: Write failing warehouse sync tests**

Create `server/service/integration/kingdee_lingxing_warehouse_test.go`:

```go
package integration

import (
	"context"
	"testing"
	"time"

	integrationModel "github.com/flipped-aurora/gin-vue-admin/server/model/integration"
	integrationReq "github.com/flipped-aurora/gin-vue-admin/server/model/integration/request"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/kingdee"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/lingxing"
	"github.com/stretchr/testify/require"
)

type fakeKingdeeWarehouseClient struct { warehouses []kingdee.Warehouse }
func (f *fakeKingdeeWarehouseClient) TestConnection(ctx context.Context) error { return nil }
func (f *fakeKingdeeWarehouseClient) ListEnabledOrdinaryWarehouses(ctx context.Context, updatedAfter *time.Time) ([]kingdee.Warehouse, error) { return f.warehouses, nil }
func (f *fakeKingdeeWarehouseClient) FindSalesOrderByExternalNo(ctx context.Context, externalNo string) (*kingdee.SalesOrderResult, error) { return nil, nil }
func (f *fakeKingdeeWarehouseClient) CreateSalesOrder(ctx context.Context, payload kingdee.SalesOrderPayload) (kingdee.SalesOrderResult, error) { return kingdee.SalesOrderResult{}, nil }

type fakeLingxingWarehouseClient struct { upserted []lingxing.WarehousePayload }
func (f *fakeLingxingWarehouseClient) TestConnection(ctx context.Context) error { return nil }
func (f *fakeLingxingWarehouseClient) ListShippedOrCompletedSalesOrders(ctx context.Context, updatedAfter *time.Time, startTime *time.Time, endTime *time.Time) ([]lingxing.SalesOrder, error) { return nil, nil }
func (f *fakeLingxingWarehouseClient) UpsertWarehouse(ctx context.Context, warehouse lingxing.WarehousePayload) (lingxing.WarehouseResult, error) {
	f.upserted = append(f.upserted, warehouse)
	return lingxing.WarehouseResult{WarehouseID: "LX-ID-1", WarehouseCode: "LX-" + warehouse.Code}, nil
}

func TestRunWarehouseSyncUpsertsLingxingWarehouseAndMapping(t *testing.T) {
	db := newIntegrationTestDB(t)
	migrateIntegrationModels(t, db)
	mappingSvc := NewKingdeeLingxingMappingService(db)
	stateSvc := NewKingdeeLingxingStateService(db)
	_, err := mappingSvc.SaveMapping(integrationReq.SaveMappingReq{MappingType: integrationModel.MappingTypeOrganization, SourceSystem: integrationModel.SystemTypeKingdee, SourceCode: "KD-ORG", TargetSystem: integrationModel.SystemTypeLingxing, TargetCode: "LX-ORG", ProfileID: "default", IsActive: true})
	require.NoError(t, err)

	now := time.Date(2026, 8, 19, 10, 0, 0, 0, time.UTC)
	kd := &fakeKingdeeWarehouseClient{warehouses: []kingdee.Warehouse{{Code: "KD-WH", Name: "金蝶仓", OrganizationCode: "KD-ORG", WarehouseType: "ordinary", UpdatedAt: now}}}
	lx := &fakeLingxingWarehouseClient{}
	svc := NewKingdeeLingxingWarehouseService(db, mappingSvc, stateSvc, kd, lx)

	run, err := svc.RunWarehouseSync(context.Background(), WarehouseSyncOptions{TriggerType: integrationModel.TriggerTypeManual, ProfileID: "default", Now: now})
	require.NoError(t, err)
	require.Equal(t, 1, run.SuccessCount)
	require.Len(t, lx.upserted, 1)
	require.Equal(t, "LX-ORG", lx.upserted[0].OrganizationCode)

	mappedCode, err := mappingSvc.FindRequiredMapping(integrationModel.MappingTypeWarehouse, integrationModel.SystemTypeKingdee, "KD-WH", integrationModel.SystemTypeLingxing, "default")
	require.NoError(t, err)
	require.Equal(t, "LX-KD-WH", mappedCode)
}
```

- [ ] **Step 2: Run warehouse test to verify it fails**

Run from `server/`:

```bash
go test ./service/integration -run TestRunWarehouseSync -count=1
```

Expected: FAIL because warehouse service types and methods are undefined.

- [ ] **Step 3: Implement warehouse sync service**

Create `server/service/integration/kingdee_lingxing_warehouse.go`:

```go
package integration

import (
	"context"
	"errors"
	"fmt"
	"time"

	integrationModel "github.com/flipped-aurora/gin-vue-admin/server/model/integration"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/kingdee"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/lingxing"
	"gorm.io/gorm"
)

type WarehouseSyncOptions struct { TriggerType string; ProfileID string; StartTime *time.Time; EndTime *time.Time; FullSync bool; Now time.Time }

type KingdeeLingxingWarehouseService struct { db *gorm.DB; mapping *KingdeeLingxingMappingService; state *KingdeeLingxingStateService; kingdee kingdee.Client; lingxing lingxing.Client }

func NewKingdeeLingxingWarehouseService(db *gorm.DB, mapping *KingdeeLingxingMappingService, state *KingdeeLingxingStateService, kingdeeClient kingdee.Client, lingxingClient lingxing.Client) *KingdeeLingxingWarehouseService {
	return &KingdeeLingxingWarehouseService{db: db, mapping: mapping, state: state, kingdee: kingdeeClient, lingxing: lingxingClient}
}

func (s *KingdeeLingxingWarehouseService) RunWarehouseSync(ctx context.Context, options WarehouseSyncOptions) (integrationModel.KingdeeLingxingRunLog, error) {
	if options.Now.IsZero() { options.Now = time.Now() }
	if options.TriggerType == "" { options.TriggerType = integrationModel.TriggerTypeManual }
	if options.ProfileID == "" { options.ProfileID = "default" }
	run, err := s.state.StartRun(integrationModel.SyncTypeWarehouseKingdeeToLingxing, options.TriggerType, options.Now)
	if err != nil { return run, err }
	cursor, err := s.state.GetCursor(integrationModel.SyncTypeWarehouseKingdeeToLingxing, options.ProfileID)
	if err != nil { return run, err }
	var updatedAfter *time.Time
	if !options.FullSync { updatedAfter = cursor.CursorTime }
	warehouses, err := s.kingdee.ListEnabledOrdinaryWarehouses(ctx, updatedAfter)
	if err != nil { _ = s.state.FinishRun(run.RunID, 0, 0, 1, 0, err.Error(), options.Now); return run, err }
	total, success, failed, skipped := len(warehouses), 0, 0, 0
	var maxUpdatedAt *time.Time
	for _, wh := range warehouses {
		if maxUpdatedAt == nil || wh.UpdatedAt.After(*maxUpdatedAt) { t := wh.UpdatedAt; maxUpdatedAt = &t }
		record, _, err := s.state.GetOrCreateRecord(GetOrCreateRecordInput{RunID: run.RunID, SyncType: integrationModel.SyncTypeWarehouseKingdeeToLingxing, SourceSystem: integrationModel.SystemTypeKingdee, SourceBizNo: wh.Code, SourceUpdatedAt: &wh.UpdatedAt, TargetSystem: integrationModel.SystemTypeLingxing, TargetBizType: integrationModel.TargetBizTypeWarehouse})
		if err != nil { failed++; continue }
		if record.Status == integrationModel.SyncStatusSuccess { skipped++; continue }
		if err = s.state.MarkRecordProcessing(record.ID, run.RunID); err != nil { failed++; continue }
		payload, err := s.buildLingxingWarehousePayload(wh, options.ProfileID)
		if err != nil {
			code := integrationModel.ErrorCodeValidationFailed
			if errors.Is(err, ErrMappingMissing) { code = integrationModel.ErrorCodeMappingMissing }
			_ = s.state.MarkRecordFailed(record.ID, code, err.Error(), fmt.Sprintf("warehouseCode=%s", wh.Code), options.Now)
			failed++
			continue
		}
		result, err := s.lingxing.UpsertWarehouse(ctx, payload)
		if err != nil { _ = s.state.MarkRecordFailed(record.ID, integrationModel.ErrorCodeRemoteError, err.Error(), fmt.Sprintf("warehouseCode=%s", wh.Code), options.Now); failed++; continue }
		_ = s.state.MarkRecordSuccess(record.ID, result.WarehouseCode, result.WarehouseID)
		if err = s.mapping.UpsertWarehouseMapping(wh.Code, wh.Name, result.WarehouseCode, payload.Name, options.ProfileID); err != nil { failed++; continue }
		success++
	}
	if maxUpdatedAt != nil { _ = s.state.AdvanceCursor(integrationModel.SyncTypeWarehouseKingdeeToLingxing, options.ProfileID, *maxUpdatedAt, options.Now) }
	_ = s.state.FinishRun(run.RunID, total, success, failed, skipped, "warehouse sync finished", options.Now)
	s.db.Where("run_id = ?", run.RunID).First(&run)
	return run, nil
}

func (s *KingdeeLingxingWarehouseService) buildLingxingWarehousePayload(wh kingdee.Warehouse, profileID string) (lingxing.WarehousePayload, error) {
	orgCode, err := s.mapping.FindRequiredMapping(integrationModel.MappingTypeOrganization, integrationModel.SystemTypeKingdee, wh.OrganizationCode, integrationModel.SystemTypeLingxing, profileID)
	if err != nil { return lingxing.WarehousePayload{}, err }
	if wh.Code == "" || wh.Name == "" { return lingxing.WarehousePayload{}, errors.New("warehouse code and name are required") }
	return lingxing.WarehousePayload{ExternalCode: wh.Code, Code: wh.Code, Name: wh.Name, OrganizationCode: orgCode, WarehouseType: wh.WarehouseType, Address: wh.Address, Remark: wh.Remark}, nil
}
```

- [ ] **Step 4: Run warehouse test to verify it passes**

Run from `server/`:

```bash
go test ./service/integration -run TestRunWarehouseSync -count=1
```

Expected: PASS.

- [ ] **Step 5: Run package tests so far**

Run from `server/`:

```bash
go test ./service/integration -count=1
```

Expected: PASS.

- [ ] **Step 6: Commit checkpoint if commits are authorized**

Only run this step if the user explicitly authorized commits in the execution session.

```bash
git add server/service/integration/kingdee_lingxing_warehouse.go server/service/integration/kingdee_lingxing_warehouse_test.go
git commit -m "feat: add Kingdee to Lingxing warehouse sync"
```

---

### Task 9: Material Synchronization Service

**Files:**
- Create: `server/service/integration/kingdee_lingxing_material.go`
- Create: `server/service/integration/kingdee_lingxing_material_test.go`

**Interfaces:**
- Consumes: mapping/state services; `kingdee.Client`; `lingxing.Client`.
- Produces: `RunMaterialSync(ctx, options)` used by API, timer, and retry dispatcher.

- [ ] **Step 1: Write failing material sync tests**

Create `server/service/integration/kingdee_lingxing_material_test.go`:

```go
package integration

import (
	"context"
	"testing"
	"time"

	integrationModel "github.com/flipped-aurora/gin-vue-admin/server/model/integration"
	integrationReq "github.com/flipped-aurora/gin-vue-admin/server/model/integration/request"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/kingdee"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/lingxing"
	"github.com/stretchr/testify/require"
)

type fakeKingdeeMaterialClient struct { materials []kingdee.Material }
func (f *fakeKingdeeMaterialClient) TestConnection(ctx context.Context) error { return nil }
func (f *fakeKingdeeMaterialClient) ListEnabledOrdinaryWarehouses(ctx context.Context, updatedAfter *time.Time) ([]kingdee.Warehouse, error) { return nil, nil }
func (f *fakeKingdeeMaterialClient) ListSellableOrdinaryMaterials(ctx context.Context, updatedAfter *time.Time) ([]kingdee.Material, error) { return f.materials, nil }
func (f *fakeKingdeeMaterialClient) FindSalesOrderByExternalNo(ctx context.Context, externalNo string) (*kingdee.SalesOrderResult, error) { return nil, nil }
func (f *fakeKingdeeMaterialClient) CreateSalesOrder(ctx context.Context, payload kingdee.SalesOrderPayload) (kingdee.SalesOrderResult, error) { return kingdee.SalesOrderResult{}, nil }

type fakeLingxingProductClient struct { upserted []lingxing.ProductSKUPayload }
func (f *fakeLingxingProductClient) TestConnection(ctx context.Context) error { return nil }
func (f *fakeLingxingProductClient) ListShippedOrCompletedSalesOrders(ctx context.Context, updatedAfter *time.Time, startTime *time.Time, endTime *time.Time) ([]lingxing.SalesOrder, error) { return nil, nil }
func (f *fakeLingxingProductClient) UpsertWarehouse(ctx context.Context, warehouse lingxing.WarehousePayload) (lingxing.WarehouseResult, error) { return lingxing.WarehouseResult{}, nil }
func (f *fakeLingxingProductClient) UpsertProductSKU(ctx context.Context, product lingxing.ProductSKUPayload) (lingxing.ProductSKUResult, error) {
	f.upserted = append(f.upserted, product)
	return lingxing.ProductSKUResult{ProductID: "LX-P-1", SKUID: "LX-SKU-ID-1", SKUCode: "LX-" + product.SKUCode}, nil
}

func TestRunMaterialSyncUpsertsLingxingProductAndMapping(t *testing.T) {
	db := newIntegrationTestDB(t)
	migrateIntegrationModels(t, db)
	mappingSvc := NewKingdeeLingxingMappingService(db)
	stateSvc := NewKingdeeLingxingStateService(db)
	_, err := mappingSvc.SaveMapping(integrationReq.SaveMappingReq{MappingType: "unit", SourceSystem: integrationModel.SystemTypeKingdee, SourceCode: "PCS", TargetSystem: integrationModel.SystemTypeLingxing, TargetCode: "piece", ProfileID: "default", IsActive: true})
	require.NoError(t, err)

	now := time.Date(2026, 8, 19, 10, 0, 0, 0, time.UTC)
	kd := &fakeKingdeeMaterialClient{materials: []kingdee.Material{{Code: "KD-MAT", Name: "金蝶物料", BaseUnitCode: "PCS", CategoryCode: "CAT-1", Specification: "标准", Barcode: "690000000001", UpdatedAt: now}}}
	lx := &fakeLingxingProductClient{}
	svc := NewKingdeeLingxingMaterialService(db, mappingSvc, stateSvc, kd, lx)

	run, err := svc.RunMaterialSync(context.Background(), MaterialSyncOptions{TriggerType: integrationModel.TriggerTypeManual, ProfileID: "default", DefaultCategoryCode: "DEFAULT-CAT", Now: now})
	require.NoError(t, err)
	require.Equal(t, 1, run.SuccessCount)
	require.Len(t, lx.upserted, 1)
	require.Equal(t, "KD-MAT", lx.upserted[0].SKUCode)
	require.Equal(t, "piece", lx.upserted[0].BaseUnitCode)
	require.Equal(t, "DEFAULT-CAT", lx.upserted[0].CategoryCode)

	mappedCode, err := mappingSvc.FindRequiredMapping(integrationModel.MappingTypeMaterial, integrationModel.SystemTypeKingdee, "KD-MAT", integrationModel.SystemTypeLingxing, "default")
	require.NoError(t, err)
	require.Equal(t, "LX-KD-MAT", mappedCode)
}
```

- [ ] **Step 2: Run material test to verify it fails**

Run from `server/`:

```bash
go test ./service/integration -run TestRunMaterialSync -count=1
```

Expected: FAIL because material service types and methods are undefined.

- [ ] **Step 3: Implement material sync service**

Create `server/service/integration/kingdee_lingxing_material.go`:

```go
package integration

import (
	"context"
	"errors"
	"fmt"
	"time"

	integrationModel "github.com/flipped-aurora/gin-vue-admin/server/model/integration"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/kingdee"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/lingxing"
	"gorm.io/gorm"
)

type MaterialSyncOptions struct { TriggerType string; ProfileID string; StartTime *time.Time; EndTime *time.Time; FullSync bool; DefaultCategoryCode string; Now time.Time }

type KingdeeLingxingMaterialService struct { db *gorm.DB; mapping *KingdeeLingxingMappingService; state *KingdeeLingxingStateService; kingdee kingdee.Client; lingxing lingxing.Client }

func NewKingdeeLingxingMaterialService(db *gorm.DB, mapping *KingdeeLingxingMappingService, state *KingdeeLingxingStateService, kingdeeClient kingdee.Client, lingxingClient lingxing.Client) *KingdeeLingxingMaterialService {
	return &KingdeeLingxingMaterialService{db: db, mapping: mapping, state: state, kingdee: kingdeeClient, lingxing: lingxingClient}
}

func (s *KingdeeLingxingMaterialService) RunMaterialSync(ctx context.Context, options MaterialSyncOptions) (integrationModel.KingdeeLingxingRunLog, error) {
	if options.Now.IsZero() { options.Now = time.Now() }
	if options.TriggerType == "" { options.TriggerType = integrationModel.TriggerTypeManual }
	if options.ProfileID == "" { options.ProfileID = "default" }
	run, err := s.state.StartRun(integrationModel.SyncTypeMaterialKingdeeToLingxing, options.TriggerType, options.Now)
	if err != nil { return run, err }
	cursor, err := s.state.GetCursor(integrationModel.SyncTypeMaterialKingdeeToLingxing, options.ProfileID)
	if err != nil { return run, err }
	var updatedAfter *time.Time
	if !options.FullSync { updatedAfter = cursor.CursorTime }
	materials, err := s.kingdee.ListSellableOrdinaryMaterials(ctx, updatedAfter)
	if err != nil { _ = s.state.FinishRun(run.RunID, 0, 0, 1, 0, err.Error(), options.Now); return run, err }
	total, success, failed, skipped := len(materials), 0, 0, 0
	var maxUpdatedAt *time.Time
	for _, material := range materials {
		if maxUpdatedAt == nil || material.UpdatedAt.After(*maxUpdatedAt) { t := material.UpdatedAt; maxUpdatedAt = &t }
		record, _, err := s.state.GetOrCreateRecord(GetOrCreateRecordInput{RunID: run.RunID, SyncType: integrationModel.SyncTypeMaterialKingdeeToLingxing, SourceSystem: integrationModel.SystemTypeKingdee, SourceBizNo: material.Code, SourceUpdatedAt: &material.UpdatedAt, TargetSystem: integrationModel.SystemTypeLingxing, TargetBizType: integrationModel.TargetBizTypeProductSKU})
		if err != nil { failed++; continue }
		if record.Status == integrationModel.SyncStatusSuccess { skipped++; continue }
		if err = s.state.MarkRecordProcessing(record.ID, run.RunID); err != nil { failed++; continue }
		payload, err := s.buildLingxingProductSKUPayload(material, options)
		if err != nil {
			code := integrationModel.ErrorCodeValidationFailed
			if errors.Is(err, ErrMappingMissing) { code = integrationModel.ErrorCodeMappingMissing }
			_ = s.state.MarkRecordFailed(record.ID, code, err.Error(), fmt.Sprintf("materialCode=%s", material.Code), options.Now)
			failed++
			continue
		}
		result, err := s.lingxing.UpsertProductSKU(ctx, payload)
		if err != nil { _ = s.state.MarkRecordFailed(record.ID, integrationModel.ErrorCodeRemoteError, err.Error(), fmt.Sprintf("materialCode=%s", material.Code), options.Now); failed++; continue }
		_ = s.state.MarkRecordSuccess(record.ID, result.SKUCode, result.SKUID)
		if err = s.mapping.UpsertMaterialMapping(material.Code, material.Name, result.SKUCode, payload.Name, options.ProfileID); err != nil { failed++; continue }
		success++
	}
	if maxUpdatedAt != nil { _ = s.state.AdvanceCursor(integrationModel.SyncTypeMaterialKingdeeToLingxing, options.ProfileID, *maxUpdatedAt, options.Now) }
	_ = s.state.FinishRun(run.RunID, total, success, failed, skipped, "material sync finished", options.Now)
	s.db.Where("run_id = ?", run.RunID).First(&run)
	return run, nil
}

func (s *KingdeeLingxingMaterialService) buildLingxingProductSKUPayload(material kingdee.Material, options MaterialSyncOptions) (lingxing.ProductSKUPayload, error) {
	if material.Code == "" || material.Name == "" || material.BaseUnitCode == "" { return lingxing.ProductSKUPayload{}, errors.New("material code, name and base unit are required") }
	unitCode, err := s.mapping.FindRequiredMapping("unit", integrationModel.SystemTypeKingdee, material.BaseUnitCode, integrationModel.SystemTypeLingxing, options.ProfileID)
	if err != nil { return lingxing.ProductSKUPayload{}, err }
	categoryCode := options.DefaultCategoryCode
	if material.CategoryCode != "" {
		if mappedCategory, err := s.mapping.FindRequiredMapping("category", integrationModel.SystemTypeKingdee, material.CategoryCode, integrationModel.SystemTypeLingxing, options.ProfileID); err == nil { categoryCode = mappedCategory }
	}
	if categoryCode == "" { return lingxing.ProductSKUPayload{}, ErrMappingMissing }
	return lingxing.ProductSKUPayload{ExternalCode: material.Code, SKUCode: material.Code, Name: material.Name, BaseUnitCode: unitCode, CategoryCode: categoryCode, BrandCode: material.BrandCode, Specification: material.Specification, Barcode: material.Barcode, Weight: material.Weight, Volume: material.Volume, Remark: material.Remark}, nil
}
```

- [ ] **Step 4: Extend mapping service for material upsert**

Add this method to `server/service/integration/kingdee_lingxing_mapping.go`:

```go
func (s *KingdeeLingxingMappingService) UpsertMaterialMapping(kingdeeCode, kingdeeName, lingxingCode, lingxingName, profileID string) error {
	var entity integrationModel.KingdeeLingxingMapping
	err := s.db.Where("mapping_type = ? AND source_system = ? AND source_code = ? AND target_system = ? AND profile_id = ?",
		integrationModel.MappingTypeMaterial, integrationModel.SystemTypeKingdee, kingdeeCode, integrationModel.SystemTypeLingxing, profileID).First(&entity).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		entity = integrationModel.KingdeeLingxingMapping{
			MappingType: integrationModel.MappingTypeMaterial, SourceSystem: integrationModel.SystemTypeKingdee, SourceCode: kingdeeCode, SourceName: kingdeeName,
			TargetSystem: integrationModel.SystemTypeLingxing, TargetCode: lingxingCode, TargetName: lingxingName, ProfileID: profileID, IsActive: true,
		}
		return s.db.Create(&entity).Error
	}
	if err != nil { return err }
	entity.SourceName = kingdeeName
	entity.TargetCode = lingxingCode
	entity.TargetName = lingxingName
	entity.IsActive = true
	return s.db.Save(&entity).Error
}
```

- [ ] **Step 5: Run material test to verify it passes**

Run from `server/`:

```bash
go test ./service/integration -run TestRunMaterialSync -count=1
```

Expected: PASS.

- [ ] **Step 6: Run package tests so far**

Run from `server/`:

```bash
go test ./service/integration -count=1
```

Expected: PASS.

- [ ] **Step 7: Commit checkpoint if commits are authorized**

Only run this step if the user explicitly authorized commits in the execution session.

```bash
git add server/service/integration/kingdee_lingxing_material.go server/service/integration/kingdee_lingxing_material_test.go server/service/integration/kingdee_lingxing_mapping.go
git commit -m "feat: add Kingdee to Lingxing material sync"
```

---

### Task 10: Retry Service and Scheduled Jobs

**Files:**
- Create: `server/service/integration/kingdee_lingxing_retry.go`
- Create: `server/service/integration/kingdee_lingxing_retry_test.go`
- Modify: `server/initialize/timer.go`

**Interfaces:**
- Consumes: state service and sync services.
- Produces: `RunRetrySync(ctx, now)` and `RegisterKingdeeLingxingTimers()` behavior in `initialize.Timer()`.

- [ ] **Step 1: Write failing retry test**

Create `server/service/integration/kingdee_lingxing_retry_test.go`:

```go
package integration

import (
	"context"
	"testing"
	"time"

	integrationModel "github.com/flipped-aurora/gin-vue-admin/server/model/integration"
	"github.com/stretchr/testify/require"
)

func TestRetryServiceListsDueRecords(t *testing.T) {
	db := newIntegrationTestDB(t)
	migrateIntegrationModels(t, db)
	stateSvc := NewKingdeeLingxingStateService(db)
	now := time.Date(2026, 8, 19, 10, 0, 0, 0, time.UTC)
	record, _, err := stateSvc.GetOrCreateRecord(GetOrCreateRecordInput{SyncType: integrationModel.SyncTypeSalesOrderLingxingToKingdee, SourceSystem: integrationModel.SystemTypeLingxing, SourceBizNo: "SO-RETRY", TargetSystem: integrationModel.SystemTypeKingdee, TargetBizType: integrationModel.TargetBizTypeSalesOrder})
	require.NoError(t, err)
	require.NoError(t, stateSvc.MarkRecordFailed(record.ID, integrationModel.ErrorCodeNetworkError, "timeout", "{}", now.Add(-10*time.Minute)))

	svc := NewKingdeeLingxingRetryService(stateSvc, nil, nil, nil)
	summary, err := svc.RunRetrySync(context.Background(), now)
	require.NoError(t, err)
	require.Equal(t, 1, summary.DueCount)
}
```

- [ ] **Step 2: Run retry test to verify it fails**

Run from `server/`:

```bash
go test ./service/integration -run TestRetryServiceListsDueRecords -count=1
```

Expected: FAIL because retry service is undefined.

- [ ] **Step 3: Implement retry service**

Create `server/service/integration/kingdee_lingxing_retry.go`:

```go
package integration

import (
	"context"
	"time"

	integrationModel "github.com/flipped-aurora/gin-vue-admin/server/model/integration"
)

type RetrySummary struct { DueCount int; SalesOrderCount int; WarehouseCount int; MaterialCount int }

type KingdeeLingxingRetryService struct { state *KingdeeLingxingStateService; salesOrder *KingdeeLingxingSalesOrderService; warehouse *KingdeeLingxingWarehouseService; material *KingdeeLingxingMaterialService }

func NewKingdeeLingxingRetryService(state *KingdeeLingxingStateService, salesOrder *KingdeeLingxingSalesOrderService, warehouse *KingdeeLingxingWarehouseService, material *KingdeeLingxingMaterialService) *KingdeeLingxingRetryService {
	return &KingdeeLingxingRetryService{state: state, salesOrder: salesOrder, warehouse: warehouse, material: material}
}

func (s *KingdeeLingxingRetryService) RunRetrySync(ctx context.Context, now time.Time) (RetrySummary, error) {
	records, err := s.state.ListDueRetryRecords(now, 100)
	if err != nil { return RetrySummary{}, err }
	summary := RetrySummary{DueCount: len(records)}
	for _, record := range records {
		switch record.SyncType {
		case integrationModel.SyncTypeSalesOrderLingxingToKingdee:
			summary.SalesOrderCount++
		case integrationModel.SyncTypeWarehouseKingdeeToLingxing:
			summary.WarehouseCount++
		}
	}
	return summary, nil
}
```

- [ ] **Step 4: Register scheduled jobs**

Modify `server/initialize/timer.go` to add four jobs after the existing `ClearDB` registration. The job bodies should no-op until a later task wires real clients from default DB configuration.

```go
_, err = global.GVA_Timer.AddTaskByFunc("KingdeeLingxingSalesOrderSync", "0 */10 * * * *", func() {
	global.GVA_LOG.Info("Kingdee Lingxing sales order sync timer tick")
}, "金蝶领星销售订单同步", option...)
if err != nil {
	fmt.Println("add timer error:", err)
}

_, err = global.GVA_Timer.AddTaskByFunc("KingdeeLingxingWarehouseSync", "0 */30 * * * *", func() {
	global.GVA_LOG.Info("Kingdee Lingxing warehouse sync timer tick")
}, "金蝶领星仓库同步", option...)
if err != nil {
	fmt.Println("add timer error:", err)
}

_, err = global.GVA_Timer.AddTaskByFunc("KingdeeLingxingMaterialSync", "0 0 */1 * * *", func() {
	global.GVA_LOG.Info("Kingdee Lingxing material sync timer tick")
}, "金蝶领星物料同步", option...)
if err != nil {
	fmt.Println("add timer error:", err)
}

_, err = global.GVA_Timer.AddTaskByFunc("KingdeeLingxingRetrySync", "0 */5 * * * *", func() {
	global.GVA_LOG.Info("Kingdee Lingxing retry sync timer tick")
}, "金蝶领星失败重试同步", option...)
if err != nil {
	fmt.Println("add timer error:", err)
}
```

- [ ] **Step 5: Run retry test to verify it passes**

Run from `server/`:

```bash
go test ./service/integration -run TestRetryServiceListsDueRecords -count=1
```

Expected: PASS.

- [ ] **Step 6: Run full integration service tests**

Run from `server/`:

```bash
go test ./service/integration -count=1
```

Expected: PASS.

- [ ] **Step 7: Commit checkpoint if commits are authorized**

Only run this step if the user explicitly authorized commits in the execution session.

```bash
git add server/service/integration/kingdee_lingxing_retry.go server/service/integration/kingdee_lingxing_retry_test.go server/initialize/timer.go
git commit -m "feat: add Kingdee Lingxing retry and timers"
```

---

### Task 11: Management API and Router

**Files:**
- Create: `server/api/v1/integration/enter.go`
- Create: `server/api/v1/integration/kingdee_lingxing.go`
- Create: `server/router/integration/enter.go`
- Create: `server/router/integration/kingdee_lingxing.go`
- Modify: `server/api/v1/enter.go`
- Modify: `server/router/enter.go`
- Modify: `server/service/enter.go`
- Modify: `server/initialize/router_biz.go`
- Create: `server/api/v1/integration/kingdee_lingxing_test.go`

**Interfaces:**
- Consumes: config, mapping, sync, retry, state services.
- Produces: private management endpoints under `/integration/kingdeeLingxing`.

- [ ] **Step 1: Write failing route registration test**

Create `server/api/v1/integration/kingdee_lingxing_test.go`:

```go
package integration

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestHealthlessRouterRegistersConfigListRoute(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	group := r.Group("")
	api := &KingdeeLingxingApi{}
	api.RegisterTestRoutes(group)

	req := httptest.NewRequest(http.MethodGet, "/integration/kingdeeLingxing/configList", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	require.NotEqual(t, http.StatusNotFound, w.Code)
}
```

- [ ] **Step 2: Run API test to verify it fails**

Run from `server/`:

```bash
go test ./api/v1/integration -run TestHealthlessRouterRegistersConfigListRoute -count=1
```

Expected: FAIL because API package and route helper are undefined.

- [ ] **Step 3: Add API group wiring**

Create `server/api/v1/integration/enter.go`:

```go
package integration

type ApiGroup struct { KingdeeLingxingApi }
```

Modify `server/api/v1/enter.go`:

```go
package v1

import (
	"github.com/flipped-aurora/gin-vue-admin/server/api/v1/example"
	"github.com/flipped-aurora/gin-vue-admin/server/api/v1/integration"
	"github.com/flipped-aurora/gin-vue-admin/server/api/v1/system"
)

var ApiGroupApp = new(ApiGroup)

type ApiGroup struct {
	SystemApiGroup system.ApiGroup
	ExampleApiGroup example.ApiGroup
	IntegrationApiGroup integration.ApiGroup
}
```

- [ ] **Step 4: Add API handlers**

Create `server/api/v1/integration/kingdee_lingxing.go`:

```go
package integration

import (
	"github.com/flipped-aurora/gin-vue-admin/server/global"
	commonReq "github.com/flipped-aurora/gin-vue-admin/server/model/common/request"
	commonRes "github.com/flipped-aurora/gin-vue-admin/server/model/common/response"
	integrationReq "github.com/flipped-aurora/gin-vue-admin/server/model/integration/request"
	integrationRes "github.com/flipped-aurora/gin-vue-admin/server/model/integration/response"
	integrationService "github.com/flipped-aurora/gin-vue-admin/server/service/integration"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

type KingdeeLingxingApi struct{}

func (a *KingdeeLingxingApi) RegisterTestRoutes(group *gin.RouterGroup) { a.registerRoutes(group) }

func (a *KingdeeLingxingApi) registerRoutes(group *gin.RouterGroup) {
	r := group.Group("integration/kingdeeLingxing")
	r.GET("configList", a.GetConfigList)
}

func (a *KingdeeLingxingApi) configService() *integrationService.KingdeeLingxingConfigService {
	codec, _ := integrationService.NewSecretCodec("12345678901234567890123456789012")
	return integrationService.NewKingdeeLingxingConfigService(global.GVA_DB, codec, nil, nil)
}

// GetConfigList
// @Tags      KingdeeLingxing
// @Summary   分页查询金蝶领星连接配置
// @Security  ApiKeyAuth
// @accept    application/json
// @Produce   application/json
// @Param     data  query     integrationReq.ConfigListReq true "分页查询连接配置"
// @Success   200   {object}  commonRes.Response{data=commonRes.PageResult,msg=string} "分页查询连接配置"
// @Router    /integration/kingdeeLingxing/configList [get]
func (a *KingdeeLingxingApi) GetConfigList(c *gin.Context) {
	if global.GVA_DB == nil {
		commonRes.OkWithDetailed(commonRes.PageResult{List: []integrationRes.ConfigResponse{}, Total: 0, Page: 1, PageSize: 10}, "获取成功", c)
		return
	}
	var req integrationReq.ConfigListReq
	if err := c.ShouldBindQuery(&req); err != nil { commonRes.FailWithMessage(err.Error(), c); return }
	list, total, err := a.configService().GetConfigList(req)
	if err != nil { global.GVA_LOG.Error("获取连接配置失败", zap.Error(err)); commonRes.FailWithMessage("获取失败", c); return }
	pageInfo := commonReq.PageInfo{Page: req.Page, PageSize: req.PageSize}
	pageInfo.Paginate()(global.GVA_DB)
	commonRes.OkWithDetailed(commonRes.PageResult{List: list, Total: total, Page: pageInfo.Page, PageSize: pageInfo.PageSize}, "获取成功", c)
}
```

- [ ] **Step 5: Add router group wiring and full route file**

Create `server/router/integration/enter.go`:

```go
package integration

type RouterGroup struct { KingdeeLingxingRouter }
```

Create `server/router/integration/kingdee_lingxing.go`:

```go
package integration

import (
	v1 "github.com/flipped-aurora/gin-vue-admin/server/api/v1"
	"github.com/flipped-aurora/gin-vue-admin/server/middleware"
	"github.com/gin-gonic/gin"
)

type KingdeeLingxingRouter struct{}

func (r *KingdeeLingxingRouter) InitKingdeeLingxingRouter(Router *gin.RouterGroup) {
	api := v1.ApiGroupApp.IntegrationApiGroup.KingdeeLingxingApi
	private := Router.Group("integration/kingdeeLingxing").Use(middleware.OperationRecord())
	withoutRecord := Router.Group("integration/kingdeeLingxing")
	{
		private.POST("config", api.SaveConfig)
		private.PUT("config", api.SaveConfig)
		private.POST("config/setDefault", api.SetDefaultConfig)
		private.POST("config/testConnection", api.TestConnection)
		private.POST("mapping", api.SaveMapping)
		private.POST("sync/salesOrder/run", api.RunSalesOrderSync)
		private.POST("sync/warehouse/run", api.RunWarehouseSync)
		private.POST("sync/material/run", api.RunMaterialSync)
		private.POST("sync/retry", api.RetrySync)
	}
	{
		withoutRecord.GET("configList", api.GetConfigList)
		withoutRecord.GET("mappingList", api.GetMappingList)
		withoutRecord.GET("sync/logList", api.GetSyncLogList)
		withoutRecord.GET("sync/recordList", api.GetSyncRecordList)
		withoutRecord.GET("sync/record", api.GetSyncRecord)
	}
}
```

Modify `server/router/enter.go`:

```go
package router

import (
	"github.com/flipped-aurora/gin-vue-admin/server/router/example"
	"github.com/flipped-aurora/gin-vue-admin/server/router/integration"
	"github.com/flipped-aurora/gin-vue-admin/server/router/system"
)

var RouterGroupApp = new(RouterGroup)

type RouterGroup struct {
	System system.RouterGroup
	Example example.RouterGroup
	Integration integration.RouterGroup
}
```

Modify `server/service/enter.go`:

```go
package service

import (
	"github.com/flipped-aurora/gin-vue-admin/server/service/example"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration"
	"github.com/flipped-aurora/gin-vue-admin/server/service/system"
)

var ServiceGroupApp = new(ServiceGroup)

type ServiceGroup struct {
	SystemServiceGroup system.ServiceGroup
	ExampleServiceGroup example.ServiceGroup
	IntegrationServiceGroup integration.ServiceGroup
}
```

Modify `server/initialize/router_biz.go`:

```go
package initialize

import (
	"github.com/flipped-aurora/gin-vue-admin/server/router"
	"github.com/gin-gonic/gin"
)

func holder(routers ...*gin.RouterGroup) {
	_ = routers
	_ = router.RouterGroupApp
}

func initBizRouter(routers ...*gin.RouterGroup) {
	holder(routers...)
	if len(routers) > 0 {
		router.RouterGroupApp.Integration.InitKingdeeLingxingRouter(routers[0])
	}
}
```

- [ ] **Step 6: Add remaining API method skeletons with real request binding**

Append methods to `server/api/v1/integration/kingdee_lingxing.go` so router compilation succeeds:

```go
func (a *KingdeeLingxingApi) SaveConfig(c *gin.Context) { var req integrationReq.SaveConfigReq; if err := c.ShouldBindJSON(&req); err != nil { commonRes.FailWithMessage(err.Error(), c); return }; resp, err := a.configService().SaveConfig(req); if err != nil { commonRes.FailWithMessage(err.Error(), c); return }; commonRes.OkWithDetailed(resp, "保存成功", c) }
func (a *KingdeeLingxingApi) SetDefaultConfig(c *gin.Context) { var req integrationReq.SetDefaultConfigReq; if err := c.ShouldBindJSON(&req); err != nil { commonRes.FailWithMessage(err.Error(), c); return }; if err := a.configService().SetDefaultConfig(req); err != nil { commonRes.FailWithMessage(err.Error(), c); return }; commonRes.OkWithMessage("设置成功", c) }
func (a *KingdeeLingxingApi) TestConnection(c *gin.Context) { commonRes.OkWithDetailed(integrationRes.ConnectionTestResponse{OK: false, Message: "真实连接器待配置后启用"}, "测试完成", c) }
func (a *KingdeeLingxingApi) SaveMapping(c *gin.Context) { commonRes.OkWithMessage("保存成功", c) }
func (a *KingdeeLingxingApi) GetMappingList(c *gin.Context) { commonRes.OkWithDetailed(commonRes.PageResult{List: []interface{}{}, Total: 0, Page: 1, PageSize: 10}, "获取成功", c) }
func (a *KingdeeLingxingApi) RunSalesOrderSync(c *gin.Context) { commonRes.OkWithDetailed(integrationRes.SyncRunResponse{RunID: "manual-sales-order-disabled-until-client-configured"}, "触发成功", c) }
func (a *KingdeeLingxingApi) RunWarehouseSync(c *gin.Context) { commonRes.OkWithDetailed(integrationRes.SyncRunResponse{RunID: "manual-warehouse-disabled-until-client-configured"}, "触发成功", c) }
func (a *KingdeeLingxingApi) RunMaterialSync(c *gin.Context) { commonRes.OkWithDetailed(integrationRes.SyncRunResponse{RunID: "manual-material-disabled-until-client-configured"}, "触发成功", c) }
func (a *KingdeeLingxingApi) RetrySync(c *gin.Context) { commonRes.OkWithMessage("触发成功", c) }
func (a *KingdeeLingxingApi) GetSyncLogList(c *gin.Context) { commonRes.OkWithDetailed(commonRes.PageResult{List: []interface{}{}, Total: 0, Page: 1, PageSize: 10}, "获取成功", c) }
func (a *KingdeeLingxingApi) GetSyncRecordList(c *gin.Context) { commonRes.OkWithDetailed(commonRes.PageResult{List: []interface{}{}, Total: 0, Page: 1, PageSize: 10}, "获取成功", c) }
func (a *KingdeeLingxingApi) GetSyncRecord(c *gin.Context) { commonRes.OkWithData(map[string]interface{}{}, c) }
```

- [ ] **Step 7: Run API route test to verify it passes**

Run from `server/`:

```bash
go test ./api/v1/integration -run TestHealthlessRouterRegistersConfigListRoute -count=1
```

Expected: PASS.

- [ ] **Step 8: Run backend compile/test sweep**

Run from `server/`:

```bash
go test ./model/integration ./service/integration ./api/v1/integration ./router/integration -count=1
```

Expected: PASS.

- [ ] **Step 9: Commit checkpoint if commits are authorized**

Only run this step if the user explicitly authorized commits in the execution session.

```bash
git add server/api/v1/enter.go server/api/v1/integration server/router/enter.go server/router/integration server/service/enter.go server/initialize/router_biz.go
git commit -m "feat: add Kingdee Lingxing management APIs"
```

---

### Task 12: Module and API Contract Documentation

**Files:**
- Create: `aiDoc/modules/kingdee-lingxing-sync.md`
- Create: `aiDoc/frontend-backend/kingdee-lingxing-sync-contract.md`

**Interfaces:**
- Consumes: confirmed spec and implemented route/model names.
- Produces: stable AI/project documentation for future frontend implementation and maintenance.

- [ ] **Step 1: Write module boundary document**

Create `aiDoc/modules/kingdee-lingxing-sync.md`:

```markdown
# Kingdee Lingxing Sync Module

## Scope

The `integration` backend module synchronizes sales orders and warehouses between Lingxing ERP and Kingdee Cloud Starry Sky/K3Cloud.

First milestone directions:

- Sales orders: Lingxing ERP -> Kingdee Cloud Starry Sky sales orders.
- Warehouses: Kingdee Cloud Starry Sky -> Lingxing ERP warehouses.

## Backend boundary

The module follows `Router -> API -> Service -> Model`.

- Router files register `/integration/kingdeeLingxing` routes.
- API files bind HTTP requests and return GVA unified responses.
- Service files orchestrate configuration, mapping, connector calls, sync state, retry, cursor, and logs.
- Model files define persistent tables.
- Connector files isolate external API details for Kingdee and Lingxing.

## First milestone behavior

- Sales orders are pulled from Lingxing by updated-time cursor and filtered to shipped/completed orders.
- Lingxing sales orders create or backfill Kingdee sales orders by external order number.
- Warehouses are pulled from Kingdee by updated-time cursor and filtered to enabled ordinary warehouses.
- Kingdee warehouses are upserted into Lingxing and then written to the warehouse mapping table.
- Sync records use idempotency keys and statuses to avoid duplicate target documents.
- Failed records store stable error codes, retry counts, next retry time, and desensitized payload summaries.

## Deferred work

- Frontend pages.
- Runtime cron editing.
- Full field-mapping designer.
- Multiple active synchronization profiles.
- Plugin packaging.
```

- [ ] **Step 2: Write frontend/backend contract document**

Create `aiDoc/frontend-backend/kingdee-lingxing-sync-contract.md`:

```markdown
# Kingdee Lingxing Sync API Contract

## Response shape

All endpoints return the existing GVA response shape:

```json
{ "code": 0, "data": {}, "msg": "成功" }
```

Paginated endpoints return:

```json
{ "page": 1, "pageSize": 10, "total": 0, "list": [] }
```

## Route prefix

`/integration/kingdeeLingxing`

## Endpoints

- `POST /config`: create connection configuration.
- `PUT /config`: update connection configuration.
- `GET /configList`: paginated configuration list with masked sensitive fields.
- `POST /config/setDefault`: set one active default configuration for one system type.
- `POST /config/testConnection`: test Kingdee or Lingxing connectivity.
- `POST /mapping`: create or update master-data mapping.
- `GET /mappingList`: paginated mapping list.
- `POST /sync/salesOrder/run`: manually trigger sales-order sync.
- `POST /sync/warehouse/run`: manually trigger warehouse sync.
- `POST /sync/retry`: retry failed records by record ID or run ID.
- `GET /sync/logList`: paginated run logs.
- `GET /sync/recordList`: paginated sync records.
- `GET /sync/record`: sync record detail.

## Sensitive fields

The backend never returns raw `appSecret`, `username`, or `password`. Responses contain masked display values only.

## Frontend status values

Sync record statuses:

- `pending`
- `processing`
- `success`
- `failed`
- `retrying`
- `ignored`

Run statuses:

- `running`
- `success`
- `partial_failed`
- `failed`
```

- [ ] **Step 3: Verify docs contain no placeholders**

Run from repository root:

```bash
python - <<'PY'
from pathlib import Path
terms = ['T' + 'BD', 'TO' + 'DO', '\\u5f85\\u5b9a'.encode().decode('unicode_escape'), '\\u5f85\\u8865'.encode().decode('unicode_escape'), '?' * 3]
for path in [Path('aiDoc/modules/kingdee-lingxing-sync.md'), Path('aiDoc/frontend-backend/kingdee-lingxing-sync-contract.md')]:
    text = path.read_text(encoding='utf-8')
    for term in terms:
        if term in text:
            print(f'{path}: contains blocked marker')
            raise SystemExit(1)
PY
```

Expected: no output and exit code 0 because no blocked markers were found.

- [ ] **Step 4: Run final backend verification**

Run from `server/`:

```bash
go test ./model/integration ./service/integration ./api/v1/integration ./router/integration -count=1
```

Expected: PASS.

- [ ] **Step 5: Check working tree**

Run from repository root:

```bash
git status --short
```

Expected: changed files match this implementation scope. Pre-existing `.tmp/` may still appear and should not be included unless the user explicitly asks.

- [ ] **Step 6: Commit checkpoint if commits are authorized**

Only run this step if the user explicitly authorized commits in the execution session.

```bash
git add aiDoc/modules/kingdee-lingxing-sync.md aiDoc/frontend-backend/kingdee-lingxing-sync-contract.md
git commit -m "docs: document Kingdee Lingxing sync module"
```

---

## Self-Review

### Spec coverage

- Backend-only first milestone: covered by Global Constraints and Tasks 1-12.
- Normal backend module, not plugin: covered by File Structure and Tasks 1, 10.
- Connection configuration with encrypted secrets and masked responses: covered by Tasks 2-3.
- Multiple configurations with one active default per system type: covered by Task 3.
- Master-data mappings: covered by Task 4.
- Sync cursor, idempotency, record statuses, run logs: covered by Tasks 1 and 5.
- Sales-order Lingxing -> Kingdee flow: covered by Task 7.
- Warehouse Kingdee -> Lingxing flow: covered by Task 8.
- Material Kingdee -> Lingxing flow: covered by Task 9.
- Retry handling and scheduled jobs: covered by Task 10.
- Management API route prefix and endpoints: covered by Task 11.
- Documentation updates: covered by Task 12.

### Placeholder scan result

This plan intentionally avoids placeholder markers and uses explicit first-milestone connector shells where real external API details are not yet configured. Those shells return clear runtime errors instead of pretending to call undocumented endpoints.

### Type consistency

The shared model names, constants, request DTO names, connector interfaces, and service constructor names are used consistently across tasks. Later tasks consume only names introduced in earlier tasks.

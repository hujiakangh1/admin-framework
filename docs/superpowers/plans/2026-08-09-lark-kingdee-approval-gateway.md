# Feishu Kingdee Approval Gateway Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Build a saleable private-deployment gateway that receives approved Feishu expense/payment approvals and creates Kingdee Cloud K3Cloud payable/payment-preparation bills with configurable mappings, idempotent tasks, retryable failures, local licensing, and an admin UI.

**Architecture:** Implement this as a focused Gin-Vue-Admin plugin named `lark_kingdee`, following the repository boundary `Router -> API -> Service -> Model`. Keep external connectors, mapping, tasks, logs, and license checks in separate packages so the V1 private deployment can later evolve into a hybrid connector plus cloud control plane.

**Tech Stack:** Go 1.24, Gin, GORM, MySQL/PostgreSQL-compatible models, `larksuite/oapi-sdk-go/v3`, standard `net/http`, Vue 3, Vite, Element Plus, Axios through `web/src/utils/request.ts`, Docker Compose packaging.

## Global Constraints

- Do not read `node_modules/` directly.
- Backend code must keep `Router -> API -> Service -> Model`; API handles HTTP and Service must not depend on `gin.Context`.
- Keep GVA response shape `{ code, data, msg }` and pagination shape `{ page, pageSize, total, list }`.
- Implement as an isolated plugin/module under `server/plugin/lark_kingdee/` and `web/src/plugin/larkKingdee/`.
- First version supports only Feishu approval completion to Kingdee Cloud K3Cloud payable/payment-preparation bills.
- First version supports only expense reimbursement and payment request templates.
- First version does not generate accounting vouchers and does not implement reverse Kingdee-to-Feishu approval.
- Store Feishu and Kingdee secrets encrypted at rest; never log raw secrets.
- All async processing must use idempotency keys, task status, retry count, and compensation paths.
- Do not commit changes unless the user explicitly authorizes commits in the execution session.

---

## File Structure

### Backend plugin shell

- Create: `server/plugin/lark_kingdee/plugin.go` - registers the plugin with GVA plugin v2.
- Create: `server/plugin/lark_kingdee/api/enter.go` - exposes grouped API handlers.
- Create: `server/plugin/lark_kingdee/router/enter.go` - exposes grouped routers.
- Create: `server/plugin/lark_kingdee/service/enter.go` - exposes grouped services.
- Create: `server/plugin/lark_kingdee/initialize/gorm.go` - migrates plugin tables.
- Create: `server/plugin/lark_kingdee/initialize/router.go` - attaches public and private routes.
- Create: `server/plugin/lark_kingdee/initialize/api.go` - registers private API metadata.
- Create: `server/plugin/lark_kingdee/initialize/menu.go` - registers admin menus.
- Modify: `server/plugin/register.go` - blank-imports the new plugin.

### Backend domain and models

- Create: `server/plugin/lark_kingdee/model/integration_instance.go`
- Create: `server/plugin/lark_kingdee/model/lark_connection.go`
- Create: `server/plugin/lark_kingdee/model/kingdee_connection.go`
- Create: `server/plugin/lark_kingdee/model/approval_template.go`
- Create: `server/plugin/lark_kingdee/model/field_mapping.go`
- Create: `server/plugin/lark_kingdee/model/master_data_mapping.go`
- Create: `server/plugin/lark_kingdee/model/lark_event_log.go`
- Create: `server/plugin/lark_kingdee/model/sync_task.go`
- Create: `server/plugin/lark_kingdee/model/sync_task_log.go`
- Create: `server/plugin/lark_kingdee/model/attachment_sync.go`
- Create: `server/plugin/lark_kingdee/model/license_info.go`
- Create: `server/plugin/lark_kingdee/model/request/common.go` - query and action DTOs.
- Create: `server/plugin/lark_kingdee/model/response/common.go` - dashboard, connection test, mapping test, detail DTOs.
- Create: `server/plugin/lark_kingdee/internal/domain/enums.go` - template/status/error constants.
- Create: `server/plugin/lark_kingdee/internal/crypto/secret.go` - encrypts connection secrets.
- Create: `server/plugin/lark_kingdee/internal/license/verifier.go` - verifies signed local license payloads.
- Create: `server/plugin/lark_kingdee/internal/mapping/engine.go` - maps Feishu fields to Kingdee bill JSON.
- Create: `server/plugin/lark_kingdee/internal/kingdee/client.go` - K3Cloud adapter interface and HTTP implementation.
- Create: `server/plugin/lark_kingdee/internal/lark/client.go` - Feishu approval client interface and SDK-backed implementation.
- Create: `server/plugin/lark_kingdee/internal/task/orchestrator.go` - executes sync tasks using interfaces.

### Backend APIs and services

- Create: `server/plugin/lark_kingdee/api/lark_event.go` - public callback endpoint.
- Create: `server/plugin/lark_kingdee/api/lark_connection.go`
- Create: `server/plugin/lark_kingdee/api/kingdee_connection.go`
- Create: `server/plugin/lark_kingdee/api/approval_template.go`
- Create: `server/plugin/lark_kingdee/api/field_mapping.go`
- Create: `server/plugin/lark_kingdee/api/master_data_mapping.go`
- Create: `server/plugin/lark_kingdee/api/sync_task.go`
- Create: `server/plugin/lark_kingdee/api/license.go`
- Create: `server/plugin/lark_kingdee/api/dashboard.go`
- Create matching service files under `server/plugin/lark_kingdee/service/`.
- Create matching router files under `server/plugin/lark_kingdee/router/`.

### Backend tests

- Create: `server/plugin/lark_kingdee/internal/domain/enums_test.go`
- Create: `server/plugin/lark_kingdee/internal/license/verifier_test.go`
- Create: `server/plugin/lark_kingdee/internal/mapping/engine_test.go`
- Create: `server/plugin/lark_kingdee/internal/kingdee/client_test.go`
- Create: `server/plugin/lark_kingdee/internal/task/orchestrator_test.go`
- Create: `server/plugin/lark_kingdee/service/lark_event_test.go`

### Frontend plugin

- Create: `web/src/plugin/larkKingdee/api/index.js` - all plugin admin API calls.
- Create: `web/src/plugin/larkKingdee/view/dashboard.vue`
- Create: `web/src/plugin/larkKingdee/view/larkConnection.vue`
- Create: `web/src/plugin/larkKingdee/view/kingdeeConnection.vue`
- Create: `web/src/plugin/larkKingdee/view/approvalTemplate.vue`
- Create: `web/src/plugin/larkKingdee/view/fieldMapping.vue`
- Create: `web/src/plugin/larkKingdee/view/masterDataMapping.vue`
- Create: `web/src/plugin/larkKingdee/view/syncTask.vue`
- Create: `web/src/plugin/larkKingdee/view/license.vue`
- Create: `web/src/plugin/larkKingdee/components/statusTag.vue`
- Create: `web/src/plugin/larkKingdee/components/mappingEditor.vue`

### Packaging and docs

- Create: `deploy/lark-kingdee/docker-compose.yml`
- Create: `deploy/lark-kingdee/.env.example`
- Create: `deploy/lark-kingdee/docs/deployment.md`
- Create: `deploy/lark-kingdee/docs/lark-app-setup.md`
- Create: `deploy/lark-kingdee/docs/kingdee-api-setup.md`
- Create: `deploy/lark-kingdee/docs/template-config-guide.md`
- Create: `deploy/lark-kingdee/docs/troubleshooting.md`
- Create: `aiDoc/modules/lark-kingdee-approval-gateway.md`
- Create: `aiDoc/frontend-backend/lark-kingdee-approval-gateway-contract.md`

### Task 1: Plugin Shell and Table Registration

**Files:**
- Create: `server/plugin/lark_kingdee/plugin.go`
- Create: `server/plugin/lark_kingdee/api/enter.go`
- Create: `server/plugin/lark_kingdee/router/enter.go`
- Create: `server/plugin/lark_kingdee/service/enter.go`
- Create: `server/plugin/lark_kingdee/initialize/gorm.go`
- Create: `server/plugin/lark_kingdee/initialize/router.go`
- Create: `server/plugin/lark_kingdee/initialize/api.go`
- Create: `server/plugin/lark_kingdee/initialize/menu.go`
- Create: all model files listed in File Structure.
- Modify: `server/plugin/register.go`
- Test: `server/plugin/lark_kingdee/model/table_name_test.go`

**Interfaces:**
- Consumes: GVA plugin v2 interface from `server/utils/plugin/v2`; global router prefix from `global.GVA_CONFIG.System.RouterPrefix`.
- Produces: importable plugin package `github.com/flipped-aurora/gin-vue-admin/server/plugin/lark_kingdee`, registered models, public route group `/lark-kingdee`, private route group `/lark-kingdee`.

- [ ] **Step 1: Write model table-name tests**

Create `server/plugin/lark_kingdee/model/table_name_test.go`:

```go
package model

import "testing"

func TestTableNames(t *testing.T) {
	cases := map[string]string{
		IntegrationInstance{}.TableName(): "lk_integration_instance",
		LarkConnection{}.TableName():     "lk_lark_connection",
		KingdeeConnection{}.TableName():  "lk_kingdee_connection",
		ApprovalTemplate{}.TableName():   "lk_approval_template",
		FieldMapping{}.TableName():       "lk_field_mapping",
		MasterDataMapping{}.TableName():  "lk_master_data_mapping",
		LarkEventLog{}.TableName():       "lk_lark_event_log",
		SyncTask{}.TableName():           "lk_sync_task",
		SyncTaskLog{}.TableName():        "lk_sync_task_log",
		AttachmentSync{}.TableName():     "lk_attachment_sync",
		LicenseInfo{}.TableName():        "lk_license_info",
	}
	for got, want := range cases {
		if got != want {
			t.Fatalf("table name mismatch: got %s want %s", got, want)
		}
	}
}
```

- [ ] **Step 2: Run the failing table-name test**

Run:

```bash
cd server && go test ./plugin/lark_kingdee/model -run TestTableNames -count=1
```

Expected: FAIL because model types do not exist.

- [ ] **Step 3: Create model structs with stable table names**

Create the model files using this pattern. `server/plugin/lark_kingdee/model/lark_connection.go` is representative:

```go
package model

import "github.com/flipped-aurora/gin-vue-admin/server/global"

type LarkConnection struct {
	global.GVA_MODEL
	Name                       string `json:"name" form:"name" gorm:"column:name;comment:连接名称;size:100;not null"`
	AppID                      string `json:"appId" form:"appId" gorm:"column:app_id;comment:飞书 App ID;size:100;not null;index"`
	AppSecretEncrypted         string `json:"-" gorm:"column:app_secret_encrypted;comment:加密后的 App Secret;type:text"`
	EncryptKeyEncrypted        string `json:"-" gorm:"column:encrypt_key_encrypted;comment:加密后的事件 Encrypt Key;type:text"`
	VerificationTokenEncrypted string `json:"-" gorm:"column:verification_token_encrypted;comment:加密后的 Verification Token;type:text"`
	TenantKey                  string `json:"tenantKey" form:"tenantKey" gorm:"column:tenant_key;comment:飞书企业标识;size:100"`
	Status                     string `json:"status" form:"status" gorm:"column:status;comment:状态;size:20;default:enabled;index"`
	LastCheckAt                *int64 `json:"lastCheckAt" form:"lastCheckAt" gorm:"column:last_check_at;comment:最近检测时间"`
	LastCheckResult            string `json:"lastCheckResult" form:"lastCheckResult" gorm:"column:last_check_result;comment:最近检测结果;type:text"`
}

func (LarkConnection) TableName() string { return "lk_lark_connection" }
```

Create the remaining structs with fields from the approved spec. Use `gorm:"uniqueIndex"` for `LarkEventLog.EventKey` and `SyncTask.IdempotencyKey`. Use `gorm:"type:text"` for request/response summaries and raw payloads.

- [ ] **Step 4: Create plugin entry files**

Create `server/plugin/lark_kingdee/plugin.go`:

```go
package lark_kingdee

import (
	"context"

	"github.com/flipped-aurora/gin-vue-admin/server/plugin/lark_kingdee/initialize"
	interfaces "github.com/flipped-aurora/gin-vue-admin/server/utils/plugin/v2"
	"github.com/gin-gonic/gin"
)

var _ interfaces.Plugin = (*plugin)(nil)

var Plugin = new(plugin)

type plugin struct{}

func init() { interfaces.Register(Plugin) }

func (p *plugin) Register(engine *gin.Engine) {
	ctx := context.Background()
	initialize.Api(ctx)
	initialize.Menu(ctx)
	initialize.Gorm(ctx)
	initialize.Router(engine)
}
```

Create `api/enter.go`, `router/enter.go`, and `service/enter.go` using the existing announcement plugin pattern, exposing named fields for every API/router/service group.

- [ ] **Step 5: Register migrations and routes**

Create `server/plugin/lark_kingdee/initialize/gorm.go`:

```go
package initialize

import (
	"context"
	"fmt"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/lark_kingdee/model"
	"github.com/pkg/errors"
	"go.uber.org/zap"
)

func Gorm(ctx context.Context) {
	err := global.GVA_DB.WithContext(ctx).AutoMigrate(
		new(model.IntegrationInstance),
		new(model.LarkConnection),
		new(model.KingdeeConnection),
		new(model.ApprovalTemplate),
		new(model.FieldMapping),
		new(model.MasterDataMapping),
		new(model.LarkEventLog),
		new(model.SyncTask),
		new(model.SyncTaskLog),
		new(model.AttachmentSync),
		new(model.LicenseInfo),
	)
	if err != nil {
		err = errors.Wrap(err, "注册飞书金蝶集成表失败")
		zap.L().Error(fmt.Sprintf("%+v", err))
	}
}
```

Create `initialize/router.go` with a public group and private JWT/Casbin group. Use `router.Router.LarkEvent.Init(public, private)` for the callback and private routers for admin APIs.

- [ ] **Step 6: Blank-import the plugin**

Modify `server/plugin/register.go`:

```go
package plugin

import (
	_ "github.com/flipped-aurora/gin-vue-admin/server/plugin/announcement"
	_ "github.com/flipped-aurora/gin-vue-admin/server/plugin/lark_kingdee"
)
```

- [ ] **Step 7: Run plugin shell tests**

Run:

```bash
cd server && go test ./plugin/lark_kingdee/model -count=1
```

Expected: PASS.

- [ ] **Step 8: Review checkpoint**

Run:

```bash
git diff -- server/plugin/lark_kingdee server/plugin/register.go
```

Expected: diff shows only the new plugin shell, model files, migration registration, route registration, API/menu registration, and blank import.

### Task 2: Domain Constants, Secret Encryption, and License Verification

**Files:**
- Create: `server/plugin/lark_kingdee/internal/domain/enums.go`
- Create: `server/plugin/lark_kingdee/internal/crypto/secret.go`
- Create: `server/plugin/lark_kingdee/internal/license/verifier.go`
- Test: `server/plugin/lark_kingdee/internal/domain/enums_test.go`
- Test: `server/plugin/lark_kingdee/internal/crypto/secret_test.go`
- Test: `server/plugin/lark_kingdee/internal/license/verifier_test.go`

**Interfaces:**
- Consumes: no database state.
- Produces: `domain.TemplateType`, `domain.TaskStatus`, `domain.ErrorType`, `crypto.SecretBox`, `license.Verifier`, `license.Claims`.

- [ ] **Step 1: Write domain tests**

Create `server/plugin/lark_kingdee/internal/domain/enums_test.go`:

```go
package domain

import "testing"

func TestTaskStatusCanRetry(t *testing.T) {
	if !TaskStatusFailed.CanManualRetry() {
		t.Fatal("failed tasks must allow manual retry")
	}
	if TaskStatusSuccess.CanManualRetry() {
		t.Fatal("success tasks must not allow manual retry")
	}
}

func TestErrorTypeAutoRetry(t *testing.T) {
	if !ErrorTypeLark.IsTemporary() || !ErrorTypeSystem.IsTemporary() {
		t.Fatal("temporary integration errors should support automatic retry")
	}
	if ErrorTypeMapping.IsTemporary() || ErrorTypeMasterData.IsTemporary() {
		t.Fatal("configuration and mapping errors require manual correction")
	}
}
```

- [ ] **Step 2: Implement domain constants**

Create `server/plugin/lark_kingdee/internal/domain/enums.go`:

```go
package domain

type TemplateType string

const (
	TemplateTypeExpenseReimbursement TemplateType = "expense_reimbursement"
	TemplateTypePaymentRequest        TemplateType = "payment_request"
)

type TaskStatus string

const (
	TaskStatusPending        TaskStatus = "pending"
	TaskStatusProcessing     TaskStatus = "processing"
	TaskStatusSuccess        TaskStatus = "success"
	TaskStatusPartialSuccess TaskStatus = "partial_success"
	TaskStatusFailed         TaskStatus = "failed"
	TaskStatusIgnored        TaskStatus = "ignored"
	TaskStatusRetrying       TaskStatus = "retrying"
	TaskStatusCancelled      TaskStatus = "cancelled"
)

func (s TaskStatus) CanManualRetry() bool {
	return s == TaskStatusFailed || s == TaskStatusPartialSuccess
}

type ErrorType string

const (
	ErrorTypeConfig     ErrorType = "config_error"
	ErrorTypeMapping    ErrorType = "mapping_error"
	ErrorTypeMasterData ErrorType = "master_data_error"
	ErrorTypeLark       ErrorType = "lark_error"
	ErrorTypeKingdee    ErrorType = "kingdee_error"
	ErrorTypeSystem     ErrorType = "system_error"
)

func (e ErrorType) IsTemporary() bool {
	return e == ErrorTypeLark || e == ErrorTypeKingdee || e == ErrorTypeSystem
}
```

- [ ] **Step 3: Write secret encryption tests**

Create `server/plugin/lark_kingdee/internal/crypto/secret_test.go`:

```go
package crypto

import "testing"

func TestSecretBoxEncryptDecrypt(t *testing.T) {
	box, err := NewSecretBox("0123456789abcdef0123456789abcdef")
	if err != nil {
		t.Fatal(err)
	}
	cipherText, err := box.Encrypt("secret-value")
	if err != nil {
		t.Fatal(err)
	}
	if cipherText == "secret-value" {
		t.Fatal("cipher text must not equal plain text")
	}
	plainText, err := box.Decrypt(cipherText)
	if err != nil {
		t.Fatal(err)
	}
	if plainText != "secret-value" {
		t.Fatalf("got %s", plainText)
	}
}
```

- [ ] **Step 4: Implement secret encryption**

Create `server/plugin/lark_kingdee/internal/crypto/secret.go` using AES-GCM with a 32-byte key:

```go
package crypto

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"io"
)

type SecretBox struct{ aead cipher.AEAD }

func NewSecretBox(key string) (*SecretBox, error) {
	if len(key) != 32 {
		return nil, fmt.Errorf("secret key must be 32 bytes")
	}
	block, err := aes.NewCipher([]byte(key))
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	return &SecretBox{aead: aead}, nil
}

func (b *SecretBox) Encrypt(plain string) (string, error) {
	nonce := make([]byte, b.aead.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", err
	}
	sealed := b.aead.Seal(nonce, nonce, []byte(plain), nil)
	return base64.StdEncoding.EncodeToString(sealed), nil
}

func (b *SecretBox) Decrypt(encoded string) (string, error) {
	data, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return "", err
	}
	if len(data) < b.aead.NonceSize() {
		return "", fmt.Errorf("cipher text is too short")
	}
	nonce := data[:b.aead.NonceSize()]
	cipherText := data[b.aead.NonceSize():]
	plain, err := b.aead.Open(nil, nonce, cipherText, nil)
	if err != nil {
		return "", err
	}
	return string(plain), nil
}
```

- [ ] **Step 5: Write license verifier tests**

Create `server/plugin/lark_kingdee/internal/license/verifier_test.go` with an Ed25519-signed payload. The test must assert valid signatures pass, changed payloads fail, expired claims fail, and app/account restrictions are enforced.

- [ ] **Step 6: Implement license verifier**

Create `server/plugin/lark_kingdee/internal/license/verifier.go`:

```go
package license

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"time"
)

type Claims struct {
	LicenseID                string   `json:"licenseId"`
	CustomerName             string   `json:"customerName"`
	Edition                  string   `json:"edition"`
	ExpireAt                 string   `json:"expireAt"`
	AllowedLarkAppIDs        []string `json:"allowedLarkAppIds"`
	AllowedKingdeeAccountIDs []string `json:"allowedKingdeeAccountIds"`
	MaxTemplates             int      `json:"maxTemplates"`
	MonthlySyncLimit         int      `json:"monthlySyncLimit"`
	Modules                  []string `json:"modules"`
}

type File struct {
	Payload   string `json:"payload"`
	Signature string `json:"signature"`
}

type Verifier struct{ publicKey ed25519.PublicKey }

func NewVerifier(publicKey ed25519.PublicKey) *Verifier { return &Verifier{publicKey: publicKey} }

func (v *Verifier) Verify(raw []byte, now time.Time) (Claims, error) {
	var f File
	if err := json.Unmarshal(raw, &f); err != nil {
		return Claims{}, err
	}
	payload, err := base64.StdEncoding.DecodeString(f.Payload)
	if err != nil {
		return Claims{}, err
	}
	sig, err := base64.StdEncoding.DecodeString(f.Signature)
	if err != nil {
		return Claims{}, err
	}
	if !ed25519.Verify(v.publicKey, payload, sig) {
		return Claims{}, fmt.Errorf("license signature is invalid")
	}
	var claims Claims
	if err := json.Unmarshal(payload, &claims); err != nil {
		return Claims{}, err
	}
	expireAt, err := time.Parse("2006-01-02", claims.ExpireAt)
	if err != nil {
		return Claims{}, err
	}
	if now.After(expireAt.Add(7 * 24 * time.Hour)) {
		return Claims{}, fmt.Errorf("license expired")
	}
	return claims, nil
}

func Contains(list []string, value string) bool {
	for _, item := range list {
		if item == value {
			return true
		}
	}
	return false
}
```

- [ ] **Step 7: Run domain, crypto, and license tests**

Run:

```bash
cd server && go test ./plugin/lark_kingdee/internal/domain ./plugin/lark_kingdee/internal/crypto ./plugin/lark_kingdee/internal/license -count=1
```

Expected: PASS.

### Task 3: Mapping Engine and Master-Data Lookup

**Files:**
- Create: `server/plugin/lark_kingdee/internal/mapping/engine.go`
- Create: `server/plugin/lark_kingdee/internal/mapping/types.go`
- Test: `server/plugin/lark_kingdee/internal/mapping/engine_test.go`

**Interfaces:**
- Consumes: `[]mapping.Rule`, `mapping.SourceApproval`, and `mapping.MasterDataResolver`.
- Produces: `mapping.Engine.BuildBill(source SourceApproval, rules []Rule) (map[string]any, []FieldResult, error)`.

- [ ] **Step 1: Write mapping tests**

Create tests for direct fields, constants, decimals, dates, dictionary lookup, required field failure, and line item mapping:

```go
package mapping

import "testing"

type fakeResolver map[string]string

func (f fakeResolver) Resolve(mappingType, sourceCode, sourceName string) (string, bool) {
	return f[mappingType+":"+sourceCode+":"+sourceName], f[mappingType+":"+sourceCode+":"+sourceName] != ""
}

func TestBuildBillMapsHeaderAndEntry(t *testing.T) {
	engine := NewEngine(fakeResolver{"expense_type::差旅费": "EXP_TRAVEL"})
	source := SourceApproval{Fields: map[string]any{"reason": "差旅报销", "amount": "12.30", "expenseType": "差旅费"}}
	rules := []Rule{
		{TargetPath: "FNote", SourceType: SourceTypeLarkField, SourceKey: "reason", Required: true},
		{TargetPath: "FCURRENCYID.FNumber", SourceType: SourceTypeConstant, SourceKey: "PRE001"},
		{TargetPath: "FEntity.0.FAMOUNTFOR", SourceType: SourceTypeLarkField, SourceKey: "amount", TransformType: TransformDecimal, Required: true},
		{TargetPath: "FEntity.0.FCOSTID.FNumber", SourceType: SourceTypeDictionary, SourceKey: "expenseType", DictionaryType: "expense_type", Required: true},
	}
	bill, results, err := engine.BuildBill(source, rules)
	if err != nil {
		t.Fatal(err)
	}
	if bill["FNote"] != "差旅报销" {
		t.Fatalf("unexpected note: %#v", bill["FNote"])
	}
	if len(results) != 4 {
		t.Fatalf("expected 4 field results, got %d", len(results))
	}
}
```

- [ ] **Step 2: Run failing mapping tests**

Run:

```bash
cd server && go test ./plugin/lark_kingdee/internal/mapping -run TestBuildBillMapsHeaderAndEntry -count=1
```

Expected: FAIL because mapping package does not exist.

- [ ] **Step 3: Implement mapping types**

Create `types.go` with these exported names:

```go
package mapping

type SourceType string

const (
	SourceTypeLarkField SourceType = "lark_field"
	SourceTypeConstant  SourceType = "constant"
	SourceTypeDictionary SourceType = "dictionary"
	SourceTypeFunction  SourceType = "function"
)

type TransformType string

const (
	TransformNone    TransformType = "none"
	TransformTrim    TransformType = "trim"
	TransformDate    TransformType = "date"
	TransformDecimal TransformType = "decimal"
	TransformSum     TransformType = "sum"
)

type Rule struct {
	TargetPath     string
	SourceType     SourceType
	SourceKey      string
	TransformType  TransformType
	DictionaryType string
	Required       bool
	DefaultValue   string
}

type SourceApproval struct {
	ApprovalCode string
	InstanceCode string
	ApplicantID  string
	DepartmentID string
	Fields       map[string]any
	Attachments  []Attachment
}

type Attachment struct {
	FileToken string
	FileName  string
	FileSize  int64
}

type FieldResult struct {
	TargetPath string `json:"targetPath"`
	SourceKey  string `json:"sourceKey"`
	Value      any    `json:"value"`
	Success    bool   `json:"success"`
	Message    string `json:"message"`
}

type MasterDataResolver interface {
	Resolve(mappingType, sourceCode, sourceName string) (targetCode string, ok bool)
}
```

- [ ] **Step 4: Implement mapping engine**

Create `engine.go` with deterministic path assignment. Support dotted object paths and numeric array segments such as `FEntity.0.FAMOUNTFOR`. Required-field failures must return an error containing the target path.

- [ ] **Step 5: Run all mapping tests**

Run:

```bash
cd server && go test ./plugin/lark_kingdee/internal/mapping -count=1
```

Expected: PASS.

### Task 4: Kingdee K3Cloud Adapter

**Files:**
- Create: `server/plugin/lark_kingdee/internal/kingdee/client.go`
- Create: `server/plugin/lark_kingdee/internal/kingdee/types.go`
- Test: `server/plugin/lark_kingdee/internal/kingdee/client_test.go`

**Interfaces:**
- Consumes: `kingdee.Config`, bill payload `map[string]any`.
- Produces: `kingdee.Adapter` with `Login`, `SaveBill`, `SubmitBill`, `QueryBill`, `NormalizeError`.

- [ ] **Step 1: Write HTTP adapter tests with httptest**

Create tests that verify login posts to `Kingdee.BOS.WebApi.ServicesStub.AuthService.ValidateUser.common.kdsvc`, save posts form-encoded JSON to the configured form ID, session cookie is reused, and failed Kingdee response becomes a normalized error.

- [ ] **Step 2: Implement adapter types**

Create `types.go`:

```go
package kingdee

import "context"

type Config struct {
	ServerURL    string
	DataCenterID string
	Username     string
	Password     string
	Locale       string
}

type SaveRequest struct {
	FormID string
	Bill   map[string]any
}

type SaveResult struct {
	BillID string
	BillNo string
	Raw    string
}

type SubmitResult struct {
	BillID string
	BillNo string
	Raw    string
}

type Adapter interface {
	Login(ctx context.Context, cfg Config) error
	SaveBill(ctx context.Context, req SaveRequest) (SaveResult, error)
	SubmitBill(ctx context.Context, formID string, billIDs []string) (SubmitResult, error)
	QueryBill(ctx context.Context, formID string, filter string) (string, error)
	NormalizeError(raw string) error
}
```

- [ ] **Step 3: Implement HTTP client**

Create `client.go` using `net/http`, `http.Client`, and `cookiejar`. Keep `http.Client` injectable through `NewHTTPAdapter(baseURL string, client *http.Client)` so tests can use `httptest.Server`.

- [ ] **Step 4: Run Kingdee adapter tests**

Run:

```bash
cd server && go test ./plugin/lark_kingdee/internal/kingdee -count=1
```

Expected: PASS.

### Task 5: Connection, Template, and Mapping CRUD Services

**Files:**
- Create API, router, service files for lark connections, kingdee connections, approval templates, field mappings, and master-data mappings.
- Create request/response DTOs in `server/plugin/lark_kingdee/model/request/common.go` and `server/plugin/lark_kingdee/model/response/common.go`.
- Test: `server/plugin/lark_kingdee/service/config_service_test.go`

**Interfaces:**
- Consumes: `global.GVA_DB`, `crypto.SecretBox`, model structs from Task 1.
- Produces: authenticated admin endpoints under `/lark-kingdee/*` and service methods used by frontend and task orchestration.

- [ ] **Step 1: Write service tests with sqlite in memory**

Create `config_service_test.go` that opens a GORM sqlite database, AutoMigrates plugin models, creates a Lark connection with plain secrets, asserts stored secrets differ from input, updates status, creates a template, and lists field mappings with pagination.

- [ ] **Step 2: Implement request DTOs**

Create DTOs with explicit fields:

```go
type LarkConnectionCreate struct {
	Name              string `json:"name" binding:"required"`
	AppID             string `json:"appId" binding:"required"`
	AppSecret         string `json:"appSecret" binding:"required"`
	EncryptKey        string `json:"encryptKey"`
	VerificationToken string `json:"verificationToken"`
	TenantKey         string `json:"tenantKey"`
}

type IDReq struct { ID uint `json:"id" form:"id" binding:"required"` }

type StatusReq struct {
	ID     uint   `json:"id" binding:"required"`
	Status string `json:"status" binding:"required,oneof=enabled disabled"`
}
```

Add equivalent DTOs for Kingdee connection, approval template, field mapping, master-data mapping, test mapping, retry, cancel, and resubmit.

- [ ] **Step 3: Implement services**

Each service method receives DTOs or models and returns Go values/errors. Do not pass `*gin.Context` into services. Use `global.GVA_DB` consistently with existing GVA code.

- [ ] **Step 4: Implement API handlers**

Follow `server/plugin/announcement/api/info.go`: bind JSON/query, call service, log `global.GVA_LOG.Error`, and respond through `response.OkWithData`, `response.OkWithDetailed`, or `response.FailWithMessage`.

- [ ] **Step 5: Implement routers**

Private route groups:

```text
/lark-kingdee/lark-connections
/lark-kingdee/kingdee-connections
/lark-kingdee/approval-templates
/lark-kingdee/field-mappings
/lark-kingdee/master-data-mappings
```

Mutating endpoints must use `middleware.OperationRecord()`.

- [ ] **Step 6: Run config service tests**

Run:

```bash
cd server && go test ./plugin/lark_kingdee/service -run TestConfigServices -count=1
```

Expected: PASS.

### Task 6: Feishu Event Ingestion and Sync Task Idempotency

**Files:**
- Create: `server/plugin/lark_kingdee/internal/lark/client.go`
- Create: `server/plugin/lark_kingdee/api/lark_event.go`
- Create: `server/plugin/lark_kingdee/router/lark_event.go`
- Create: `server/plugin/lark_kingdee/service/lark_event.go`
- Test: `server/plugin/lark_kingdee/service/lark_event_test.go`

**Interfaces:**
- Consumes: approval template records, event payload, `lark.ApprovalClient`.
- Produces: event log rows and unique sync tasks with idempotency key `tenant_id + template_id + lark_instance_code`.

- [ ] **Step 1: Write event idempotency tests**

The test must seed one enabled template, call `HandleApprovalEvent` twice with the same instance code, and assert one `LarkEventLog` and one `SyncTask` exist while duplicate count increments.

- [ ] **Step 2: Implement Feishu client interface**

Create `internal/lark/client.go`:

```go
package lark

import "context"

type ApprovalInstance struct {
	ApprovalCode string
	InstanceCode string
	Status       string
	ApplicantID  string
	DepartmentID string
	Fields       map[string]any
	Attachments  []Attachment
}

type Attachment struct {
	FileToken string
	FileName  string
	FileSize  int64
}

type ApprovalClient interface {
	GetApprovalInstance(ctx context.Context, approvalCode, instanceCode string) (ApprovalInstance, error)
	GetAttachmentMeta(ctx context.Context, fileToken string) (Attachment, error)
}
```

- [ ] **Step 3: Implement event service**

Service method signature:

```go
func (s *larkEvent) HandleApprovalEvent(input request.LarkApprovalEvent) (response.EventIngestResult, error)
```

Rules:

- Return `ignored` for non-approved status.
- Return `ignored` for unbound approval definition.
- Insert or update `lk_lark_event_log` by `event_key`.
- Create `lk_sync_task` only once per idempotency key.
- Initial task status is `pending`.

- [ ] **Step 4: Implement public callback API**

Route:

```http
POST /lark-kingdee/lark/events
```

The API handler must support Feishu challenge response and normal event payload. It must return quickly after local event/task persistence.

- [ ] **Step 5: Run event tests**

Run:

```bash
cd server && go test ./plugin/lark_kingdee/service -run TestHandleApprovalEvent -count=1
```

Expected: PASS.

### Task 7: Sync Task Orchestrator, Retry, and Compensation

**Files:**
- Create: `server/plugin/lark_kingdee/internal/task/orchestrator.go`
- Create: `server/plugin/lark_kingdee/service/sync_task.go`
- Create: `server/plugin/lark_kingdee/api/sync_task.go`
- Create: `server/plugin/lark_kingdee/router/sync_task.go`
- Test: `server/plugin/lark_kingdee/internal/task/orchestrator_test.go`

**Interfaces:**
- Consumes: pending `SyncTask`, Feishu client, mapping engine, Kingdee adapter, task log writer.
- Produces: `success`, `failed`, or `partial_success` task status; target bill number/id; structured step logs.

- [ ] **Step 1: Write orchestrator tests with fake clients**

Create tests for:

- success path: fetch Feishu, map fields, save Kingdee, update task success.
- mapping failure: set `failed` and `mapping_error` without calling Kingdee.
- Save success Submit failure: set `partial_success` and keep Kingdee bill id.
- temporary Kingdee login failure: schedule next retry with retry count incremented.

- [ ] **Step 2: Implement orchestrator interface**

Use this constructor:

```go
type Orchestrator struct {
	DB       *gorm.DB
	Lark     lark.ApprovalClient
	Kingdee  kingdee.Adapter
	Mapper   *mapping.Engine
	Now      func() time.Time
}

func (o *Orchestrator) Run(ctx context.Context, taskID uint) error
```

- [ ] **Step 3: Implement step logging**

Every run writes `SyncTaskLog` rows for `fetch_lark`, `map_fields`, `map_master_data`, `save_kingdee`, `submit_kingdee`, and `sync_attachment` when the step is executed. Store summaries without secrets.

- [ ] **Step 4: Implement retry scheduling**

Use retry delays of 1 minute, 5 minutes, 15 minutes, and 60 minutes. After the fourth retry, set status `failed`. Only temporary errors from `domain.ErrorType.IsTemporary()` can be scheduled automatically.

- [ ] **Step 5: Implement admin task actions**

Private endpoints:

```http
GET  /lark-kingdee/sync-tasks
GET  /lark-kingdee/sync-tasks/detail
POST /lark-kingdee/sync-tasks/retry
POST /lark-kingdee/sync-tasks/cancel
POST /lark-kingdee/sync-tasks/resubmit-kingdee
```

Manual retry must write an operation log row and set the task to `retrying` before execution.

- [ ] **Step 6: Run orchestrator tests**

Run:

```bash
cd server && go test ./plugin/lark_kingdee/internal/task ./plugin/lark_kingdee/service -run 'TestOrchestrator|TestSyncTask' -count=1
```

Expected: PASS.

### Task 8: Dashboard and License Admin APIs

**Files:**
- Create: `server/plugin/lark_kingdee/service/dashboard.go`
- Create: `server/plugin/lark_kingdee/api/dashboard.go`
- Create: `server/plugin/lark_kingdee/router/dashboard.go`
- Create: `server/plugin/lark_kingdee/service/license.go`
- Create: `server/plugin/lark_kingdee/api/license.go`
- Create: `server/plugin/lark_kingdee/router/license.go`
- Test: `server/plugin/lark_kingdee/service/dashboard_license_test.go`

**Interfaces:**
- Consumes: task rows and license files.
- Produces: dashboard summary, license upload/reload/status endpoints.

- [ ] **Step 1: Write dashboard and license tests**

Tests must seed tasks with today/month timestamps and assert `todayTotal`, `todaySuccess`, `todayFailed`, `pending`, `monthTotal`, `monthlyLimit`, and `licenseExpireAt` match expected values. License test must verify invalid signatures persist `signature_valid=false` and valid signatures persist `signature_valid=true`.

- [ ] **Step 2: Implement dashboard summary service**

Signature:

```go
func (s *dashboard) Summary() (response.DashboardSummary, error)
```

Use database counts grouped by task status and current month.

- [ ] **Step 3: Implement license upload and reload service**

Signature:

```go
func (s *licenseService) Load(raw []byte) (model.LicenseInfo, error)
```

Persist allowed app ids, account ids, modules, and limits as JSON text. Do not store the private signing key anywhere in the application.

- [ ] **Step 4: Implement routes and API handlers**

Private endpoints:

```http
GET  /lark-kingdee/dashboard/summary
GET  /lark-kingdee/license
POST /lark-kingdee/license/upload
POST /lark-kingdee/license/reload
```

- [ ] **Step 5: Run dashboard/license tests**

Run:

```bash
cd server && go test ./plugin/lark_kingdee/service -run 'TestDashboard|TestLicense' -count=1
```

Expected: PASS.

### Task 9: Frontend API Client and Admin Pages

**Files:**
- Create: `web/src/plugin/larkKingdee/api/index.js`
- Create all Vue files and components listed in File Structure.

**Interfaces:**
- Consumes: backend endpoints from Tasks 5-8 and `web/src/utils/request.ts` response handling.
- Produces: admin pages for dashboard, connections, templates, mappings, task detail/retry, and license status.

- [ ] **Step 1: Create API client functions**

Create `web/src/plugin/larkKingdee/api/index.js`:

```js
import service from '@/utils/request'

export const getDashboardSummary = () => service({ url: '/lark-kingdee/dashboard/summary', method: 'get' })
export const getLarkConnections = (params) => service({ url: '/lark-kingdee/lark-connections', method: 'get', params })
export const createLarkConnection = (data) => service({ url: '/lark-kingdee/lark-connections', method: 'post', data })
export const updateLarkConnection = (data) => service({ url: '/lark-kingdee/lark-connections', method: 'put', data })
export const testLarkConnection = (data) => service({ url: '/lark-kingdee/lark-connections/test', method: 'post', data })
export const getKingdeeConnections = (params) => service({ url: '/lark-kingdee/kingdee-connections', method: 'get', params })
export const createKingdeeConnection = (data) => service({ url: '/lark-kingdee/kingdee-connections', method: 'post', data })
export const updateKingdeeConnection = (data) => service({ url: '/lark-kingdee/kingdee-connections', method: 'put', data })
export const testKingdeeConnection = (data) => service({ url: '/lark-kingdee/kingdee-connections/test', method: 'post', data })
export const getApprovalTemplates = (params) => service({ url: '/lark-kingdee/approval-templates', method: 'get', params })
export const saveApprovalTemplate = (data) => service({ url: '/lark-kingdee/approval-templates', method: data.ID ? 'put' : 'post', data })
export const getFieldMappings = (params) => service({ url: '/lark-kingdee/field-mappings', method: 'get', params })
export const saveFieldMapping = (data) => service({ url: '/lark-kingdee/field-mappings', method: data.ID ? 'put' : 'post', data })
export const getMasterDataMappings = (params) => service({ url: '/lark-kingdee/master-data-mappings', method: 'get', params })
export const saveMasterDataMapping = (data) => service({ url: '/lark-kingdee/master-data-mappings', method: data.ID ? 'put' : 'post', data })
export const getSyncTasks = (params) => service({ url: '/lark-kingdee/sync-tasks', method: 'get', params })
export const getSyncTaskDetail = (params) => service({ url: '/lark-kingdee/sync-tasks/detail', method: 'get', params })
export const retrySyncTask = (data) => service({ url: '/lark-kingdee/sync-tasks/retry', method: 'post', data })
export const cancelSyncTask = (data) => service({ url: '/lark-kingdee/sync-tasks/cancel', method: 'post', data })
export const resubmitKingdee = (data) => service({ url: '/lark-kingdee/sync-tasks/resubmit-kingdee', method: 'post', data })
export const getLicense = () => service({ url: '/lark-kingdee/license', method: 'get' })
export const uploadLicense = (data) => service({ url: '/lark-kingdee/license/upload', method: 'post', data })
```

- [ ] **Step 2: Implement reusable status tag**

Create `components/statusTag.vue` mapping `success`, `partial_success`, `failed`, `pending`, `processing`, `retrying`, `ignored`, and `cancelled` to Element Plus tag types and Chinese labels.

- [ ] **Step 3: Implement dashboard page**

`dashboard.vue` must show today total, today success, today failed, pending, month usage, monthly limit, license expiry, and recent failure table.

- [ ] **Step 4: Implement connection pages**

`larkConnection.vue` and `kingdeeConnection.vue` must follow the existing GVA table + drawer style. Secret fields are write-only: never render stored secrets back to the user.

- [ ] **Step 5: Implement template and mapping pages**

`approvalTemplate.vue` lists templates and opens drawers for template editing. `fieldMapping.vue` groups header and entry mappings. `masterDataMapping.vue` supports filtering by mapping type and batch text paste using rows `sourceCode,sourceName,targetCode,targetName`.

- [ ] **Step 6: Implement task and license pages**

`syncTask.vue` lists tasks, shows detail drawer with approval info, mapping result, step logs, and action buttons. `license.vue` shows edition, expiry, limits, modules, and upload box.

- [ ] **Step 7: Run frontend checks**

Run:

```bash
cd web && npm run lint
cd web && npm run typecheck
```

Expected: both commands complete without errors.

### Task 10: Deployment Package and Operator Documentation

**Files:**
- Create deployment files listed in File Structure.
- Create: `aiDoc/modules/lark-kingdee-approval-gateway.md`
- Create: `aiDoc/frontend-backend/lark-kingdee-approval-gateway-contract.md`

**Interfaces:**
- Consumes: backend/frontend commands and endpoint contract.
- Produces: repeatable private-deployment package layout and AI-maintained module/contract documentation.

- [ ] **Step 1: Write Docker Compose deployment files**

Create `deploy/lark-kingdee/docker-compose.yml` with services `gateway-api`, `gateway-web`, `mysql`, and optional `redis`. The compose file must mount `./license.lic`, `./config`, and `./logs` into the API container.

- [ ] **Step 2: Write `.env.example`**

Include concrete variables:

```dotenv
GATEWAY_HTTP_PORT=8888
MYSQL_ROOT_PASSWORD=change-me-root
MYSQL_DATABASE=lark_kingdee_gateway
MYSQL_USER=gateway
MYSQL_PASSWORD=change-me-gateway
REDIS_PASSWORD=change-me-redis
SECRET_BOX_KEY=0123456789abcdef0123456789abcdef
LICENSE_PUBLIC_KEY_BASE64=replace-with-ed25519-public-key
```

- [ ] **Step 3: Write operator docs**

Create the five deployment docs with exact sections:

```markdown
# Deployment
## Server Requirements
## Files in the Package
## Configure Environment
## Load Images
## Start Services
## Health Check
## Upgrade
## Rollback
```

```markdown
# Feishu App Setup
## Create App
## Add Approval Permissions
## Configure Event Subscription
## Configure Callback URL
## Copy Credentials into Gateway
## Test Connection
```

```markdown
# Kingdee API Setup
## Confirm K3Cloud WebAPI URL
## Create Integration User
## Grant Form Permissions
## Record Data Center and Account Values
## Test Login
## Test Save
```

```markdown
# Template Configuration Guide
## Expense Reimbursement Template
## Payment Request Template
## Field Mapping
## Master Data Mapping
## Test Sync
```

```markdown
# Troubleshooting
## Feishu Callback Fails
## Kingdee Login Fails
## Required Field Missing
## Master Data Missing
## Save Success Submit Failure
## License Expired
```

- [ ] **Step 4: Update AI docs**

`aiDoc/modules/lark-kingdee-approval-gateway.md` must describe module boundaries, owned tables, services, and extension points. `aiDoc/frontend-backend/lark-kingdee-approval-gateway-contract.md` must list every endpoint, method, request DTO, and response DTO.

- [ ] **Step 5: Validate docs and compose syntax**

Run:

```bash
git diff --check -- deploy/lark-kingdee aiDoc/modules/lark-kingdee-approval-gateway.md aiDoc/frontend-backend/lark-kingdee-approval-gateway-contract.md
docker compose -f deploy/lark-kingdee/docker-compose.yml config
```

Expected: `git diff --check` has no output; Docker Compose config renders services without syntax errors.

### Task 11: End-to-End Verification and Release Gate

**Files:**
- Modify only files from previous tasks when defects are found.
- Create: `docs/superpowers/verification/2026-08-09-lark-kingdee-approval-gateway.md`

**Interfaces:**
- Consumes: all implemented backend, frontend, deployment, and docs changes.
- Produces: verification evidence for the saleable MVP.

- [ ] **Step 1: Run backend test suite for the plugin**

Run:

```bash
cd server && go test ./plugin/lark_kingdee/... -count=1
```

Expected: PASS.

- [ ] **Step 2: Run repository backend smoke tests**

Run:

```bash
cd server && go test ./utils/... ./service/system/... -count=1
```

Expected: PASS or only pre-existing unrelated failures documented with exact failing package and error.

- [ ] **Step 3: Run frontend checks**

Run:

```bash
cd web && npm run lint
cd web && npm run typecheck
cd web && npm run build
```

Expected: all commands complete successfully.

- [ ] **Step 4: Exercise the approval-to-task flow with local HTTP fixtures**

Use local test servers or mocked services to simulate:

1. Feishu approved event callback.
2. Approval detail fetch with applicant, department, amount, expense type, and one attachment.
3. Kingdee login success.
4. Kingdee Save success.
5. Optional Submit success.

Verify in the database that one event log, one sync task, one task log per executed step, and one target bill number are stored.

- [ ] **Step 5: Exercise failure recovery**

Simulate missing master-data mapping and verify task status `failed` with `master_data_error`. Add the mapping, trigger manual retry, and verify the task becomes `success` without creating a second Kingdee bill.

- [ ] **Step 6: Write verification evidence**

Create `docs/superpowers/verification/2026-08-09-lark-kingdee-approval-gateway.md` with sections:

```markdown
# Feishu Kingdee Approval Gateway Verification
## Backend Tests
## Frontend Checks
## Approval-to-Kingdee Success Flow
## Duplicate Event Idempotency
## Master-Data Failure and Manual Retry
## License Limit Checks
## Known Issues
```

If there are no known issues, write `No known issues after the verification commands above.` under Known Issues.

- [ ] **Step 7: Final diff review**

Run:

```bash
git status --short
git diff --check
git diff --stat
```

Expected: only planned files changed; `git diff --check` has no output.

## Red-Flag Review

- Spec coverage: Tasks 1-2 cover plugin shell, models, secrets, and license; Tasks 3-7 cover mapping, Feishu event ingestion, Kingdee adapter, sync state, idempotency, retry, and compensation; Task 8 covers dashboard/license APIs; Task 9 covers frontend pages; Task 10 covers deployment/docs; Task 11 covers verification.
- Ambiguity check: MVP is explicitly limited to Feishu approval completion into K3Cloud payable/payment-preparation bills; no reverse flow, vouchers, SaaS tenancy, or full rule engine are included.
- Type consistency: Shared names are fixed as `lark_kingdee`, `larkKingdee`, `TaskStatusPartialSuccess`, `ErrorTypeMasterData`, `mapping.Engine.BuildBill`, `kingdee.Adapter`, and `lark.ApprovalClient`.

package integration_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	integrationModel "github.com/flipped-aurora/gin-vue-admin/server/model/integration"
	"github.com/flipped-aurora/gin-vue-admin/server/model/system"
	integrationRouter "github.com/flipped-aurora/gin-vue-admin/server/router/integration"
	integrationService "github.com/flipped-aurora/gin-vue-admin/server/service/integration"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func connectionRouter(t *testing.T) (*gin.Engine, *gorm.DB) {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	sqlDB.SetMaxOpenConns(1)
	require.NoError(t, db.AutoMigrate(&integrationModel.KingdeeLingxingConfig{}, &system.SysOperationRecord{}))
	previousDB, previousLog := global.GVA_DB, global.GVA_LOG
	global.GVA_DB, global.GVA_LOG = db, zap.NewNop()
	t.Cleanup(func() { global.GVA_DB, global.GVA_LOG = previousDB, previousLog; _ = sqlDB.Close() })
	gin.SetMode(gin.TestMode)
	router := gin.New()
	(&integrationRouter.KingdeeLingxingRouter{}).InitKingdeeLingxingRouter(router.Group(""))
	return router, db
}

func requestJSON(t *testing.T, router http.Handler, method, path string, body any) map[string]json.RawMessage {
	t.Helper()
	encoded, err := json.Marshal(body)
	require.NoError(t, err)
	req := httptest.NewRequest(method, "/integration/kingdeeLingxing"+path, strings.NewReader(string(encoded)))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)
	var response map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &response))
	return response
}

func TestSavedConnectionAuthenticatesUsingDeploymentKey(t *testing.T) {
	t.Setenv("INTEGRATION_SECRET_KEY", "0123456789abcdef0123456789abcdef")
	router, db := connectionRouter(t)
	var calls atomic.Int32
	remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if !assert.NoError(t, r.ParseMultipartForm(4096)) {
			return
		}
		defer r.MultipartForm.RemoveAll()
		assert.Equal(t, "local-test-app", r.FormValue("appId"))
		assert.Equal(t, "local-private-secret", r.FormValue("appSecret"))
		fmt.Fprint(w, `{"code":"200","data":{"access_token":"local-private-token"}}`)
	}))
	defer remote.Close()
	response := requestJSON(t, router, http.MethodPost, "/config", map[string]any{"name": "test", "systemType": "lingxing", "baseUrl": remote.URL, "appKey": "local-test-app", "appSecret": "local-private-secret"})
	require.JSONEq(t, `0`, string(response["code"]))
	var stored integrationModel.KingdeeLingxingConfig
	require.NoError(t, db.First(&stored).Error)
	codec, err := integrationService.NewSecretCodec("0123456789abcdef0123456789abcdef")
	require.NoError(t, err)
	secret, err := codec.Decrypt(stored.AppSecretEncrypted)
	require.NoError(t, err)
	require.Equal(t, "local-private-secret", secret)
	response = requestJSON(t, router, http.MethodPost, "/config/testConnection", map[string]any{"id": stored.ID, "systemType": "lingxing"})
	var result struct {
		OK bool `json:"ok"`
	}
	require.NoError(t, json.Unmarshal(response["data"], &result))
	require.True(t, result.OK)
	require.Equal(t, int32(1), calls.Load())
	require.NotContains(t, string(response["data"]), "local-private-token")
}

func TestConfigurationWriteAuditDoesNotStoreCredentials(t *testing.T) {
	t.Setenv("INTEGRATION_SECRET_KEY", "0123456789abcdef0123456789abcdef")
	router, db := connectionRouter(t)
	response := requestJSON(t, router, http.MethodPost, "/config", map[string]any{"name": "test", "systemType": "kingdee", "baseUrl": "https://example.com/K3Cloud", "username": "private-user", "password": "private-password", "appSecret": "private-secret"})
	require.JSONEq(t, `0`, string(response["code"]))
	// Even invalid input must not be copied into audit bodies or errors.
	req := httptest.NewRequest(http.MethodPut, "/integration/kingdeeLingxing/config", strings.NewReader(`{"password":"private-password",`))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	var records []system.SysOperationRecord
	require.NoError(t, db.Order("id").Find(&records).Error)
	require.Len(t, records, 2)
	for _, record := range records {
		encoded, err := json.Marshal(record)
		require.NoError(t, err)
		for _, secret := range []string{"private-user", "private-password", "private-secret"} {
			require.NotContains(t, string(encoded), secret)
		}
		require.Equal(t, "/integration/kingdeeLingxing/config", record.Path)
		require.Equal(t, http.StatusOK, record.Status)
	}
}

func TestConfigurationAPIRejectsMissingKeyAndDatabase(t *testing.T) {
	for _, key := range []string{"", "invalid"} {
		t.Run("key="+key, func(t *testing.T) {
			t.Setenv("INTEGRATION_SECRET_KEY", key)
			router, _ := connectionRouter(t)
			response := requestJSON(t, router, http.MethodPost, "/config", map[string]any{"name": "test", "systemType": "lingxing", "baseUrl": "https://example.com", "appSecret": "private-secret"})
			require.NotEqual(t, "0", string(response["code"]))
			require.NotContains(t, string(response["msg"]), "private-secret")
		})
	}
	// The list route has no audit middleware and must fail explicitly without DB.
	router, _ := connectionRouter(t)
	global.GVA_DB = nil
	response := requestJSON(t, router, http.MethodGet, "/configList", nil)
	require.NotEqual(t, "0", string(response["code"]))
	t.Setenv("INTEGRATION_SECRET_KEY", "0123456789abcdef0123456789abcdef")
	require.NotPanics(t, func() {
		response := requestJSON(t, router, http.MethodPost, "/config", map[string]any{"name": "test", "systemType": "lingxing", "baseUrl": "https://example.com"})
		require.NotEqual(t, "0", string(response["code"]))
	})
}

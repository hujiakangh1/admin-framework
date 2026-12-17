package integration_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	integrationModel "github.com/flipped-aurora/gin-vue-admin/server/model/integration"
	"github.com/flipped-aurora/gin-vue-admin/server/model/system"
	integrationRouter "github.com/flipped-aurora/gin-vue-admin/server/router/integration"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func syncRouter(t *testing.T) (*gin.Engine, *gorm.DB) {
	t.Helper()
	t.Setenv("INTEGRATION_SECRET_KEY", "0123456789abcdef0123456789abcdef")
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	sqlDB.SetMaxOpenConns(1)
	require.NoError(t, db.AutoMigrate(&integrationModel.KingdeeLingxingConfig{}, &integrationModel.KingdeeLingxingMapping{}, &integrationModel.KingdeeLingxingCursor{}, &integrationModel.KingdeeLingxingRecord{}, &integrationModel.KingdeeLingxingRunLog{}, &integrationModel.KingdeeLingxingSchedule{}, &system.SysOperationRecord{}))
	previousDB, previousLog := global.GVA_DB, global.GVA_LOG
	global.GVA_DB, global.GVA_LOG = db, zap.NewNop()
	t.Cleanup(func() { global.GVA_DB, global.GVA_LOG = previousDB, previousLog; _ = sqlDB.Close() })
	gin.SetMode(gin.TestMode)
	router := gin.New()
	(&integrationRouter.KingdeeLingxingRouter{}).InitKingdeeLingxingRouter(router.Group(""))
	return router, db
}

func seedDefaults(t *testing.T, db *gorm.DB) {
	t.Helper()
	for _, systemType := range []string{integrationModel.SystemTypeKingdee, integrationModel.SystemTypeLingxing} {
		require.NoError(t, db.Create(&integrationModel.KingdeeLingxingConfig{Name: systemType, SystemType: systemType, BaseURL: "https://" + systemType + ".example.com", IsActive: true, IsDefault: true}).Error)
	}
}

func getJSON(t *testing.T, router http.Handler, path string) map[string]json.RawMessage {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/integration/kingdeeLingxing"+path, nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)
	var response map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &response))
	return response
}

func messageOf(t *testing.T, response map[string]json.RawMessage) string {
	t.Helper()
	var msg string
	require.NoError(t, json.Unmarshal(response["msg"], &msg))
	return msg
}

func TestRunSyncRequiresDefaultConnections(t *testing.T) {
	router, db := syncRouter(t)
	response := requestJSON(t, router, http.MethodPost, "/sync/warehouse/run", map[string]any{})
	require.NotEqual(t, "0", string(response["code"]))
	require.Contains(t, messageOf(t, response), "默认连接")
	var count int64
	require.NoError(t, db.Model(&integrationModel.KingdeeLingxingRunLog{}).Count(&count).Error)
	require.Zero(t, count)
}

func TestRunWarehouseSyncRecordsConnectorFailure(t *testing.T) {
	router, db := syncRouter(t)
	// Seeded connections carry no credentials, so the Kingdee login fails
	// before any network call and the run is recorded as failed.
	seedDefaults(t, db)
	response := requestJSON(t, router, http.MethodPost, "/sync/warehouse/run", map[string]any{"fullSync": true})
	require.NotEqual(t, "0", string(response["code"]))
	require.Contains(t, messageOf(t, response), "运行日志")
	var run struct {
		RunID       string `json:"runId"`
		Status      string `json:"status"`
		FailedCount int    `json:"failedCount"`
	}
	require.NoError(t, json.Unmarshal(response["data"], &run))
	require.NotEmpty(t, run.RunID)
	require.Equal(t, integrationModel.RunStatusFailed, run.Status)

	logs := getJSON(t, router, "/sync/logList?page=1&pageSize=10")
	require.JSONEq(t, `0`, string(logs["code"]))
	var page struct {
		Total int64 `json:"total"`
		List  []struct {
			RunID string `json:"runId"`
		} `json:"list"`
	}
	require.NoError(t, json.Unmarshal(logs["data"], &page))
	require.EqualValues(t, 1, page.Total)
	require.Equal(t, run.RunID, page.List[0].RunID)
}

func TestRunSalesOrderSyncRejectsBadTime(t *testing.T) {
	router, db := syncRouter(t)
	seedDefaults(t, db)
	response := requestJSON(t, router, http.MethodPost, "/sync/salesOrder/run", map[string]any{"startTime": "2026-12-01 00:00:00"})
	require.NotEqual(t, "0", string(response["code"]))
	require.Contains(t, messageOf(t, response), "startTime")
}

func TestSyncRecordQueries(t *testing.T) {
	router, db := syncRouter(t)
	record := integrationModel.KingdeeLingxingRecord{RunID: "run-1", SyncType: integrationModel.SyncTypeWarehouseKingdeeToLingxing, SourceSystem: "kingdee", SourceBizNo: "WH-A", TargetSystem: "lingxing", TargetBizType: "warehouse", IdempotencyKey: "k1", Status: integrationModel.SyncStatusFailed, LastErrorMessage: "boom"}
	require.NoError(t, db.Create(&record).Error)

	list := getJSON(t, router, "/sync/recordList?status=failed&sourceBizNo=wh")
	require.JSONEq(t, `0`, string(list["code"]))
	require.Contains(t, string(list["data"]), `"total":1`)

	detail := getJSON(t, router, "/sync/record?id=1")
	require.JSONEq(t, `0`, string(detail["code"]))
	require.Contains(t, string(detail["data"]), `"lastErrorMessage":"boom"`)

	missing := getJSON(t, router, "/sync/record?id=99")
	require.NotEqual(t, "0", string(missing["code"]))

	retry := requestJSON(t, router, http.MethodPost, "/sync/retry", map[string]any{"recordId": 99})
	require.NotEqual(t, "0", string(retry["code"]))
}

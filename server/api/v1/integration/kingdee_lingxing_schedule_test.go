package integration_test

import (
	"encoding/json"
	"net/http"
	"testing"

	integrationModel "github.com/flipped-aurora/gin-vue-admin/server/model/integration"
	systemReq "github.com/flipped-aurora/gin-vue-admin/server/model/system/request"
	integrationRouter "github.com/flipped-aurora/gin-vue-admin/server/router/integration"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

const scheduleOperatorID = 42

// scheduleRouter is syncRouter with a logged-in user, so handlers can read the operator ID.
func scheduleRouter(t *testing.T) (*gin.Engine, *gorm.DB) {
	t.Helper()
	_, db := syncRouter(t)
	router := gin.New()
	router.Use(func(c *gin.Context) {
		c.Set("claims", &systemReq.CustomClaims{BaseClaims: systemReq.BaseClaims{ID: scheduleOperatorID}})
	})
	(&integrationRouter.KingdeeLingxingRouter{}).InitKingdeeLingxingRouter(router.Group(""))
	return router, db
}

type scheduleListData struct {
	List      []integrationModel.KingdeeLingxingSchedule `json:"list"`
	Intervals []int                                      `json:"intervals"`
}

func TestGetScheduleListReturnsDefaults(t *testing.T) {
	router, _ := scheduleRouter(t)
	response := getJSON(t, router, "/sync/scheduleList")
	require.Equal(t, "0", string(response["code"]))
	var data scheduleListData
	require.NoError(t, json.Unmarshal(response["data"], &data))
	require.Len(t, data.List, 4)
	require.Equal(t, []int{5, 10, 30, 60, 1440}, data.Intervals)
}

func TestUpdateScheduleEnablesAndRecordsOperator(t *testing.T) {
	router, db := scheduleRouter(t)
	response := requestJSON(t, router, http.MethodPut, "/sync/schedule", map[string]any{"scheduleType": integrationModel.SyncTypeWarehouseKingdeeToLingxing, "enabled": true, "intervalMinutes": 30})
	require.Equal(t, "0", string(response["code"]), messageOf(t, response))
	var row integrationModel.KingdeeLingxingSchedule
	require.NoError(t, json.Unmarshal(response["data"], &row))
	require.True(t, row.Enabled)
	require.NotNil(t, row.NextRunAt)

	var stored integrationModel.KingdeeLingxingSchedule
	require.NoError(t, db.Where("schedule_type = ?", integrationModel.SyncTypeWarehouseKingdeeToLingxing).First(&stored).Error)
	require.Equal(t, uint(scheduleOperatorID), stored.UpdatedBy)
	require.Equal(t, 30, stored.IntervalMinutes)
}

func TestUpdateScheduleRejectsBadInterval(t *testing.T) {
	router, _ := scheduleRouter(t)
	response := requestJSON(t, router, http.MethodPut, "/sync/schedule", map[string]any{"scheduleType": integrationModel.SyncTypeWarehouseKingdeeToLingxing, "enabled": true, "intervalMinutes": 7})
	require.Equal(t, "7", string(response["code"]))
	require.Contains(t, messageOf(t, response), "自动同步参数错误")
}

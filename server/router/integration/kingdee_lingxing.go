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
	sensitive := Router.Group("integration/kingdeeLingxing").Use(middleware.OperationRecordWithoutBody())
	sensitive.POST("config", api.SaveConfig)
	sensitive.PUT("config", api.SaveConfig)
	{
		private.POST("config/setDefault", api.SetDefaultConfig)
		private.POST("config/testConnection", api.TestConnection)
		private.POST("mapping", api.SaveMapping)
		private.POST("sync/salesOrder/run", api.RunSalesOrderSync)
		private.POST("sync/warehouse/run", api.RunWarehouseSync)
		private.POST("sync/material/run", api.RunMaterialSync)
		private.POST("sync/retry", api.RetrySync)
		private.PUT("sync/schedule", api.UpdateSchedule)
	}
	{
		withoutRecord.GET("configList", api.GetConfigList)
		withoutRecord.GET("mappingList", api.GetMappingList)
		withoutRecord.GET("sync/logList", api.GetSyncLogList)
		withoutRecord.GET("sync/recordList", api.GetSyncRecordList)
		withoutRecord.GET("sync/record", api.GetSyncRecord)
		withoutRecord.GET("sync/scheduleList", api.GetScheduleList)
	}
}

package integration

import (
	v1 "github.com/flipped-aurora/gin-vue-admin/server/api/v1"
	"github.com/flipped-aurora/gin-vue-admin/server/middleware"
	"github.com/gin-gonic/gin"
)

type AlertRouter struct{}

func (r *AlertRouter) InitAlertRouter(Router *gin.RouterGroup) {
	api := v1.ApiGroupApp.IntegrationApiGroup.AlertApi
	// Both requests may hold the robot's address and secret.
	sensitive := Router.Group("integration/alert").Use(middleware.OperationRecordWithoutBody())
	withoutRecord := Router.Group("integration/alert")
	{
		sensitive.PUT("setting", api.SaveAlertSetting)
		sensitive.POST("test", api.TestAlert)
	}
	{
		withoutRecord.GET("setting", api.GetAlertSetting)
	}
}

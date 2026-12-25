package integration

import (
	v1 "github.com/flipped-aurora/gin-vue-admin/server/api/v1"
	"github.com/flipped-aurora/gin-vue-admin/server/middleware"
	"github.com/gin-gonic/gin"
)

type HubRouter struct{}

func (r *HubRouter) InitHubRouter(Router *gin.RouterGroup) {
	api := v1.ApiGroupApp.IntegrationApiGroup.HubApi
	private := Router.Group("integration/hub").Use(middleware.OperationRecord())
	withoutRecord := Router.Group("integration/hub")
	{
		private.PUT("flow", api.UpdateHubFlow)
		private.POST("flow/run", api.RunHubFlow)
		private.POST("flow/approve", api.ApproveHubFlow)
		private.POST("task/action", api.RunHubAction)
	}
	{
		withoutRecord.GET("flowList", api.GetHubFlowList)
		withoutRecord.GET("taskList", api.GetHubTaskList)
		withoutRecord.GET("task", api.GetHubTask)
	}
}

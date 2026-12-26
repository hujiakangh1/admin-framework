package integration

import (
	v1 "github.com/flipped-aurora/gin-vue-admin/server/api/v1"
	"github.com/flipped-aurora/gin-vue-admin/server/middleware"
	"github.com/gin-gonic/gin"
)

type ApprovalRouter struct{}

func (r *ApprovalRouter) InitApprovalRouter(Router *gin.RouterGroup) {
	api := v1.ApiGroupApp.IntegrationApiGroup.ApprovalApi
	private := Router.Group("integration/approval").Use(middleware.OperationRecord())
	withoutRecord := Router.Group("integration/approval")
	{
		private.POST("form", api.SaveApprovalForm)
		private.POST("form/enabled", api.SetApprovalFormEnabled)
	}
	{
		withoutRecord.GET("formList", api.GetApprovalFormList)
		withoutRecord.GET("definition", api.GetApprovalDefinition)
		withoutRecord.GET("recent", api.GetRecentApprovals)
		// The operation log keeps responses, and a trial shows what people
		// filled in.
		withoutRecord.POST("trial", api.RunApprovalTrial)
	}
}

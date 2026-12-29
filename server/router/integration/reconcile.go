package integration

import (
	v1 "github.com/flipped-aurora/gin-vue-admin/server/api/v1"
	"github.com/flipped-aurora/gin-vue-admin/server/middleware"
	"github.com/gin-gonic/gin"
)

type ReconcileRouter struct{}

func (r *ReconcileRouter) InitReconcileRouter(Router *gin.RouterGroup) {
	api := v1.ApiGroupApp.IntegrationApiGroup.ReconcileApi
	private := Router.Group("integration/reconcile").Use(middleware.OperationRecord())
	withoutRecord := Router.Group("integration/reconcile")
	{
		private.PUT("setting", api.SaveReconcileSetting)
		private.POST("run", api.RunReconcile)
		private.POST("item/action", api.RunReconcileAction)
	}
	{
		withoutRecord.GET("overview", api.GetReconcileOverview)
		withoutRecord.GET("itemList", api.GetReconcileItemList)
	}
}

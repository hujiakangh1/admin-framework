package shortage

import (
	v1 "github.com/flipped-aurora/gin-vue-admin/server/api/v1"
	"github.com/flipped-aurora/gin-vue-admin/server/middleware"
	"github.com/gin-gonic/gin"
)

type RouterGroup struct{}

func (r *RouterGroup) InitShortageRouter(privateGroup *gin.RouterGroup) {
	api := v1.ApiGroupApp.ShortageApiGroup
	group := privateGroup.Group("shortage")
	group.GET("list", api.GetList)
	group.GET("detail", api.GetDetail)
	group.GET("supply", api.GetSupply)
	group.GET("changes", api.GetChanges)
	group.GET("material", api.GetMaterial)
	group.GET("asks", api.GetAsks)
	group.POST("refresh", middleware.OperationRecord(), api.Refresh)
	// Without OperationRecord: it would copy questions and answers, which can
	// hold ERP data, into the operation history. shortage_asks records them.
	group.POST("ask", api.Ask)
}

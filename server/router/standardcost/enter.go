package standardcost

import (
	v1 "github.com/flipped-aurora/gin-vue-admin/server/api/v1"
	"github.com/flipped-aurora/gin-vue-admin/server/middleware"
	"github.com/gin-gonic/gin"
)

type RouterGroup struct{}

func (r *RouterGroup) InitStandardCostRouter(privateGroup *gin.RouterGroup) {
	api := v1.ApiGroupApp.StandardCostApiGroup
	read := privateGroup.Group("cost")
	write := privateGroup.Group("cost").Use(middleware.OperationRecord())
	read.GET("month", api.GetMonth)
	read.GET("product", api.GetProduct)
	read.GET("template", api.GetTemplate)
	write.POST("import", api.Import)
	write.POST("note", api.SaveNote)
	write.POST("close", api.Close)
	write.POST("reopen", api.Reopen)
	read.GET("limits", api.GetLimits)
	write.PUT("limits", api.SaveLimits)
	read.GET("export", api.Export)
}

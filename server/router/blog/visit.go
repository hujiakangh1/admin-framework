package blog

import (
	v1 "github.com/flipped-aurora/gin-vue-admin/server/api/v1"
	"github.com/flipped-aurora/gin-vue-admin/server/middleware"
	"github.com/gin-gonic/gin"
)

type VisitRouter struct{}

func (r *VisitRouter) InitVisitRouter(privateGroup, publicGroup *gin.RouterGroup) {
	api := v1.ApiGroupApp.BlogApiGroup.VisitApi
	visits := privateGroup.Group("blog/visits")
	links := privateGroup.Group("blog/visitor-links")
	writes := links.Group("").Use(middleware.OperationRecordWithoutBody())
	visits.GET("", api.List)
	visits.GET("/summary", api.Summary)
	links.GET("", api.ListLinks)
	writes.POST("", api.CreateLink)
	writes.PUT("/:id", api.UpdateLink)
	writes.DELETE("/:id", api.DeleteLink)
	publicGroup.POST("public/visits", noStore, api.Record)
}

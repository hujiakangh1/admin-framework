package blog

import (
	v1 "github.com/flipped-aurora/gin-vue-admin/server/api/v1"
	"github.com/flipped-aurora/gin-vue-admin/server/middleware"
	"github.com/gin-gonic/gin"
)

type CaseStudyRouter struct{}

func (r *CaseStudyRouter) InitCaseStudyRouter(privateGroup, publicGroup *gin.RouterGroup) {
	api := v1.ApiGroupApp.BlogApiGroup.CaseStudyApi
	private := privateGroup.Group("blog/cases").Use(middleware.OperationRecordWithoutBody())
	private.GET("", api.ListAdmin)
	private.POST("", api.Create)
	private.GET("/:id", api.FindAdmin)
	private.PUT("/:id", api.Update)
	private.DELETE("/:id", api.Delete)
	private.POST("/:id/publish", api.Publish)
	private.POST("/:id/offline", api.Offline)
	public := publicGroup.Group("public/cases")
	public.Use(func(c *gin.Context) { c.Header("Cache-Control", "no-store"); c.Next() })
	public.GET("", api.ListPublic)
	public.GET("/:slug", api.FindPublic)
}

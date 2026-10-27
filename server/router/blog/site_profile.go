package blog

import (
	v1 "github.com/flipped-aurora/gin-vue-admin/server/api/v1"
	"github.com/flipped-aurora/gin-vue-admin/server/middleware"
	"github.com/gin-gonic/gin"
)

type SiteProfileRouter struct{}

func (r *SiteProfileRouter) InitSiteProfileRouter(privateGroup, publicGroup *gin.RouterGroup) {
	api := v1.ApiGroupApp.BlogApiGroup.SiteProfileApi
	private := privateGroup.Group("blog/site-profile").Use(middleware.OperationRecordWithoutBody())
	private.GET("", api.GetAdmin)
	private.PUT("", api.Save)
	public := publicGroup.Group("public/site-profile")
	public.Use(func(c *gin.Context) { c.Header("Cache-Control", "no-store"); c.Next() })
	public.GET("", api.GetPublic)
}

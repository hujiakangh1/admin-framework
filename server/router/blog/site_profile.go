package blog

import (
	v1 "github.com/flipped-aurora/gin-vue-admin/server/api/v1"
	"github.com/flipped-aurora/gin-vue-admin/server/middleware"
	"github.com/gin-gonic/gin"
)

type SiteProfileRouter struct{}

func (r *SiteProfileRouter) InitSiteProfileRouter(privateGroup, publicGroup *gin.RouterGroup) {
	api := v1.ApiGroupApp.BlogApiGroup.SiteProfileApi
	private := privateGroup.Group("blog/site-profile")
	writes := private.Group("").Use(middleware.OperationRecordWithoutBody())
	public := publicGroup.Group("public/site-profile")
	public.Use(noStore)
	private.GET("", api.GetAdmin)
	writes.PUT("", api.Save)
	public.GET("", api.GetPublic)
}

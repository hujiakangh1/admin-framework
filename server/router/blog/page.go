package blog

import (
	v1 "github.com/flipped-aurora/gin-vue-admin/server/api/v1"
	"github.com/gin-gonic/gin"
)

type PageRouter struct{}

// InitPageRouter registers what IIS serves as /articles/<slug>, /cases/<slug>
// and /sitemap.xml (see deploy/iis/web.config).
func (r *PageRouter) InitPageRouter(publicGroup *gin.RouterGroup) {
	api := v1.ApiGroupApp.BlogApiGroup.PageApi
	public := publicGroup.Group("public")
	public.Use(noStore)
	public.GET("/pages/articles/:slug", api.Article)
	public.GET("/pages/cases/:slug", api.Case)
	public.GET("/sitemap.xml", api.Sitemap)
}

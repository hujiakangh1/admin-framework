package blog

import (
	v1 "github.com/flipped-aurora/gin-vue-admin/server/api/v1"
	"github.com/flipped-aurora/gin-vue-admin/server/middleware"
	"github.com/gin-gonic/gin"
)

type ArticleRouter struct{}

func (r *ArticleRouter) InitArticleRouter(privateGroup, publicGroup *gin.RouterGroup) {
	api := v1.ApiGroupApp.BlogApiGroup.ArticleApi
	private := privateGroup.Group("blog/articles")
	writes := private.Group("").Use(middleware.OperationRecordWithoutBody())
	public := publicGroup.Group("public/articles")
	public.Use(noStore)
	private.GET("", api.ListAdmin)
	writes.POST("", api.Create)
	private.GET("/:id", api.FindAdmin)
	writes.PUT("/:id", api.Update)
	writes.DELETE("/:id", api.Delete)
	writes.POST("/:id/publish", api.Publish)
	writes.POST("/:id/offline", api.Offline)
	public.GET("", api.ListPublic)
	public.GET("/:slug", api.FindPublic)
}

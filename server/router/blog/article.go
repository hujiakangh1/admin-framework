package blog

import (
	v1 "github.com/flipped-aurora/gin-vue-admin/server/api/v1"
	"github.com/flipped-aurora/gin-vue-admin/server/middleware"
	"github.com/gin-gonic/gin"
)

type ArticleRouter struct{}

func (r *ArticleRouter) InitArticleRouter(privateGroup, publicGroup *gin.RouterGroup) {
	api := v1.ApiGroupApp.BlogApiGroup.ArticleApi
	private := privateGroup.Group("blog/articles").Use(middleware.OperationRecordWithoutBody())
	private.GET("", api.ListAdmin)
	private.POST("", api.Create)
	private.GET("/:id", api.FindAdmin)
	private.PUT("/:id", api.Update)
	private.DELETE("/:id", api.Delete)
	private.POST("/:id/publish", api.Publish)
	private.POST("/:id/offline", api.Offline)
	public := publicGroup.Group("public/articles")
	public.Use(func(c *gin.Context) { c.Header("Cache-Control", "no-store"); c.Next() })
	public.GET("", api.ListPublic)
	public.GET("/:slug", api.FindPublic)
}

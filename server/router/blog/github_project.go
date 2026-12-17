package blog

import (
	v1 "github.com/flipped-aurora/gin-vue-admin/server/api/v1"
	"github.com/flipped-aurora/gin-vue-admin/server/middleware"
	"github.com/gin-gonic/gin"
)

type GitHubProjectRouter struct{}

func (r *GitHubProjectRouter) InitGitHubProjectRouter(privateGroup, publicGroup *gin.RouterGroup) {
	api := &v1.ApiGroupApp.BlogApiGroup.GitHubProjectApi
	private := privateGroup.Group("blog/projects")
	writes := private.Group("").Use(middleware.OperationRecordWithoutBody())
	public := publicGroup.Group("public/projects")
	public.Use(noStore)
	private.GET("", api.ListAdmin)
	writes.POST("", api.Create)
	writes.POST("/sync", api.SyncAll)
	private.GET("/:id", api.FindAdmin)
	writes.PUT("/:id", api.Update)
	writes.DELETE("/:id", api.Delete)
	writes.POST("/:id/sync", api.Sync)
	public.GET("", api.ListPublic)
}

package blog

import "github.com/gin-gonic/gin"

type RouterGroup struct {
	ArticleRouter
	CaseStudyRouter
	SiteProfileRouter
	GitHubProjectRouter
	PageRouter
	VisitRouter
}

func noStore(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	c.Next()
}

func (r *RouterGroup) InitBlogRouter(privateGroup, publicGroup *gin.RouterGroup) {
	r.ArticleRouter.InitArticleRouter(privateGroup, publicGroup)
	r.CaseStudyRouter.InitCaseStudyRouter(privateGroup, publicGroup)
	r.SiteProfileRouter.InitSiteProfileRouter(privateGroup, publicGroup)
	r.GitHubProjectRouter.InitGitHubProjectRouter(privateGroup, publicGroup)
	r.PageRouter.InitPageRouter(publicGroup)
	r.VisitRouter.InitVisitRouter(privateGroup, publicGroup)
}

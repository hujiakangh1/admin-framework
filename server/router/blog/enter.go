package blog

import "github.com/gin-gonic/gin"

type RouterGroup struct {
	ArticleRouter
	CaseStudyRouter
	SiteProfileRouter
}

func (r *RouterGroup) InitBlogRouter(privateGroup, publicGroup *gin.RouterGroup) {
	r.ArticleRouter.InitArticleRouter(privateGroup, publicGroup)
	r.CaseStudyRouter.InitCaseStudyRouter(privateGroup, publicGroup)
	r.SiteProfileRouter.InitSiteProfileRouter(privateGroup, publicGroup)
}

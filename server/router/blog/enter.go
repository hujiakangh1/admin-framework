package blog

import "github.com/gin-gonic/gin"

type RouterGroup struct {
	ArticleRouter
	CaseStudyRouter
	SiteProfileRouter
}

func (r *RouterGroup) InitBlogRouter(private, public *gin.RouterGroup) {
	r.InitArticleRouter(private, public)
	r.InitCaseStudyRouter(private, public)
	r.InitSiteProfileRouter(private, public)
}

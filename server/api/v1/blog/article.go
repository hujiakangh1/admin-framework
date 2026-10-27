package blog

import (
	"github.com/flipped-aurora/gin-vue-admin/server/global"
	req "github.com/flipped-aurora/gin-vue-admin/server/model/blog/request"
	blogResponse "github.com/flipped-aurora/gin-vue-admin/server/model/blog/response"
	svc "github.com/flipped-aurora/gin-vue-admin/server/service/blog"
	"github.com/gin-gonic/gin"
)

type ArticleApi struct{}

// ListPublicArticles
// @Tags PublicBlog
// @Summary 获取已发布文章列表
// @Produce json
// @Param page query int false "页码"
// @Param pageSize query int false "每页数量"
// @Param featured query bool false "仅精选"
// @Success 200 {object} response.Response{data=response.PageResult}
// @Router /public/articles [get]
func (a *ArticleApi) ListPublic(c *gin.Context) {
	input, ok := publicList(c)
	if !ok {
		return
	}
	data, err := svc.NewArticleService(global.GVA_DB).ListPublic(input)
	reply(c, data, err, true)
}

// @Tags PublicBlog
// @Summary 获取已发布文章详情
// @Produce json
// @Param slug path string true "文章 slug"
// @Success 200 {object} response.Response{data=blogResponse.PublicArticleDetail}
// @Router /public/articles/{slug} [get]
func (a *ArticleApi) FindPublic(c *gin.Context) {
	var data blogResponse.PublicArticleDetail
	data, err := svc.NewArticleService(global.GVA_DB).FindPublicBySlug(c.Param("slug"))
	reply(c, data, err, true)
}

// @Tags Blog
// @Summary 获取文章管理列表
// @Security ApiKeyAuth
// @Success 200 {object} response.Response{data=response.PageResult}
// @Router /blog/articles [get]
func (a *ArticleApi) ListAdmin(c *gin.Context) {
	input, ok := adminList(c)
	if !ok {
		return
	}
	data, err := svc.NewArticleService(global.GVA_DB).ListAdmin(input)
	reply(c, data, err, false)
}

// @Tags Blog
// @Summary 创建文章草稿
// @Security ApiKeyAuth
// @Accept json
// @Param data body request.SaveArticleReq true "文章草稿"
// @Success 200 {object} response.Response{data=blogResponse.AdminArticle}
// @Router /blog/articles [post]
func (a *ArticleApi) Create(c *gin.Context) {
	var input req.SaveArticleReq
	if !bindBody(c, &input) {
		return
	}
	input.ID = 0
	data, err := svc.NewArticleService(global.GVA_DB).Save(input)
	reply(c, data, err, false)
}

// @Tags Blog
// @Summary 获取文章管理详情
// @Security ApiKeyAuth
// @Param id path int true "文章 ID"
// @Success 200 {object} response.Response{data=blogResponse.AdminArticle}
// @Router /blog/articles/{id} [get]
func (a *ArticleApi) FindAdmin(c *gin.Context) {
	id, ok := recordID(c)
	if !ok {
		return
	}
	data, err := svc.NewArticleService(global.GVA_DB).FindAdminByID(id)
	reply(c, data, err, false)
}

// @Tags Blog
// @Summary 更新文章内容
// @Security ApiKeyAuth
// @Accept json
// @Param id path int true "文章 ID"
// @Param data body request.SaveArticleReq true "文章内容"
// @Success 200 {object} response.Response{data=blogResponse.AdminArticle}
// @Router /blog/articles/{id} [put]
func (a *ArticleApi) Update(c *gin.Context) {
	id, ok := recordID(c)
	if !ok {
		return
	}
	var input req.SaveArticleReq
	if !bindBody(c, &input) {
		return
	}
	input.ID = id
	data, err := svc.NewArticleService(global.GVA_DB).Save(input)
	reply(c, data, err, false)
}

// @Tags Blog
// @Summary 删除文章
// @Security ApiKeyAuth
// @Param id path int true "文章 ID"
// @Success 200 {object} response.Response
// @Router /blog/articles/{id} [delete]
func (a *ArticleApi) Delete(c *gin.Context) {
	id, ok := recordID(c)
	if !ok {
		return
	}
	reply(c, gin.H{}, svc.NewArticleService(global.GVA_DB).Delete(id), false)
}

// @Tags Blog
// @Summary 发布文章
// @Security ApiKeyAuth
// @Accept json
// @Param id path int true "文章 ID"
// @Param data body request.PublishReq false "可选发布时间"
// @Success 200 {object} response.Response
// @Router /blog/articles/{id}/publish [post]
func (a *ArticleApi) Publish(c *gin.Context) {
	id, ok := recordID(c)
	if !ok {
		return
	}
	input, ok := bindPublish(c)
	if !ok {
		return
	}
	reply(c, gin.H{}, svc.NewArticleService(global.GVA_DB).Publish(id, input.PublishedAt), false)
}

// @Tags Blog
// @Summary 下线文章
// @Security ApiKeyAuth
// @Param id path int true "文章 ID"
// @Success 200 {object} response.Response
// @Router /blog/articles/{id}/offline [post]
func (a *ArticleApi) Offline(c *gin.Context) {
	id, ok := recordID(c)
	if !ok {
		return
	}
	reply(c, gin.H{}, svc.NewArticleService(global.GVA_DB).Offline(id), false)
}

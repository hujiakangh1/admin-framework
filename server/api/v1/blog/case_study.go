package blog

import (
	"github.com/flipped-aurora/gin-vue-admin/server/global"
	req "github.com/flipped-aurora/gin-vue-admin/server/model/blog/request"
	blogResponse "github.com/flipped-aurora/gin-vue-admin/server/model/blog/response"
	svc "github.com/flipped-aurora/gin-vue-admin/server/service/blog"
	"github.com/gin-gonic/gin"
)

type CaseStudyApi struct{}

// @Tags PublicBlog
// @Summary 获取已发布案例列表
// @Produce json
// @Param page query int false "页码"
// @Param pageSize query int false "每页数量"
// @Param featured query bool false "仅精选"
// @Success 200 {object} response.Response{data=response.PageResult}
// @Router /public/cases [get]
func (a *CaseStudyApi) ListPublic(c *gin.Context) {
	input, ok := publicList(c)
	if !ok {
		return
	}
	data, err := svc.NewCaseStudyService(global.GVA_DB).ListPublic(input)
	reply(c, data, err, true)
}

// @Tags PublicBlog
// @Summary 获取已发布案例详情
// @Produce json
// @Param slug path string true "案例 slug"
// @Success 200 {object} response.Response{data=blogResponse.PublicCaseDetail}
// @Router /public/cases/{slug} [get]
func (a *CaseStudyApi) FindPublic(c *gin.Context) {
	var data blogResponse.PublicCaseDetail
	data, err := svc.NewCaseStudyService(global.GVA_DB).FindPublicBySlug(c.Param("slug"))
	reply(c, data, err, true)
}

// @Tags Blog
// @Summary 获取案例管理列表
// @Security ApiKeyAuth
// @Success 200 {object} response.Response{data=response.PageResult}
// @Router /blog/cases [get]
func (a *CaseStudyApi) ListAdmin(c *gin.Context) {
	input, ok := adminList(c)
	if !ok {
		return
	}
	data, err := svc.NewCaseStudyService(global.GVA_DB).ListAdmin(input)
	reply(c, data, err, false)
}

// @Tags Blog
// @Summary 创建案例草稿
// @Security ApiKeyAuth
// @Accept json
// @Param data body request.SaveCaseStudyReq true "案例草稿"
// @Success 200 {object} response.Response{data=blogResponse.AdminCaseStudy}
// @Router /blog/cases [post]
func (a *CaseStudyApi) Create(c *gin.Context) {
	var input req.SaveCaseStudyReq
	if !bindBody(c, &input) {
		return
	}
	input.ID = 0
	data, err := svc.NewCaseStudyService(global.GVA_DB).Save(input)
	reply(c, data, err, false)
}

// @Tags Blog
// @Summary 获取案例管理详情
// @Security ApiKeyAuth
// @Param id path int true "案例 ID"
// @Success 200 {object} response.Response{data=blogResponse.AdminCaseStudy}
// @Router /blog/cases/{id} [get]
func (a *CaseStudyApi) FindAdmin(c *gin.Context) {
	id, ok := recordID(c)
	if !ok {
		return
	}
	data, err := svc.NewCaseStudyService(global.GVA_DB).FindAdminByID(id)
	reply(c, data, err, false)
}

// @Tags Blog
// @Summary 更新案例内容、精选及排序
// @Security ApiKeyAuth
// @Accept json
// @Param id path int true "案例 ID"
// @Param data body request.SaveCaseStudyReq true "案例内容"
// @Success 200 {object} response.Response{data=blogResponse.AdminCaseStudy}
// @Router /blog/cases/{id} [put]
func (a *CaseStudyApi) Update(c *gin.Context) {
	id, ok := recordID(c)
	if !ok {
		return
	}
	var input req.SaveCaseStudyReq
	if !bindBody(c, &input) {
		return
	}
	input.ID = id
	data, err := svc.NewCaseStudyService(global.GVA_DB).Save(input)
	reply(c, data, err, false)
}

// @Tags Blog
// @Summary 删除案例
// @Security ApiKeyAuth
// @Param id path int true "案例 ID"
// @Success 200 {object} response.Response
// @Router /blog/cases/{id} [delete]
func (a *CaseStudyApi) Delete(c *gin.Context) {
	id, ok := recordID(c)
	if !ok {
		return
	}
	reply(c, gin.H{}, svc.NewCaseStudyService(global.GVA_DB).Delete(id), false)
}

// @Tags Blog
// @Summary 发布案例
// @Security ApiKeyAuth
// @Accept json
// @Param id path int true "案例 ID"
// @Param data body request.PublishReq false "可选发布时间"
// @Success 200 {object} response.Response
// @Router /blog/cases/{id}/publish [post]
func (a *CaseStudyApi) Publish(c *gin.Context) {
	id, ok := recordID(c)
	if !ok {
		return
	}
	input, ok := bindPublish(c)
	if !ok {
		return
	}
	reply(c, gin.H{}, svc.NewCaseStudyService(global.GVA_DB).Publish(id, input.PublishedAt), false)
}

// @Tags Blog
// @Summary 下线案例
// @Security ApiKeyAuth
// @Param id path int true "案例 ID"
// @Success 200 {object} response.Response
// @Router /blog/cases/{id}/offline [post]
func (a *CaseStudyApi) Offline(c *gin.Context) {
	id, ok := recordID(c)
	if !ok {
		return
	}
	reply(c, gin.H{}, svc.NewCaseStudyService(global.GVA_DB).Offline(id), false)
}

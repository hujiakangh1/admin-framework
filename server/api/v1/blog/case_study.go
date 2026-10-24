package blog

import (
	"errors"
	"io"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	blogReq "github.com/flipped-aurora/gin-vue-admin/server/model/blog/request"
	commonRes "github.com/flipped-aurora/gin-vue-admin/server/model/common/response"
	blogService "github.com/flipped-aurora/gin-vue-admin/server/service/blog"
	"github.com/gin-gonic/gin"
)

type CaseStudyApi struct{}

func (a *CaseStudyApi) service() *blogService.CaseStudyService {
	return blogService.NewCaseStudyService(global.GVA_DB)
}

// ListAdmin
// @Summary 分页查询案例
// @Tags Blog
// @Security ApiKeyAuth
// @Produce json
// @Param page query int false "页码"
// @Param pageSize query int false "每页数量"
// @Param status query string false "发布状态"
// @Success 200 {object} commonRes.Response
// @Router /blog/cases [get]
func (a *CaseStudyApi) ListAdmin(c *gin.Context) {
	var req blogReq.AdminListReq
	if err := c.ShouldBindQuery(&req); err != nil {
		commonRes.FailWithMessage(err.Error(), c)
		return
	}
	result, err := a.service().ListAdmin(req)
	if err != nil {
		commonRes.FailWithMessage(err.Error(), c)
		return
	}
	commonRes.OkWithDetailed(result, "获取成功", c)
}

// Create
// @Summary 创建案例
// @Tags Blog
// @Security ApiKeyAuth
// @Accept json
// @Produce json
// @Param data body blogReq.SaveCaseStudyReq true "案例"
// @Success 200 {object} commonRes.Response
// @Router /blog/cases [post]
func (a *CaseStudyApi) Create(c *gin.Context) {
	var req blogReq.SaveCaseStudyReq
	if err := c.ShouldBindJSON(&req); err != nil {
		commonRes.FailWithMessage(err.Error(), c)
		return
	}
	if req.ID != 0 {
		commonRes.FailWithMessage("创建请求不能包含 ID", c)
		return
	}
	result, err := a.service().Save(req)
	if err != nil {
		commonRes.FailWithMessage(err.Error(), c)
		return
	}
	commonRes.OkWithDetailed(result, "创建成功", c)
}

// FindAdmin
// @Summary 查询案例详情
// @Tags Blog
// @Security ApiKeyAuth
// @Produce json
// @Param id path int true "案例ID"
// @Success 200 {object} commonRes.Response
// @Router /blog/cases/{id} [get]
func (a *CaseStudyApi) FindAdmin(c *gin.Context) {
	id, err := uintParam(c)
	if err != nil {
		commonRes.FailWithMessage(err.Error(), c)
		return
	}
	result, err := a.service().FindAdminByID(id)
	if err != nil {
		commonRes.FailWithMessage(err.Error(), c)
		return
	}
	commonRes.OkWithDetailed(result, "获取成功", c)
}

// Update
// @Summary 更新案例
// @Tags Blog
// @Security ApiKeyAuth
// @Accept json
// @Produce json
// @Param id path int true "案例ID"
// @Param data body blogReq.SaveCaseStudyReq true "案例"
// @Success 200 {object} commonRes.Response
// @Router /blog/cases/{id} [put]
func (a *CaseStudyApi) Update(c *gin.Context) {
	id, err := uintParam(c)
	if err != nil {
		commonRes.FailWithMessage(err.Error(), c)
		return
	}
	var req blogReq.SaveCaseStudyReq
	if err := c.ShouldBindJSON(&req); err != nil {
		commonRes.FailWithMessage(err.Error(), c)
		return
	}
	req.ID = id
	result, err := a.service().Save(req)
	if err != nil {
		commonRes.FailWithMessage(err.Error(), c)
		return
	}
	commonRes.OkWithDetailed(result, "更新成功", c)
}

// Delete
// @Summary 删除案例
// @Tags Blog
// @Security ApiKeyAuth
// @Produce json
// @Param id path int true "案例ID"
// @Success 200 {object} commonRes.Response
// @Router /blog/cases/{id} [delete]
func (a *CaseStudyApi) Delete(c *gin.Context) {
	id, err := uintParam(c)
	if err != nil {
		commonRes.FailWithMessage(err.Error(), c)
		return
	}
	if err = a.service().Delete(id); err != nil {
		commonRes.FailWithMessage(err.Error(), c)
		return
	}
	commonRes.OkWithMessage("删除成功", c)
}

// Publish
// @Summary 发布案例
// @Tags Blog
// @Security ApiKeyAuth
// @Accept json
// @Produce json
// @Param id path int true "案例ID"
// @Param data body blogReq.PublishReq false "发布时间"
// @Success 200 {object} commonRes.Response
// @Router /blog/cases/{id}/publish [post]
func (a *CaseStudyApi) Publish(c *gin.Context) { a.publishState(c, true) }

// Offline
// @Summary 下线案例
// @Tags Blog
// @Security ApiKeyAuth
// @Produce json
// @Param id path int true "案例ID"
// @Success 200 {object} commonRes.Response
// @Router /blog/cases/{id}/offline [post]
func (a *CaseStudyApi) Offline(c *gin.Context) { a.publishState(c, false) }

func (a *CaseStudyApi) publishState(c *gin.Context, publish bool) {
	id, err := uintParam(c)
	if err != nil {
		commonRes.FailWithMessage(err.Error(), c)
		return
	}
	if publish {
		var req blogReq.PublishReq
		if err := c.ShouldBindJSON(&req); err != nil && !errors.Is(err, io.EOF) {
			commonRes.FailWithMessage(err.Error(), c)
			return
		}
		err = a.service().Publish(id, req.PublishedAt)
	} else {
		err = a.service().Offline(id)
	}
	if err != nil {
		commonRes.FailWithMessage(err.Error(), c)
		return
	}
	commonRes.OkWithMessage("操作成功", c)
}

// ListPublic
// @Summary 获取已发布案例列表
// @Tags PublicBlog
// @Produce json
// @Param page query int false "页码"
// @Param pageSize query int false "每页数量"
// @Param featured query bool false "仅精选"
// @Success 200 {object} commonRes.Response{data=commonRes.PageResult}
// @Router /public/cases [get]
func (a *CaseStudyApi) ListPublic(c *gin.Context) {
	var req blogReq.PublicListReq
	if err := c.ShouldBindQuery(&req); err != nil {
		commonRes.FailWithMessage("内容暂不可用", c)
		return
	}
	result, err := a.service().ListPublic(req)
	if err != nil {
		failPublicError(err, c)
		return
	}
	commonRes.OkWithDetailed(result, "获取成功", c)
}

// FindPublic
// @Summary 获取已发布案例详情
// @Tags PublicBlog
// @Produce json
// @Param slug path string true "案例标识"
// @Success 200 {object} commonRes.Response
// @Router /public/cases/{slug} [get]
func (a *CaseStudyApi) FindPublic(c *gin.Context) {
	result, err := a.service().FindPublicBySlug(c.Param("slug"))
	if err != nil {
		failPublicError(err, c)
		return
	}
	commonRes.OkWithDetailed(result, "获取成功", c)
}

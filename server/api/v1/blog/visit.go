package blog

import (
	"net/http"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	blogReq "github.com/flipped-aurora/gin-vue-admin/server/model/blog/request"
	blogRes "github.com/flipped-aurora/gin-vue-admin/server/model/blog/response"
	commonRes "github.com/flipped-aurora/gin-vue-admin/server/model/common/response"
	blogService "github.com/flipped-aurora/gin-vue-admin/server/service/blog"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

const (
	maxVisitBody       = 4 << 10
	visitsPerMinute    = 60
	visitLimiterWindow = time.Minute
)

var (
	visitRegions = blogService.NewRegionFinder(blogService.RegionDataPath)
	visitLimiter = blogService.NewVisitLimiter(visitsPerMinute, visitLimiterWindow)
)

type VisitApi struct{}

func (a *VisitApi) service() *blogService.VisitService {
	return blogService.NewVisitService(global.GVA_DB, visitRegions)
}

func (a *VisitApi) links() *blogService.VisitorLinkService {
	return blogService.NewVisitorLinkService(global.GVA_DB)
}

// Record
// @Summary 上报一次公开页面访问
// @Description 无论是否记录都返回成功。爬虫、不存在的页面、格式不对的内容，以及同一 IP 每分钟超过 60 次的部分不记录
// @Tags PublicBlog
// @Accept json
// @Produce json
// @Param data body blogReq.RecordVisitReq true "访问"
// @Success 200 {object} commonRes.Response
// @Router /public/visits [post]
func (a *VisitApi) Record(c *gin.Context) {
	// The visitor is reading a page; nothing here may get in the way.
	defer commonRes.Ok(c)
	if global.GVA_DB == nil || !visitLimiter.Allow(c.ClientIP(), time.Now()) {
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxVisitBody)
	var req blogReq.RecordVisitReq
	if err := c.ShouldBindJSON(&req); err != nil {
		return
	}
	if err := a.service().Record(blogService.VisitInput{
		VisitorID: req.VisitorID, Path: req.Path, Referrer: req.Referrer, Ref: req.Ref,
		IP: c.ClientIP(), UserAgent: c.Request.UserAgent(),
	}); err != nil {
		global.GVA_LOG.Error("记录博客访问失败", zap.Error(err))
	}
}

// List
// @Summary 分页查询访客记录
// @Tags Blog
// @Security ApiKeyAuth
// @Produce json
// @Param page query int false "页码"
// @Param pageSize query int false "每页数量"
// @Param linkId query int false "只看某个专属链接带来的访问"
// @Success 200 {object} commonRes.Response{data=commonRes.PageResult{list=[]blogRes.Visit}}
// @Router /blog/visits [get]
func (a *VisitApi) List(c *gin.Context) {
	var req blogReq.VisitListReq
	if err := c.ShouldBindQuery(&req); err != nil {
		failInvalidRequest(c)
		return
	}
	result, err := a.service().List(req)
	if err != nil {
		failPrivateError(err, c)
		return
	}
	commonRes.OkWithDetailed(result, "获取成功", c)
}

// Summary
// @Summary 访客汇总：今日、近 7 天、近 30 天和热门内容
// @Tags Blog
// @Security ApiKeyAuth
// @Produce json
// @Success 200 {object} commonRes.Response{data=blogRes.VisitSummary}
// @Router /blog/visits/summary [get]
func (a *VisitApi) Summary(c *gin.Context) {
	result, err := a.service().Summary()
	if err != nil {
		failPrivateError(err, c)
		return
	}
	commonRes.OkWithDetailed(result, "获取成功", c)
}

// ListLinks
// @Summary 查询全部专属链接
// @Tags Blog
// @Security ApiKeyAuth
// @Produce json
// @Success 200 {object} commonRes.Response{data=blogRes.VisitorLinkList}
// @Router /blog/visitor-links [get]
func (a *VisitApi) ListLinks(c *gin.Context) {
	links, err := a.links().List()
	if err != nil {
		failPrivateError(err, c)
		return
	}
	commonRes.OkWithDetailed(blogRes.VisitorLinkList{List: links}, "获取成功", c)
}

// CreateLink
// @Summary 新建专属链接
// @Tags Blog
// @Security ApiKeyAuth
// @Accept json
// @Produce json
// @Param data body blogReq.SaveVisitorLinkReq true "专属链接"
// @Success 200 {object} commonRes.Response{data=blogRes.VisitorLink}
// @Router /blog/visitor-links [post]
func (a *VisitApi) CreateLink(c *gin.Context) {
	var req blogReq.SaveVisitorLinkReq
	if err := c.ShouldBindJSON(&req); err != nil {
		failInvalidRequest(c)
		return
	}
	if req.ID != 0 {
		commonRes.FailWithMessage("创建请求不能包含 ID", c)
		return
	}
	a.saveLink(c, req, "创建成功")
}

// UpdateLink
// @Summary 修改专属链接的名字
// @Description 链接代码不变；返回内容不含访问统计
// @Tags Blog
// @Security ApiKeyAuth
// @Accept json
// @Produce json
// @Param id path int true "专属链接ID"
// @Param data body blogReq.SaveVisitorLinkReq true "专属链接"
// @Success 200 {object} commonRes.Response{data=blogRes.VisitorLink}
// @Router /blog/visitor-links/{id} [put]
func (a *VisitApi) UpdateLink(c *gin.Context) {
	id, err := uintParam(c)
	if err != nil {
		failInvalidRequest(c)
		return
	}
	var req blogReq.SaveVisitorLinkReq
	if err := c.ShouldBindJSON(&req); err != nil {
		failInvalidRequest(c)
		return
	}
	req.ID = id
	a.saveLink(c, req, "更新成功")
}

func (a *VisitApi) saveLink(c *gin.Context, req blogReq.SaveVisitorLinkReq, message string) {
	link, err := a.links().Save(req)
	if err != nil {
		failPrivateError(err, c)
		return
	}
	commonRes.OkWithDetailed(link, message, c)
}

// DeleteLink
// @Summary 删除专属链接
// @Description 之后不再识别这个链接；已有访问记录保留名字
// @Tags Blog
// @Security ApiKeyAuth
// @Produce json
// @Param id path int true "专属链接ID"
// @Success 200 {object} commonRes.Response
// @Router /blog/visitor-links/{id} [delete]
func (a *VisitApi) DeleteLink(c *gin.Context) {
	id, err := uintParam(c)
	if err != nil {
		failInvalidRequest(c)
		return
	}
	if err := a.links().Delete(id); err != nil {
		failPrivateError(err, c)
		return
	}
	commonRes.OkWithMessage("删除成功", c)
}

package blog

import (
	"errors"
	req "github.com/flipped-aurora/gin-vue-admin/server/model/blog/request"
	common "github.com/flipped-aurora/gin-vue-admin/server/model/common/response"
	svc "github.com/flipped-aurora/gin-vue-admin/server/service/blog"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"io"
	"net/http"
	"strconv"
)

type ApiGroup struct {
	ArticleApi
	CaseStudyApi
	SiteProfileApi
}

func reply(c *gin.Context, data interface{}, err error, public bool) {
	if err == nil {
		common.OkWithData(data, c)
		return
	}
	if public {
		if errors.Is(err, svc.ErrPublicContentNotFound) || errors.Is(err, gorm.ErrRecordNotFound) {
			common.FailWithDetailed(gin.H{}, "内容不存在", c)
		} else {
			common.FailWithMessage("内容暂不可用", c)
		}
		return
	}
	if errors.Is(err, gorm.ErrRecordNotFound) {
		common.FailWithMessage("内容不存在", c)
		return
	}
	// Only explicitly typed validation errors are safe for display. Driver
	// failures can contain SQL values, credentials or connection details.
	if svc.IsValidationError(err) || errors.Is(err, svc.ErrSlugConflict) {
		common.FailWithMessage(err.Error(), c)
		return
	}
	common.FailWithMessage("操作失败，请重试", c)
}
func recordID(c *gin.Context) (uint, bool) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil || id == 0 {
		common.FailWithMessage("内容 ID 无效", c)
		return 0, false
	}
	return uint(id), true
}
func bindBody(c *gin.Context, target interface{}) bool {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 2<<20)
	if err := c.ShouldBindJSON(target); err != nil {
		common.FailWithMessage("请求内容格式无效或超过大小限制", c)
		return false
	}
	return true
}
func bindPublish(c *gin.Context) (req.PublishReq, bool) {
	var input req.PublishReq
	if c.Request.ContentLength == 0 {
		return input, true
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 4096)
	if err := c.ShouldBindJSON(&input); err != nil && !errors.Is(err, io.EOF) {
		common.FailWithMessage("发布时间格式无效", c)
		return input, false
	}
	return input, true
}
func publicList(c *gin.Context) (req.PublicListReq, bool) {
	var input req.PublicListReq
	if err := c.ShouldBindQuery(&input); err != nil {
		common.FailWithMessage("分页参数无效", c)
		return input, false
	}
	return input, true
}
func adminList(c *gin.Context) (req.AdminListReq, bool) {
	var input req.AdminListReq
	if err := c.ShouldBindQuery(&input); err != nil {
		common.FailWithMessage("分页参数无效", c)
		return input, false
	}
	return input, true
}

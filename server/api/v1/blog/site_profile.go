package blog

import (
	"github.com/flipped-aurora/gin-vue-admin/server/global"
	blogReq "github.com/flipped-aurora/gin-vue-admin/server/model/blog/request"
	_ "github.com/flipped-aurora/gin-vue-admin/server/model/blog/response" // Swagger schemas.
	commonRes "github.com/flipped-aurora/gin-vue-admin/server/model/common/response"
	blogService "github.com/flipped-aurora/gin-vue-admin/server/service/blog"
	"github.com/gin-gonic/gin"
)

type SiteProfileApi struct{}

func (a *SiteProfileApi) service() *blogService.SiteProfileService {
	return blogService.NewSiteProfileService(global.GVA_DB)
}

// GetAdmin
// @Summary 获取站点资料
// @Tags Blog
// @Security ApiKeyAuth
// @Produce json
// @Success 200 {object} commonRes.Response{data=response.AdminSiteProfile}
// @Router /blog/site-profile [get]
func (a *SiteProfileApi) GetAdmin(c *gin.Context) {
	result, err := a.service().GetAdmin()
	if err != nil {
		failPrivateError(err, c)
		return
	}
	commonRes.OkWithDetailed(result, "获取成功", c)
}

// Save
// @Summary 保存站点资料
// @Tags Blog
// @Security ApiKeyAuth
// @Accept json
// @Produce json
// @Param data body blogReq.SaveSiteProfileReq true "站点资料"
// @Success 200 {object} commonRes.Response{data=response.AdminSiteProfile}
// @Router /blog/site-profile [put]
func (a *SiteProfileApi) Save(c *gin.Context) {
	var req blogReq.SaveSiteProfileReq
	if err := c.ShouldBindJSON(&req); err != nil {
		failInvalidRequest(c)
		return
	}
	result, err := a.service().Save(req)
	if err != nil {
		failPrivateError(err, c)
		return
	}
	commonRes.OkWithDetailed(result, "保存成功", c)
}

// GetPublic
// @Summary 获取公开站点资料
// @Tags PublicBlog
// @Produce json
// @Success 200 {object} commonRes.Response{data=response.PublicSiteProfile}
// @Router /public/site-profile [get]
func (a *SiteProfileApi) GetPublic(c *gin.Context) {
	result, err := a.service().GetPublic()
	if err != nil {
		failPublicError(err, c)
		return
	}
	commonRes.OkWithDetailed(result, "获取成功", c)
}

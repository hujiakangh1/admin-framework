package blog

import (
	"github.com/flipped-aurora/gin-vue-admin/server/global"
	req "github.com/flipped-aurora/gin-vue-admin/server/model/blog/request"
	blogResponse "github.com/flipped-aurora/gin-vue-admin/server/model/blog/response"
	svc "github.com/flipped-aurora/gin-vue-admin/server/service/blog"
	"github.com/gin-gonic/gin"
)

type SiteProfileApi struct{}

// @Tags PublicBlog
// @Summary 获取公开站点资料（仅已授权联系方式）
// @Success 200 {object} response.Response{data=blogResponse.PublicSiteProfile}
// @Router /public/site-profile [get]
func (a *SiteProfileApi) GetPublic(c *gin.Context) {
	var data blogResponse.PublicSiteProfile
	data, err := svc.NewSiteProfileService(global.GVA_DB).GetPublic()
	reply(c, data, err, true)
}

// @Tags Blog
// @Summary 获取站点管理资料
// @Security ApiKeyAuth
// @Success 200 {object} response.Response{data=blogResponse.AdminSiteProfile}
// @Router /blog/site-profile [get]
func (a *SiteProfileApi) GetAdmin(c *gin.Context) {
	data, err := svc.NewSiteProfileService(global.GVA_DB).GetAdmin()
	reply(c, data, err, false)
}

// @Tags Blog
// @Summary 更新站点资料
// @Security ApiKeyAuth
// @Accept json
// @Param data body request.SaveSiteProfileReq true "站点资料"
// @Success 200 {object} response.Response{data=blogResponse.AdminSiteProfile}
// @Router /blog/site-profile [put]
func (a *SiteProfileApi) Save(c *gin.Context) {
	var input req.SaveSiteProfileReq
	if !bindBody(c, &input) {
		return
	}
	data, err := svc.NewSiteProfileService(global.GVA_DB).Save(input)
	reply(c, data, err, false)
}

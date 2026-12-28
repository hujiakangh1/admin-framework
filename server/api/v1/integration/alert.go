package integration

import (
	"errors"
	"net/http"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	commonRes "github.com/flipped-aurora/gin-vue-admin/server/model/common/response"
	integrationReq "github.com/flipped-aurora/gin-vue-admin/server/model/integration/request"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/notify"
	"github.com/flipped-aurora/gin-vue-admin/server/utils"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

// alertClient is replaced in tests; nil is the default client.
var alertClient *http.Client

// AlertApi sets up the messages to a Feishu group. No response holds the
// robot's address or secret.
type AlertApi struct{}

func failAlert(c *gin.Context, err error, message string) {
	if errors.Is(err, notify.ErrInvalid) || errors.Is(err, notify.ErrSend) {
		commonRes.FailWithMessage(err.Error(), c)
		return
	}
	global.GVA_LOG.Error("群提醒接口出错", zap.String("path", c.FullPath()), zap.Error(err))
	commonRes.FailWithMessage(message, c)
}

// alertInput answers the request itself when it is not usable.
func alertInput(c *gin.Context) (notify.Input, bool) {
	var req integrationReq.HubAlertReq
	if err := c.ShouldBindJSON(&req); err != nil {
		commonRes.FailWithMessage("群提醒参数格式错误", c)
		return notify.Input{}, false
	}
	return notify.Input{
		Enabled: *req.Enabled, Webhook: req.Webhook, Secret: req.Secret, PageURL: req.PageURL, OperatorID: utils.GetUserID(c),
	}, hubReady(c)
}

// GetAlertSetting
// @Tags      IntegrationAlert
// @Summary   获取群提醒设置
// @Description 机器人地址和签名密钥只返回有没有填写。lastError 是最近一次发送失败的原因，发送成功后清空。
// @Security  ApiKeyAuth
// @accept    application/json
// @Produce   application/json
// @Success   200   {object}  commonRes.Response{data=notify.View,msg=string} "群提醒设置"
// @Router    /integration/alert/setting [get]
func (a *AlertApi) GetAlertSetting(c *gin.Context) {
	if !hubReady(c) {
		return
	}
	setting, err := notify.NewService(global.GVA_DB, alertClient).Setting()
	if err != nil {
		failAlert(c, err, "获取失败")
		return
	}
	commonRes.OkWithDetailed(setting, "获取成功", c)
}

// SaveAlertSetting
// @Tags      IntegrationAlert
// @Summary   修改群提醒设置
// @Description enabled 必填。webhook 为空时保留原来的机器人地址，这时 secret 为空也保留原来的密钥；填写新地址时，secret 为空表示新机器人没有启用签名校验。
// @Security  ApiKeyAuth
// @accept    application/json
// @Produce   application/json
// @Param     data  body      integrationReq.HubAlertReq true "是否开启、机器人地址、签名密钥、后台链接"
// @Success   200   {object}  commonRes.Response{data=notify.View,msg=string} "保存后的设置"
// @Router    /integration/alert/setting [put]
func (a *AlertApi) SaveAlertSetting(c *gin.Context) {
	in, ok := alertInput(c)
	if !ok {
		return
	}
	setting, err := notify.NewService(global.GVA_DB, alertClient).Save(in)
	if err != nil {
		failAlert(c, err, "保存失败")
		return
	}
	commonRes.OkWithDetailed(setting, "保存成功", c)
}

// TestAlert
// @Tags      IntegrationAlert
// @Summary   发送群提醒测试消息
// @Description 用请求中的设置发送一条测试消息，不保存。留空的内容使用已保存的，规则和保存相同。
// @Security  ApiKeyAuth
// @accept    application/json
// @Produce   application/json
// @Param     data  body      integrationReq.HubAlertReq true "是否开启、机器人地址、签名密钥、后台链接"
// @Success   200   {object}  commonRes.Response{msg=string} "已发送"
// @Router    /integration/alert/test [post]
func (a *AlertApi) TestAlert(c *gin.Context) {
	in, ok := alertInput(c)
	if !ok {
		return
	}
	if err := notify.NewService(global.GVA_DB, alertClient).Test(c.Request.Context(), in); err != nil {
		failAlert(c, err, "发送失败")
		return
	}
	commonRes.OkWithMessage("测试消息已发送，请在群里查看", c)
}

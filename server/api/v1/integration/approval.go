package integration

import (
	"errors"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	commonRes "github.com/flipped-aurora/gin-vue-admin/server/model/common/response"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/approval"
	"github.com/flipped-aurora/gin-vue-admin/server/utils"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

// ApprovalApi configures and tries Feishu approval forms. Only RunApprovalTrial
// answers with what people filled in.
type ApprovalApi struct{}

// ApprovalForms is what the page needs to edit the forms.
type ApprovalForms struct {
	List        []approval.Form     `json:"list"`
	Documents   []approval.Document `json:"documents"`
	WidgetTypes map[string][]string `json:"widgetTypes"`
}

// failApproval answers with errors that were written for a person. Any other
// error only goes to the service log.
func failApproval(c *gin.Context, err error, message string) {
	var unread *approval.ReadError
	switch {
	case errors.As(err, &unread):
		commonRes.FailWithMessage(unread.Error(), c)
	case errors.Is(err, approval.ErrInvalidForm):
		commonRes.FailWithMessage(err.Error(), c)
	case errors.Is(err, gorm.ErrRecordNotFound):
		commonRes.FailWithMessage("审批表单不存在", c)
	default:
		global.GVA_LOG.Error("审批表单接口出错", zap.String("path", c.FullPath()), zap.Error(err))
		commonRes.FailWithMessage(message, c)
	}
}

// GetApprovalFormList
// @Tags      IntegrationApproval
// @Summary   获取审批表单列表
// @Description 返回全部审批表单、每种用途的金蝶字段预设，以及每种字段类型能用的飞书栏位类型。
// @Security  ApiKeyAuth
// @accept    application/json
// @Produce   application/json
// @Success   200   {object}  commonRes.Response{data=ApprovalForms,msg=string} "审批表单列表"
// @Router    /integration/approval/formList [get]
func (a *ApprovalApi) GetApprovalFormList(c *gin.Context) {
	if !hubReady(c) {
		return
	}
	list, err := approval.ListForms(global.GVA_DB)
	if err != nil {
		failApproval(c, err, "获取失败")
		return
	}
	commonRes.OkWithDetailed(ApprovalForms{List: list, Documents: approval.Documents(), WidgetTypes: approval.WidgetTypes}, "获取成功", c)
}

// SaveApprovalForm
// @Tags      IntegrationApproval
// @Summary   保存审批表单
// @Description 没有 ID 时新增，有 ID 时整体替换。是否启用和起始时间不会改变。停用的表单必填字段没有配置也能保存；启用过的表单不能改用途和审批定义代码。
// @Security  ApiKeyAuth
// @accept    application/json
// @Produce   application/json
// @Param     data  body      approval.Form true "审批表单"
// @Success   200   {object}  commonRes.Response{data=approval.Form,msg=string} "已保存的审批表单"
// @Router    /integration/approval/form [post]
func (a *ApprovalApi) SaveApprovalForm(c *gin.Context) {
	var form approval.Form
	if c.ShouldBindJSON(&form) != nil {
		commonRes.FailWithMessage("参数格式错误", c)
		return
	}
	if !hubReady(c) {
		return
	}
	saved, err := approval.SaveForm(global.GVA_DB, form, utils.GetUserID(c))
	if err != nil {
		failApproval(c, err, "保存失败")
		return
	}
	commonRes.OkWithDetailed(saved, "保存成功", c)
}

// SetApprovalFormEnabled
// @Tags      IntegrationApproval
// @Summary   启用或停用审批表单
// @Description 启用后，流程任务会给起始时间之后通过的审批生成金蝶单据。第一次启用不填起始时间时从现在算起，再次启用不填时沿用原来的。必填字段没有配置时不能启用。
// @Security  ApiKeyAuth
// @accept    application/json
// @Produce   application/json
// @Param     data  body      approval.EnableRequest true "表单、是否启用和起始时间"
// @Success   200   {object}  commonRes.Response{data=approval.Form,msg=string} "已保存的审批表单"
// @Router    /integration/approval/form/enabled [post]
func (a *ApprovalApi) SetApprovalFormEnabled(c *gin.Context) {
	var req approval.EnableRequest
	if c.ShouldBindJSON(&req) != nil {
		commonRes.FailWithMessage("参数格式错误", c)
		return
	}
	if !hubReady(c) {
		return
	}
	saved, err := approval.SetEnabled(global.GVA_DB, req, utils.GetUserID(c), time.Now())
	if err != nil {
		failApproval(c, err, "保存失败")
		return
	}
	commonRes.OkWithDetailed(saved, "保存成功", c)
}

// GetApprovalDefinition
// @Tags      IntegrationApproval
// @Summary   读取飞书审批表单的栏位
// @Description 使用默认飞书连接，返回表单现在的名称、是否启用和栏位；明细表的列在 children 中。
// @Security  ApiKeyAuth
// @accept    application/json
// @Produce   application/json
// @Param     approvalCode query  string true "审批定义代码"
// @Success   200   {object}  commonRes.Response{data=feishu.Definition,msg=string} "飞书审批表单"
// @Router    /integration/approval/definition [get]
func (a *ApprovalApi) GetApprovalDefinition(c *gin.Context) {
	if !hubReady(c) {
		return
	}
	definition, err := approval.ReadDefinition(c.Request.Context(), global.GVA_DB, c.Query("approvalCode"))
	if err != nil {
		failApproval(c, err, "获取失败")
		return
	}
	commonRes.OkWithDetailed(definition, "获取成功", c)
}

// GetRecentApprovals
// @Tags      IntegrationApproval
// @Summary   获取最近通过的审批
// @Description 最近 90 天内发起并已通过的审批，按通过时间从新到旧，最多 10 张，只有编号和时间。
// @Security  ApiKeyAuth
// @accept    application/json
// @Produce   application/json
// @Param     approvalCode query  string true "审批定义代码"
// @Success   200   {object}  commonRes.Response{data=[]approval.Recent,msg=string} "最近通过的审批"
// @Router    /integration/approval/recent [get]
func (a *ApprovalApi) GetRecentApprovals(c *gin.Context) {
	if !hubReady(c) {
		return
	}
	recent, err := approval.RecentApprovals(c.Request.Context(), global.GVA_DB, c.Query("approvalCode"), time.Now())
	if err != nil {
		failApproval(c, err, "获取失败")
		return
	}
	commonRes.OkWithDetailed(recent, "获取成功", c)
}

// RunApprovalTrial
// @Tags      IntegrationApproval
// @Summary   试算审批表单
// @Description 用提交的配置换算一张已通过的审批，返回将要写入金蝶的内容和要处理的问题。只读取，不写入金蝶；结果含表单内容，不保存，也不写操作日志。
// @Security  ApiKeyAuth
// @accept    application/json
// @Produce   application/json
// @Param     data  body      approval.TrialRequest true "审批和配置"
// @Success   200   {object}  commonRes.Response{data=approval.Trial,msg=string} "试算结果"
// @Router    /integration/approval/trial [post]
func (a *ApprovalApi) RunApprovalTrial(c *gin.Context) {
	var req approval.TrialRequest
	if c.ShouldBindJSON(&req) != nil {
		commonRes.FailWithMessage("参数格式错误", c)
		return
	}
	if !hubReady(c) {
		return
	}
	trial, err := approval.RunTrial(c.Request.Context(), global.GVA_DB, req)
	if err != nil {
		failApproval(c, err, "试算失败")
		return
	}
	commonRes.OkWithDetailed(trial, "试算完成", c)
}

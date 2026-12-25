package integration

import (
	"errors"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	commonRes "github.com/flipped-aurora/gin-vue-admin/server/model/common/response"
	integrationModel "github.com/flipped-aurora/gin-vue-admin/server/model/integration"
	integrationReq "github.com/flipped-aurora/gin-vue-admin/server/model/integration/request"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/flows"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/hub"
	"github.com/flipped-aurora/gin-vue-admin/server/utils"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

// hubFlows is replaced in tests.
var hubFlows = flows.All

// HubApi shows the integration flows and their tasks. No response holds
// source data.
type HubApi struct{}

// failHub answers with the text of a rejected request. Any other error only
// goes to the service log, because it may contain SQL.
func failHub(c *gin.Context, err error, message string) {
	switch {
	case errors.Is(err, hub.ErrInvalidFlow), errors.Is(err, hub.ErrInvalidAction):
		commonRes.FailWithMessage(err.Error(), c)
	case errors.Is(err, gorm.ErrRecordNotFound):
		commonRes.FailWithMessage("任务不存在", c)
	default:
		global.GVA_LOG.Error("流程任务接口出错", zap.String("path", c.FullPath()), zap.Error(err))
		commonRes.FailWithMessage(message, c)
	}
}

func hubReady(c *gin.Context) bool {
	if global.GVA_DB == nil {
		commonRes.FailWithMessage("数据库未初始化", c)
		return false
	}
	return true
}

// GetHubFlowList
// @Tags      IntegrationHub
// @Summary   获取集成流程列表
// @Description 返回每个流程的开关、频率、步骤名称、上次拉取结果、各状态任务数和提醒，以及可选频率和当日金蝶调用量。没有默认金蝶连接时 usage 为 null。
// @Security  ApiKeyAuth
// @accept    application/json
// @Produce   application/json
// @Success   200   {object}  commonRes.Response{data=hub.Overview,msg=string} "集成流程列表"
// @Router    /integration/hub/flowList [get]
func (a *HubApi) GetHubFlowList(c *gin.Context) {
	if !hubReady(c) {
		return
	}
	overview, err := hub.NewAdmin(global.GVA_DB, hubFlows()).Overview(time.Now())
	if err != nil {
		failHub(c, err, "获取失败")
		return
	}
	commonRes.OkWithDetailed(overview, "获取成功", c)
}

// UpdateHubFlow
// @Tags      IntegrationHub
// @Summary   修改集成流程开关和频率
// @Description enabled 和 wasEnabled 必填；wasEnabled 是页面上显示的开关状态，和当前不一致时拒绝修改。频率只能是 5、10、30、60、1440 分钟；不拉取的流程忽略频率。开启后 1 分钟内拉取一次。
// @Security  ApiKeyAuth
// @accept    application/json
// @Produce   application/json
// @Param     data  body      integrationReq.HubFlowReq true "流程、是否开启、频率（分钟）、页面上的开关状态"
// @Success   200   {object}  commonRes.Response{data=integrationModel.HubFlow,msg=string} "修改后的流程"
// @Router    /integration/hub/flow [put]
func (a *HubApi) UpdateHubFlow(c *gin.Context) {
	var req integrationReq.HubFlowReq
	if err := c.ShouldBindJSON(&req); err != nil {
		commonRes.FailWithMessage("流程参数格式错误", c)
		return
	}
	if !hubReady(c) {
		return
	}
	var row integrationModel.HubFlow
	row, err := hub.UpdateFlow(global.GVA_DB, hubFlows(), hub.FlowSettings{
		Flow:            req.Flow,
		Enabled:         *req.Enabled,
		IntervalMinutes: req.IntervalMinutes,
		WasEnabled:      req.WasEnabled,
		OperatorID:      utils.GetUserID(c),
	}, time.Now())
	if err != nil {
		failHub(c, err, "保存失败")
		return
	}
	commonRes.OkWithDetailed(row, "保存成功", c)
}

// RunHubFlow
// @Tags      IntegrationHub
// @Summary   立即拉取集成流程
// @Description 安排流程在 1 分钟内拉取一次，并解除因连接问题的暂停。流程关闭或不需要拉取时拒绝。
// @Security  ApiKeyAuth
// @accept    application/json
// @Produce   application/json
// @Param     data  body      integrationReq.HubRunReq true "流程"
// @Success   200   {object}  commonRes.Response{msg=string} "已安排拉取"
// @Router    /integration/hub/flow/run [post]
func (a *HubApi) RunHubFlow(c *gin.Context) {
	var req integrationReq.HubRunReq
	if err := c.ShouldBindJSON(&req); err != nil {
		commonRes.FailWithMessage("流程参数格式错误", c)
		return
	}
	if !hubReady(c) {
		return
	}
	if err := hub.RequestPoll(global.GVA_DB, hubFlows(), req.Flow, time.Now()); err != nil {
		failHub(c, err, "保存失败")
		return
	}
	commonRes.OkWithMessage("已安排，1 分钟内开始拉取", c)
}

// ApproveHubFlow
// @Tags      IntegrationHub
// @Summary   确认批量停用
// @Description 一次拉取中停用和缺失过多时，整批数据等待确认（flowList 的 pendingRemovals）。count 必须等于当前的待确认数量，否则拒绝。确认后 1 分钟内重新拉取，1 小时内有效，只放行一次，并且只放行当前待确认的这些对象；出现别的停用或缺失时重新等待确认。
// @Security  ApiKeyAuth
// @accept    application/json
// @Produce   application/json
// @Param     data  body      integrationReq.HubApproveReq true "流程和页面上的待确认数量"
// @Success   200   {object}  commonRes.Response{msg=string} "已确认"
// @Router    /integration/hub/flow/approve [post]
func (a *HubApi) ApproveHubFlow(c *gin.Context) {
	var req integrationReq.HubApproveReq
	if err := c.ShouldBindJSON(&req); err != nil {
		commonRes.FailWithMessage("流程参数格式错误", c)
		return
	}
	if !hubReady(c) {
		return
	}
	if err := hub.ApproveRemovals(global.GVA_DB, hubFlows(), req.Flow, req.Count, utils.GetUserID(c), time.Now()); err != nil {
		failHub(c, err, "保存失败")
		return
	}
	commonRes.OkWithMessage("已确认，1 分钟内开始处理", c)
}

// GetHubTaskList
// @Tags      IntegrationHub
// @Summary   获取流程任务列表
// @Description bizKey 匹配业务键的开头，其余条件为精确匹配，按更新时间倒序。
// @Security  ApiKeyAuth
// @accept    application/json
// @Produce   application/json
// @Param     data  query     integrationReq.HubTaskListReq true "分页查询流程任务"
// @Success   200   {object}  commonRes.Response{data=commonRes.PageResult{list=[]integrationModel.HubTask},msg=string} "流程任务列表"
// @Router    /integration/hub/taskList [get]
func (a *HubApi) GetHubTaskList(c *gin.Context) {
	var req integrationReq.HubTaskListReq
	if err := c.ShouldBindQuery(&req); err != nil {
		commonRes.FailWithMessage("查询参数格式错误", c)
		return
	}
	if !hubReady(c) {
		return
	}
	list, total, err := hub.NewAdmin(global.GVA_DB, hubFlows()).ListTasks(hub.TaskFilter{
		Flow: req.Flow, Status: req.Status, BizKey: req.BizKey, ErrorCode: req.ErrorCode, Page: req.Page, PageSize: req.PageSize,
	})
	if err != nil {
		failHub(c, err, "获取失败")
		return
	}
	commonRes.OkWithDetailed(defaultPageResult(list, total, req.Page, req.PageSize), "获取成功", c)
}

// GetHubTask
// @Tags      IntegrationHub
// @Summary   获取流程任务详情
// @Description 返回任务、流程步骤、最近 100 条日志、对应单据和操作人昵称。流程已删除时 steps 为空。
// @Security  ApiKeyAuth
// @accept    application/json
// @Produce   application/json
// @Param     id  query     int true "任务ID"
// @Success   200 {object}  commonRes.Response{data=hub.TaskDetail,msg=string} "流程任务详情"
// @Router    /integration/hub/task [get]
func (a *HubApi) GetHubTask(c *gin.Context) {
	var req struct {
		ID uint `form:"id"`
	}
	if err := c.ShouldBindQuery(&req); err != nil {
		commonRes.FailWithMessage("任务ID格式错误", c)
		return
	}
	if !hubReady(c) {
		return
	}
	detail, err := hub.NewAdmin(global.GVA_DB, hubFlows()).Task(req.ID)
	if err != nil {
		failHub(c, err, "获取失败")
		return
	}
	commonRes.OkWithDetailed(detail, "获取成功", c)
}

// RunHubAction
// @Tags      IntegrationHub
// @Summary   重试或忽略流程任务
// @Description 只处理待人工的任务，一次 1 到 100 个。retry 从当前步骤继续，restart 从第一步重来，ignore 放弃并必须填写原因。没有处理的任务和原因在 skipped 中。
// @Security  ApiKeyAuth
// @accept    application/json
// @Produce   application/json
// @Param     data  body      integrationReq.HubActionReq true "操作、任务ID、原因"
// @Success   200   {object}  commonRes.Response{data=hub.ActionResult,msg=string} "处理结果"
// @Router    /integration/hub/task/action [post]
func (a *HubApi) RunHubAction(c *gin.Context) {
	var req integrationReq.HubActionReq
	if err := c.ShouldBindJSON(&req); err != nil {
		commonRes.FailWithMessage("操作参数格式错误", c)
		return
	}
	if !hubReady(c) {
		return
	}
	result, err := hub.NewAdmin(global.GVA_DB, hubFlows()).Act(hub.Action{
		Name: req.Action, IDs: req.IDs, Reason: req.Reason, OperatorID: utils.GetUserID(c),
	}, time.Now())
	if err != nil {
		failHub(c, err, "保存失败")
		return
	}
	commonRes.OkWithDetailed(result, "处理完成", c)
}

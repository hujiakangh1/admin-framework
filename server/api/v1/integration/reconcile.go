package integration

import (
	"errors"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	commonRes "github.com/flipped-aurora/gin-vue-admin/server/model/common/response"
	integrationReq "github.com/flipped-aurora/gin-vue-admin/server/model/integration/request"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/flows"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/reconcile"
	"github.com/flipped-aurora/gin-vue-admin/server/utils"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

// ReconcileApi shows where Kingdee differs from what was synced. No response
// holds names or amounts.
type ReconcileApi struct{}

func reconciler() *reconcile.Service {
	return reconcile.NewService(global.GVA_DB, flows.Checks(), global.GVA_LOG)
}

func failReconcile(c *gin.Context, err error, message string) {
	if errors.Is(err, reconcile.ErrInvalid) {
		commonRes.FailWithMessage(err.Error(), c)
		return
	}
	global.GVA_LOG.Error("每日对账接口出错", zap.String("path", c.FullPath()), zap.Error(err))
	commonRes.FailWithMessage(message, c)
}

// GetReconcileOverview
// @Tags      IntegrationReconcile
// @Summary   获取每日对账的设置和结果
// @Description 返回开关、每天开始的时间（北京时间）、是否正在对账，以及每个对账项目的上次结果和差异数量。active 为 false 表示对应的流程或自动同步没有开启，不对账。
// @Security  ApiKeyAuth
// @accept    application/json
// @Produce   application/json
// @Success   200   {object}  commonRes.Response{data=reconcile.Overview,msg=string} "对账设置和结果"
// @Router    /integration/reconcile/overview [get]
func (a *ReconcileApi) GetReconcileOverview(c *gin.Context) {
	if !hubReady(c) {
		return
	}
	overview, err := reconciler().Overview(time.Now())
	if err != nil {
		failReconcile(c, err, "获取失败")
		return
	}
	commonRes.OkWithDetailed(overview, "获取成功", c)
}

// SaveReconcileSetting
// @Tags      IntegrationReconcile
// @Summary   修改每日对账的开关和时间
// @Security  ApiKeyAuth
// @accept    application/json
// @Produce   application/json
// @Param     data  body      integrationReq.ReconcileSettingReq true "是否开启、每天开始的时间（如 06:30，北京时间）"
// @Success   200   {object}  commonRes.Response{msg=string} "保存成功"
// @Router    /integration/reconcile/setting [put]
func (a *ReconcileApi) SaveReconcileSetting(c *gin.Context) {
	var req integrationReq.ReconcileSettingReq
	if err := c.ShouldBindJSON(&req); err != nil {
		commonRes.FailWithMessage("对账参数格式错误", c)
		return
	}
	if !hubReady(c) {
		return
	}
	if err := reconciler().Save(*req.Enabled, req.RunAt, utils.GetUserID(c), time.Now()); err != nil {
		failReconcile(c, err, "保存失败")
		return
	}
	commonRes.OkWithMessage("保存成功", c)
}

// RunReconcile
// @Tags      IntegrationReconcile
// @Summary   立即对账
// @Description 1 分钟内开始，没有开启每日对账时也可以用。只读取金蝶、飞书和领星，不修改任何数据。
// @Security  ApiKeyAuth
// @accept    application/json
// @Produce   application/json
// @Success   200   {object}  commonRes.Response{msg=string} "已安排"
// @Router    /integration/reconcile/run [post]
func (a *ReconcileApi) RunReconcile(c *gin.Context) {
	if !hubReady(c) {
		return
	}
	if err := reconciler().Request(time.Now()); err != nil {
		failReconcile(c, err, "操作失败")
		return
	}
	commonRes.OkWithMessage("1 分钟内开始对账", c)
}

// GetReconcileItemList
// @Tags      IntegrationReconcile
// @Summary   获取对账差异列表
// @Description 只返回业务键、单号和内码。差异消失后，下一次对账会把它从列表中去掉。
// @Security  ApiKeyAuth
// @accept    application/json
// @Produce   application/json
// @Param     data  query     integrationReq.ReconcileItemListReq true "分页、对账项目、状态、差异类型、业务键开头"
// @Success   200   {object}  commonRes.Response{data=commonRes.PageResult,msg=string} "对账差异列表"
// @Router    /integration/reconcile/itemList [get]
func (a *ReconcileApi) GetReconcileItemList(c *gin.Context) {
	var req integrationReq.ReconcileItemListReq
	if err := c.ShouldBindQuery(&req); err != nil {
		commonRes.FailWithMessage("查询参数格式错误", c)
		return
	}
	if !hubReady(c) {
		return
	}
	list, total, err := reconciler().Items(reconcile.Filter{Check: req.Check, Status: req.Status, Kind: req.Kind, BizKey: req.BizKey, Page: req.Page, PageSize: req.PageSize})
	if err != nil {
		failReconcile(c, err, "获取失败")
		return
	}
	commonRes.OkWithDetailed(commonRes.PageResult{List: list, Total: total, Page: req.Page, PageSize: req.PageSize}, "获取成功", c)
}

// RunReconcileAction
// @Tags      IntegrationReconcile
// @Summary   忽略或恢复对账差异
// @Description action 为 ignore（必须填写原因，最多 200 字）或 restore，每次 1 到 100 条。忽略的差异不再提醒，直到它消失后又重新出现。返回处理的数量。
// @Security  ApiKeyAuth
// @accept    application/json
// @Produce   application/json
// @Param     data  body      integrationReq.ReconcileActionReq true "操作、差异ID、原因"
// @Success   200   {object}  commonRes.Response{data=int,msg=string} "处理的数量"
// @Router    /integration/reconcile/item/action [post]
func (a *ReconcileApi) RunReconcileAction(c *gin.Context) {
	var req integrationReq.ReconcileActionReq
	if err := c.ShouldBindJSON(&req); err != nil {
		commonRes.FailWithMessage("操作参数格式错误", c)
		return
	}
	if !hubReady(c) {
		return
	}
	done, err := reconciler().Act(req.Action, req.IDs, req.Reason, utils.GetUserID(c))
	if err != nil {
		failReconcile(c, err, "操作失败")
		return
	}
	commonRes.OkWithDetailed(done, "操作成功", c)
}

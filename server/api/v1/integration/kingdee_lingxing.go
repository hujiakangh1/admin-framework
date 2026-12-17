package integration

import (
	"errors"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	commonReq "github.com/flipped-aurora/gin-vue-admin/server/model/common/request"
	commonRes "github.com/flipped-aurora/gin-vue-admin/server/model/common/response"
	integrationModel "github.com/flipped-aurora/gin-vue-admin/server/model/integration"
	integrationReq "github.com/flipped-aurora/gin-vue-admin/server/model/integration/request"
	integrationRes "github.com/flipped-aurora/gin-vue-admin/server/model/integration/response"
	integrationService "github.com/flipped-aurora/gin-vue-admin/server/service/integration"
	"github.com/flipped-aurora/gin-vue-admin/server/utils"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

type KingdeeLingxingApi struct{}

func (a *KingdeeLingxingApi) RegisterTestRoutes(group *gin.RouterGroup) { a.registerRoutes(group) }

func (a *KingdeeLingxingApi) registerRoutes(group *gin.RouterGroup) {
	r := group.Group("integration/kingdeeLingxing")
	r.GET("configList", a.GetConfigList)
}

func (a *KingdeeLingxingApi) configService() (*integrationService.KingdeeLingxingConfigService, error) {
	return integrationService.NewRuntimeConfigService(global.GVA_DB)
}

func (a *KingdeeLingxingApi) mappingService() *integrationService.KingdeeLingxingMappingService {
	return integrationService.NewKingdeeLingxingMappingService(global.GVA_DB)
}

func defaultPageResult(list interface{}, total int64, page, pageSize int) commonRes.PageResult {
	page, pageSize = integrationService.NormalizePage(page, pageSize)
	return commonRes.PageResult{List: list, Total: total, Page: page, PageSize: pageSize}
}

// runtimeProvider is replaceable so handlers stay free of construction details.
var runtimeProvider = func() (*integrationService.KingdeeLingxingRuntime, error) {
	return integrationService.NewDefaultRuntime(global.GVA_DB)
}

// GetConfigList
// @Tags      KingdeeLingxing
// @Summary   分页查询金蝶领星连接配置
// @Security  ApiKeyAuth
// @accept    application/json
// @Produce   application/json
// @Param     data  query     integrationReq.ConfigListReq true "分页查询连接配置"
// @Success   200   {object}  commonRes.Response{data=commonRes.PageResult,msg=string} "分页查询连接配置"
// @Router    /integration/kingdeeLingxing/configList [get]
func (a *KingdeeLingxingApi) GetConfigList(c *gin.Context) {
	if global.GVA_DB == nil {
		commonRes.FailWithMessage("数据库未初始化", c)
		return
	}
	var req integrationReq.ConfigListReq
	if err := c.ShouldBindQuery(&req); err != nil {
		commonRes.FailWithMessage(err.Error(), c)
		return
	}
	// Listing configured fields does not require decrypting credentials.
	service := integrationService.NewKingdeeLingxingConfigService(global.GVA_DB, nil, nil, nil)
	list, total, err := service.GetConfigList(req)
	if err != nil {
		global.GVA_LOG.Error("获取连接配置失败", zap.Error(err))
		commonRes.FailWithMessage("获取失败", c)
		return
	}
	pageInfo := commonReq.PageInfo{Page: req.Page, PageSize: req.PageSize}
	pageInfo.Paginate()(global.GVA_DB)
	commonRes.OkWithDetailed(commonRes.PageResult{List: list, Total: total, Page: pageInfo.Page, PageSize: pageInfo.PageSize}, "获取成功", c)
}

// SaveConfig
// @Tags      KingdeeLingxing
// @Summary   保存金蝶领星连接配置
// @Security  ApiKeyAuth
// @accept    application/json
// @Produce   application/json
// @Param     data  body      integrationReq.SaveConfigReq true "连接配置"
// @Success   200   {object}  commonRes.Response{data=integrationRes.ConfigResponse,msg=string} "保存连接配置"
// @Router    /integration/kingdeeLingxing/config [post]
// @Router    /integration/kingdeeLingxing/config [put]
func (a *KingdeeLingxingApi) SaveConfig(c *gin.Context) {
	var req integrationReq.SaveConfigReq
	if err := c.ShouldBindJSON(&req); err != nil {
		commonRes.FailWithMessage("连接配置请求格式错误", c)
		return
	}
	service, err := a.configService()
	if err != nil {
		commonRes.FailWithMessage(err.Error(), c)
		return
	}
	resp, err := service.SaveConfig(req)
	if err != nil {
		commonRes.FailWithMessage(err.Error(), c)
		return
	}
	commonRes.OkWithDetailed(resp, "保存成功", c)
}

// SetDefaultConfig
// @Tags      KingdeeLingxing
// @Summary   设置默认金蝶领星连接配置
// @Security  ApiKeyAuth
// @accept    application/json
// @Produce   application/json
// @Param     data  body      integrationReq.SetDefaultConfigReq true "默认连接配置"
// @Success   200   {object}  commonRes.Response{msg=string} "设置默认连接配置"
// @Router    /integration/kingdeeLingxing/config/setDefault [post]
func (a *KingdeeLingxingApi) SetDefaultConfig(c *gin.Context) {
	var req integrationReq.SetDefaultConfigReq
	if err := c.ShouldBindJSON(&req); err != nil {
		commonRes.FailWithMessage(err.Error(), c)
		return
	}
	service := integrationService.NewKingdeeLingxingConfigService(global.GVA_DB, nil, nil, nil)
	if err := service.SetDefaultConfig(req); err != nil {
		commonRes.FailWithMessage(err.Error(), c)
		return
	}
	commonRes.OkWithMessage("设置成功", c)
}

// TestConnection
// @Tags      KingdeeLingxing
// @Summary   测试金蝶领星连接配置
// @Security  ApiKeyAuth
// @accept    application/json
// @Produce   application/json
// @Param     data  body      integrationReq.TestConnectionReq true "连接测试参数"
// @Success   200   {object}  commonRes.Response{data=integrationRes.ConnectionTestResponse,msg=string} "测试连接配置"
// @Router    /integration/kingdeeLingxing/config/testConnection [post]
func (a *KingdeeLingxingApi) TestConnection(c *gin.Context) {
	var req integrationReq.TestConnectionReq
	if err := c.ShouldBindJSON(&req); err != nil {
		commonRes.FailWithMessage(err.Error(), c)
		return
	}
	if global.GVA_DB == nil {
		commonRes.OkWithDetailed(integrationRes.ConnectionTestResponse{OK: false, Message: "数据库未初始化"}, "测试完成", c)
		return
	}
	service, err := a.configService()
	if err != nil {
		commonRes.OkWithDetailed(integrationRes.ConnectionTestResponse{OK: false, Message: err.Error()}, "测试完成", c)
		return
	}
	if err := service.TestConnectionContext(c.Request.Context(), req); err != nil {
		commonRes.OkWithDetailed(integrationRes.ConnectionTestResponse{OK: false, Message: err.Error()}, "测试完成", c)
		return
	}
	commonRes.OkWithDetailed(integrationRes.ConnectionTestResponse{OK: true, Message: "认证成功；业务接口权限需在同步联调时验证"}, "测试完成", c)
}

// SaveMapping
// @Tags      KingdeeLingxing
// @Summary   保存金蝶领星基础资料映射
// @Security  ApiKeyAuth
// @accept    application/json
// @Produce   application/json
// @Param     data  body      integrationReq.SaveMappingReq true "基础资料映射"
// @Success   200   {object}  commonRes.Response{msg=string} "保存基础资料映射"
// @Router    /integration/kingdeeLingxing/mapping [post]
func (a *KingdeeLingxingApi) SaveMapping(c *gin.Context) {
	var req integrationReq.SaveMappingReq
	if err := c.ShouldBindJSON(&req); err != nil {
		commonRes.FailWithMessage(err.Error(), c)
		return
	}
	if global.GVA_DB == nil {
		commonRes.FailWithMessage("数据库未初始化", c)
		return
	}
	resp, err := a.mappingService().SaveMapping(req)
	if err != nil {
		commonRes.FailWithMessage(err.Error(), c)
		return
	}
	commonRes.OkWithDetailed(resp, "保存成功", c)
}

// GetMappingList
// @Tags      KingdeeLingxing
// @Summary   分页查询金蝶领星基础资料映射
// @Security  ApiKeyAuth
// @accept    application/json
// @Produce   application/json
// @Param     data  query     integrationReq.MappingListReq true "分页查询基础资料映射"
// @Success   200   {object}  commonRes.Response{data=commonRes.PageResult,msg=string} "分页查询基础资料映射"
// @Router    /integration/kingdeeLingxing/mappingList [get]
func (a *KingdeeLingxingApi) GetMappingList(c *gin.Context) {
	var req integrationReq.MappingListReq
	if err := c.ShouldBindQuery(&req); err != nil {
		commonRes.FailWithMessage(err.Error(), c)
		return
	}
	if global.GVA_DB == nil {
		commonRes.FailWithMessage("数据库未初始化", c)
		return
	}
	list, total, err := a.mappingService().GetMappingList(req)
	if err != nil {
		commonRes.FailWithMessage(err.Error(), c)
		return
	}
	pageInfo := commonReq.PageInfo{Page: req.Page, PageSize: req.PageSize}
	pageInfo.Paginate()(global.GVA_DB)
	commonRes.OkWithDetailed(commonRes.PageResult{List: list, Total: total, Page: pageInfo.Page, PageSize: pageInfo.PageSize}, "获取成功", c)
}

// RunSalesOrderSync
// @Tags      KingdeeLingxing
// @Summary   手动触发销售订单同步（领星 → 金蝶）
// @Description 使用启用的默认金蝶、领星连接同步执行一次。startTime/endTime 为可选 RFC3339 时间，不支持 fullSync。运行有失败或连接器未就绪时返回失败码，data 仍包含本次运行结果。
// @Security  ApiKeyAuth
// @accept    application/json
// @Produce   application/json
// @Param     data  body      integrationReq.ManualSyncReq true "手动同步参数"
// @Success   200   {object}  commonRes.Response{data=integrationRes.SyncRunResponse,msg=string} "本次运行结果"
// @Router    /integration/kingdeeLingxing/sync/salesOrder/run [post]
func (a *KingdeeLingxingApi) RunSalesOrderSync(c *gin.Context) {
	a.runSync(c, integrationModel.SyncTypeSalesOrderLingxingToKingdee)
}

// RunWarehouseSync
// @Tags      KingdeeLingxing
// @Summary   手动触发仓库同步（金蝶 → 领星）
// @Description 使用启用的默认金蝶、领星连接同步执行一次。支持 fullSync 忽略游标，不接受时间范围。运行有失败或连接器未就绪时返回失败码，data 仍包含本次运行结果。
// @Security  ApiKeyAuth
// @accept    application/json
// @Produce   application/json
// @Param     data  body      integrationReq.ManualSyncReq true "手动同步参数"
// @Success   200   {object}  commonRes.Response{data=integrationRes.SyncRunResponse,msg=string} "本次运行结果"
// @Router    /integration/kingdeeLingxing/sync/warehouse/run [post]
func (a *KingdeeLingxingApi) RunWarehouseSync(c *gin.Context) {
	a.runSync(c, integrationModel.SyncTypeWarehouseKingdeeToLingxing)
}

// RunMaterialSync
// @Tags      KingdeeLingxing
// @Summary   手动触发物料同步（金蝶 → 领星）
// @Description 使用启用的默认金蝶、领星连接同步执行一次。支持 fullSync 忽略游标，不接受时间范围。运行有失败或连接器未就绪时返回失败码，data 仍包含本次运行结果。
// @Security  ApiKeyAuth
// @accept    application/json
// @Produce   application/json
// @Param     data  body      integrationReq.ManualSyncReq true "手动同步参数"
// @Success   200   {object}  commonRes.Response{data=integrationRes.SyncRunResponse,msg=string} "本次运行结果"
// @Router    /integration/kingdeeLingxing/sync/material/run [post]
func (a *KingdeeLingxingApi) RunMaterialSync(c *gin.Context) {
	a.runSync(c, integrationModel.SyncTypeMaterialKingdeeToLingxing)
}

func (a *KingdeeLingxingApi) runSync(c *gin.Context, syncType string) {
	var req integrationReq.ManualSyncReq
	if err := c.ShouldBindJSON(&req); err != nil {
		commonRes.FailWithMessage("同步参数格式错误", c)
		return
	}
	input, err := integrationService.ParseManualSyncInput(syncType, req)
	if err != nil {
		commonRes.FailWithMessage(integrationService.SyncErrorMessage(err), c)
		return
	}
	runtime, err := runtimeProvider()
	if err != nil {
		commonRes.FailWithMessage(err.Error(), c)
		return
	}
	run, err := runtime.Run(c.Request.Context(), input)
	if run.RunID == "" {
		commonRes.FailWithMessage(integrationService.SyncErrorMessage(err), c)
		return
	}
	data := integrationRes.SyncRunResponseFromModel(run)
	switch {
	case err != nil:
		global.GVA_LOG.Warn("集成同步运行失败", zap.String("runId", run.RunID), zap.String("syncType", syncType), zap.Error(err))
		commonRes.FailWithDetailed(data, integrationService.SyncErrorMessage(err), c)
	case run.Status != integrationModel.RunStatusSuccess:
		commonRes.FailWithDetailed(data, "同步完成但有失败记录，请在同步记录中查看原因", c)
	default:
		commonRes.OkWithDetailed(data, "同步完成", c)
	}
}

// RetrySync
// @Tags      KingdeeLingxing
// @Summary   重试失败的同步记录
// @Description 给 recordId 重试单条失败记录；给 runId 重试该批次全部失败记录；都不给则重试所有已到期的失败记录。记录被置为立即到期后重新运行其同步类型，不重置重试次数。
// @Security  ApiKeyAuth
// @accept    application/json
// @Produce   application/json
// @Param     data  body      integrationReq.RetrySyncReq true "重试参数"
// @Success   200   {object}  commonRes.Response{data=integrationRes.RetrySyncResponse,msg=string} "重试运行结果"
// @Router    /integration/kingdeeLingxing/sync/retry [post]
func (a *KingdeeLingxingApi) RetrySync(c *gin.Context) {
	var req integrationReq.RetrySyncReq
	if err := c.ShouldBindJSON(&req); err != nil {
		commonRes.FailWithMessage("重试参数格式错误", c)
		return
	}
	runtime, err := runtimeProvider()
	if err != nil {
		commonRes.FailWithMessage(err.Error(), c)
		return
	}
	runs, err := runtime.Retry(c.Request.Context(), req, time.Now())
	data := integrationRes.RetrySyncResponse{Runs: make([]integrationRes.SyncRunResponse, 0, len(runs))}
	allSucceeded := true
	for _, run := range runs {
		data.Runs = append(data.Runs, integrationRes.SyncRunResponseFromModel(run))
		allSucceeded = allSucceeded && run.Status == integrationModel.RunStatusSuccess
	}
	switch {
	case err != nil && len(runs) == 0:
		commonRes.FailWithMessage(integrationService.SyncErrorMessage(err), c)
	case err != nil:
		global.GVA_LOG.Warn("集成同步重试失败", zap.Error(err))
		commonRes.FailWithDetailed(data, integrationService.SyncErrorMessage(err), c)
	case !allSucceeded:
		commonRes.FailWithDetailed(data, "重试完成但仍有失败记录，请在同步记录中查看原因", c)
	default:
		commonRes.OkWithDetailed(data, "重试完成", c)
	}
}

// GetSyncLogList
// @Tags      KingdeeLingxing
// @Summary   分页查询同步运行日志
// @Security  ApiKeyAuth
// @accept    application/json
// @Produce   application/json
// @Param     data  query     integrationReq.SyncLogListReq true "分页查询同步运行日志"
// @Success   200   {object}  commonRes.Response{data=commonRes.PageResult{list=[]integrationModel.KingdeeLingxingRunLog},msg=string} "分页查询同步运行日志"
// @Router    /integration/kingdeeLingxing/sync/logList [get]
func (a *KingdeeLingxingApi) GetSyncLogList(c *gin.Context) {
	var req integrationReq.SyncLogListReq
	if err := c.ShouldBindQuery(&req); err != nil {
		commonRes.FailWithMessage(err.Error(), c)
		return
	}
	if global.GVA_DB == nil {
		commonRes.FailWithMessage("数据库未初始化", c)
		return
	}
	list, total, err := integrationService.NewKingdeeLingxingQueryService(global.GVA_DB).ListRunLogs(req)
	if err != nil {
		global.GVA_LOG.Error("获取同步运行日志失败", zap.Error(err))
		commonRes.FailWithMessage("获取失败", c)
		return
	}
	commonRes.OkWithDetailed(defaultPageResult(list, total, req.Page, req.PageSize), "获取成功", c)
}

// GetSyncRecordList
// @Tags      KingdeeLingxing
// @Summary   分页查询同步记录
// @Description sourceBizNo、targetBizNo 为不区分大小写的模糊匹配，其余条件为精确匹配，按 ID 倒序。
// @Security  ApiKeyAuth
// @accept    application/json
// @Produce   application/json
// @Param     data  query     integrationReq.SyncRecordListReq true "分页查询同步记录"
// @Success   200   {object}  commonRes.Response{data=commonRes.PageResult{list=[]integrationModel.KingdeeLingxingRecord},msg=string} "分页查询同步记录"
// @Router    /integration/kingdeeLingxing/sync/recordList [get]
func (a *KingdeeLingxingApi) GetSyncRecordList(c *gin.Context) {
	var req integrationReq.SyncRecordListReq
	if err := c.ShouldBindQuery(&req); err != nil {
		commonRes.FailWithMessage(err.Error(), c)
		return
	}
	if global.GVA_DB == nil {
		commonRes.FailWithMessage("数据库未初始化", c)
		return
	}
	list, total, err := integrationService.NewKingdeeLingxingQueryService(global.GVA_DB).ListRecords(req)
	if err != nil {
		global.GVA_LOG.Error("获取同步记录失败", zap.Error(err))
		commonRes.FailWithMessage("获取失败", c)
		return
	}
	commonRes.OkWithDetailed(defaultPageResult(list, total, req.Page, req.PageSize), "获取成功", c)
}

// GetSyncRecord
// @Tags      KingdeeLingxing
// @Summary   查询同步记录详情
// @Security  ApiKeyAuth
// @accept    application/json
// @Produce   application/json
// @Param     id  query     int true "同步记录ID"
// @Success   200 {object}  commonRes.Response{data=integrationModel.KingdeeLingxingRecord,msg=string} "查询同步记录详情"
// @Router    /integration/kingdeeLingxing/sync/record [get]
func (a *KingdeeLingxingApi) GetSyncRecord(c *gin.Context) {
	var req struct {
		ID uint `form:"id"`
	}
	if err := c.ShouldBindQuery(&req); err != nil {
		commonRes.FailWithMessage("同步记录ID格式错误", c)
		return
	}
	if global.GVA_DB == nil {
		commonRes.FailWithMessage("数据库未初始化", c)
		return
	}
	record, err := integrationService.NewKingdeeLingxingQueryService(global.GVA_DB).GetRecord(req.ID)
	if err != nil {
		commonRes.FailWithMessage(integrationService.SyncErrorMessage(err), c)
		return
	}
	commonRes.OkWithDetailed(record, "获取成功", c)
}

// GetScheduleList
// @Tags      KingdeeLingxing
// @Summary   获取自动同步计划
// @Description 返回销售订单、仓库、物料、失败重试四项自动同步计划，以及可选的频率（分钟）。所有计划默认关闭。
// @Security  ApiKeyAuth
// @accept    application/json
// @Produce   application/json
// @Success   200   {object}  commonRes.Response{data=integrationRes.ScheduleListResponse,msg=string} "自动同步计划"
// @Router    /integration/kingdeeLingxing/sync/scheduleList [get]
func (a *KingdeeLingxingApi) GetScheduleList(c *gin.Context) {
	list, err := integrationService.NewKingdeeLingxingScheduleService(global.GVA_DB).List()
	if err != nil {
		global.GVA_LOG.Error("获取自动同步计划失败", zap.Error(err))
		commonRes.FailWithMessage("获取自动同步计划失败", c)
		return
	}
	commonRes.OkWithData(integrationRes.ScheduleListResponse{List: list, Intervals: integrationModel.ScheduleIntervals}, c)
}

// UpdateSchedule
// @Tags      KingdeeLingxing
// @Summary   修改自动同步计划
// @Description 开关某一项自动同步并设置频率。开启后在下一分钟内运行一次；修改频率不会推迟已排定的下次运行。
// @Security  ApiKeyAuth
// @accept    application/json
// @Produce   application/json
// @Param     data  body      integrationReq.UpdateScheduleReq true "计划类型、是否开启、频率（分钟）"
// @Success   200   {object}  commonRes.Response{data=integrationModel.KingdeeLingxingSchedule,msg=string} "修改后的计划"
// @Router    /integration/kingdeeLingxing/sync/schedule [put]
func (a *KingdeeLingxingApi) UpdateSchedule(c *gin.Context) {
	var req integrationReq.UpdateScheduleReq
	if err := c.ShouldBindJSON(&req); err != nil {
		commonRes.FailWithMessage("自动同步参数格式错误", c)
		return
	}
	row, err := integrationService.NewKingdeeLingxingScheduleService(global.GVA_DB).Update(integrationService.UpdateScheduleInput{
		ScheduleType:    req.ScheduleType,
		Enabled:         req.Enabled,
		IntervalMinutes: req.IntervalMinutes,
		OperatorID:      utils.GetUserID(c),
	}, time.Now())
	switch {
	case errors.Is(err, integrationService.ErrInvalidSchedule):
		commonRes.FailWithMessage("自动同步参数错误："+err.Error(), c)
	case err != nil:
		global.GVA_LOG.Error("保存自动同步计划失败", zap.Error(err))
		commonRes.FailWithMessage("保存自动同步计划失败", c)
	default:
		commonRes.OkWithDetailed(row, "保存成功", c)
	}
}

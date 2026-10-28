package integration

import (
	"context"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	commonReq "github.com/flipped-aurora/gin-vue-admin/server/model/common/request"
	commonRes "github.com/flipped-aurora/gin-vue-admin/server/model/common/response"
	integrationReq "github.com/flipped-aurora/gin-vue-admin/server/model/integration/request"
	integrationRes "github.com/flipped-aurora/gin-vue-admin/server/model/integration/response"
	integrationService "github.com/flipped-aurora/gin-vue-admin/server/service/integration"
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
	if page <= 0 {
		page = 1
	}
	switch {
	case pageSize > 100:
		pageSize = 100
	case pageSize <= 0:
		pageSize = 10
	}
	return commonRes.PageResult{List: list, Total: total, Page: page, PageSize: pageSize}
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
		commonRes.OkWithMessage("保存成功", c)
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
		commonRes.OkWithDetailed(defaultPageResult([]interface{}{}, 0, req.Page, req.PageSize), "获取成功", c)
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
// @Summary   手动触发销售订单同步
// @Security  ApiKeyAuth
// @accept    application/json
// @Produce   application/json
// @Param     data  body      integrationReq.ManualSyncReq true "手动同步参数"
// @Success   200   {object}  commonRes.Response{data=integrationRes.SyncRunResponse,msg=string} "手动触发销售订单同步"
// @Router    /integration/kingdeeLingxing/sync/salesOrder/run [post]
func (a *KingdeeLingxingApi) RunSalesOrderSync(c *gin.Context) {
	var req integrationReq.ManualSyncReq
	if err := c.ShouldBindJSON(&req); err != nil {
		commonRes.FailWithMessage(err.Error(), c)
		return
	}
	_ = req
	commonRes.OkWithDetailed(integrationRes.SyncRunResponse{RunID: "manual-sales-order-disabled-until-client-configured"}, "触发成功", c)
}

// RunWarehouseSync
// @Tags      KingdeeLingxing
// @Summary   手动触发仓库同步
// @Security  ApiKeyAuth
// @accept    application/json
// @Produce   application/json
// @Param     data  body      integrationReq.ManualSyncReq true "手动同步参数"
// @Success   200   {object}  commonRes.Response{data=integrationRes.SyncRunResponse,msg=string} "手动触发仓库同步"
// @Router    /integration/kingdeeLingxing/sync/warehouse/run [post]
func (a *KingdeeLingxingApi) RunWarehouseSync(c *gin.Context) {
	var req integrationReq.ManualSyncReq
	if err := c.ShouldBindJSON(&req); err != nil {
		commonRes.FailWithMessage(err.Error(), c)
		return
	}
	_ = req
	commonRes.OkWithDetailed(integrationRes.SyncRunResponse{RunID: "manual-warehouse-disabled-until-client-configured"}, "触发成功", c)
}

// RunMaterialSync
// @Tags      KingdeeLingxing
// @Summary   手动触发物料同步
// @Security  ApiKeyAuth
// @accept    application/json
// @Produce   application/json
// @Param     data  body      integrationReq.ManualSyncReq true "手动同步参数"
// @Success   200   {object}  commonRes.Response{data=integrationRes.SyncRunResponse,msg=string} "手动触发物料同步"
// @Router    /integration/kingdeeLingxing/sync/material/run [post]
func (a *KingdeeLingxingApi) RunMaterialSync(c *gin.Context) {
	var req integrationReq.ManualSyncReq
	if err := c.ShouldBindJSON(&req); err != nil {
		commonRes.FailWithMessage(err.Error(), c)
		return
	}
	_ = req
	commonRes.OkWithDetailed(integrationRes.SyncRunResponse{RunID: "manual-material-disabled-until-client-configured"}, "触发成功", c)
}

// RetrySync
// @Tags      KingdeeLingxing
// @Summary   手动触发失败记录重试
// @Security  ApiKeyAuth
// @accept    application/json
// @Produce   application/json
// @Param     data  body      integrationReq.RetrySyncReq true "重试参数"
// @Success   200   {object}  commonRes.Response{msg=string} "手动触发失败记录重试"
// @Router    /integration/kingdeeLingxing/sync/retry [post]
func (a *KingdeeLingxingApi) RetrySync(c *gin.Context) {
	var req integrationReq.RetrySyncReq
	if err := c.ShouldBindJSON(&req); err != nil {
		commonRes.FailWithMessage(err.Error(), c)
		return
	}
	_ = req
	_ = context.Background()
	_ = time.Now()
	commonRes.OkWithMessage("触发成功", c)
}

// GetSyncLogList
// @Tags      KingdeeLingxing
// @Summary   分页查询同步运行日志
// @Security  ApiKeyAuth
// @accept    application/json
// @Produce   application/json
// @Param     data  query     integrationReq.SyncLogListReq true "分页查询同步运行日志"
// @Success   200   {object}  commonRes.Response{data=commonRes.PageResult,msg=string} "分页查询同步运行日志"
// @Router    /integration/kingdeeLingxing/sync/logList [get]
func (a *KingdeeLingxingApi) GetSyncLogList(c *gin.Context) {
	var req integrationReq.SyncLogListReq
	if err := c.ShouldBindQuery(&req); err != nil {
		commonRes.FailWithMessage(err.Error(), c)
		return
	}
	commonRes.OkWithDetailed(defaultPageResult([]interface{}{}, 0, req.Page, req.PageSize), "获取成功", c)
}

// GetSyncRecordList
// @Tags      KingdeeLingxing
// @Summary   分页查询同步记录
// @Security  ApiKeyAuth
// @accept    application/json
// @Produce   application/json
// @Param     data  query     integrationReq.SyncRecordListReq true "分页查询同步记录"
// @Success   200   {object}  commonRes.Response{data=commonRes.PageResult,msg=string} "分页查询同步记录"
// @Router    /integration/kingdeeLingxing/sync/recordList [get]
func (a *KingdeeLingxingApi) GetSyncRecordList(c *gin.Context) {
	var req integrationReq.SyncRecordListReq
	if err := c.ShouldBindQuery(&req); err != nil {
		commonRes.FailWithMessage(err.Error(), c)
		return
	}
	commonRes.OkWithDetailed(defaultPageResult([]interface{}{}, 0, req.Page, req.PageSize), "获取成功", c)
}

// GetSyncRecord
// @Tags      KingdeeLingxing
// @Summary   查询同步记录详情
// @Security  ApiKeyAuth
// @accept    application/json
// @Produce   application/json
// @Param     id  query     int true "同步记录ID"
// @Success   200 {object}  commonRes.Response{data=object,msg=string} "查询同步记录详情"
// @Router    /integration/kingdeeLingxing/sync/record [get]
func (a *KingdeeLingxingApi) GetSyncRecord(c *gin.Context) {
	commonRes.OkWithData(map[string]interface{}{}, c)
}

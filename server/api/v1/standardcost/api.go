package standardcost

import (
	"errors"
	"net/http"
	"net/url"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/model/common/response"
	"github.com/flipped-aurora/gin-vue-admin/server/service/standardcost"
	"github.com/flipped-aurora/gin-vue-admin/server/utils"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

type ApiGroup struct{}

func service() *standardcost.Service { return standardcost.NewService(global.GVA_DB) }

// reply shows errors that are meant for the user and logs all others.
func reply(c *gin.Context, data any, err error) {
	var refused standardcost.Invalid
	switch {
	case errors.As(err, &refused):
		response.FailWithMessage(refused.Error(), c)
	case err != nil:
		global.GVA_LOG.Error("成本接口出错", zap.String("path", c.FullPath()), zap.Error(err))
		response.FailWithMessage("操作失败，请稍后重试", c)
	default:
		response.OkWithDetailed(data, "操作成功", c)
	}
}

func bind(c *gin.Context, into any) bool {
	if err := c.ShouldBindJSON(into); err != nil {
		response.FailWithMessage("参数格式错误", c)
		return false
	}
	return true
}

func sendFile(c *gin.Context, data []byte, name string, err error) {
	if err != nil {
		reply(c, nil, err)
		return
	}
	c.Header("Content-Disposition", "attachment; filename*=UTF-8''"+url.PathEscape(name))
	c.Data(http.StatusOK, "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", data)
}

type idReq struct {
	ID uint `form:"id" binding:"required"`
}

type monthReq struct {
	Month string `json:"month"`
}

type reopenReq struct {
	Month  string `json:"month"`
	Reason string `json:"reason"`
}

// GetMonth
// @Tags      StandardCost
// @Summary   获取某个月的成本差异
// @Security  ApiKeyAuth
// @accept    application/json
// @Produce   application/json
// @Param     month query string true "月份，如 2026-11"
// @Success   200   {object}  response.Response{data=standardcost.MonthView,msg=string} "获取某个月的成本差异"
// @Router    /cost/month [get]
func (a *ApiGroup) GetMonth(c *gin.Context) {
	data, err := service().Month(c.Query("month"))
	reply(c, data, err)
}

// GetProduct
// @Tags      StandardCost
// @Summary   获取产品的材料和工时明细
// @Security  ApiKeyAuth
// @accept    application/json
// @Produce   application/json
// @Param     id query int true "产品行 ID"
// @Success   200   {object}  response.Response{data=standardcost.ProductDetail,msg=string} "获取产品的材料和工时明细"
// @Router    /cost/product [get]
func (a *ApiGroup) GetProduct(c *gin.Context) {
	var req idReq
	if err := c.ShouldBindQuery(&req); err != nil {
		response.FailWithMessage("参数格式错误", c)
		return
	}
	data, err := service().Product(req.ID)
	reply(c, data, err)
}

// GetTemplate
// @Tags      StandardCost
// @Summary   下载成本数据模板
// @Description 失败时返回 JSON。
// @Security  ApiKeyAuth
// @accept    application/json
// @Produce   application/vnd.openxmlformats-officedocument.spreadsheetml.sheet
// @Param     month query string true "月份，如 2026-11"
// @Success   200   {file}  file "下载成本数据模板"
// @Router    /cost/template [get]
func (a *ApiGroup) GetTemplate(c *gin.Context) {
	data, name, err := service().Template(c.Query("month"))
	sendFile(c, data, name, err)
}

// Import
// @Tags      StandardCost
// @Summary   上传某个月的成本数据
// @Description 替换当月原有的数据。文件有任何错误时不保存，msg 每行一处错误。
// @Security  ApiKeyAuth
// @accept    multipart/form-data
// @Produce   application/json
// @Param     month formData string true "月份，如 2026-11"
// @Param     file formData file true "填好的模板"
// @Success   200   {object}  response.Response{msg=string} "上传某个月的成本数据"
// @Router    /cost/import [post]
func (a *ApiGroup) Import(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, standardcost.MaxFileSize+1<<20)
	header, err := c.FormFile("file")
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			response.FailWithMessage("文件最大 10 MB", c)
			return
		}
		response.FailWithMessage("没有收到文件，请重新选择", c)
		return
	}
	file, err := header.Open()
	if err != nil {
		reply(c, nil, err)
		return
	}
	defer file.Close()
	reply(c, nil, service().Import(c.PostForm("month"), header.Filename, file, utils.GetUserID(c)))
}

// SaveNote
// @Tags      StandardCost
// @Summary   填写成本差异的原因
// @Security  ApiKeyAuth
// @accept    application/json
// @Produce   application/json
// @Param     data body standardcost.NoteInput true "原因"
// @Success   200   {object}  response.Response{msg=string} "填写成本差异的原因"
// @Router    /cost/note [post]
func (a *ApiGroup) SaveNote(c *gin.Context) {
	var in standardcost.NoteInput
	if !bind(c, &in) {
		return
	}
	author := ""
	if user := utils.GetUserInfo(c); user != nil {
		author = user.NickName
	}
	reply(c, nil, service().SaveNote(in, utils.GetUserID(c), author))
}

// Close
// @Tags      StandardCost
// @Summary   完成某个月的成本对比
// @Security  ApiKeyAuth
// @accept    application/json
// @Produce   application/json
// @Param     data body monthReq true "月份"
// @Success   200   {object}  response.Response{msg=string} "完成某个月的成本对比"
// @Router    /cost/close [post]
func (a *ApiGroup) Close(c *gin.Context) {
	var in monthReq
	if bind(c, &in) {
		reply(c, nil, service().Close(in.Month, utils.GetUserID(c)))
	}
}

// Reopen
// @Tags      StandardCost
// @Summary   重新打开某个月的成本对比
// @Security  ApiKeyAuth
// @accept    application/json
// @Produce   application/json
// @Param     data body reopenReq true "月份和原因"
// @Success   200   {object}  response.Response{msg=string} "重新打开某个月的成本对比"
// @Router    /cost/reopen [post]
func (a *ApiGroup) Reopen(c *gin.Context) {
	var in reopenReq
	if bind(c, &in) {
		reply(c, nil, service().Reopen(in.Month, in.Reason))
	}
}

// GetLimits
// @Tags      StandardCost
// @Summary   获取要写原因的界限
// @Security  ApiKeyAuth
// @accept    application/json
// @Produce   application/json
// @Success   200   {object}  response.Response{data=standardcost.Limits,msg=string} "获取要写原因的界限"
// @Router    /cost/limits [get]
func (a *ApiGroup) GetLimits(c *gin.Context) {
	data, err := service().Limits()
	reply(c, data, err)
}

// SaveLimits
// @Tags      StandardCost
// @Summary   修改要写原因的界限
// @Description 也用于还没有完成的月份。
// @Security  ApiKeyAuth
// @accept    application/json
// @Produce   application/json
// @Param     data body standardcost.Limits true "界限"
// @Success   200   {object}  response.Response{msg=string} "修改要写原因的界限"
// @Router    /cost/limits [put]
func (a *ApiGroup) SaveLimits(c *gin.Context) {
	var in standardcost.Limits
	if bind(c, &in) {
		reply(c, nil, service().SaveLimits(in, utils.GetUserID(c)))
	}
}

// Export
// @Tags      StandardCost
// @Summary   导出某个月的成本差异
// @Description 失败时返回 JSON。
// @Security  ApiKeyAuth
// @accept    application/json
// @Produce   application/vnd.openxmlformats-officedocument.spreadsheetml.sheet
// @Param     month query string true "月份，如 2026-11"
// @Success   200   {file}  file "导出某个月的成本差异"
// @Router    /cost/export [get]
func (a *ApiGroup) Export(c *gin.Context) {
	data, name, err := service().Export(c.Query("month"))
	sendFile(c, data, name, err)
}

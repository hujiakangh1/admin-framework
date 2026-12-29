package rdproject

import (
	"errors"
	"net/http"
	"net/url"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/model/common/response"
	model "github.com/flipped-aurora/gin-vue-admin/server/model/rdproject"
	"github.com/flipped-aurora/gin-vue-admin/server/service/rdproject"
	"github.com/flipped-aurora/gin-vue-admin/server/utils"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

type ApiGroup struct {
	AdminApi
	MyApi
}

// AdminApi is for the administrators of R&D projects and for finance.
type AdminApi struct{}

func service() *rdproject.Service { return rdproject.NewService(global.GVA_DB) }

// reply shows errors that are meant for the user and logs all others.
func reply(c *gin.Context, data any, err error) {
	var refused rdproject.Invalid
	switch {
	case errors.As(err, &refused):
		response.FailWithMessage(refused.Error(), c)
	case err != nil:
		global.GVA_LOG.Error("研发项目接口出错", zap.String("path", c.FullPath()), zap.Error(err))
		response.FailWithMessage("操作失败，请稍后重试", c)
	default:
		response.OkWithDetailed(data, "操作成功", c)
	}
}

// bind reports whether the body of the request could be read.
func bind(c *gin.Context, into any) bool {
	if err := c.ShouldBindJSON(into); err != nil {
		response.FailWithMessage("参数格式错误", c)
		return false
	}
	return true
}

type idReq struct {
	ID uint `form:"id" binding:"required"`
}

type peopleReq struct {
	People []rdproject.PersonInput `json:"people"`
}

type benefitReq struct {
	Departments []string `json:"departments"`
}

type monthReq struct {
	Month string `json:"month"`
}

// GetProjects
// @Tags      RDProject
// @Summary   获取研发项目列表
// @Security  ApiKeyAuth
// @accept    application/json
// @Produce   application/json
// @Success   200   {object}  response.Response{data=[]rdproject.ProjectView,msg=string} "获取研发项目列表"
// @Router    /rd/project/list [get]
func (a *AdminApi) GetProjects(c *gin.Context) {
	data, err := service().Projects()
	reply(c, data, err)
}

// GetProject
// @Tags      RDProject
// @Summary   获取研发项目详情和变更记录
// @Security  ApiKeyAuth
// @accept    application/json
// @Produce   application/json
// @Param     id query int true "项目ID"
// @Success   200   {object}  response.Response{data=rdproject.ProjectDetail,msg=string} "获取研发项目详情和变更记录"
// @Router    /rd/project/detail [get]
func (a *AdminApi) GetProject(c *gin.Context) {
	var req idReq
	if err := c.ShouldBindQuery(&req); err != nil {
		response.FailWithMessage("参数格式错误", c)
		return
	}
	data, err := service().Project(req.ID)
	reply(c, data, err)
}

// CreateProject
// @Tags      RDProject
// @Summary   登记研发项目
// @Description 新项目的状态是草稿，核算方式是费用化。返回项目ID。
// @Security  ApiKeyAuth
// @accept    application/json
// @Produce   application/json
// @Param     data body rdproject.ProjectInput true "项目内容"
// @Success   200   {object}  response.Response{data=uint,msg=string} "登记研发项目"
// @Router    /rd/project [post]
func (a *AdminApi) CreateProject(c *gin.Context) {
	var in rdproject.ProjectInput
	if bind(c, &in) {
		id, err := service().CreateProject(in, utils.GetUserID(c))
		reply(c, id, err)
	}
}

// UpdateProject
// @Tags      RDProject
// @Summary   修改研发项目
// @Description 项目编号和开始日期不能修改。变更前后的内容会保留。
// @Security  ApiKeyAuth
// @accept    application/json
// @Produce   application/json
// @Param     data body rdproject.ProjectInput true "项目内容和变更原因"
// @Success   200   {object}  response.Response{msg=string} "修改研发项目"
// @Router    /rd/project [put]
func (a *AdminApi) UpdateProject(c *gin.Context) {
	var in rdproject.ProjectInput
	if bind(c, &in) {
		reply(c, nil, service().UpdateProject(in, utils.GetUserID(c)))
	}
}

// SaveMembers
// @Tags      RDProject
// @Summary   修改研发项目成员
// @Description 用提交的名单替换原来的成员。成员已提交工时的日期不能排除在外。
// @Security  ApiKeyAuth
// @accept    application/json
// @Produce   application/json
// @Param     data body rdproject.MembersInput true "全部成员和变更原因"
// @Success   200   {object}  response.Response{msg=string} "修改研发项目成员"
// @Router    /rd/project/members [put]
func (a *AdminApi) SaveMembers(c *gin.Context) {
	var in rdproject.MembersInput
	if bind(c, &in) {
		reply(c, nil, service().SaveMembers(in, utils.GetUserID(c)))
	}
}

// SetStatus
// @Tags      RDProject
// @Summary   变更研发项目状态
// @Description 草稿 → 审批中 → 进行中 ⇄ 暂停 → 结项。只有进行中的日期能填工时。
// @Security  ApiKeyAuth
// @accept    application/json
// @Produce   application/json
// @Param     data body rdproject.PhaseInput true "状态、生效日和变更原因"
// @Success   200   {object}  response.Response{msg=string} "变更研发项目状态"
// @Router    /rd/project/status [post]
func (a *AdminApi) SetStatus(c *gin.Context) {
	var in rdproject.PhaseInput
	if bind(c, &in) {
		reply(c, nil, service().SetStatus(in, utils.GetUserID(c)))
	}
}

// SetStage
// @Tags      RDProject
// @Summary   变更研发项目阶段
// @Description 改为研究阶段时，资本化的项目会同时改为费用化。
// @Security  ApiKeyAuth
// @accept    application/json
// @Produce   application/json
// @Param     data body rdproject.PhaseInput true "阶段、生效日和变更原因"
// @Success   200   {object}  response.Response{msg=string} "变更研发项目阶段"
// @Router    /rd/project/stage [post]
func (a *AdminApi) SetStage(c *gin.Context) {
	var in rdproject.PhaseInput
	if bind(c, &in) {
		reply(c, nil, service().SetStage(in, utils.GetUserID(c)))
	}
}

// SetTreatment
// @Tags      RDProject
// @Summary   变更研发项目核算方式（财务）
// @Description 只有开发阶段能资本化，生效日最早为本月 1 日。
// @Security  ApiKeyAuth
// @accept    application/json
// @Produce   application/json
// @Param     data body rdproject.PhaseInput true "核算方式、生效日和依据"
// @Success   200   {object}  response.Response{msg=string} "变更研发项目核算方式（财务）"
// @Router    /rd/project/treatment [post]
func (a *AdminApi) SetTreatment(c *gin.Context) {
	var in rdproject.PhaseInput
	if bind(c, &in) {
		reply(c, nil, service().SetTreatment(in, utils.GetUserID(c)))
	}
}

// GetPeople
// @Tags      RDProject
// @Summary   获取研发人员
// @Security  ApiKeyAuth
// @accept    application/json
// @Produce   application/json
// @Success   200   {object}  response.Response{data=[]model.Person,msg=string} "获取研发人员"
// @Router    /rd/person/list [get]
func (a *AdminApi) GetPeople(c *gin.Context) {
	var data []model.Person
	data, err := service().People()
	reply(c, data, err)
}

// SavePeople
// @Tags      RDProject
// @Summary   保存研发人员
// @Description 工号已存在时更新。停用后不能登录，已填的工时保留。
// @Security  ApiKeyAuth
// @accept    application/json
// @Produce   application/json
// @Param     data body peopleReq true "研发人员，1 到 500 人"
// @Success   200   {object}  response.Response{msg=string} "保存研发人员"
// @Router    /rd/person [post]
func (a *AdminApi) SavePeople(c *gin.Context) {
	var in peopleReq
	if bind(c, &in) {
		reply(c, nil, service().SavePeople(in.People, utils.GetUserID(c)))
	}
}

// GetBenefits
// @Tags      RDProject
// @Summary   获取受益部门
// @Security  ApiKeyAuth
// @accept    application/json
// @Produce   application/json
// @Success   200   {object}  response.Response{data=[]string,msg=string} "获取受益部门"
// @Router    /rd/benefit [get]
func (a *AdminApi) GetBenefits(c *gin.Context) {
	data, err := service().BenefitDepartments()
	reply(c, data, err)
}

// SaveBenefits
// @Tags      RDProject
// @Summary   修改受益部门
// @Security  ApiKeyAuth
// @accept    application/json
// @Produce   application/json
// @Param     data body benefitReq true "全部受益部门"
// @Success   200   {object}  response.Response{msg=string} "修改受益部门"
// @Router    /rd/benefit [put]
func (a *AdminApi) SaveBenefits(c *gin.Context) {
	var in benefitReq
	if bind(c, &in) {
		reply(c, nil, service().SaveBenefitDepartments(in.Departments, utils.GetUserID(c)))
	}
}

// GetProgress
// @Tags      RDProject
// @Summary   获取某一周的填报进度
// @Security  ApiKeyAuth
// @accept    application/json
// @Produce   application/json
// @Param     monday query string false "周一的日期，空为本周"
// @Success   200   {object}  response.Response{data=[]rdproject.PersonWeek,msg=string} "获取某一周的填报进度"
// @Router    /rd/timesheet/progress [get]
func (a *AdminApi) GetProgress(c *gin.Context) {
	data, err := service().Progress(c.Query("monday"))
	reply(c, data, err)
}

// GetReviews
// @Tags      RDProject
// @Summary   获取待确认的工时
// @Security  ApiKeyAuth
// @accept    application/json
// @Produce   application/json
// @Param     status query string true "submitted 或 confirmed"
// @Success   200   {object}  response.Response{data=[]rdproject.ReviewItem,msg=string} "获取待确认的工时"
// @Router    /rd/timesheet/reviewList [get]
func (a *AdminApi) GetReviews(c *gin.Context) {
	data, err := service().Reviews(rdproject.Reviewer{Admin: utils.GetUserID(c)}, c.Query("status"))
	reply(c, data, err)
}

// Review
// @Tags      RDProject
// @Summary   确认或退回工时
// @Description action 为 confirm 或 return（必须填写原因）。
// @Security  ApiKeyAuth
// @accept    application/json
// @Produce   application/json
// @Param     data body rdproject.ReviewInput true "操作、原因和工时"
// @Success   200   {object}  response.Response{msg=string} "确认或退回工时"
// @Router    /rd/timesheet/review [post]
func (a *AdminApi) Review(c *gin.Context) {
	var in rdproject.ReviewInput
	if bind(c, &in) {
		reply(c, nil, service().Review(rdproject.Reviewer{Admin: utils.GetUserID(c)}, in))
	}
}

// GetMonth
// @Tags      RDProject
// @Summary   获取某个月的工时合计
// @Security  ApiKeyAuth
// @accept    application/json
// @Produce   application/json
// @Param     month query string true "月份，如 2026-12"
// @Success   200   {object}  response.Response{data=rdproject.MonthView,msg=string} "获取某个月的工时合计"
// @Router    /rd/timesheet/month [get]
func (a *AdminApi) GetMonth(c *gin.Context) {
	data, err := service().Month(c.Query("month"))
	reply(c, data, err)
}

// LockMonth
// @Tags      RDProject
// @Summary   锁定某个月的工时
// @Description 只能锁定已结束、没有待确认工时的月份，锁定后不能解锁。
// @Security  ApiKeyAuth
// @accept    application/json
// @Produce   application/json
// @Param     data body monthReq true "月份"
// @Success   200   {object}  response.Response{msg=string} "锁定某个月的工时"
// @Router    /rd/timesheet/lock [post]
func (a *AdminApi) LockMonth(c *gin.Context) {
	var in monthReq
	if bind(c, &in) {
		reply(c, nil, service().LockMonth(in.Month, utils.GetUserID(c)))
	}
}

// GetAdjustments
// @Tags      RDProject
// @Summary   获取工时调整
// @Security  ApiKeyAuth
// @accept    application/json
// @Produce   application/json
// @Param     month query string true "记入的月份"
// @Success   200   {object}  response.Response{data=[]rdproject.AdjustmentView,msg=string} "获取工时调整"
// @Router    /rd/timesheet/adjustments [get]
func (a *AdminApi) GetAdjustments(c *gin.Context) {
	data, err := service().Adjustments(c.Query("month"))
	reply(c, data, err)
}

// Adjust
// @Tags      RDProject
// @Summary   登记工时调整
// @Description 更正已锁定月份的工时，记入一个未锁定的月份。
// @Security  ApiKeyAuth
// @accept    application/json
// @Produce   application/json
// @Param     data body rdproject.AdjustmentInput true "调整内容"
// @Success   200   {object}  response.Response{msg=string} "登记工时调整"
// @Router    /rd/timesheet/adjustment [post]
func (a *AdminApi) Adjust(c *gin.Context) {
	var in rdproject.AdjustmentInput
	if bind(c, &in) {
		reply(c, nil, service().Adjust(in, utils.GetUserID(c)))
	}
}

// Export
// @Tags      RDProject
// @Summary   导出某个月的工时
// @Description 只包含已确认的工时和记入当月的调整。失败时返回 JSON。
// @Security  ApiKeyAuth
// @Produce   application/vnd.openxmlformats-officedocument.spreadsheetml.sheet
// @Param     month query string true "月份，如 2026-12"
// @Success   200   {file}  file "Excel 文件"
// @Router    /rd/timesheet/export [get]
func (a *AdminApi) Export(c *gin.Context) {
	data, name, err := service().Export(c.Query("month"))
	if err != nil {
		reply(c, nil, err)
		return
	}
	c.Header("Content-Disposition", "attachment; filename*=UTF-8''"+url.PathEscape(name))
	c.Data(http.StatusOK, "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", data)
}

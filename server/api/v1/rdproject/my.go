package rdproject

import (
	"errors"
	"net/http"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/model/common/response"
	model "github.com/flipped-aurora/gin-vue-admin/server/model/rdproject"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration"
	"github.com/flipped-aurora/gin-vue-admin/server/service/rdproject"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

const (
	tokenHeader = "x-rd-token"
	personKey   = "rdPerson"
)

// MyApi is the timesheet page that people open from Feishu.
type MyApi struct{}

type loginReq struct {
	Code        string `json:"code"`
	RedirectURI string `json:"redirectUri"`
}

func login(withFeishu bool) (*rdproject.Login, error) {
	var client rdproject.Feishu
	if withFeishu {
		connection, _, err := integration.NewFeishuClient(global.GVA_DB, 0)
		if errors.Is(err, integration.ErrRuntimeNotConfigured) {
			return nil, rdproject.Invalid("后台还没有启用默认的飞书连接，请联系 IT")
		}
		if err != nil {
			return nil, err
		}
		client = connection
	}
	return rdproject.NewLogin(service(), client, global.GVA_CONFIG.JWT.SigningKey)
}

// Auth lets only people with a valid token of the timesheet page through.
func (a *MyApi) Auth(c *gin.Context) {
	l, err := login(false)
	if err != nil {
		reply(c, nil, err)
		c.Abort()
		return
	}
	person, err := l.Person(c.GetHeader(tokenHeader))
	switch err {
	case nil:
		c.Set(personKey, person)
	case rdproject.ErrSignedOut:
		c.AbortWithStatusJSON(http.StatusUnauthorized, response.Response{Code: response.ERROR, Msg: err.Error()})
	default:
		reply(c, nil, err)
		c.Abort()
	}
}

func me(c *gin.Context) model.Person { return c.MustGet(personKey).(model.Person) }

// GetLoginURL
// @Tags      RDTimesheet
// @Summary   获取飞书登录地址
// @accept    application/json
// @Produce   application/json
// @Param     redirectUri query string true "登录后返回的地址"
// @Param     state query string true "随机字符串，返回时核对"
// @Success   200   {object}  response.Response{data=string,msg=string} "获取飞书登录地址"
// @Router    /rd/my/loginUrl [get]
func (a *MyApi) GetLoginURL(c *gin.Context) {
	l, err := login(true)
	if err != nil {
		reply(c, nil, err)
		return
	}
	address, err := l.URL(c.Query("redirectUri"), c.Query("state"))
	reply(c, address, err)
}

// SignIn
// @Tags      RDTimesheet
// @Summary   用飞书授权码登录
// @Description 返回工时页的登录凭证，12 小时有效，不能用于后台接口。
// @accept    application/json
// @Produce   application/json
// @Param     data body loginReq true "授权码和返回地址"
// @Success   200   {object}  response.Response{data=string,msg=string} "用飞书授权码登录"
// @Router    /rd/my/login [post]
func (a *MyApi) SignIn(c *gin.Context) {
	var in loginReq
	if !bind(c, &in) {
		return
	}
	l, err := login(true)
	if err != nil {
		reply(c, nil, err)
		return
	}
	token, err := l.SignIn(c.Request.Context(), in.Code, in.RedirectURI)
	var refused rdproject.Invalid
	if err != nil && !errors.As(err, &refused) {
		global.GVA_LOG.Error("飞书登录失败", zap.Error(err))
		err = rdproject.Invalid(rdproject.LoginProblem(err))
	}
	reply(c, token, err)
}

// GetWeek
// @Tags      RDTimesheet
// @Summary   获取本人一周的工时
// @accept    application/json
// @Produce   application/json
// @Param     x-rd-token header string true "登录凭证"
// @Param     monday query string false "周一的日期，空为本周"
// @Success   200   {object}  response.Response{data=rdproject.WeekView,msg=string} "获取本人一周的工时"
// @Router    /rd/my/week [get]
func (a *MyApi) GetWeek(c *gin.Context) {
	data, err := service().Week(me(c), c.Query("monday"))
	reply(c, data, err)
}

// SaveWeek
// @Tags      RDTimesheet
// @Summary   保存或提交本人一周的工时
// @Description 替换这一周的草稿和退回的工时。已提交、已确认的不变。
// @accept    application/json
// @Produce   application/json
// @Param     x-rd-token header string true "登录凭证"
// @Param     data body rdproject.WeekInput true "一周的工时"
// @Success   200   {object}  response.Response{msg=string} "保存或提交本人一周的工时"
// @Router    /rd/my/week [put]
func (a *MyApi) SaveWeek(c *gin.Context) {
	var in rdproject.WeekInput
	if bind(c, &in) {
		reply(c, nil, service().SaveWeek(me(c), in))
	}
}

// GetReviews
// @Tags      RDTimesheet
// @Summary   项目经理获取待确认的工时
// @accept    application/json
// @Produce   application/json
// @Param     x-rd-token header string true "登录凭证"
// @Param     status query string true "submitted 或 confirmed"
// @Success   200   {object}  response.Response{data=[]rdproject.ReviewItem,msg=string} "项目经理获取待确认的工时"
// @Router    /rd/my/reviewList [get]
func (a *MyApi) GetReviews(c *gin.Context) {
	data, err := service().Reviews(rdproject.Reviewer{EmployeeNo: me(c).EmployeeNo}, c.Query("status"))
	reply(c, data, err)
}

// Review
// @Tags      RDTimesheet
// @Summary   项目经理确认或退回工时
// @Description 只能处理自己负责的项目，不能确认自己的工时。
// @accept    application/json
// @Produce   application/json
// @Param     x-rd-token header string true "登录凭证"
// @Param     data body rdproject.ReviewInput true "操作、原因和工时"
// @Success   200   {object}  response.Response{msg=string} "项目经理确认或退回工时"
// @Router    /rd/my/review [post]
func (a *MyApi) Review(c *gin.Context) {
	var in rdproject.ReviewInput
	if bind(c, &in) {
		reply(c, nil, service().Review(rdproject.Reviewer{EmployeeNo: me(c).EmployeeNo}, in))
	}
}

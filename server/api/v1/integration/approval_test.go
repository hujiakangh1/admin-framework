package integration_test

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	integrationModel "github.com/flipped-aurora/gin-vue-admin/server/model/integration"
	integrationReq "github.com/flipped-aurora/gin-vue-admin/server/model/integration/request"
	"github.com/flipped-aurora/gin-vue-admin/server/model/system"
	systemReq "github.com/flipped-aurora/gin-vue-admin/server/model/system/request"
	integrationRouter "github.com/flipped-aurora/gin-vue-admin/server/router/integration"
	integrationService "github.com/flipped-aurora/gin-vue-admin/server/service/integration"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/approval"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

const approvalFormJSON = `"approvalCode":"A-1","config":{"entryKey":"FEntity","fields":[{"key":"FCausa","title":"事由","kind":"text","entry":true,"required":true,"source":"widget","value":"w1"}],"widgetNames":{"w1":"报销事由"}}`

type approvalAPI struct {
	t      *testing.T
	router *gin.Engine
	db     *gorm.DB
}

func newApprovalAPI(t *testing.T) *approvalAPI {
	t.Helper()
	_, db := syncRouter(t)
	require.NoError(t, db.AutoMigrate(&integrationModel.HubApprovalForm{}))
	router := gin.New()
	router.Use(func(c *gin.Context) {
		c.Set("claims", &systemReq.CustomClaims{BaseClaims: systemReq.BaseClaims{ID: scheduleOperatorID}})
	})
	(&integrationRouter.ApprovalRouter{}).InitApprovalRouter(router.Group(""))
	return &approvalAPI{t: t, router: router, db: db}
}

// connect saves a Feishu with one approval and a Kingdee that is not asked.
func (a *approvalAPI) connect() {
	a.t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		switch path := r.URL.Path; {
		case strings.HasSuffix(path, "/internal"):
			fmt.Fprint(w, `{"code":0,"tenant_access_token":"t","expire":7200}`)
		case strings.HasSuffix(path, "/instances/query"):
			fmt.Fprint(w, `{"code":0,"data":{"instance_list":[{"instance":{"code":"I1","serial_id":"S1","status":"approved","end_time":"1766682000000"}}]}}`)
		case strings.HasSuffix(path, "/instances/I1"):
			fmt.Fprint(w, `{"code":0,"data":{"instance_code":"I1","approval_code":"A-1","serial_number":"S1","status":"APPROVED","form":"[{\"id\":\"w1\",\"type\":\"input\",\"value\":\"`+sourceMarker+`\"}]"}}`)
		case strings.HasSuffix(path, "/approvals/A-1"):
			fmt.Fprint(w, `{"code":0,"data":{"approval_name":"日常报销","status":"ACTIVE","form":"[{\"id\":\"w1\",\"name\":\"报销事由\",\"type\":\"input\"}]"}}`)
		default:
			fmt.Fprint(w, `{"code":1390002,"msg":"approval code not found"}`)
		}
	}))
	a.t.Cleanup(server.Close)
	configs, err := integrationService.NewRuntimeConfigService(a.db)
	require.NoError(a.t, err)
	for _, systemType := range []string{integrationModel.SystemTypeFeishu, integrationModel.SystemTypeKingdee} {
		_, err = configs.SaveConfig(integrationReq.SaveConfigReq{Name: systemType, SystemType: systemType, BaseURL: server.URL, AccountID: "db", Username: "u", AppKey: "cli_test", AppSecret: "s", ExtraConfigJSON: "{}", IsActive: true, IsDefault: true})
		require.NoError(a.t, err)
	}
}

func (a *approvalAPI) call(method, path, body string) hubReply {
	a.t.Helper()
	req := httptest.NewRequest(method, "/integration/approval"+path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	a.router.ServeHTTP(w, req)
	require.Equal(a.t, http.StatusOK, w.Code)
	reply := hubReply{raw: w.Body.String()}
	require.NoError(a.t, json.Unmarshal(w.Body.Bytes(), &reply))
	return reply
}

func (a *approvalAPI) records() []string {
	a.t.Helper()
	paths := []string{}
	require.NoError(a.t, a.db.Model(&system.SysOperationRecord{}).Order("id").Pluck("path", &paths).Error)
	return paths
}

func TestApprovalFormAPI(t *testing.T) {
	a := newApprovalAPI(t)
	reply := a.call(http.MethodGet, "/formList", "")
	require.Contains(t, string(reply.Data), `"list":[]`)
	var page struct {
		List        []approval.Form     `json:"list"`
		Documents   []approval.Document `json:"documents"`
		WidgetTypes map[string][]string `json:"widgetTypes"`
	}
	reply.decode(t, &page)
	require.Equal(t, approval.Documents(), page.Documents)
	require.Equal(t, approval.WidgetTypes, page.WidgetTypes)

	var saved approval.Form
	a.call(http.MethodPost, "/form", `{"purpose":"expense","name":"日常报销","updatedBy":99,`+approvalFormJSON+`}`).decode(t, &saved)
	require.EqualValues(t, scheduleOperatorID, saved.UpdatedBy)
	reply = a.call(http.MethodPost, "/form", `{"purpose":"expense",`+approvalFormJSON+`}`)
	require.Equal(t, []any{7, "审批表单不正确：这个审批定义代码已经配置过"}, []any{reply.Code, reply.Msg})
	a.call(http.MethodPost, "/form", fmt.Sprintf(`{"ID":%d,"purpose":"payment","name":"新名称",%s}`, saved.ID, approvalFormJSON)).decode(t, &saved)
	reply = a.call(http.MethodPost, "/form", `{"ID":99,"purpose":"expense",`+strings.Replace(approvalFormJSON, "A-1", "A-9", 1)+`}`)
	require.Equal(t, []any{7, "审批表单不存在"}, []any{reply.Code, reply.Msg})
	reply = a.call(http.MethodPost, "/form", `{"ID":"x"}`)
	require.Equal(t, []any{7, "参数格式错误"}, []any{reply.Code, reply.Msg})

	a.call(http.MethodGet, "/formList", "").decode(t, &page)
	require.Len(t, page.List, 1)
	require.Equal(t, []string{"payment", "新名称", "A-1", "报销事由"}, []string{page.List[0].Purpose, page.List[0].Name, page.List[0].ApprovalCode, page.List[0].Config.WidgetNames["w1"]})

	require.NoError(t, a.db.Migrator().DropTable(&integrationModel.HubApprovalForm{}))
	require.Equal(t, "保存失败", a.call(http.MethodPost, "/form", `{"purpose":"expense",`+approvalFormJSON+`}`).Msg)
	require.Equal(t, "获取失败", a.call(http.MethodGet, "/formList", "").Msg)
}

func TestApprovalEnableAPI(t *testing.T) {
	a := newApprovalAPI(t)
	var form approval.Form
	a.call(http.MethodPost, "/form", `{"purpose":"expense","enabled":true,`+approvalFormJSON+`}`).decode(t, &form)
	require.False(t, form.Enabled)

	enable := func(body string) hubReply { return a.call(http.MethodPost, "/form/enabled", body) }
	enable(`{"id":1,"enabled":true,"startAt":"2026-12-26T00:00:00+08:00"}`).decode(t, &form)
	require.True(t, form.Enabled)
	require.Equal(t, "2026-12-25T16:00:00Z", form.StartAt.UTC().Format(time.RFC3339))
	require.EqualValues(t, scheduleOperatorID, form.UpdatedBy)
	require.Equal(t, "事由", form.Config.Fields[0].Title)
	enable(`{"id":1,"enabled":false}`).decode(t, &form)
	require.False(t, form.Enabled)
	require.NotNil(t, form.StartAt)

	a.call(http.MethodPost, "/form", `{"ID":1,"purpose":"expense",`+strings.Replace(approvalFormJSON, `"value":"w1"`, `"value":""`, 1)+`}`).decode(t, &form)
	reply := enable(`{"id":1,"enabled":true}`)
	require.Equal(t, []any{7, "审批表单不正确：必填字段还没有配置：事由"}, []any{reply.Code, reply.Msg})
	reply = enable(`{"id":99,"enabled":true}`)
	require.Equal(t, []any{7, "审批表单不存在"}, []any{reply.Code, reply.Msg})
	reply = enable(`{"id":"x"}`)
	require.Equal(t, []any{7, "参数格式错误"}, []any{reply.Code, reply.Msg})
	require.Contains(t, a.records(), "/integration/approval/form/enabled")
}

func TestApprovalDefinitionAPI(t *testing.T) {
	a := newApprovalAPI(t)
	require.Contains(t, a.call(http.MethodGet, "/definition?approvalCode=A-1", "").Msg, "飞书连接不可用")
	a.connect()
	reply := a.call(http.MethodGet, "/definition?approvalCode=A-1", "")
	require.JSONEq(t, `{"name":"日常报销","active":true,"fields":[{"id":"w1","name":"报销事由","type":"input","required":false}]}`, string(reply.Data))
	require.Contains(t, a.call(http.MethodGet, "/definition", "").Msg, "审批定义代码")
	require.Contains(t, a.call(http.MethodGet, "/definition?approvalCode=A-2", "").Msg, "1390002")
	reply = a.call(http.MethodGet, "/recent?approvalCode=A-1", "")
	require.Contains(t, string(reply.Data), `"serialNumber":"S1"`)
	require.Contains(t, a.call(http.MethodGet, "/recent?approvalCode=", "").Msg, "审批定义代码")
}

// What people filled in must not reach the operation log.
func TestTrialIsNotRecorded(t *testing.T) {
	a := newApprovalAPI(t)
	a.connect()
	reply := a.call(http.MethodPost, "/trial", `{"instanceCode":"I1",`+approvalFormJSON+`}`)
	var trial approval.Trial
	reply.decode(t, &trial)
	require.Equal(t, []approval.Line{{Row: 1, Key: "FCausa", Title: "事由", Value: sourceMarker}}, trial.Lines)
	require.Contains(t, reply.raw, `"problems":[]`)
	require.Equal(t, "只含字母", a.call(http.MethodPost, "/trial", `{"instanceCode":"I1","approvalCode":"/"}`).Msg[len("审批表单不正确：审批定义代码"):][:len("只含字母")])
	require.Equal(t, "这张审批不属于所选表单", a.call(http.MethodPost, "/trial", `{"instanceCode":"I1",`+strings.Replace(approvalFormJSON, "A-1", "A-2", 1)+`}`).Msg)
	require.Equal(t, "参数格式错误", a.call(http.MethodPost, "/trial", `[]`).Msg)
	a.call(http.MethodGet, "/definition?approvalCode=A-1", "")
	require.Empty(t, a.records())

	require.Zero(t, a.call(http.MethodPost, "/form", `{"purpose":"expense",`+approvalFormJSON+`}`).Code)
	require.Equal(t, []string{"/integration/approval/form"}, a.records())
}

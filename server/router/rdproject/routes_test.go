package rdproject

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	integrationModel "github.com/flipped-aurora/gin-vue-admin/server/model/integration"
	integrationReq "github.com/flipped-aurora/gin-vue-admin/server/model/integration/request"
	model "github.com/flipped-aurora/gin-vue-admin/server/model/rdproject"
	"github.com/flipped-aurora/gin-vue-admin/server/model/system"
	systemReq "github.com/flipped-aurora/gin-vue-admin/server/model/system/request"
	integrationService "github.com/flipped-aurora/gin-vue-admin/server/service/integration"
	service "github.com/flipped-aurora/gin-vue-admin/server/service/rdproject"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

func TestAdminRoutesMatchTheManifest(t *testing.T) {
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	new(RouterGroup).InitRDProjectRouter(engine.Group("admin"), engine.Group("public"))
	var registered, provisioned, public []string
	for _, route := range engine.Routes() {
		if path, ok := strings.CutPrefix(route.Path, "/admin"); ok {
			registered = append(registered, route.Method+" "+path)
		} else {
			public = append(public, route.Method+" "+strings.TrimPrefix(route.Path, "/public"))
		}
	}
	for _, api := range service.APIs {
		provisioned = append(provisioned, api.Method+" "+api.Path)
	}
	sort.Strings(registered)
	sort.Strings(provisioned)
	sort.Strings(public)
	require.Equal(t, provisioned, registered)
	require.Equal(t, []string{"GET /rd/my/loginUrl", "GET /rd/my/reviewList", "GET /rd/my/week", "POST /rd/my/login", "POST /rd/my/review", "PUT /rd/my/week"}, public)
}

func TestSignInWithoutFeishuConnectionSaysSo(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&integrationModel.KingdeeLingxingConfig{}))
	oldDB, oldLog := global.GVA_DB, global.GVA_LOG
	global.GVA_DB, global.GVA_LOG = db, zap.NewNop()
	t.Cleanup(func() { global.GVA_DB, global.GVA_LOG = oldDB, oldLog })
	engine := gin.New()
	new(RouterGroup).InitRDProjectRouter(engine.Group("admin"), engine.Group(""))
	reply := httptest.NewRecorder()
	engine.ServeHTTP(reply, httptest.NewRequest(http.MethodGet, "/rd/my/loginUrl", nil))
	require.Contains(t, reply.Body.String(), "还没有启用默认的飞书连接")
}

func TestTimesheetPageNeedsItsOwnSignIn(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&model.Person{}))
	oldDB, oldLog, oldKey := global.GVA_DB, global.GVA_LOG, global.GVA_CONFIG.JWT.SigningKey
	global.GVA_DB, global.GVA_LOG, global.GVA_CONFIG.JWT.SigningKey = db, zap.NewNop(), "test-key"
	t.Cleanup(func() { global.GVA_DB, global.GVA_LOG, global.GVA_CONFIG.JWT.SigningKey = oldDB, oldLog, oldKey })
	engine := gin.New()
	new(RouterGroup).InitRDProjectRouter(engine.Group("admin"), engine.Group(""))
	for _, call := range [][2]string{{"GET", "/rd/my/week"}, {"PUT", "/rd/my/week"}, {"GET", "/rd/my/reviewList"}, {"POST", "/rd/my/review"}} {
		request := httptest.NewRequest(call[0], call[1], strings.NewReader("{}"))
		request.Header.Set("x-rd-token", "not-a-token")
		w := httptest.NewRecorder()
		engine.ServeHTTP(w, request)
		require.Equal(t, http.StatusUnauthorized, w.Code, call)
		require.Equal(t, "no-store", w.Header().Get("Cache-Control"))
	}
}

// From the Feishu login to the exported month, over HTTP.
func TestWholeFlow(t *testing.T) {
	gin.SetMode(gin.TestMode)
	t.Setenv("INTEGRATION_SECRET_KEY", "0123456789abcdef0123456789abcdef")
	feishu := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/oauth/v3/token":
			fmt.Fprint(w, `{"code":0,"access_token":"private-user-token"}`)
		case "/open-apis/authen/v1/user_info":
			fmt.Fprint(w, `{"code":0,"data":{"open_id":"ou_1"}}`)
		case "/open-apis/auth/v3/tenant_access_token/internal":
			fmt.Fprint(w, `{"code":0,"tenant_access_token":"private-app-token","expire":7200}`)
		case "/open-apis/contact/v3/users/ou_1":
			fmt.Fprint(w, `{"code":0,"data":{"user":{"employee_no":"E1"}}}`)
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
		}
	}))
	t.Cleanup(feishu.Close)
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	pool, err := db.DB()
	require.NoError(t, err)
	pool.SetMaxOpenConns(1)
	require.NoError(t, db.AutoMigrate(&system.SysOperationRecord{}, &integrationModel.KingdeeLingxingConfig{}, &model.Person{}, &model.Setting{}, &model.Project{}, &model.ProjectMember{}, &model.ProjectPhase{}, &model.ProjectChange{}, &model.TimesheetLine{}, &model.TimesheetEvent{}, &model.MonthLock{}, &model.Adjustment{}))
	oldDB, oldLog, oldKey := global.GVA_DB, global.GVA_LOG, global.GVA_CONFIG.JWT.SigningKey
	global.GVA_DB, global.GVA_LOG, global.GVA_CONFIG.JWT.SigningKey = db, zap.NewNop(), "test-key"
	t.Cleanup(func() { global.GVA_DB, global.GVA_LOG, global.GVA_CONFIG.JWT.SigningKey = oldDB, oldLog, oldKey })
	configs, err := integrationService.NewRuntimeConfigService(db)
	require.NoError(t, err)
	_, err = configs.SaveConfig(integrationReq.SaveConfigReq{Name: "feishu", SystemType: integrationModel.SystemTypeFeishu, BaseURL: feishu.URL, AppKey: "cli_test", AppSecret: "s", ExtraConfigJSON: "{}", IsActive: true, IsDefault: true})
	require.NoError(t, err)

	engine := gin.New()
	admin := engine.Group("", func(c *gin.Context) {
		c.Set("claims", &systemReq.CustomClaims{BaseClaims: systemReq.BaseClaims{ID: 7}})
	})
	new(RouterGroup).InitRDProjectRouter(admin, engine.Group(""))
	token := ""
	send := func(method, path, body string) *httptest.ResponseRecorder {
		request := httptest.NewRequest(method, "/rd"+path, strings.NewReader(body))
		request.Header.Set("Content-Type", "application/json")
		request.Header.Set("x-rd-token", token)
		w := httptest.NewRecorder()
		engine.ServeHTTP(w, request)
		return w
	}
	ok := func(method, path, body string) json.RawMessage {
		t.Helper()
		var reply struct {
			Code int
			Msg  string
			Data json.RawMessage
		}
		require.NoError(t, json.Unmarshal(send(method, path, body).Body.Bytes(), &reply))
		require.Zero(t, reply.Code, reply.Msg)
		return reply.Data
	}
	today := time.Now().In(time.FixedZone("CST", 8*3600))
	date, monday := today.Format("2006-01-02"), today.AddDate(0, 0, -(int(today.Weekday())+6)%7).Format("2006-01-02")

	const login = `{"code":"c1","redirectUri":"https://a.example.com/timesheet"}`
	require.Contains(t, send("POST", "/my/login", login).Body.String(), "工号 E1 不在研发人员名单里")
	ok("POST", "/person", `{"people":[{"employeeNo":"E1","name":"员工一","department":"研发一部","enabled":true},{"employeeNo":"M1","name":"经理一","department":"研发一部","enabled":true}]}`)
	require.Equal(t, "1", string(ok("POST", "/project", `{"code":"P1","name":"项目一","managerNo":"M1","startDate":"2026-01-01","endDate":"2099-12-31","stage":"research","approvalNo":"A1"}`)))
	require.Contains(t, send("POST", "/project/status", `{"projectId":1,"value":"active","effectiveFrom":"2026-01-01"}`).Body.String(), "请填写变更原因")
	ok("POST", "/project/status", `{"projectId":1,"value":"active","effectiveFrom":"2026-01-01","reason":"启动"}`)
	ok("PUT", "/project/members", `{"projectId":1,"members":[{"employeeNo":"E1","startDate":"2026-01-01","endDate":""}],"reason":"组队"}`)

	require.NoError(t, json.Unmarshal(ok("POST", "/my/login", login), &token))
	ok("PUT", "/my/week", fmt.Sprintf(`{"monday":%q,"submit":true,"lines":[{"date":%q,"target":"p:1","hours":7.5,"note":""}]}`, monday, date))
	require.Contains(t, string(ok("GET", "/my/week", "")), `"status":"submitted"`)
	require.Equal(t, "[]", string(ok("GET", "/my/reviewList?status=submitted", "")))
	ok("POST", "/timesheet/review", fmt.Sprintf(`{"action":"confirm","status":"submitted","items":[{"employeeNo":"E1","monday":%q,"target":"p:1","hours":7.5}]}`, monday))
	require.Contains(t, string(ok("GET", "/timesheet/month?month="+date[:7], "")), `"confirmed":7.5`)
	export := send("GET", "/timesheet/export?month="+date[:7], "")
	require.Contains(t, export.Header().Get("Content-Disposition"), "filename*=UTF-8''%E7%A0%94")
	require.Equal(t, "PK", export.Body.String()[:2])
	require.Contains(t, send("GET", "/timesheet/export?month=2026", "").Body.String(), "月份要写成")

	var line model.TimesheetLine
	require.NoError(t, db.First(&line).Error)
	require.Equal(t, "admin:7", line.DecidedBy)
}

package approval

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	integrationModel "github.com/flipped-aurora/gin-vue-admin/server/model/integration"
	integrationReq "github.com/flipped-aurora/gin-vue-admin/server/model/integration/request"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/transport"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

// remote is a fake Feishu and a fake Kingdee, saved as default connections.
type remote struct {
	db      *gorm.DB
	feishu  map[string]string // replies by the end of the path
	kingdee map[string]string // rows by form
	calls   []string          // Kingdee services
	bodies  []string          // sent to Feishu
}

func (r *remote) serveFeishu(w http.ResponseWriter, req *http.Request) {
	body, _ := io.ReadAll(req.Body)
	if strings.HasSuffix(req.URL.Path, "/tenant_access_token/internal") {
		fmt.Fprint(w, `{"code":0,"tenant_access_token":"t","expire":7200}`)
		return
	}
	r.bodies = append(r.bodies, string(body))
	_, name, _ := strings.Cut(req.URL.Path, "/v4/")
	if name == "" {
		_, name, _ = strings.Cut(req.URL.Path, "/v3/")
	}
	reply, ok := r.feishu[name]
	if !ok {
		reply = `{"code":1390002,"msg":"approval code not found"}`
	}
	fmt.Fprint(w, reply)
}

func (r *remote) serveKingdee(w http.ResponseWriter, req *http.Request) {
	service := strings.TrimSuffix(req.URL.Path[strings.LastIndex(req.URL.Path, "Service.")+len("Service."):], ".common.kdsvc")
	r.calls = append(r.calls, service)
	if service == "LoginByAppSecret" {
		http.SetCookie(w, &http.Cookie{Name: "kdservice-sessionid", Value: "s"})
		fmt.Fprint(w, `{"LoginResultType":1}`)
		return
	}
	var body struct {
		Data struct {
			FormId   string
			StartRow int
		} `json:"data"`
	}
	if json.NewDecoder(req.Body).Decode(&body) != nil || r.kingdee == nil {
		w.WriteHeader(http.StatusBadGateway)
		return
	}
	rows := r.kingdee[body.Data.FormId]
	if rows == "" || body.Data.StartRow > 0 {
		rows = "[]"
	}
	fmt.Fprint(w, rows)
}

// form is what Feishu calls the list of widgets: JSON inside a string.
func form(items ...string) string {
	return strconv.Quote("[" + strings.Join(items, ",") + "]")
}

func newRemote(t *testing.T) *remote {
	t.Helper()
	t.Setenv("INTEGRATION_SECRET_KEY", "0123456789abcdef0123456789abcdef")
	r := &remote{db: testDB(t), feishu: map[string]string{
		"instances/I1": `{"code":0,"data":{"instance_code":"I1","approval_code":"A-1","serial_number":"202612250001","status":"APPROVED","open_id":"ou_1","end_time":"1766682000000","form":` +
			form(reasonWidget, totalWidget, table(row("差旅费", "300.5"))) + `}}`,
		"users/ou_1": `{"code":0,"data":{"user":{"employee_no":"E001"}}}`,
	}, kingdee: map[string]string{
		"BD_NEWSTAFF": `[["1","N1","x","ORG","A","C","D01","P1"]]`,
		"BD_Expense":  `[["1","6601","差旅费","A","C"]]`,
	}}
	require.NoError(t, r.db.AutoMigrate(&integrationModel.KingdeeLingxingConfig{}, &integrationModel.HubAPIUsage{}))
	sqlDB, err := r.db.DB()
	require.NoError(t, err)
	sqlDB.SetMaxOpenConns(1)
	feishuServer := httptest.NewServer(http.HandlerFunc(r.serveFeishu))
	kingdeeServer := httptest.NewServer(http.HandlerFunc(r.serveKingdee))
	t.Cleanup(feishuServer.Close)
	t.Cleanup(kingdeeServer.Close)
	configs, err := integration.NewRuntimeConfigService(r.db)
	require.NoError(t, err)
	for _, req := range []integrationReq.SaveConfigReq{
		{SystemType: integrationModel.SystemTypeFeishu, BaseURL: feishuServer.URL, AppKey: "cli_test", AppSecret: "s"},
		{SystemType: integrationModel.SystemTypeKingdee, BaseURL: kingdeeServer.URL, AccountID: "db", Username: "u", AppKey: "a", AppSecret: "s"},
	} {
		req.Name, req.ExtraConfigJSON, req.IsActive, req.IsDefault = req.SystemType, "{}", true, true
		_, err = configs.SaveConfig(req)
		require.NoError(t, err)
	}
	return r
}

func (r *remote) trial(config Config) (Trial, error) {
	return RunTrial(context.Background(), r.db, TrialRequest{ApprovalCode: " A-1 ", InstanceCode: "I1", Config: config})
}

func TestTrialEndToEnd(t *testing.T) {
	r := newRemote(t)
	trial, err := r.trial(expense(t))
	require.NoError(t, err)
	require.Equal(t, "202612250001", trial.SerialNumber)
	require.NotNil(t, trial.Problems)
	require.Empty(t, trial.Problems)
	require.Len(t, trial.Lines, 16)
	require.Equal(t, Line{Row: 0, Key: "FDate", Title: "申请日期", Value: "2025-12-26"}, trial.Lines[0])
	require.Equal(t, "E001", trial.Lines[1].Value)
	require.Equal(t, "D01", trial.Lines[2].Value)
	require.Equal(t, Line{Row: 1, Key: "FExpID.FNumber", Title: "费用项目", Value: "6601", From: "差旅费"}, trial.Lines[12])

	r.kingdee["BD_Expense"] = ""
	trial, err = r.trial(expense(t))
	require.NoError(t, err)
	require.Equal(t, []string{"mapping_missing"}, problemCodes(trial.Problems))
	require.Len(t, trial.Lines, 15)
	for _, service := range r.calls {
		require.Contains(t, []string{"LoginByAppSecret", "ExecuteBillQuery"}, service)
	}

	raw, err := json.Marshal(Trial{})
	require.NoError(t, err)
	require.JSONEq(t, `{"serialNumber":"","lines":null,"problems":null}`, string(raw))
	r.feishu["instances/I1"] = `{"code":0,"data":{"instance_code":"I1","approval_code":"A-1","status":"APPROVED","form":"[]"}}`
	trial, err = r.trial(single(KindText, true))
	require.NoError(t, err)
	require.NotNil(t, trial.Lines)
}

func TestTrialRefusals(t *testing.T) {
	r := newRemote(t)
	good := r.feishu["instances/I1"]
	fails := func(want string) error {
		t.Helper()
		trial, err := r.trial(expense(t))
		require.Empty(t, trial)
		require.ErrorContains(t, err, want)
		return err
	}
	requireShown := func(err error) {
		t.Helper()
		var shown *ReadError
		require.ErrorAs(t, err, &shown)
	}

	r.feishu["instances/I1"] = strings.Replace(good, `"A-1"`, `"A-2"`, 1)
	requireShown(fails("这张审批不属于所选表单"))
	r.feishu["instances/I1"] = strings.Replace(good, "APPROVED", "PENDING", 1)
	requireShown(fails("只能用已通过的审批试算"))
	r.feishu["instances/I1"] = strings.Replace(good, `"status"`, `"reverted":true,"status"`, 1)
	requireShown(fails("只能用已通过的审批试算"))
	delete(r.feishu, "instances/I1")
	err := fails("读取飞书失败：")
	requireShown(err)
	require.ErrorContains(t, err, "1390002")
	require.Equal(t, transport.ClassRejected, transport.ClassOf(err))
	r.feishu["instances/I1"] = good

	r.feishu["users/ou_1"] = `{"code":99991672,"msg":"Access denied"}`
	requireShown(fails("读取飞书失败："))
	r.feishu["users/ou_1"] = `{"code":41050,"msg":"no user authority"}`
	trial, err := r.trial(expense(t))
	require.NoError(t, err)
	require.Equal(t, []string{"employee_missing"}, problemCodes(trial.Problems))
	r.feishu["users/ou_1"] = `{"code":0,"data":{"user":{"employee_no":"E001"}}}`

	r.kingdee = nil
	requireShown(fails("查询金蝶失败："))
	r.kingdee = map[string]string{}

	bad := expense(t)
	bad.EntryKey = ""
	_, err = r.trial(bad)
	require.ErrorIs(t, err, ErrInvalidForm)
	_, err = RunTrial(context.Background(), r.db, TrialRequest{ApprovalCode: "A/1", InstanceCode: "I1", Config: expense(t)})
	require.ErrorIs(t, err, ErrInvalidForm)
	_, err = RunTrial(context.Background(), r.db, TrialRequest{ApprovalCode: "A-1", InstanceCode: " ", Config: expense(t)})
	require.ErrorContains(t, err, "请选择一张审批")

	require.NoError(t, r.db.Migrator().DropTable(&integrationModel.KingdeeLingxingMapping{}))
	r.kingdee["BD_NEWSTAFF"] = `[["1","N1","x","ORG","A","C","D01","P1"]]`
	_, err = r.trial(expense(t))
	require.Error(t, err)
	var shown *ReadError
	require.NotErrorAs(t, err, &shown)

	require.NoError(t, r.db.Where("system_type = ?", integrationModel.SystemTypeKingdee).Delete(&integrationModel.KingdeeLingxingConfig{}).Error)
	requireShown(fails("金蝶连接不可用，请检查“连接配置”"))
	require.NoError(t, r.db.Where("system_type = ?", integrationModel.SystemTypeFeishu).Delete(&integrationModel.KingdeeLingxingConfig{}).Error)
	requireShown(fails("飞书连接不可用，请检查“连接配置”"))
}

func TestRecentApprovals(t *testing.T) {
	r := newRemote(t)
	now := time.Date(2026, 12, 25, 4, 0, 0, 0, time.UTC)
	var items []string
	for i := range 12 {
		ended := strconv.FormatInt(now.AddDate(0, 0, i-20).UnixMilli(), 10)
		if i == 11 {
			ended = "0"
		}
		items = append(items, fmt.Sprintf(`{"instance":{"code":"I%d","serial_id":"S%d","status":"approved","end_time":"%s"}}`, i, i, ended))
	}
	r.feishu["instances/query"] = `{"code":0,"data":{"instance_list":[` + strings.Join(items, ",") + `],"has_more":false}}`
	recent, err := RecentApprovals(context.Background(), r.db, "A-1", now)
	require.NoError(t, err)
	require.Len(t, recent, 10)
	require.Equal(t, []string{"I10", "S10"}, []string{recent[0].InstanceCode, recent[0].SerialNumber})
	require.Equal(t, now.AddDate(0, 0, -10).UnixMilli(), recent[0].EndedAt.UnixMilli())
	require.Equal(t, "I1", recent[9].InstanceCode)
	var first, last struct {
		From string `json:"instance_start_time_from"`
		To   string `json:"instance_start_time_to"`
	}
	require.NoError(t, json.Unmarshal([]byte(r.bodies[0]), &first))
	require.NoError(t, json.Unmarshal([]byte(r.bodies[len(r.bodies)-1]), &last))
	require.Contains(t, []string{first.From, last.From}, strconv.FormatInt(now.AddDate(0, 0, -90).UnixMilli(), 10))
	require.Contains(t, []string{first.To, last.To}, strconv.FormatInt(now.UnixMilli(), 10))

	r.feishu["instances/query"] = `{"code":0,"data":{"instance_list":[` + strings.Join(items[10:], ",") + `],"has_more":false}}`
	recent, err = RecentApprovals(context.Background(), r.db, "A-1", now)
	require.NoError(t, err)
	require.Len(t, recent, 2)
	require.Equal(t, "I11", recent[1].InstanceCode)
	require.Nil(t, recent[1].EndedAt)

	r.feishu["instances/query"] = `{"code":0,"data":{"has_more":false}}`
	recent, err = RecentApprovals(context.Background(), r.db, "A-1", now)
	require.NoError(t, err)
	require.NotNil(t, recent)
	require.Empty(t, recent)
	_, err = RecentApprovals(context.Background(), r.db, "", now)
	require.ErrorIs(t, err, ErrInvalidForm)
}

func TestReadDefinition(t *testing.T) {
	r := newRemote(t)
	r.feishu["approvals/A-1"] = `{"code":0,"data":{"approval_name":"日常报销","status":"ACTIVE","form":` +
		form(`{"id":"w1","name":"报销事由","type":"textarea","required":true}`, `{"id":"w4","name":"费用明细","type":"fieldList","children":[{"id":"w5","name":"费用类型","type":"radioV2"}]}`) + `}}`
	definition, err := ReadDefinition(context.Background(), r.db, " A-1 ")
	require.NoError(t, err)
	raw, err := json.Marshal(definition)
	require.NoError(t, err)
	require.JSONEq(t, `{"name":"日常报销","active":true,"fields":[
		{"id":"w1","name":"报销事由","type":"textarea","required":true},
		{"id":"w4","name":"费用明细","type":"fieldList","required":false,"children":[{"id":"w5","name":"费用类型","type":"radioV2","required":false}]}]}`, string(raw))
	_, err = ReadDefinition(context.Background(), r.db, "A-2")
	require.ErrorContains(t, err, "读取飞书失败：")
	_, err = ReadDefinition(context.Background(), r.db, "")
	require.ErrorIs(t, err, ErrInvalidForm)
}

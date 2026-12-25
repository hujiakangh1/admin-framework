package integration_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	integrationApi "github.com/flipped-aurora/gin-vue-admin/server/api/v1/integration"
	integrationModel "github.com/flipped-aurora/gin-vue-admin/server/model/integration"
	"github.com/flipped-aurora/gin-vue-admin/server/model/system"
	systemReq "github.com/flipped-aurora/gin-vue-admin/server/model/system/request"
	integrationRouter "github.com/flipped-aurora/gin-vue-admin/server/router/integration"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/hub"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

const sourceMarker = "secret-marker"

type hubAPI struct {
	t      *testing.T
	router *gin.Engine
	db     *gorm.DB
}

// newHubAPI serves the hub endpoints to a logged-in user, with the flow "f"
// that polls and the flow "g" that does not.
func newHubAPI(t *testing.T, flows ...hub.Flow) *hubAPI {
	t.Helper()
	_, db := syncRouter(t)
	require.NoError(t, db.AutoMigrate(&integrationModel.HubFlow{}, &integrationModel.HubTask{}, &integrationModel.HubTaskLog{}, &integrationModel.HubDocLink{}, &integrationModel.HubAPIUsage{}, &system.SysUser{}))
	t.Cleanup(integrationApi.SetHubFlows(flows))
	router := gin.New()
	router.Use(func(c *gin.Context) {
		c.Set("claims", &systemReq.CustomClaims{BaseClaims: systemReq.BaseClaims{ID: scheduleOperatorID}})
	})
	(&integrationRouter.HubRouter{}).InitHubRouter(router.Group(""))
	return &hubAPI{t: t, router: router, db: db}
}

func hubTestFlows() []hub.Flow {
	run := func(context.Context, *hub.Exec) error { return nil }
	steps := []hub.Step{{Name: "one", Title: "第一步", Run: run}, {Name: "two", Title: "第二步", Run: run}}
	poll := func(context.Context, *hub.PollRun) error { return nil }
	return []hub.Flow{{Name: "f", Title: "流程甲", Interval: 5 * time.Minute, Poll: poll, Steps: steps}, {Name: "g", Title: "流程乙", Steps: steps}}
}

type hubReply struct {
	Code int             `json:"code"`
	Msg  string          `json:"msg"`
	Data json.RawMessage `json:"data"`
	raw  string
}

func (r hubReply) decode(t *testing.T, v any) {
	t.Helper()
	require.Zero(t, r.Code, r.Msg)
	require.NoError(t, json.Unmarshal(r.Data, v))
}

func (a *hubAPI) call(method, path, body string) hubReply {
	a.t.Helper()
	req := httptest.NewRequest(method, "/integration/hub"+path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	a.router.ServeHTTP(w, req)
	require.Equal(a.t, http.StatusOK, w.Code)
	reply := hubReply{raw: w.Body.String()}
	require.NoError(a.t, json.Unmarshal(w.Body.Bytes(), &reply))
	return reply
}

func (a *hubAPI) task(flow, bizKey, status string) uint {
	a.t.Helper()
	now := time.Now().UTC()
	task := integrationModel.HubTask{KeyHash: integrationModel.HubKeyHash(flow, bizKey), Flow: flow, BizKey: bizKey, SourceVersion: 1, PayloadEncrypted: sourceMarker, Status: status, Step: "two", LastErrorCode: "rejected:11"}
	if status == integrationModel.HubStatusManual {
		task.ManualSince = &now
	}
	require.NoError(a.t, a.db.Create(&task).Error)
	return task.ID
}

func (a *hubAPI) flow(name string) integrationModel.HubFlow {
	a.t.Helper()
	var row integrationModel.HubFlow
	require.NoError(a.t, a.db.Where("flow = ?", name).First(&row).Error)
	return row
}

func TestHubFlowList(t *testing.T) {
	a := newHubAPI(t, hubTestFlows()...)
	a.task("f", "E1", integrationModel.HubStatusManual)
	reply := a.call(http.MethodGet, "/flowList", "")
	var overview hub.Overview
	reply.decode(t, &overview)
	require.Len(t, overview.Flows, 2)
	require.Equal(t, "流程甲", overview.Flows[0].Title)
	require.EqualValues(t, 1, overview.Flows[0].Counts["manual"])
	require.Equal(t, []int{5, 10, 30, 60, 1440}, overview.Intervals)
	require.Contains(t, string(reply.Data), `"usage":null`)
}

func TestHubFlowListWithoutFlows(t *testing.T) {
	require.Contains(t, string(newHubAPI(t).call(http.MethodGet, "/flowList", "").Data), `"flows":[]`)
}

func TestHubUpdateFlow(t *testing.T) {
	a := newHubAPI(t, hubTestFlows()...)
	var row integrationModel.HubFlow
	a.call(http.MethodPut, "/flow", `{"flow":"f","enabled":true,"intervalMinutes":30,"wasEnabled":false}`).decode(t, &row)
	require.True(t, row.Enabled)
	stored := a.flow("f")
	require.Equal(t, []any{true, 30, uint(scheduleOperatorID)}, []any{stored.Enabled, stored.IntervalMinutes, stored.UpdatedBy})
	reply := a.call(http.MethodPut, "/flow", `{"flow":"f","enabled":true,"intervalMinutes":7,"wasEnabled":true}`)
	require.Equal(t, []any{7, "流程参数错误：频率只能是 5、10、30、60、1440 分钟"}, []any{reply.Code, reply.Msg})
}

// Leaving out the switch must not turn the flow off.
func TestHubUpdateFlowNeedsEnabled(t *testing.T) {
	a := newHubAPI(t, hubTestFlows()...)
	require.Zero(t, a.call(http.MethodPut, "/flow", `{"flow":"f","enabled":true,"intervalMinutes":30,"wasEnabled":false}`).Code)
	reply := a.call(http.MethodPut, "/flow", `{"flow":"f","intervalMinutes":30,"wasEnabled":false}`)
	require.Equal(t, []any{7, "流程参数格式错误"}, []any{reply.Code, reply.Msg})
	require.True(t, a.flow("f").Enabled)
}

// A page that still shows a flow as on must not turn it back on, or off, by
// changing the interval.
func TestHubUpdateFlowFromOldPage(t *testing.T) {
	a := newHubAPI(t, hubTestFlows()...)
	require.Zero(t, a.call(http.MethodPut, "/flow", `{"flow":"f","enabled":true,"intervalMinutes":30,"wasEnabled":false}`).Code)
	require.Zero(t, a.call(http.MethodPut, "/flow", `{"flow":"f","enabled":false,"intervalMinutes":30,"wasEnabled":true}`).Code)
	reply := a.call(http.MethodPut, "/flow", `{"flow":"f","enabled":true,"intervalMinutes":60,"wasEnabled":true}`)
	require.Equal(t, []any{7, "流程参数错误：流程“流程甲”的开关刚被修改过，请核对后重试"}, []any{reply.Code, reply.Msg})
	stored := a.flow("f")
	require.Equal(t, []any{false, 30}, []any{stored.Enabled, stored.IntervalMinutes})
	reply = a.call(http.MethodPut, "/flow", `{"flow":"f","enabled":true,"intervalMinutes":30}`)
	require.Equal(t, []any{7, "流程参数格式错误"}, []any{reply.Code, reply.Msg})
	require.False(t, a.flow("f").Enabled)
}

func TestHubRunFlow(t *testing.T) {
	a := newHubAPI(t, hubTestFlows()...)
	reply := a.call(http.MethodPost, "/flow/run", `{"flow":"f"}`)
	require.Equal(t, 7, reply.Code)
	require.Contains(t, reply.Msg, "已关闭，请先开启")
	require.Zero(t, a.call(http.MethodPut, "/flow", `{"flow":"f","enabled":true,"intervalMinutes":30,"wasEnabled":false}`).Code)
	require.NoError(t, a.db.Model(&integrationModel.HubFlow{}).Where("flow = ?", "f").Update("next_poll_at", time.Now().Add(time.Hour)).Error)
	require.Zero(t, a.call(http.MethodPost, "/flow/run", `{"flow":"f"}`).Code)
	require.WithinDuration(t, time.Now(), *a.flow("f").NextPollAt, time.Minute)
	require.Equal(t, "流程参数格式错误", a.call(http.MethodPost, "/flow/run", `{}`).Msg)
}

func TestHubTaskList(t *testing.T) {
	a := newHubAPI(t, hubTestFlows()...)
	a.task("f", "E1", integrationModel.HubStatusManual)
	a.task("f", "E2", integrationModel.HubStatusSuccess)
	a.task("g", "X1", integrationModel.HubStatusManual)
	for query, want := range map[string]int{
		"":                                3,
		"?flow=f":                         2,
		"?status=manual":                  2,
		"?bizKey=E":                       2,
		"?errorCode=rejected:11":          3,
		"?errorCode=other":                0,
		"?flow=f&status=manual&bizKey=E1": 1,
	} {
		var page struct {
			List  []integrationModel.HubTask `json:"list"`
			Total int                        `json:"total"`
		}
		reply := a.call(http.MethodGet, "/taskList"+query, "")
		reply.decode(t, &page)
		require.Equal(t, []int{want, want}, []int{page.Total, len(page.List)}, query)
		require.NotContains(t, string(reply.Data), `"list":null`)
	}
	var first, second struct {
		List                  []integrationModel.HubTask `json:"list"`
		Total, Page, PageSize int
	}
	a.call(http.MethodGet, "/taskList?page=1&pageSize=1", "").decode(t, &first)
	a.call(http.MethodGet, "/taskList?page=2&pageSize=1", "").decode(t, &second)
	require.Equal(t, []int{3, 2, 1}, []int{second.Total, second.Page, second.PageSize})
	require.Len(t, second.List, 1)
	require.NotEqual(t, first.List[0].ID, second.List[0].ID)
	require.Equal(t, "查询参数格式错误", a.call(http.MethodGet, "/taskList?page=x", "").Msg)
}

func TestHubTask(t *testing.T) {
	a := newHubAPI(t, hubTestFlows()...)
	id := a.task("f", "E1", integrationModel.HubStatusManual)
	user := system.SysUser{NickName: "测试员"}
	user.ID = scheduleOperatorID
	require.NoError(t, a.db.Create(&user).Error)
	require.NoError(t, a.db.Create(&integrationModel.HubTaskLog{TaskID: id, Step: "two", Result: integrationModel.HubResultOperator, OperatorID: scheduleOperatorID}).Error)
	require.NoError(t, a.db.Create(&integrationModel.HubDocLink{KeyHash: "k", TaskID: id, Flow: "f", SourceNo: "E1", TargetSystem: "kingdee", TargetType: "BD_Empinfo", TargetNo: "K1"}).Error)
	var detail hub.TaskDetail
	a.call(http.MethodGet, "/task?id=1", "").decode(t, &detail)
	require.Equal(t, "E1", detail.Task.BizKey)
	require.Equal(t, []hub.StepView{{Name: "one", Title: "第一步"}, {Name: "two", Title: "第二步"}}, detail.Steps)
	require.Len(t, detail.Logs, 1)
	require.Equal(t, "K1", detail.Links[0].TargetNo)
	require.Equal(t, map[uint]string{scheduleOperatorID: "测试员"}, detail.Operators)
	for query, msg := range map[string]string{"?id=0": "任务不存在", "": "任务不存在", "?id=99": "任务不存在", "?id=x": "任务ID格式错误", "?id=-1": "任务ID格式错误"} {
		reply := a.call(http.MethodGet, "/task"+query, "")
		require.Equal(t, []any{7, msg}, []any{reply.Code, reply.Msg}, query)
	}
}

func TestHubTaskAction(t *testing.T) {
	a := newHubAPI(t, hubTestFlows()...)
	manual := a.task("f", "E1", integrationModel.HubStatusManual)
	a.task("f", "E2", integrationModel.HubStatusSuccess)
	var result hub.ActionResult
	a.call(http.MethodPost, "/task/action", `{"action":"retry","ids":[1,2]}`).decode(t, &result)
	require.Equal(t, hub.ActionResult{Done: 1, Skipped: []hub.SkippedTask{{ID: 2, Reason: "任务不是待人工状态"}}}, result)
	var log integrationModel.HubTaskLog
	require.NoError(t, a.db.Where("task_id = ?", manual).First(&log).Error)
	require.EqualValues(t, scheduleOperatorID, log.OperatorID)
	reply := a.call(http.MethodPost, "/task/action", `{"action":"ignore","ids":[1]}`)
	require.Equal(t, []any{7, "操作参数错误：请填写忽略原因"}, []any{reply.Code, reply.Msg})
	require.Equal(t, "操作参数格式错误", a.call(http.MethodPost, "/task/action", `{"action":"retry","ids":["x"]}`).Msg)
}

// everyHubCall uses all six endpoints on task 1, which waits for a person.
func (a *hubAPI) everyHubCall() (raw []string) {
	for _, call := range [][3]string{
		{http.MethodPut, "/flow", `{"flow":"f","enabled":true,"intervalMinutes":30,"wasEnabled":false}`},
		{http.MethodPost, "/flow/run", `{"flow":"f"}`},
		{http.MethodGet, "/flowList", ""},
		{http.MethodGet, "/taskList", ""},
		{http.MethodGet, "/task?id=1", ""},
		{http.MethodPost, "/task/action", `{"action":"retry","ids":[1]}`},
	} {
		reply := a.call(call[0], call[1], call[2])
		require.Zero(a.t, reply.Code, reply.Msg)
		raw = append(raw, reply.raw)
	}
	return raw
}

func TestHubNeverReturnsSourceData(t *testing.T) {
	a := newHubAPI(t, hubTestFlows()...)
	a.task("f", "E1", integrationModel.HubStatusManual)
	texts := a.everyHubCall()
	var records []system.SysOperationRecord
	require.NoError(t, a.db.Find(&records).Error)
	for _, record := range records {
		texts = append(texts, record.Body, record.Resp)
	}
	for _, text := range texts {
		require.NotContains(t, text, sourceMarker)
		require.NotContains(t, strings.ToLower(text), "payload")
	}
}

func TestHubWritesAreRecorded(t *testing.T) {
	a := newHubAPI(t, hubTestFlows()...)
	a.task("f", "E1", integrationModel.HubStatusManual)
	a.everyHubCall()
	var paths []string
	require.NoError(t, a.db.Model(&system.SysOperationRecord{}).Order("id").Pluck("path", &paths).Error)
	require.Equal(t, []string{"/integration/hub/flow", "/integration/hub/flow/run", "/integration/hub/task/action"}, paths)
}

func TestHubHidesDatabaseErrors(t *testing.T) {
	a := newHubAPI(t, hubTestFlows()...)
	require.NoError(t, a.db.Migrator().DropTable(&integrationModel.HubTask{}, &integrationModel.HubFlow{}))
	for _, path := range []string{"/flowList", "/taskList", "/task?id=1"} {
		reply := a.call(http.MethodGet, path, "")
		require.Equal(t, []any{7, "获取失败"}, []any{reply.Code, reply.Msg}, path)
	}
	reply := a.call(http.MethodPut, "/flow", `{"flow":"f","enabled":true,"intervalMinutes":30,"wasEnabled":false}`)
	require.Equal(t, []any{7, "保存失败"}, []any{reply.Code, reply.Msg})
	require.Equal(t, "保存失败", a.call(http.MethodPost, "/flow/run", `{"flow":"f"}`).Msg)
}

func TestApproveHubFlow(t *testing.T) {
	a := newHubAPI(t, hubTestFlows()...)
	require.Zero(t, a.call("PUT", "/flow", `{"flow":"f","enabled":true,"intervalMinutes":30,"wasEnabled":false}`).Code)
	later := time.Now().UTC().Add(time.Hour)
	require.NoError(t, a.db.Model(&integrationModel.HubFlow{}).Where("flow = ?", "f").Updates(map[string]any{"pending_removals": 9, "next_poll_at": later}).Error)

	var overview struct {
		Flows []struct{ PendingRemovals int }
	}
	a.call("GET", "/flowList", "").decode(t, &overview)
	require.Equal(t, 9, overview.Flows[0].PendingRemovals)

	for body, message := range map[string]string{
		`{"flow":"f"}`:              "流程参数格式错误",
		`{"flow":"f","count":0}`:    "流程参数格式错误",
		`{"flow":"f","count":7}`:    "流程参数错误：待确认数量已变成 9，请刷新后重新核对",
		`{"flow":"nope","count":9}`: "流程参数错误：流程“nope”不存在",
	} {
		reply := a.call("POST", "/flow/approve", body)
		require.NotZero(t, reply.Code, body)
		require.Equal(t, message, reply.Msg, body)
	}
	reply := a.call("POST", "/flow/approve", `{"flow":"f","count":9}`)
	require.Zero(t, reply.Code, reply.Msg)
	require.Equal(t, "已确认，1 分钟内开始处理", reply.Msg)
	var row integrationModel.HubFlow
	require.NoError(t, a.db.Where("flow = ?", "f").First(&row).Error)
	require.Equal(t, 9, row.ApprovedRemovals)
	require.EqualValues(t, scheduleOperatorID, row.ApprovedBy)
	require.True(t, row.NextPollAt.Before(later))
}

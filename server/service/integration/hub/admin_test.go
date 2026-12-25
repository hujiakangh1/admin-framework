package hub

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	integrationModel "github.com/flipped-aurora/gin-vue-admin/server/model/integration"
	"github.com/flipped-aurora/gin-vue-admin/server/model/system"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

type adminFixture struct {
	*queueFixture
	admin *Admin
	other Flow
}

func newAdminFixture(t *testing.T) *adminFixture {
	f := &adminFixture{queueFixture: newQueueFixture(t), other: twoSteps("g")}
	f.flow.Interval, f.flow.Poll = 5*time.Minute, func(context.Context, *PollRun) error { return nil }
	f.admin = NewAdmin(f.db, []Flow{f.flow, f.other})
	return f
}

func (f *adminFixture) overview() Overview {
	f.t.Helper()
	overview, err := f.admin.Overview(f.clock.Now())
	require.NoError(f.t, err)
	return overview
}

// manual adds a task that waits for a person at its second step.
func (f *adminFixture) manual(bizKey string) uint {
	f.t.Helper()
	f.enqueue(bizKey, 1, "a")
	f.set(bizKey, map[string]any{"status": integrationModel.HubStatusManual, "step": "two", "attempts": 5, "manual_since": f.clock.Now(), "last_error_code": "rejected:11"})
	return loadTask(f.t, f.db, bizKey).ID
}

func (f *adminFixture) act(name, reason string, ids ...uint) ActionResult {
	f.t.Helper()
	result, err := f.admin.Act(Action{Name: name, IDs: ids, Reason: reason, OperatorID: 7}, f.clock.Now())
	require.NoError(f.t, err)
	return result
}

func alertCodes(alerts []Alert) []string {
	codes := make([]string, len(alerts))
	for i, alert := range alerts {
		codes[i] = alert.Code
	}
	return codes
}

func TestOverviewCounts(t *testing.T) {
	f := newAdminFixture(t)
	f.enqueue("E1", 1, "a")
	f.enqueue("E2", 1, "a")
	f.manual("E3")
	_, err := f.queue.Enqueue(f.other, []Change{{"E1", 1, "a"}}, time.Time{})
	require.NoError(t, err)
	overview := f.overview()
	require.Nil(t, overview.Usage)
	require.Len(t, overview.Flows, 2)
	first, second := overview.Flows[0], overview.Flows[1]
	require.Equal(t, map[string]int64{"pending": 2, "running": 0, "retrying": 0, "manual": 1, "success": 0, "ignored": 0}, first.Counts)
	require.EqualValues(t, 1, second.Counts["pending"])
	require.Equal(t, []any{"f", false, true, 5}, []any{first.Flow, first.Enabled, first.Polls, first.IntervalMinutes})
	require.False(t, second.Polls)
	require.Empty(t, first.Alerts)
}

func TestAlerts(t *testing.T) {
	f := newAdminFixture(t)
	id := f.manual("E1")
	_, err := ensureFlow(f.db, f.flow)
	require.NoError(t, err)
	now := f.clock.Now()
	for name, tc := range map[string]struct {
		manualFor time.Duration
		flow      map[string]any
		want      []string
	}{
		"nothing":         {239 * time.Minute, map[string]any{}, []string{}},
		"manual":          {241 * time.Minute, map[string]any{}, []string{AlertManualOverdue}},
		"four failures":   {0, map[string]any{"failed_polls": 4}, []string{}},
		"five failures":   {0, map[string]any{"failed_polls": 5}, []string{AlertPollFailing}},
		"two intervals":   {0, map[string]any{"poll_ok_at": now.Add(-10 * time.Minute)}, []string{}},
		"stale":           {0, map[string]any{"poll_ok_at": now.Add(-11 * time.Minute)}, []string{AlertPollStale}},
		"held":            {0, map[string]any{"hold_until": now.Add(3 * time.Minute), "hold_reason": "auth_failed: x"}, []string{AlertHeld}},
		"hold is over":    {0, map[string]any{"hold_until": now}, []string{}},
		"off, all others": {241 * time.Minute, map[string]any{"enabled": false, "failed_polls": 9, "poll_ok_at": now.Add(-time.Hour), "hold_until": now.Add(time.Minute)}, []string{AlertManualOverdue}},
	} {
		t.Run(name, func(t *testing.T) {
			require.NoError(t, f.db.Model(&integrationModel.HubTask{}).Where("id = ?", id).Update("manual_since", now.Add(-tc.manualFor)).Error)
			values := map[string]any{"enabled": true, "failed_polls": 0, "poll_ok_at": now, "hold_until": nil, "hold_reason": ""}
			for key, value := range tc.flow {
				values[key] = value
			}
			require.NoError(t, f.db.Model(&integrationModel.HubFlow{}).Where("flow = ?", "f").Updates(values).Error)
			alerts := f.overview().Flows[0].Alerts
			require.Equal(t, tc.want, alertCodes(alerts))
			if name == "held" {
				require.Contains(t, alerts[0].Message, "auth_failed: x")
				require.Contains(t, alerts[0].Message, "10:03") // Beijing time
			}
		})
	}
}

func saveKingdee(t *testing.T, db *gorm.DB, extra string, calls int64) {
	t.Helper()
	config := integrationModel.KingdeeLingxingConfig{Name: "k", SystemType: integrationModel.SystemTypeKingdee, BaseURL: "https://example.test", ExtraConfigJSON: extra, IsActive: true, IsDefault: true}
	require.NoError(t, db.Create(&config).Error)
	require.NoError(t, db.Create(&integrationModel.HubAPIUsage{ConfigID: config.ID, Day: "2026-12-25", Calls: calls}).Error)
}

func TestUsageWarning(t *testing.T) {
	for calls, warning := range map[int64]bool{69: false, 70: true} {
		f := newAdminFixture(t)
		saveKingdee(t, f.db, `{"dailyCallLimit":100}`, calls)
		require.Equal(t, &UsageView{Calls: calls, Limit: 100, Warning: warning}, f.overview().Usage)
	}
}

func TestListTasksFilters(t *testing.T) {
	f := newAdminFixture(t)
	for i, key := range []string{"A1", "A2", "A%1", "A_1", "a!1"} {
		f.enqueue(key, 1, "a")
		f.set(key, map[string]any{"updated_at": testStart.Add(time.Duration(i) * time.Minute)})
	}
	f.set("A2", map[string]any{"status": integrationModel.HubStatusManual, "last_error_code": "x", "updated_at": testStart.Add(time.Hour)})
	_, err := f.queue.Enqueue(f.other, []Change{{"A1", 1, "a"}}, time.Time{})
	require.NoError(t, err)
	list := func(filter TaskFilter) ([]string, int64) {
		tasks, total, err := f.admin.ListTasks(filter)
		require.NoError(t, err)
		keys := []string{}
		for _, task := range tasks {
			require.Empty(t, task.PayloadEncrypted)
			keys = append(keys, task.BizKey)
		}
		return keys, total
	}
	for name, tc := range map[string]struct {
		filter TaskFilter
		want   []string
	}{
		"flow, newest first": {TaskFilter{Flow: "f"}, []string{"A2", "a!1", "A_1", "A%1", "A1"}},
		"status":             {TaskFilter{Status: "manual"}, []string{"A2"}},
		"error code":         {TaskFilter{ErrorCode: "x"}, []string{"A2"}},
		"percent":            {TaskFilter{BizKey: "A%"}, []string{"A%1"}},
		"underscore":         {TaskFilter{BizKey: "A_"}, []string{"A_1"}},
		"escape character":   {TaskFilter{BizKey: "a!"}, []string{"a!1"}},
		"prefix only":        {TaskFilter{BizKey: "1"}, []string{}},
		"combined":           {TaskFilter{Flow: "f", Status: "pending", BizKey: "A1"}, []string{"A1"}},
	} {
		keys, total := list(tc.filter)
		require.Equal(t, tc.want, keys, name)
		require.EqualValues(t, len(tc.want), total, name)
	}
	keys, total := list(TaskFilter{Flow: "f", Page: 2, PageSize: 2})
	require.Equal(t, []string{"A_1", "A%1"}, keys)
	require.EqualValues(t, 5, total)

	changes := make([]Change, 101)
	for i := range changes {
		changes[i] = Change{fmt.Sprintf("M%03d", i), 1, "a"}
	}
	_, err = f.queue.Enqueue(f.other, changes, time.Time{})
	require.NoError(t, err)
	keys, total = list(TaskFilter{BizKey: "M", PageSize: 1000})
	require.Len(t, keys, 100)
	require.EqualValues(t, 101, total)
}

func TestTaskDetail(t *testing.T) {
	f := newAdminFixture(t)
	f.enqueue("E1", 1, "a")
	c := f.claim()
	require.NoError(t, f.queue.advance(c, "two", logEntry{step: "one", result: integrationModel.HubResultSuccess}))
	require.NoError(t, f.queue.finish(c, outcome{status: integrationModel.HubStatusManual, step: "two"}, logEntry{step: "two", result: integrationModel.HubResultManual}))
	require.NoError(t, f.db.Create(&integrationModel.HubDocLink{KeyHash: "h1", TaskID: c.task.ID, Flow: "f", SourceNo: "E1", TargetNo: "N1"}).Error)
	require.NoError(t, f.db.Create(&integrationModel.HubDocLink{KeyHash: "h2", TaskID: c.task.ID + 1, Flow: "f", SourceNo: "E2"}).Error)
	detail, err := f.admin.Task(c.task.ID)
	require.NoError(t, err)
	require.Equal(t, "E1", detail.Task.BizKey)
	require.Empty(t, detail.Task.PayloadEncrypted)
	require.Equal(t, []StepView{{"one", "第一步"}, {"two", "第二步"}}, detail.Steps)
	require.Equal(t, []string{"two:manual", "one:success"}, logResults(detail.Logs))
	require.Len(t, detail.Links, 1)
	require.Equal(t, "N1", detail.Links[0].TargetNo)
	_, err = f.admin.Task(9999)
	require.ErrorIs(t, err, gorm.ErrRecordNotFound)
}

func TestActRetryAndRestart(t *testing.T) {
	for name, step := range map[string]string{ActionRetry: "two", ActionRestart: "one"} {
		t.Run(name, func(t *testing.T) {
			f := newAdminFixture(t)
			id := f.manual("E1")
			require.Equal(t, 1, f.act(name, "", id).Done)
			task := loadTask(t, f.db, "E1")
			require.Equal(t, []any{integrationModel.HubStatusPending, step, 0}, []any{task.Status, task.Step, task.Attempts})
			require.Nil(t, task.ManualSince)
			logs := loadLogs(t, f.db, id)
			require.Len(t, logs, 1)
			require.Equal(t, integrationModel.HubResultOperator, logs[0].Result)
			require.EqualValues(t, 7, logs[0].OperatorID)
			require.Equal(t, step, f.claim().task.Step)
		})
	}
}

func TestActIgnore(t *testing.T) {
	f := newAdminFixture(t)
	id := f.manual("E1")
	_, err := f.admin.Act(Action{Name: ActionIgnore, IDs: []uint{id}, Reason: "  "}, f.clock.Now())
	require.ErrorIs(t, err, ErrInvalidAction)
	require.Equal(t, 1, f.act(ActionIgnore, "线下已处理", id).Done)
	task := loadTask(t, f.db, "E1")
	require.Equal(t, integrationModel.HubStatusIgnored, task.Status)
	require.Empty(t, task.PayloadEncrypted)
	require.Nil(t, task.ManualSince)
	require.Contains(t, loadLogs(t, f.db, id)[0].Message, "线下已处理")
	require.Nil(t, f.claim())
}

// What a task waits for may never happen, and only a person can know that.
func TestActIgnoreWaitingTask(t *testing.T) {
	f := newAdminFixture(t)
	f.enqueue("E1", 1, "a")
	f.enqueue("E2", 1, "a")
	since := f.clock.Now().Add(-48 * time.Hour)
	f.set("E1", map[string]any{"status": integrationModel.HubStatusRetrying, "last_error_code": waitingCode, "waiting_since": since})
	f.set("E2", map[string]any{"status": integrationModel.HubStatusRetrying, "last_error_code": "transient"})
	waiting, failed := loadTask(t, f.db, "E1").ID, loadTask(t, f.db, "E2").ID
	require.Len(t, f.act(ActionRetry, "", waiting).Skipped, 1, "it looks again by itself")
	result := f.act(ActionIgnore, "部门不会再同步", waiting, failed)
	require.Equal(t, 1, result.Done)
	require.Equal(t, failed, result.Skipped[0].ID)
	task := loadTask(t, f.db, "E1")
	require.Equal(t, integrationModel.HubStatusIgnored, task.Status)
	require.Nil(t, task.WaitingSince)
	alerts, err := waitingAlert(f.db, task.Flow, f.clock.Now())
	require.NoError(t, err)
	require.Empty(t, alerts)
}

func TestActSkipsOthers(t *testing.T) {
	f := newAdminFixture(t)
	id := f.manual("E1")
	f.enqueue("E2", 1, "a")
	f.set("E2", map[string]any{"status": integrationModel.HubStatusSuccess})
	done := loadTask(t, f.db, "E2").ID
	result := f.act(ActionRetry, "", done, 9999, id)
	require.Equal(t, 1, result.Done)
	require.Len(t, result.Skipped, 2)
	require.Equal(t, []uint{done, 9999}, []uint{result.Skipped[0].ID, result.Skipped[1].ID})
	require.NotEmpty(t, result.Skipped[0].Reason)
	require.NotEqual(t, result.Skipped[0].Reason, result.Skipped[1].Reason)
	require.Empty(t, loadLogs(t, f.db, done))
}

func TestActOnRemovedFlow(t *testing.T) {
	f := newAdminFixture(t)
	id := f.manual("E1")
	f.admin = NewAdmin(f.db, nil)
	require.Len(t, f.act(ActionRetry, "", id).Skipped, 1)
	require.Equal(t, 1, f.act(ActionIgnore, "流程已停用", id).Done)
}

func TestActLimits(t *testing.T) {
	f := newAdminFixture(t)
	many := make([]uint, 101)
	for i := range many {
		many[i] = uint(i + 1)
	}
	for name, in := range map[string]Action{
		"none":    {Name: ActionRetry},
		"many":    {Name: ActionRetry, IDs: many},
		"unknown": {Name: "delete", IDs: []uint{1}},
	} {
		_, err := f.admin.Act(in, f.clock.Now())
		require.ErrorIs(t, err, ErrInvalidAction, name)
	}
	id := f.manual("E1")
	result := f.act(ActionRetry, "", id, id)
	require.Equal(t, 1, result.Done)
	require.Empty(t, result.Skipped)
}

func TestAlertsAreLoggedHourly(t *testing.T) {
	flow := flowOf("f", okStep)
	f := newRunnerFixture(t, flow)
	saveKingdee(t, f.db, `{"dailyCallLimit":100}`, 70)
	f.enqueue(flow, "E1", 1, "a")
	require.NoError(t, f.db.Model(&integrationModel.HubTask{}).Where("biz_key = ?", "E1").Updates(map[string]any{"status": integrationModel.HubStatusManual, "manual_since": testStart.Add(-5 * time.Hour)}).Error)
	alerts := func() int { return f.logs.FilterMessage("集成平台提醒").Len() }
	f.tick()
	require.Equal(t, 2, alerts())
	f.clock.Advance(time.Minute)
	f.tick()
	require.Equal(t, 2, alerts())
	for _, entry := range f.logs.FilterMessage("集成平台提醒").All() {
		require.False(t, strings.Contains(fmt.Sprint(entry.ContextMap()), "E1"))
	}
}

func TestOverviewListsIntervals(t *testing.T) {
	require.Equal(t, []int{5, 10, 30, 60, 1440}, newAdminFixture(t).overview().Intervals)
}

func TestOverviewNamesSteps(t *testing.T) {
	f := newAdminFixture(t)
	require.Equal(t, []StepView{{"one", "第一步"}, {"two", "第二步"}}, f.overview().Flows[0].Steps)
}

// A person who has left is still named in old logs.
func TestTaskNamesOperators(t *testing.T) {
	f := newAdminFixture(t)
	user := system.SysUser{NickName: "测试员"}
	user.ID = 7
	require.NoError(t, f.db.Create(&user).Error)
	require.NoError(t, f.db.Delete(&user).Error)
	id := f.manual("E1")
	detail, err := f.admin.Task(id)
	require.NoError(t, err)
	require.Equal(t, map[uint]string{}, detail.Operators)
	f.act(ActionRetry, "", id)
	detail, err = f.admin.Task(id)
	require.NoError(t, err)
	require.Equal(t, map[uint]string{7: "测试员"}, detail.Operators)
}

// The page shows these texts as they are.
func TestRejectedRequestsAreExplained(t *testing.T) {
	f := newAdminFixture(t)
	flows, now := []Flow{f.flow, f.other}, f.clock.Now()
	_, unknown := UpdateFlow(f.db, flows, FlowSettings{Flow: "x", Enabled: true, IntervalMinutes: 5}, now)
	_, interval := UpdateFlow(f.db, flows, FlowSettings{Flow: "f", Enabled: true, IntervalMinutes: 7}, now)
	_, action := f.admin.Act(Action{Name: "delete", IDs: []uint{1}}, now)
	_, none := f.admin.Act(Action{Name: ActionRetry}, now)
	_, reason := f.admin.Act(Action{Name: ActionIgnore, IDs: []uint{1}}, now)
	for want, err := range map[string]error{
		"流程参数错误：流程“x”不存在":                 unknown,
		"流程参数错误：频率只能是 5、10、30、60、1440 分钟": interval,
		"流程参数错误：流程“f”已关闭，请先开启":            RequestPoll(f.db, flows, "f", now),
		"流程参数错误：流程“g”不需要拉取":               RequestPoll(f.db, flows, "g", now),
		"操作参数错误：不支持的操作":                   action,
		"操作参数错误：一次只能处理 1 到 100 个任务":       none,
		"操作参数错误：请填写忽略原因":                  reason,
	} {
		require.EqualError(t, err, want)
	}
}

func TestOverviewWarnsAboutLongWaits(t *testing.T) {
	f := newAdminFixture(t)
	_, err := ensureFlow(f.db, f.flow)
	require.NoError(t, err)
	now := f.clock.Now()
	for _, key := range []string{"E1", "E2"} {
		f.enqueue(key, 1, "a")
		f.set(key, map[string]any{"status": integrationModel.HubStatusRetrying, "last_error_code": "waiting", "waiting_since": now.Add(-23 * time.Hour)})
	}
	enable := func(on bool) {
		require.NoError(t, f.db.Model(&integrationModel.HubFlow{}).Where("flow = ?", "f").Updates(map[string]any{"enabled": on, "poll_ok_at": now}).Error)
	}
	enable(true)
	require.Empty(t, f.overview().Flows[0].Alerts)
	f.set("E1", map[string]any{"waiting_since": now.Add(-25 * time.Hour)})
	require.Equal(t, []Alert{{AlertWaitingLong, "1 个任务等待超过 24 小时"}}, f.overview().Flows[0].Alerts)
	enable(false)
	require.Empty(t, f.overview().Flows[0].Alerts)
}

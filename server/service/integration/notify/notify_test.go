package notify

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"

	integrationModel "github.com/flipped-aurora/gin-vue-admin/server/model/integration"
	"github.com/flipped-aurora/gin-vue-admin/server/model/standardcost"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/hub"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

const (
	hook      = "https://open.feishu.cn/open-apis/bot/v2/hook/"
	webhook   = hook + "token-marker-1"
	secret    = "secret-marker"
	accepted  = `{"code":0,"msg":"success"}`
	pageURL   = "https://admin.example.com/#/layout/integration/hub"
	flowTitle = "部门同步"
)

var start = time.Date(2026, 12, 28, 2, 0, 30, 0, time.UTC)

// fakeRobot stands in for the network, so the real address checks run.
type fakeRobot struct {
	status   int
	reply    string
	err      error
	urls     []string
	messages []map[string]any
}

func (f *fakeRobot) RoundTrip(r *http.Request) (*http.Response, error) {
	f.urls = append(f.urls, r.URL.String())
	if f.err != nil {
		return nil, f.err
	}
	var message map[string]any
	if err := json.NewDecoder(r.Body).Decode(&message); err != nil {
		return nil, err
	}
	f.messages = append(f.messages, message)
	return &http.Response{StatusCode: f.status, Body: io.NopCloser(strings.NewReader(f.reply)), Header: http.Header{}, Request: r}, nil
}

type fixture struct {
	t       *testing.T
	db      *gorm.DB
	robot   *fakeRobot
	service *Service
	flows   []hub.Flow
	now     time.Time
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	t.Setenv("INTEGRATION_SECRET_KEY", "0123456789abcdef0123456789abcdef")
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "notify.db")), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	require.NoError(t, err)
	t.Cleanup(func() {
		sqlDB, err := db.DB()
		require.NoError(t, err)
		require.NoError(t, sqlDB.Close())
	})
	require.NoError(t, db.AutoMigrate(&integrationModel.HubFlow{}, &integrationModel.HubTask{}, &integrationModel.HubAPIUsage{}, &integrationModel.HubAlertChannel{}, &integrationModel.HubAlertState{}, &integrationModel.HubReconcileSetting{}, &integrationModel.HubReconcileCheck{}, &integrationModel.HubReconcileItem{}, &standardcost.Month{},
		&integrationModel.KingdeeLingxingConfig{}, &integrationModel.KingdeeLingxingSchedule{}, &integrationModel.KingdeeLingxingRecord{}))
	f := &fixture{t: t, db: db, robot: &fakeRobot{status: 200, reply: accepted}, now: start}
	f.service = NewService(db, &http.Client{Transport: f.robot})
	f.flows = []hub.Flow{{
		Name: "f", Title: flowTitle, Interval: 30 * time.Minute,
		Poll:  func(context.Context, *hub.PollRun) error { return nil },
		Steps: []hub.Step{{Name: "one", Title: "one", Run: func(context.Context, *hub.Exec) error { return nil }}},
	}}
	require.NoError(t, db.Create(&integrationModel.HubFlow{Flow: "f", Enabled: true, IntervalMinutes: 30}).Error)
	return f
}

// on switches the alerts on.
func (f *fixture) on() *fixture {
	f.t.Helper()
	_, err := f.service.Save(Input{Enabled: true, Webhook: webhook, Secret: secret, PageURL: pageURL})
	require.NoError(f.t, err)
	return f
}

func (f *fixture) flow(values map[string]any) {
	f.t.Helper()
	require.NoError(f.t, f.db.Model(&integrationModel.HubFlow{}).Where("flow = ?", "f").Updates(values).Error)
}

// after moves the clock, checks once, and returns the message, if any.
func (f *fixture) after(d time.Duration) string {
	f.t.Helper()
	text, err := f.tryAfter(d)
	require.NoError(f.t, err)
	return text
}

func (f *fixture) tryAfter(d time.Duration) (string, error) {
	f.now = f.now.Add(d)
	before := len(f.robot.messages)
	err := f.service.Check(context.Background(), f.flows, f.now)
	if len(f.robot.messages) == before {
		return "", err
	}
	return f.robot.messages[before]["content"].(map[string]any)["text"].(string), err
}

func (f *fixture) states() int64 {
	f.t.Helper()
	var n int64
	require.NoError(f.t, f.db.Model(&integrationModel.HubAlertState{}).Count(&n).Error)
	return n
}

func TestSignature(t *testing.T) {
	// Computed with the Python example in Feishu's documentation.
	require.Equal(t, "l1N0gAcBjdwBvGm1xMjOF0XSyaLRpR7tuO5dHfhAYc8=", sign("demo", 1599360473))
}

func TestSendExplainsRefusals(t *testing.T) {
	for name, tc := range map[string]struct {
		status int
		reply  string
		err    error
		want   string
	}{
		"address":      {200, `{"code":19001,"msg":"token-marker-1"}`, nil, "地址无效"},
		"signature":    {200, `{"code":19021}`, nil, "签名校验"},
		"address list": {200, `{"code":19022}`, nil, "白名单"},
		"keyword":      {400, `{"code":19024}`, nil, "自定义关键词"},
		"unknown":      {200, `{"code":5,"msg":"token-marker-1"}`, nil, "错误码 5"},
		"http":         {502, `bad gateway`, nil, "HTTP 502"},
		"no code":      {200, `{}`, nil, "无法识别"},
		"html":         {200, `<html>`, nil, "无法识别"},
		"network":      {0, "", errors.New("dial token-marker-1"), "连接飞书失败"},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			f.robot.status, f.robot.reply, f.robot.err = tc.status, tc.reply, tc.err
			err := f.service.Test(context.Background(), Input{Webhook: webhook})
			require.ErrorIs(t, err, ErrSend)
			require.ErrorContains(t, err, tc.want)
			require.NotContains(t, err.Error(), "marker")
		})
	}
}

func TestTestMessageUsesUnsavedSettings(t *testing.T) {
	f := newFixture(t)
	require.ErrorIs(t, f.service.Test(context.Background(), Input{}), ErrInvalid)
	require.NoError(t, f.service.Test(context.Background(), Input{Webhook: webhook}))
	require.NotContains(t, f.robot.messages[0], "sign")
	f.on()
	require.NoError(t, f.service.Test(context.Background(), Input{PageURL: pageURL}))
	require.Equal(t, []string{webhook, webhook}, f.robot.urls)
	require.Contains(t, f.robot.messages[1], "sign")
	require.Contains(t, f.robot.messages[1]["content"].(map[string]any)["text"], pageURL)
}

func TestSaveRefusesOtherAddresses(t *testing.T) {
	f := newFixture(t)
	for _, address := range []string{
		"http://open.feishu.cn/open-apis/bot/v2/hook/a", "https://example.com/open-apis/bot/v2/hook/a",
		"https://open.feishu.cn@example.com/open-apis/bot/v2/hook/a", "https://open.feishu.cn:8443/open-apis/bot/v2/hook/a",
		"https://open.feishu.cn/other", hook, hook + "a/b", hook + "..%2fa", hook + "a?x=1", "a",
	} {
		_, err := f.service.Save(Input{Webhook: address})
		require.ErrorIs(t, err, ErrInvalid, address)
	}
	for _, page := range []string{"javascript:alert(1)", "/hub", "https://user:pw@example.com", "https://example.com/a b", "https://example.com/" + strings.Repeat("a", 500)} {
		_, err := f.service.Save(Input{PageURL: page})
		require.ErrorIs(t, err, ErrInvalid, page)
	}
	_, err := f.service.Save(Input{Enabled: true})
	require.ErrorIs(t, err, ErrInvalid)
	view, err := f.service.Setting()
	require.NoError(t, err)
	require.Equal(t, View{}, view)
}

func TestSaveKeepsAndReplacesSecrets(t *testing.T) {
	f := newFixture(t).on()
	row, err := load(f.db)
	require.NoError(t, err)
	require.NotContains(t, row.WebhookEncrypted+row.SecretEncrypted, "marker")

	view, err := f.service.Save(Input{Enabled: true})
	require.NoError(t, err)
	require.True(t, view.HasWebhook && view.HasSecret)

	// Another robot must not be signed with the old robot's secret.
	view, err = f.service.Save(Input{Enabled: true, Webhook: hook + "other"})
	require.NoError(t, err)
	require.False(t, view.HasSecret)
	view, err = f.service.Save(Input{Enabled: true, Secret: "new"})
	require.NoError(t, err)
	require.True(t, view.HasSecret)
	require.NoError(t, f.service.Test(context.Background(), Input{}))
	require.Equal(t, []string{hook + "other"}, f.robot.urls)
}

func TestSettingsNeedTheDeploymentKey(t *testing.T) {
	f := newFixture(t).on()
	t.Setenv("INTEGRATION_SECRET_KEY", "")
	_, err := f.service.Save(Input{Webhook: webhook})
	require.ErrorIs(t, err, ErrInvalid)
	t.Setenv("INTEGRATION_SECRET_KEY", "another-key-another-key-another-")
	require.ErrorContains(t, f.service.Test(context.Background(), Input{}), "重新填写")
}

func TestReportsOnceThenDailyThenRecovery(t *testing.T) {
	f := newFixture(t).on()
	require.Empty(t, f.after(0))
	f.flow(map[string]any{"pending_removals": 7})
	text := f.after(time.Minute)
	require.Equal(t, "【集成平台】异常提醒\n\n新问题：\n• 部门同步：有 7 个停用或缺失等待确认，这批数据还没有处理\n\n查看详情："+pageURL, text)
	require.Empty(t, f.after(time.Minute))
	require.Empty(t, f.after(23*time.Hour))
	require.Contains(t, f.after(time.Hour), "超过一天仍未处理")
	require.Empty(t, f.after(time.Minute))

	f.flow(map[string]any{"pending_removals": 0})
	require.Empty(t, f.after(time.Minute))
	require.Empty(t, f.after(14*time.Minute))
	text = f.after(time.Minute)
	require.Contains(t, text, "【集成平台】恢复通知\n\n已恢复：\n• 部门同步：等待确认的停用已处理")
	require.Zero(t, f.states())
	require.Empty(t, f.after(time.Minute))
}

func TestBrokenConnectionIsOneProblem(t *testing.T) {
	f := newFixture(t).on()
	hold := func() {
		f.flow(map[string]any{"hold_until": f.now.Add(5 * time.Minute), "hold_reason": "secret-marker"})
	}
	hold()
	require.Empty(t, f.after(0), "a short loss stays quiet")
	require.Empty(t, f.after(6*time.Minute), "the hold is over for a moment")
	hold()
	text := f.after(4 * time.Minute)
	require.Contains(t, text, "部门同步：连接有问题，流程已暂停")
	require.NotContains(t, text, "marker")
	for range 6 {
		require.Empty(t, f.after(2*time.Minute))
		hold()
		require.Empty(t, f.after(4*time.Minute))
	}
	f.flow(map[string]any{"failed_polls": 6, "poll_ok_at": start.Add(-5 * time.Hour)})
	require.Empty(t, f.after(time.Minute), "still the same problem")
	require.EqualValues(t, 1, f.states())
}

func TestShortLossOfConnectionStaysQuiet(t *testing.T) {
	f := newFixture(t).on()
	f.flow(map[string]any{"hold_until": f.now.Add(5 * time.Minute)})
	for range 40 {
		require.Empty(t, f.after(time.Minute))
	}
	require.Zero(t, f.states())
}

func TestPollAndTaskProblems(t *testing.T) {
	f := newFixture(t).on()
	old := f.now.Add(-25 * time.Hour)
	for _, task := range []integrationModel.HubTask{
		{BizKey: "key-marker", Status: integrationModel.HubStatusManual, ManualSince: &old},
		{BizKey: "key-marker-2", Status: integrationModel.HubStatusRetrying, WaitingSince: &old},
	} {
		task.Flow, task.KeyHash = "f", integrationModel.HubKeyHash("f", task.BizKey)
		require.NoError(t, f.db.Create(&task).Error)
	}
	f.flow(map[string]any{"poll_ok_at": f.now.Add(-2 * time.Hour)})
	text := f.after(0)
	require.Contains(t, text, "1 个任务待人工处理超过 4 小时")
	require.Contains(t, text, "没有拉取成功")
	require.Contains(t, text, "1 个任务等待超过 24 小时")
	require.NotContains(t, text, "marker")
}

func TestSwitchedOffFlowIsNotCalledRecovered(t *testing.T) {
	f := newFixture(t).on()
	f.flow(map[string]any{"failed_polls": 6})
	require.Contains(t, f.after(0), "连续 6 次拉取失败")
	f.flow(map[string]any{"enabled": false})
	require.Empty(t, f.after(time.Minute))
	require.Empty(t, f.after(time.Hour))
	require.Zero(t, f.states())
}

func TestFailedMessageIsSentAgain(t *testing.T) {
	f := newFixture(t).on()
	f.flow(map[string]any{"failed_polls": 6})
	f.robot.reply = `{"code":19001}`
	_, err := f.tryAfter(0)
	require.ErrorIs(t, err, ErrSend)
	view, err := f.service.Setting()
	require.NoError(t, err)
	require.Contains(t, view.LastError, "地址无效")
	require.Nil(t, view.LastSentAt)
	for range 4 {
		require.Empty(t, f.after(time.Minute))
	}
	f.robot.reply = accepted
	require.Contains(t, f.after(time.Minute), "新问题")
	view, err = f.service.Setting()
	require.NoError(t, err)
	require.Empty(t, view.LastError)
	require.NotNil(t, view.LastSentAt)

	// A recovery that could not be sent is not lost either.
	f.flow(map[string]any{"failed_polls": 0})
	f.after(time.Minute)
	f.robot.err = errors.New("offline")
	_, err = f.tryAfter(20 * time.Minute)
	require.ErrorIs(t, err, ErrSend)
	f.robot.err = nil
	require.Contains(t, f.after(5*time.Minute), "已恢复")
}

func TestOneMessagePerMinute(t *testing.T) {
	f := newFixture(t).on()
	f.flow(map[string]any{"failed_polls": 6})
	require.NotEmpty(t, f.after(0))
	require.NoError(t, f.db.Where("1 = 1").Delete(&integrationModel.HubAlertState{}).Error)
	require.Empty(t, f.after(10*time.Second), "another process in the same minute")
	require.NotEmpty(t, f.after(time.Minute))
}

func TestSwitchedOffAlertsSendNothing(t *testing.T) {
	f := newFixture(t)
	f.flow(map[string]any{"failed_polls": 6})
	require.Empty(t, f.after(0))
	f.on()
	require.NotEmpty(t, f.after(time.Minute))
	_, err := f.service.Save(Input{})
	require.NoError(t, err)
	require.Zero(t, f.states())
	require.Empty(t, f.after(time.Minute))
	_, err = f.service.Save(Input{Enabled: true})
	require.NoError(t, err)
	require.NotEmpty(t, f.after(time.Minute), "the present problems are reported again")
}

func TestUsage(t *testing.T) {
	f := newFixture(t).on()
	config := integrationModel.KingdeeLingxingConfig{Name: "k", SystemType: integrationModel.SystemTypeKingdee, BaseURL: "https://k.example.com", ExtraConfigJSON: `{"dailyCallLimit":100}`, IsActive: true, IsDefault: true}
	require.NoError(t, f.db.Create(&config).Error)
	require.NoError(t, f.db.Create(&integrationModel.HubAPIUsage{ConfigID: config.ID, Day: "2026-12-28", Calls: 70}).Error)
	require.Contains(t, f.after(0), "金蝶今天已调用 70 次，达到每日上限 100 次的 70%")
	// The next day starts at zero, which is no news.
	require.Empty(t, f.after(15*time.Hour))
	require.Empty(t, f.after(20*time.Minute))
	require.Zero(t, f.states())
}

func TestAutomaticSync(t *testing.T) {
	f := newFixture(t).on()
	plan := integrationModel.KingdeeLingxingSchedule{ScheduleType: integrationModel.SyncTypeSalesOrderLingxingToKingdee, IntervalMinutes: 10, LastStatus: integrationModel.ScheduleStatusFailed, LastMessage: "marker"}
	require.NoError(t, f.db.Create(&plan).Error)
	record := integrationModel.KingdeeLingxingRecord{SyncType: plan.ScheduleType, SourceBizNo: "marker", IdempotencyKey: "k", Status: integrationModel.SyncStatusFailed, RetryCount: 5}
	require.NoError(t, f.db.Create(&record).Error)
	set := func(column string, value any) {
		require.NoError(t, f.db.Model(&plan).Update(column, value).Error)
	}
	require.Empty(t, f.after(time.Hour), "nothing runs automatically")

	set("enabled", true)
	text := f.after(time.Minute)
	require.Contains(t, text, "1 条记录已失败 5 次")
	require.NotContains(t, text, "自动同步失败")
	text = f.after(10 * time.Minute)
	require.Contains(t, text, "金蝶与领星同步（销售订单）：自动同步失败")
	require.NotContains(t, text, "marker")

	// A skipped run says nothing about the problem.
	set("last_status", integrationModel.ScheduleStatusSkippedRunning)
	require.Empty(t, f.after(20*time.Minute))
	require.Empty(t, f.after(20*time.Minute))
	set("last_status", integrationModel.ScheduleStatusPartial)
	require.Empty(t, f.after(time.Minute))
	require.Contains(t, f.after(15*time.Minute), "（销售订单）：恢复正常")

	set("last_status", integrationModel.ScheduleStatusSkippedNotConfigured)
	require.Empty(t, f.after(time.Minute))
	require.Contains(t, f.after(10*time.Minute), "没有可用的连接")
	require.NoError(t, f.db.Model(&record).Update("retry_count", 4).Error)
	require.Empty(t, f.after(time.Minute))
	require.Contains(t, f.after(15*time.Minute), "失败的记录已处理")
}

func TestReconcileDifferences(t *testing.T) {
	f := newFixture(t).on()
	setting := integrationModel.HubReconcileSetting{Name: "default", RunAt: "06:30"}
	require.NoError(t, f.db.Create(&setting).Error)
	item := integrationModel.HubReconcileItem{KeyHash: "h", CheckName: "c", BizKey: "marker", Kind: "k", Detail: "marker", Status: integrationModel.ReconcileItemOpen, FirstSeenAt: start, LastSeenAt: start}
	require.NoError(t, f.db.Create(&item).Error)
	require.NoError(t, f.db.Create(&integrationModel.HubReconcileCheck{CheckName: "c", Status: integrationModel.ReconcileCheckFailed, Message: "marker"}).Error)
	require.Empty(t, f.after(time.Minute), "not switched on")

	require.NoError(t, f.db.Model(&setting).Update("enabled", true).Error)
	text := f.after(time.Minute)
	require.Contains(t, text, "每日对账：有 1 条差异待处理")
	require.Contains(t, text, "每日对账：有 1 个项目没有完成")
	require.NotContains(t, text, "marker")
	require.NoError(t, f.db.Model(&item).Update("status", integrationModel.ReconcileItemIgnored).Error)
	require.Empty(t, f.after(time.Minute))
	require.Contains(t, f.after(15*time.Minute), "没有待处理的差异了")
}

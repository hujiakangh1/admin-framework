package hub

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	integrationModel "github.com/flipped-aurora/gin-vue-admin/server/model/integration"
	integration "github.com/flipped-aurora/gin-vue-admin/server/service/integration"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/feishu"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/kingdee"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/transport"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"
	"gorm.io/gorm"
)

type runnerFixture struct {
	t      *testing.T
	db     *gorm.DB
	clock  *testClock
	queue  *Queue
	runner *Runner
	logs   *observer.ObservedLogs
}

func newRunnerFixture(t *testing.T, flows ...Flow) *runnerFixture {
	t.Helper()
	t.Setenv("INTEGRATION_SECRET_KEY", testKey)
	f := &runnerFixture{t: t, db: newHubTestDB(t), clock: &testClock{now: testStart}}
	core, logs := observer.New(zapcore.InfoLevel)
	f.logs = logs
	f.runner = NewRunner(f.db, flows, zap.New(core))
	f.runner.now = f.clock.Now
	t.Cleanup(func() { f.runner.Stop(); f.runner.Wait() })
	f.queue = NewQueue(f.db, testCodec(t, testKey), f.clock.Now)
	for _, flow := range flows {
		_, err := ensureFlow(f.db, flow)
		require.NoError(t, err)
		f.setFlow(flow.Name, map[string]any{"enabled": true})
	}
	return f
}

func (f *runnerFixture) setFlow(name string, values map[string]any) {
	f.t.Helper()
	require.NoError(f.t, f.db.Model(&integrationModel.HubFlow{}).Where("flow = ?", name).Updates(values).Error)
}

func (f *runnerFixture) loadFlow(name string) integrationModel.HubFlow {
	f.t.Helper()
	var flow integrationModel.HubFlow
	require.NoError(f.t, f.db.Where("flow = ?", name).First(&flow).Error)
	return flow
}

func (f *runnerFixture) enqueue(flow Flow, bizKey string, version int64, payload any) {
	f.t.Helper()
	n, err := f.queue.Enqueue(flow, []Change{{bizKey, version, payload}}, time.Time{})
	require.NoError(f.t, err)
	require.Equal(f.t, 1, n)
}

// flowOf builds a flow whose steps are named s1, s2, ...
func flowOf(name string, runs ...func(context.Context, *Exec) error) Flow {
	flow := Flow{Name: name, Title: name}
	for i, run := range runs {
		flow.Steps = append(flow.Steps, Step{Name: fmt.Sprintf("s%d", i+1), Title: fmt.Sprintf("步骤%d", i+1), Run: run})
	}
	return flow
}

func classified(class transport.Class, code int, text string) error {
	return &transport.Error{Class: class, Code: code, Err: errors.New(text)}
}

func TestRunnerRunsStepsInOrder(t *testing.T) {
	var got []string
	step := func(name string) func(context.Context, *Exec) error {
		return func(_ context.Context, x *Exec) error {
			var payload map[string]string
			require.NoError(t, x.Decode(&payload))
			got = append(got, name+payload["n"]+x.BizKey+fmt.Sprint(x.Version))
			return nil
		}
	}
	flow := flowOf("f", step("a"), step("b"), step("c"))
	f := newRunnerFixture(t, flow)
	f.enqueue(flow, "E1", 7, map[string]string{"n": "-"})
	f.runner.runTasks(flow)
	require.Equal(t, []string{"a-E17", "b-E17", "c-E17"}, got)
	task := loadTask(t, f.db, "E1")
	require.Equal(t, integrationModel.HubStatusSuccess, task.Status)
	require.Empty(t, task.PayloadEncrypted)
	require.Equal(t, []string{"s1:success", "s2:success", "s3:success"}, logResults(loadLogs(t, f.db, task.ID)))
}

func TestRunnerResumesFailedStep(t *testing.T) {
	first, second := 0, 0
	flow := flowOf("f", func(context.Context, *Exec) error { first++; return nil }, func(context.Context, *Exec) error {
		second++
		if second == 1 {
			return classified(transport.ClassTransient, 0, "network_error: x")
		}
		return nil
	})
	f := newRunnerFixture(t, flow)
	f.enqueue(flow, "E1", 1, "a")
	f.runner.runTasks(flow)
	task := loadTask(t, f.db, "E1")
	require.Equal(t, integrationModel.HubStatusRetrying, task.Status)
	require.Equal(t, "s2", task.Step)
	require.Equal(t, 1, task.Attempts)
	require.Equal(t, testStart.Add(5*time.Minute), task.NextRunAt.UTC())
	f.runner.runTasks(flow)
	require.Equal(t, 1, second)
	f.clock.Advance(5 * time.Minute)
	f.runner.runTasks(flow)
	require.Equal(t, integrationModel.HubStatusSuccess, loadTask(t, f.db, "E1").Status)
	require.Equal(t, 1, first)
	require.Equal(t, 2, second)
}

func TestRunnerGoesManualAfterFiveFailures(t *testing.T) {
	flow := flowOf("f", func(context.Context, *Exec) error { return classified(transport.ClassUnknown, 4, "remote_error: x") })
	f := newRunnerFixture(t, flow)
	f.enqueue(flow, "E1", 1, "a")
	for _, minutes := range []int{5, 15, 30, 60} {
		f.runner.runTasks(flow)
		task := loadTask(t, f.db, "E1")
		require.Equal(t, integrationModel.HubStatusRetrying, task.Status)
		wait := time.Duration(minutes) * time.Minute
		require.Equal(t, f.clock.Now().Add(wait), task.NextRunAt.UTC())
		require.Nil(t, task.ManualSince)
		f.clock.Advance(wait)
	}
	f.runner.runTasks(flow)
	task := loadTask(t, f.db, "E1")
	require.Equal(t, integrationModel.HubStatusManual, task.Status)
	require.Equal(t, 5, task.Attempts)
	require.Equal(t, f.clock.Now(), task.ManualSince.UTC())
	require.NotEmpty(t, task.PayloadEncrypted)
}

func TestAttemptsResetPerStep(t *testing.T) {
	calls := 0
	flow := flowOf("f", func(context.Context, *Exec) error {
		if calls++; calls <= 3 {
			return classified(transport.ClassTransient, 0, "x")
		}
		return nil
	}, func(context.Context, *Exec) error { return classified(transport.ClassTransient, 0, "y") })
	f := newRunnerFixture(t, flow)
	f.enqueue(flow, "E1", 1, "a")
	for range 4 {
		f.runner.runTasks(flow)
		f.clock.Advance(time.Hour)
	}
	task := loadTask(t, f.db, "E1")
	require.Equal(t, "s2", task.Step)
	require.Equal(t, 1, task.Attempts)
}

func TestRunnerErrorTable(t *testing.T) {
	const private = "步骤执行出错，详情请查看服务日志"
	for name, tc := range map[string]struct {
		err                   error
		status, code, message string
		result                string
	}{
		"manual":         {Manual("mapping_missing", "缺少映射"), integrationModel.HubStatusManual, "mapping_missing", "缺少映射", integrationModel.HubResultManual},
		"wrapped manual": {fmt.Errorf("x: %w", Manual("c", "m")), integrationModel.HubStatusManual, "c", "m", integrationModel.HubResultManual},
		"transient":      {classified(transport.ClassTransient, 0, "network_error: a"), integrationModel.HubStatusRetrying, "transient", "network_error: a", integrationModel.HubResultRetry},
		"unknown":        {classified(transport.ClassUnknown, 6, "remote_error: b"), integrationModel.HubStatusRetrying, "unknown:6", "remote_error: b", integrationModel.HubResultRetry},
		"rejected":       {classified(transport.ClassRejected, 11, "remote_error: c"), integrationModel.HubStatusManual, "rejected:11", "remote_error: c", integrationModel.HubResultManual},
		"connection":     {classified(transport.ClassConnection, 15, "remote_error: d"), integrationModel.HubStatusPending, "connection:15", "remote_error: d", integrationModel.HubResultHeld},
		"wrapped class":  {fmt.Errorf("save secret-payload: %w", classified(transport.ClassTransient, 0, "network_error: a")), integrationModel.HubStatusRetrying, "transient", "network_error: a", integrationModel.HubResultRetry},
		"joined class":   {errors.Join(errors.New("sql: secret-payload"), classified(transport.ClassRejected, 11, "remote_error: c")), integrationModel.HubStatusManual, "rejected:11", "remote_error: c", integrationModel.HubResultManual},
		"unclassified":   {errors.New("sql: secret"), integrationModel.HubStatusRetrying, "internal_error", private, integrationModel.HubResultRetry},
	} {
		t.Run(name, func(t *testing.T) {
			flow := flowOf("f", func(context.Context, *Exec) error { return tc.err })
			f := newRunnerFixture(t, flow)
			f.enqueue(flow, "E1", 1, "a")
			f.runner.runTasks(flow)
			task := loadTask(t, f.db, "E1")
			require.Equal(t, []string{tc.status, tc.code, tc.message}, []string{task.Status, task.LastErrorCode, task.LastErrorMessage})
			logs := loadLogs(t, f.db, task.ID)
			require.Len(t, logs, 1)
			require.Equal(t, []string{tc.result, tc.code, tc.message}, []string{logs[0].Result, logs[0].ErrorCode, logs[0].Message})
		})
	}
}

func TestConnectionErrorHoldsFlow(t *testing.T) {
	calls := 0
	flow := flowOf("f", func(context.Context, *Exec) error {
		calls++
		return classified(transport.ClassConnection, 0, "auth_failed: x")
	})
	f := newRunnerFixture(t, flow)
	f.enqueue(flow, "E1", 1, "a")
	f.enqueue(flow, "E2", 1, "a")
	f.runner.runTasks(flow)
	require.Equal(t, 1, calls)
	row := f.loadFlow("f")
	require.Equal(t, testStart.Add(5*time.Minute), row.HoldUntil.UTC())
	require.Equal(t, "auth_failed: x", row.HoldReason)
	f.runner.runTasks(flow)
	require.Equal(t, 1, calls)
	for _, key := range []string{"E1", "E2"} {
		task := loadTask(t, f.db, key)
		require.Zero(t, task.Attempts)
		require.Equal(t, integrationModel.HubStatusPending, task.Status)
	}
	f.clock.Advance(5 * time.Minute)
	f.runner.runTasks(flow)
	require.Equal(t, 2, calls)
}

func TestInternalErrorTextStaysPrivate(t *testing.T) {
	flow := flowOf("f", func(context.Context, *Exec) error { return errors.New("bad secret-payload") })
	f := newRunnerFixture(t, flow)
	f.enqueue(flow, "E1", 1, "a")
	f.runner.runTasks(flow)
	task := loadTask(t, f.db, "E1")
	require.NotContains(t, fmt.Sprintf("%+v %+v", task, loadLogs(t, f.db, task.ID)), "secret-payload")
	logged := f.logs.FilterMessage("流程步骤出错").All()
	require.Len(t, logged, 1)
	require.Contains(t, fmt.Sprint(logged[0].ContextMap()), "secret-payload")
}

// What a step adds around a known error may be source data, so only the known
// text is stored; the rest is in the service log.
func TestWrappedErrorIsLogged(t *testing.T) {
	flow := flowOf("f", func(_ context.Context, x *Exec) error {
		err := classified(transport.ClassTransient, 0, "network_error: a")
		if x.BizKey == "E1" {
			return fmt.Errorf("save secret-payload: %w", err)
		}
		return err
	})
	f := newRunnerFixture(t, flow)
	f.enqueue(flow, "E1", 1, "a")
	f.enqueue(flow, "E2", 1, "a")
	f.runner.runTasks(flow)
	logged := f.logs.FilterMessage("流程步骤出错").All()
	require.Len(t, logged, 1)
	require.Contains(t, fmt.Sprint(logged[0].ContextMap()), "secret-payload")
}

// MySQL refuses text that is too long or not UTF-8. If the result could not be
// saved, the step would run again and again.
func TestOddErrorTextIsStored(t *testing.T) {
	flow := flowOf("f", func(context.Context, *Exec) error {
		return Manual(strings.Repeat("码", 81), "bad \xe5\xbc"+strings.Repeat("长", 600))
	})
	f := newRunnerFixture(t, flow)
	f.enqueue(flow, "E1", 1, "a")
	f.runner.runTasks(flow)
	task := loadTask(t, f.db, "E1")
	require.Equal(t, integrationModel.HubStatusManual, task.Status)
	log := loadLogs(t, f.db, task.ID)[0]
	for limit, texts := range map[int][]string{80: {task.LastErrorCode, log.ErrorCode}, 500: {task.LastErrorMessage, log.Message}} {
		for _, text := range texts {
			require.True(t, utf8.ValidString(text))
			require.LessOrEqual(t, utf8.RuneCountInString(text), limit)
			require.NotEmpty(t, text)
		}
	}
}

func TestPanicIsRecovered(t *testing.T) {
	flow := flowOf("f", func(_ context.Context, x *Exec) error {
		if x.BizKey == "E1" {
			panic("boom")
		}
		return nil
	})
	f := newRunnerFixture(t, flow)
	f.enqueue(flow, "E1", 1, "a")
	f.enqueue(flow, "E2", 1, "a")
	f.runner.runTasks(flow)
	require.Equal(t, "internal_error", loadTask(t, f.db, "E1").LastErrorCode)
	require.Equal(t, integrationModel.HubStatusSuccess, loadTask(t, f.db, "E2").Status)
}

func TestChangeDuringRunRunsAgain(t *testing.T) {
	var f *runnerFixture
	var flow Flow
	var got []string
	record := func(x *Exec) {
		var payload string
		require.NoError(t, x.Decode(&payload))
		got = append(got, payload)
	}
	flow = flowOf("f", func(_ context.Context, x *Exec) error {
		record(x)
		if len(got) == 1 {
			f.enqueue(flow, "E1", 2, "new")
		}
		return nil
	}, func(_ context.Context, x *Exec) error { record(x); return nil })
	f = newRunnerFixture(t, flow)
	f.enqueue(flow, "E1", 1, "old")
	f.runner.runTasks(flow)
	require.Equal(t, []string{"old", "old", "new", "new"}, got)
	task := loadTask(t, f.db, "E1")
	require.Equal(t, integrationModel.HubStatusSuccess, task.Status)
	require.EqualValues(t, 2, task.SourceVersion)
}

func TestStopReleasesTask(t *testing.T) {
	var f *runnerFixture
	flow := flowOf("f", okStep, func(ctx context.Context, _ *Exec) error {
		f.runner.Stop()
		<-ctx.Done()
		return classified(transport.ClassUnknown, 0, "request_canceled: x")
	})
	f = newRunnerFixture(t, flow)
	f.enqueue(flow, "E1", 1, "a")
	f.runner.runTasks(flow)
	task := loadTask(t, f.db, "E1")
	require.Equal(t, integrationModel.HubStatusPending, task.Status)
	require.Equal(t, "s2", task.Step)
	require.Zero(t, task.Attempts)
	require.Equal(t, []string{"s1:success", "s2:released"}, logResults(loadLogs(t, f.db, task.ID)))
}

func TestStopKeepsFinishedStep(t *testing.T) {
	var f *runnerFixture
	flow := flowOf("f", func(context.Context, *Exec) error { f.runner.Stop(); return nil }, okStep)
	f = newRunnerFixture(t, flow)
	f.enqueue(flow, "E1", 1, "a")
	f.runner.runTasks(flow)
	task := loadTask(t, f.db, "E1")
	require.Equal(t, integrationModel.HubStatusPending, task.Status)
	require.Equal(t, "s2", task.Step)
}

func TestDisabledBetweenStepsReleases(t *testing.T) {
	var f *runnerFixture
	second := 0
	flow := flowOf("f", func(context.Context, *Exec) error {
		f.setFlow("f", map[string]any{"enabled": false})
		return nil
	}, func(context.Context, *Exec) error { second++; return nil })
	f = newRunnerFixture(t, flow)
	f.enqueue(flow, "E1", 1, "a")
	f.runner.runTasks(flow)
	require.Zero(t, second)
	task := loadTask(t, f.db, "E1")
	require.Equal(t, integrationModel.HubStatusPending, task.Status)
	require.Equal(t, "s2", task.Step)
}

func TestStepTimeout(t *testing.T) {
	flow := flowOf("f", func(ctx context.Context, _ *Exec) error { <-ctx.Done(); return ctx.Err() })
	f := newRunnerFixture(t, flow)
	f.runner.limits.step = 50 * time.Millisecond
	f.enqueue(flow, "E1", 1, "a")
	f.runner.runTasks(flow)
	task := loadTask(t, f.db, "E1")
	require.Equal(t, integrationModel.HubStatusRetrying, task.Status)
	require.Equal(t, 1, task.Attempts)
}

func TestBatchLimitLeavesTheRest(t *testing.T) {
	var f *runnerFixture
	flow := flowOf("f", func(context.Context, *Exec) error { f.clock.Advance(6 * time.Minute); return nil })
	f = newRunnerFixture(t, flow)
	for _, key := range []string{"E1", "E2", "E3"} {
		f.enqueue(flow, key, 1, "a")
	}
	f.runner.runTasks(flow)
	require.Equal(t, integrationModel.HubStatusSuccess, loadTask(t, f.db, "E2").Status)
	require.Equal(t, integrationModel.HubStatusPending, loadTask(t, f.db, "E3").Status)
}

func TestUnreadablePayloadGoesManual(t *testing.T) {
	flow := flowOf("f", okStep)
	f := newRunnerFixture(t, flow)
	other := NewQueue(f.db, testCodec(t, strings.Repeat("x", 32)), f.clock.Now)
	_, err := other.Enqueue(flow, []Change{{"E1", 1, "a"}}, time.Time{})
	require.NoError(t, err)
	f.runner.runTasks(flow)
	task := loadTask(t, f.db, "E1")
	require.Equal(t, integrationModel.HubStatusManual, task.Status)
	require.Equal(t, "payload_unreadable", task.LastErrorCode)
}

func TestDecodeMismatchIsManual(t *testing.T) {
	flow := flowOf("f", func(_ context.Context, x *Exec) error { var n int; return x.Decode(&n) })
	f := newRunnerFixture(t, flow)
	f.enqueue(flow, "E1", 1, "secret-text")
	f.runner.runTasks(flow)
	task := loadTask(t, f.db, "E1")
	require.Equal(t, "payload_invalid", task.LastErrorCode)
	require.Equal(t, integrationModel.HubStatusManual, task.Status)
	require.NotContains(t, task.LastErrorMessage, "secret-text")
}

func TestLinksAreExact(t *testing.T) {
	flow := flowOf("f", func(_ context.Context, x *Exec) error {
		none, err := x.Link("e1", "SAL_SaleOrder")
		require.NoError(t, err)
		require.Nil(t, none)
		for _, id := range []string{"1", "2"} {
			require.NoError(t, x.SaveLink("E1", integrationModel.SystemTypeKingdee, "SAL_SaleOrder", kingdee.Ref{ID: id, Number: "N" + id}))
		}
		none, err = x.Link("e1", "SAL_SaleOrder")
		require.NoError(t, err)
		require.Nil(t, none)
		link, err := x.Link("E1", "SAL_SaleOrder")
		require.NoError(t, err)
		require.Equal(t, []string{"2", "N2"}, []string{link.TargetID, link.TargetNo})
		return nil
	})
	f := newRunnerFixture(t, flow)
	f.enqueue(flow, "E1", 3, "a")
	f.runner.runTasks(flow)
	task := loadTask(t, f.db, "E1")
	require.Equal(t, integrationModel.HubStatusSuccess, task.Status)
	var links []integrationModel.HubDocLink
	require.NoError(t, f.db.Find(&links).Error)
	require.Len(t, links, 1)
	require.Equal(t, task.ID, links[0].TaskID)
	require.EqualValues(t, 3, links[0].SourceVersion)
}

func TestMappingLookup(t *testing.T) {
	flow := flowOf("f", func(_ context.Context, x *Exec) error {
		code, err := x.Mapping(integrationModel.MappingTypeOrganization, "hr", "D-01", integrationModel.SystemTypeKingdee)
		require.NoError(t, err)
		require.Equal(t, "100", code)
		_, err = x.Mapping(integrationModel.MappingTypeOrganization, "hr", "D-07", integrationModel.SystemTypeKingdee)
		return err
	})
	f := newRunnerFixture(t, flow)
	require.NoError(t, f.db.Create(&integrationModel.KingdeeLingxingMapping{MappingType: integrationModel.MappingTypeOrganization, SourceSystem: "hr", SourceCode: "D-01", TargetSystem: integrationModel.SystemTypeKingdee, TargetCode: "100", ProfileID: integration.DefaultProfileID, IsActive: true}).Error)
	f.enqueue(flow, "E1", 1, "a")
	f.runner.runTasks(flow)
	task := loadTask(t, f.db, "E1")
	require.Equal(t, integrationModel.HubStatusManual, task.Status)
	require.Equal(t, "mapping_missing", task.LastErrorCode)
	require.Contains(t, task.LastErrorMessage, "D-07")
}

func TestKingdeeClientIsReused(t *testing.T) {
	var clients []*kingdee.HTTPClient
	flow := flowOf("f", func(_ context.Context, x *Exec) error {
		client, err := x.Kingdee()
		clients = append(clients, client)
		return err
	})
	f := newRunnerFixture(t, flow)
	run := func(key string) {
		f.enqueue(flow, key, 1, "a")
		f.runner.runTasks(flow)
	}
	run("E0")
	require.Equal(t, "connection", loadTask(t, f.db, "E0").LastErrorCode)
	require.NotNil(t, f.loadFlow("f").HoldUntil)

	secret, err := testCodec(t, testKey).Encrypt("secret-value")
	require.NoError(t, err)
	config := integrationModel.KingdeeLingxingConfig{Name: "k", SystemType: integrationModel.SystemTypeKingdee, BaseURL: "https://example.test/K3Cloud", AccountID: "acct", AppKey: "app", AppSecretEncrypted: secret, UsernameEncrypted: secret, IsActive: true, IsDefault: true}
	require.NoError(t, f.db.Create(&config).Error)
	f.setFlow("f", map[string]any{"hold_until": nil})
	clients = nil
	f.runner.runTasks(flow)
	run("E1")
	require.Len(t, clients, 2)
	require.NotNil(t, clients[0])
	require.Same(t, clients[0], clients[1])
	require.NoError(t, f.db.Model(&config).Updates(map[string]any{"account_id": "other", "updated_at": time.Now().Add(time.Second)}).Error)
	run("E2")
	require.NotSame(t, clients[0], clients[2])
}

// Both ways to the client share its token and its one-request-at-a-time rule.
func TestFlowsShareOneFeishuClient(t *testing.T) {
	var fromStep *feishu.HTTPClient
	flow := flowOf("f", func(_ context.Context, x *Exec) (err error) {
		fromStep, err = x.Feishu()
		return err
	})
	f := newRunnerFixture(t, flow)
	poll := &PollRun{flow: flow, queue: f.queue, connections: f.runner.connections}
	_, err := poll.Feishu()
	require.Equal(t, transport.ClassConnection, transport.ClassOf(err))

	secret, err := testCodec(t, testKey).Encrypt("secret-value")
	require.NoError(t, err)
	config := integrationModel.KingdeeLingxingConfig{Name: "f", SystemType: integrationModel.SystemTypeFeishu, BaseURL: "https://example.test", AppKey: "app", AppSecretEncrypted: secret, IsActive: true, IsDefault: true}
	require.NoError(t, f.db.Create(&config).Error)
	first, err := poll.Feishu()
	require.NoError(t, err)
	f.enqueue(flow, "E1", 1, "a")
	f.runner.runTasks(flow)
	require.NotNil(t, first)
	require.Same(t, first, fromStep)

	require.NoError(t, f.db.Model(&config).Updates(map[string]any{"app_key": "other", "updated_at": time.Now().Add(time.Second)}).Error)
	second, err := poll.Feishu()
	require.NoError(t, err)
	require.NotSame(t, first, second)
}

func TestFlowsReachTheirOwnTables(t *testing.T) {
	var fromStep *gorm.DB
	flow := flowOf("f", func(_ context.Context, x *Exec) error { fromStep = x.DB(); return nil })
	f := newRunnerFixture(t, flow)
	f.enqueue(flow, "E1", 1, "a")
	f.runner.runTasks(flow)
	require.Same(t, f.db, fromStep)
	require.Same(t, f.db, (&PollRun{queue: f.queue}).DB())
}

func TestNoteIsShownInTheTaskLog(t *testing.T) {
	flow := flowOf("f",
		func(_ context.Context, x *Exec) error { x.Note("没有生成单据"); return nil },
		okStep,
		func(_ context.Context, x *Exec) error { x.Note("忽略"); return Manual("m", "请处理") })
	f := newRunnerFixture(t, flow)
	f.enqueue(flow, "E1", 1, "a")
	f.runner.runTasks(flow)
	var messages []string
	for _, log := range loadLogs(t, f.db, loadTask(t, f.db, "E1").ID) {
		messages = append(messages, log.Message)
	}
	require.Equal(t, []string{"没有生成单据", "", "请处理"}, messages)
}

func TestWaitDoesNotCountAsFailure(t *testing.T) {
	flow := flowOf("f", func(context.Context, *Exec) error { return Wait("上级部门 D1 还没有同步") })
	f := newRunnerFixture(t, flow)
	f.enqueue(flow, "E1", 1, "a")
	for range 7 {
		f.runner.runTasks(flow)
		task := loadTask(t, f.db, "E1")
		require.Equal(t, integrationModel.HubStatusRetrying, task.Status)
		require.Zero(t, task.Attempts)
		require.Equal(t, "waiting", task.LastErrorCode)
		require.Equal(t, "上级部门 D1 还没有同步", task.LastErrorMessage)
		require.Equal(t, f.clock.Now().Add(10*time.Minute), task.NextRunAt.UTC())
		require.Equal(t, testStart, task.WaitingSince.UTC())
		require.Equal(t, []string{"s1:waiting"}, logResults(loadLogs(t, f.db, task.ID)))
		f.clock.Advance(10 * time.Minute)
	}
}

func TestWaitLogsANewReason(t *testing.T) {
	reasons, i := []string{"A", "A", "B"}, 0
	flow := flowOf("f", func(context.Context, *Exec) error { i++; return Wait(reasons[i-1]) })
	f := newRunnerFixture(t, flow)
	f.enqueue(flow, "E1", 1, "a")
	for range reasons {
		f.runner.runTasks(flow)
		f.clock.Advance(10 * time.Minute)
	}
	task := loadTask(t, f.db, "E1")
	require.Equal(t, testStart, task.WaitingSince.UTC())
	logs := loadLogs(t, f.db, task.ID)
	require.Len(t, logs, 2)
	require.Equal(t, []string{"A", "B"}, []string{logs[0].Message, logs[1].Message})
}

func TestWaitEnds(t *testing.T) {
	i := 0
	flow := flowOf("f", func(context.Context, *Exec) error {
		if i++; i == 1 {
			return fmt.Errorf("step: %w", Wait("A"))
		}
		return nil
	}, okStep)
	f := newRunnerFixture(t, flow)
	f.enqueue(flow, "E1", 1, "a")
	f.runner.runTasks(flow)
	f.clock.Advance(10 * time.Minute)
	f.runner.runTasks(flow)
	task := loadTask(t, f.db, "E1")
	require.Equal(t, integrationModel.HubStatusSuccess, task.Status)
	require.Nil(t, task.WaitingSince)
	require.Empty(t, task.LastErrorCode)
	require.Equal(t, []string{"s1:waiting", "s1:success", "s2:success"}, logResults(loadLogs(t, f.db, task.ID)))
}

// Each step has its own wait: the time of the first step must not count for
// the second.
func TestWaitStartsAgainInTheNextStep(t *testing.T) {
	i := 0
	flow := flowOf("f", func(context.Context, *Exec) error {
		if i++; i == 1 {
			return Wait("A")
		}
		return nil
	}, func(context.Context, *Exec) error { return Wait("A") })
	f := newRunnerFixture(t, flow)
	f.enqueue(flow, "E1", 1, "a")
	f.runner.runTasks(flow)
	f.clock.Advance(10 * time.Minute)
	f.runner.runTasks(flow)
	task := loadTask(t, f.db, "E1")
	require.Equal(t, testStart.Add(10*time.Minute), task.WaitingSince.UTC())
	require.Equal(t, []string{"s1:waiting", "s1:success", "s2:waiting"}, logResults(loadLogs(t, f.db, task.ID)))
}

// Getting as far as waiting means that the calls before it worked. Without this,
// failures that are days apart would add up and hand the task to a person.
func TestWaitForgetsEarlierFailures(t *testing.T) {
	i := 0
	flow := flowOf("f", func(context.Context, *Exec) error {
		if i++; i == 3 {
			return Wait("A")
		}
		return classified(transport.ClassTransient, 0, "network_error: x")
	})
	f := newRunnerFixture(t, flow)
	f.enqueue(flow, "E1", 1, "a")
	for range 4 {
		f.runner.runTasks(flow)
		f.clock.Advance(time.Hour)
	}
	task := loadTask(t, f.db, "E1")
	require.Equal(t, 4, i)
	require.Equal(t, 1, task.Attempts)
	require.Equal(t, testStart.Add(2*time.Hour), task.WaitingSince.UTC(), "a failed look does not end the wait")
	require.Equal(t, "transient", task.LastErrorCode)
}

func TestWaitSurvivesAnInterruption(t *testing.T) {
	i := 0
	var f *runnerFixture
	flow := flowOf("f", func(ctx context.Context, _ *Exec) error {
		if i++; i == 1 {
			return Wait("A")
		}
		f.runner.Stop()
		return ctx.Err()
	})
	f = newRunnerFixture(t, flow)
	f.enqueue(flow, "E1", 1, "a")
	f.runner.runTasks(flow)
	f.clock.Advance(10 * time.Minute)
	f.runner.runTasks(flow)
	task := loadTask(t, f.db, "E1")
	require.Equal(t, integrationModel.HubStatusPending, task.Status)
	require.Equal(t, testStart, task.WaitingSince.UTC())
}

func TestWaitSurvivesOutages(t *testing.T) {
	i := 0
	flow := flowOf("f", func(context.Context, *Exec) error {
		switch i++; i % 5 {
		case 2, 3:
			return classified(transport.ClassTransient, 0, "network_error: x")
		case 4:
			return classified(transport.ClassConnection, 0, "auth_failed: x")
		}
		return Wait("A")
	})
	f := newRunnerFixture(t, flow)
	f.enqueue(flow, "E1", 1, "a")
	for range 40 {
		f.runner.runTasks(flow)
		task := loadTask(t, f.db, "E1")
		require.NotEqual(t, integrationModel.HubStatusManual, task.Status)
		require.Equal(t, testStart, task.WaitingSince.UTC())
		f.clock.Advance(time.Hour)
	}
	require.Equal(t, 40, i)
}

func TestManualEndsTheWait(t *testing.T) {
	i := 0
	flow := flowOf("f", func(context.Context, *Exec) error {
		if i++; i == 1 {
			return Wait("A")
		}
		return Manual("x", "y")
	})
	f := newRunnerFixture(t, flow)
	f.enqueue(flow, "E1", 1, "a")
	f.runner.runTasks(flow)
	f.clock.Advance(time.Hour)
	f.runner.runTasks(flow)
	require.Nil(t, loadTask(t, f.db, "E1").WaitingSince)
}

func TestFirstMapping(t *testing.T) {
	var step func(x *Exec) error
	flow := flowOf("f", func(_ context.Context, x *Exec) error { return step(x) })
	f := newRunnerFixture(t, flow)
	for source, target := range map[string]string{"ROOT": "100", "SZ": "200"} {
		require.NoError(t, f.db.Create(&integrationModel.KingdeeLingxingMapping{
			MappingType: integrationModel.MappingTypeOrganization, SourceSystem: integrationModel.SystemTypeBeisen, SourceCode: source,
			TargetSystem: integrationModel.SystemTypeKingdee, TargetCode: target, ProfileID: integration.DefaultProfileID, IsActive: true,
		}).Error)
	}
	first := func(x *Exec, codes ...string) (string, error) {
		return x.FirstMapping(integrationModel.MappingTypeOrganization, integrationModel.SystemTypeBeisen, codes, integrationModel.SystemTypeKingdee)
	}
	step = func(x *Exec) error {
		for want, codes := range map[string][]string{"200": {"SZ", "ROOT"}, "100": {"GZ", "ROOT"}} {
			code, err := first(x, codes...)
			require.NoError(t, err)
			require.Equal(t, want, code)
		}
		_, err := first(x)
		require.ErrorContains(t, err, "mapping_missing")
		_, err = first(x, "GZ", "BJ")
		return err
	}
	f.enqueue(flow, "E1", 1, "a")
	f.runner.runTasks(flow)
	task := loadTask(t, f.db, "E1")
	require.Equal(t, integrationModel.HubStatusManual, task.Status)
	require.Equal(t, "mapping_missing", task.LastErrorCode)
	require.Contains(t, task.LastErrorMessage, "GZ")

	require.NoError(t, f.db.Migrator().DropTable(&integrationModel.KingdeeLingxingMapping{}))
	step = func(x *Exec) error {
		_, err := first(x, "SZ")
		require.Error(t, err)
		require.NotContains(t, err.Error(), "mapping_missing", "a database error is not a missing mapping")
		return nil
	}
	f.enqueue(flow, "E2", 1, "a")
	f.runner.runTasks(flow)
	require.Equal(t, integrationModel.HubStatusSuccess, loadTask(t, f.db, "E2").Status)
}

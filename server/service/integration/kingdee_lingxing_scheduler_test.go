package integration

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	integrationModel "github.com/flipped-aurora/gin-vue-admin/server/model/integration"
	integrationReq "github.com/flipped-aurora/gin-vue-admin/server/model/integration/request"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"
	"gorm.io/gorm"
)

type runResult struct {
	run integrationModel.KingdeeLingxingRunLog
	err error
}

type fakeScheduleRunner struct {
	mu         sync.Mutex
	runs       []ManualSyncInput
	retries    []integrationReq.RetrySyncReq
	results    map[string]runResult
	retryRuns  []integrationModel.KingdeeLingxingRunLog
	retryErr   error
	block      bool
	blockedCtx context.Context
	started    chan struct{}
}

func (f *fakeScheduleRunner) Run(ctx context.Context, in ManualSyncInput) (integrationModel.KingdeeLingxingRunLog, error) {
	f.mu.Lock()
	f.runs = append(f.runs, in)
	result := f.results[in.SyncType]
	block := f.block
	if block {
		f.blockedCtx = ctx
	}
	f.mu.Unlock()
	if block {
		close(f.started)
		<-ctx.Done()
		return integrationModel.KingdeeLingxingRunLog{}, ctx.Err()
	}
	return result.run, result.err
}

func (f *fakeScheduleRunner) Retry(ctx context.Context, req integrationReq.RetrySyncReq, now time.Time) ([]integrationModel.KingdeeLingxingRunLog, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.retries = append(f.retries, req)
	return f.retryRuns, f.retryErr
}

type schedulerFixture struct {
	db        *gorm.DB
	schedules *KingdeeLingxingScheduleService
	scheduler *KingdeeLingxingScheduler
	runner    *fakeScheduleRunner
	logs      *observer.ObservedLogs
	providErr error
}

func newSchedulerFixture(t *testing.T) *schedulerFixture {
	t.Helper()
	f := &schedulerFixture{runner: &fakeScheduleRunner{results: map[string]runResult{}}}
	f.db = newIntegrationTestDB(t)
	migrateIntegrationModels(t, f.db)
	f.schedules = NewKingdeeLingxingScheduleService(f.db)
	core, logs := observer.New(zapcore.InfoLevel)
	f.logs = logs
	f.scheduler = NewKingdeeLingxingScheduler(f.db, func() (ScheduleRunner, error) {
		if f.providErr != nil {
			return nil, f.providErr
		}
		return f.runner, nil
	}, zap.New(core))
	t.Cleanup(f.scheduler.Stop)
	return f
}

func (f *schedulerFixture) enable(t *testing.T, scheduleType string, interval int, at time.Time) {
	t.Helper()
	_, err := f.schedules.Update(UpdateScheduleInput{ScheduleType: scheduleType, Enabled: true, IntervalMinutes: interval}, at)
	require.NoError(t, err)
}

func (f *schedulerFixture) tick(now time.Time) int {
	n := f.scheduler.Tick(now)
	f.scheduler.Wait()
	return n
}

func TestTickRunsOnlyDueSchedules(t *testing.T) {
	f := newSchedulerFixture(t)
	f.enable(t, integrationModel.SyncTypeSalesOrderLingxingToKingdee, 10, scheduleTestNow)
	f.enable(t, integrationModel.SyncTypeWarehouseKingdeeToLingxing, 30, scheduleTestNow.Add(time.Hour))
	require.NoError(t, f.db.Model(&integrationModel.KingdeeLingxingSchedule{}).Where("schedule_type = ?", integrationModel.SyncTypeWarehouseKingdeeToLingxing).Update("next_run_at", scheduleTestNow.Add(time.Hour)).Error)
	f.runner.results[integrationModel.SyncTypeSalesOrderLingxingToKingdee] = runResult{run: integrationModel.KingdeeLingxingRunLog{RunID: "run-1", Status: integrationModel.RunStatusSuccess}}

	require.Equal(t, 1, f.tick(scheduleTestNow))
	require.Len(t, f.runner.runs, 1)
	require.Equal(t, integrationModel.SyncTypeSalesOrderLingxingToKingdee, f.runner.runs[0].SyncType)
	require.Equal(t, integrationModel.TriggerTypeScheduled, f.runner.runs[0].TriggerType)
	require.Empty(t, f.runner.retries)
}

func TestTickMapsRunOutcomes(t *testing.T) {
	failure := errors.New("boom")
	cases := []struct {
		name    string
		result  runResult
		status  string
		runID   string
		message string
	}{
		{"success", runResult{run: integrationModel.KingdeeLingxingRunLog{RunID: "run-ok", Status: integrationModel.RunStatusSuccess, TotalCount: 3, SuccessCount: 3}}, integrationModel.ScheduleStatusSuccess, "run-ok", ""},
		{"partial", runResult{run: integrationModel.KingdeeLingxingRunLog{RunID: "run-part", Status: integrationModel.RunStatusPartialFailed}}, integrationModel.ScheduleStatusPartial, "run-part", ""},
		{"failed", runResult{run: integrationModel.KingdeeLingxingRunLog{RunID: "run-bad", Status: integrationModel.RunStatusFailed}, err: failure}, integrationModel.ScheduleStatusFailed, "run-bad", SyncErrorMessage(failure)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newSchedulerFixture(t)
			typ := integrationModel.SyncTypeMaterialKingdeeToLingxing
			f.enable(t, typ, 60, scheduleTestNow)
			f.runner.results[typ] = tc.result

			require.Equal(t, 1, f.tick(scheduleTestNow))
			row := scheduleByType(t, f.db, typ)
			require.Equal(t, tc.status, row.LastStatus)
			require.Equal(t, tc.runID, row.LastRunID)
			if tc.message != "" {
				require.Equal(t, tc.message, row.LastMessage)
			}
			requireSameTime(t, scheduleTestNow, row.LastRunAt)
		})
	}
}

func TestTickRecordsSkippedRunningWhenLocked(t *testing.T) {
	f := newSchedulerFixture(t)
	typ := integrationModel.SyncTypeWarehouseKingdeeToLingxing
	f.enable(t, typ, 30, scheduleTestNow)
	f.runner.results[typ] = runResult{err: ErrSyncAlreadyRunning}

	require.Equal(t, 1, f.tick(scheduleTestNow))
	row := scheduleByType(t, f.db, typ)
	require.Equal(t, integrationModel.ScheduleStatusSkippedRunning, row.LastStatus)
	requireSameTime(t, scheduleTestNow.Add(30*time.Minute), row.NextRunAt)
}

func TestTickRetryUsesDueRetry(t *testing.T) {
	f := newSchedulerFixture(t)
	typ := integrationModel.ScheduleTypeRetry
	f.enable(t, typ, 5, scheduleTestNow)
	f.runner.retryErr = ErrNothingToRetry

	require.Equal(t, 1, f.tick(scheduleTestNow))
	require.Equal(t, []integrationReq.RetrySyncReq{{}}, f.runner.retries)
	require.Empty(t, f.runner.runs)
	require.Equal(t, integrationModel.ScheduleStatusNothingToRetry, scheduleByType(t, f.db, typ).LastStatus)

	f.runner.retryErr = nil
	f.runner.retryRuns = []integrationModel.KingdeeLingxingRunLog{
		{RunID: "r1", Status: integrationModel.RunStatusSuccess},
		{RunID: "r2", Status: integrationModel.RunStatusPartialFailed},
	}
	require.Equal(t, 1, f.tick(scheduleTestNow.Add(5*time.Minute)))
	row := scheduleByType(t, f.db, typ)
	require.Equal(t, integrationModel.ScheduleStatusPartial, row.LastStatus)
	require.Equal(t, "", row.LastRunID)
	require.Equal(t, "重试 2 批", row.LastMessage)
}

func TestTickWarnsOncePerNotConfiguredStreak(t *testing.T) {
	f := newSchedulerFixture(t)
	typ := integrationModel.SyncTypeSalesOrderLingxingToKingdee
	f.enable(t, typ, 10, scheduleTestNow)
	f.providErr = errors.New("INTEGRATION_SECRET_KEY is required for integration configuration")
	warnings := func() int {
		return f.logs.FilterLevelExact(zapcore.WarnLevel).Len()
	}

	now := scheduleTestNow
	for i := 0; i < 3; i++ {
		require.Equal(t, 1, f.tick(now))
		require.Equal(t, integrationModel.ScheduleStatusSkippedNotConfigured, scheduleByType(t, f.db, typ).LastStatus)
		now = now.Add(10 * time.Minute)
	}
	require.Equal(t, 1, warnings())
	var runLogs int64
	require.NoError(t, f.db.Model(&integrationModel.KingdeeLingxingRunLog{}).Count(&runLogs).Error)
	require.Zero(t, runLogs)

	f.providErr = nil
	f.runner.results[typ] = runResult{run: integrationModel.KingdeeLingxingRunLog{RunID: "run-1", Status: integrationModel.RunStatusSuccess}}
	require.Equal(t, 1, f.tick(now))
	require.Equal(t, integrationModel.ScheduleStatusSuccess, scheduleByType(t, f.db, typ).LastStatus)

	f.runner.results[typ] = runResult{err: ErrRuntimeNotConfigured}
	require.Equal(t, 1, f.tick(now.Add(10*time.Minute)))
	require.Equal(t, integrationModel.ScheduleStatusSkippedNotConfigured, scheduleByType(t, f.db, typ).LastStatus)
	require.Equal(t, 2, warnings())
}

func TestTickWithoutScheduleTableDoesNotPanic(t *testing.T) {
	db := newIntegrationTestDB(t)
	core, logs := observer.New(zapcore.InfoLevel)
	scheduler := NewKingdeeLingxingScheduler(db, func() (ScheduleRunner, error) { return &fakeScheduleRunner{}, nil }, zap.New(core))
	defer scheduler.Stop()

	require.Equal(t, 0, scheduler.Tick(scheduleTestNow))
	require.Equal(t, 1, logs.FilterLevelExact(zapcore.ErrorLevel).Len())
}

func TestStopPreventsDispatchAndCancelsRuns(t *testing.T) {
	f := newSchedulerFixture(t)
	typ := integrationModel.SyncTypeWarehouseKingdeeToLingxing
	f.enable(t, typ, 30, scheduleTestNow)
	f.runner.block = true
	f.runner.started = make(chan struct{})

	require.Equal(t, 1, f.scheduler.Tick(scheduleTestNow))
	<-f.runner.started
	f.scheduler.Stop()
	f.scheduler.Wait()
	require.Error(t, f.runner.blockedCtx.Err())

	f.enable(t, integrationModel.SyncTypeMaterialKingdeeToLingxing, 60, scheduleTestNow)
	require.Equal(t, 0, f.scheduler.Tick(scheduleTestNow.Add(time.Hour)))
}

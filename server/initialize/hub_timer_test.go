package initialize

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	integrationModel "github.com/flipped-aurora/gin-vue-admin/server/model/integration"
	integrationService "github.com/flipped-aurora/gin-vue-admin/server/service/integration"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/hub"
	"github.com/glebarez/sqlite"
	"github.com/robfig/cron/v3"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// useHubFlow replaces the flow list with one flow that polls a single task,
// and returns a database in which that flow is on.
func useHubFlow(t *testing.T, step func(context.Context, *hub.Exec) error) *gorm.DB {
	t.Helper()
	t.Setenv("INTEGRATION_SECRET_KEY", "0123456789abcdef0123456789abcdef")
	previousDB, previousLog, previousFlows, previousWait := global.GVA_DB, global.GVA_LOG, hubFlows, integrationShutdownWait
	global.GVA_DB, global.GVA_LOG = nil, zap.NewNop()
	t.Cleanup(func() {
		StopTimers()
		global.GVA_DB, global.GVA_LOG, hubFlows, integrationShutdownWait = previousDB, previousLog, previousFlows, previousWait
	})
	flows := []hub.Flow{{
		Name: "f", Title: "f", Interval: 5 * time.Minute,
		Poll: func(_ context.Context, p *hub.PollRun) error {
			return p.Emit([]hub.Change{{BizKey: "E1", Version: 1, Payload: "a"}}, time.Time{})
		},
		Steps: []hub.Step{{Name: "one", Title: "one", Run: step}},
	}}
	hubFlows = func() []hub.Flow { return flows }

	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "hub.db")+"?_txlock=immediate&_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	require.NoError(t, err)
	t.Cleanup(func() {
		sqlDB, err := db.DB()
		require.NoError(t, err)
		require.NoError(t, sqlDB.Close())
	})
	require.NoError(t, db.AutoMigrate(&integrationModel.HubFlow{}, &integrationModel.HubTask{}, &integrationModel.HubTaskLog{}, &integrationModel.KingdeeLingxingSchedule{}))
	_, err = hub.UpdateFlow(db, flows, hub.FlowSettings{Flow: "f", Enabled: true, IntervalMinutes: 5}, time.Now())
	require.NoError(t, err)
	return db
}

func waitFor(t *testing.T, signal <-chan struct{}) {
	t.Helper()
	select {
	case <-signal:
	case <-time.After(10 * time.Second):
		t.Fatal("timed out")
	}
}

func TestHubTimerRegistersBeforeDatabaseExists(t *testing.T) {
	ran := make(chan struct{})
	db := useHubFlow(t, func(context.Context, *hub.Exec) error { close(ran); return nil })
	registerHub([]cron.Option{cron.WithSeconds()})
	_, registered := global.GVA_Timer.FindCron(hubCron)
	require.True(t, registered)
	require.Zero(t, hubTick(time.Now()))
	global.GVA_DB = db
	require.Equal(t, 1, hubTick(time.Now()))
	waitFor(t, ran)
}

func TestHubTimerRegistersOnce(t *testing.T) {
	started, stopped := make(chan struct{}), make(chan struct{})
	db := useHubFlow(t, func(ctx context.Context, _ *hub.Exec) error {
		close(started)
		<-ctx.Done()
		close(stopped)
		return ctx.Err()
	})
	option := []cron.Option{cron.WithSeconds()}
	registerHub(option)
	global.GVA_DB = db
	require.Equal(t, 1, hubTick(time.Now()))
	waitFor(t, started)
	registerHub(option)
	waitFor(t, stopped)
	_, registered := global.GVA_Timer.FindTask(hubCron, "集成平台流程派发")
	require.True(t, registered)
}

func TestStopTimersWaitsForHub(t *testing.T) {
	started := make(chan struct{})
	db := useHubFlow(t, func(ctx context.Context, _ *hub.Exec) error {
		close(started)
		<-ctx.Done()
		time.Sleep(100 * time.Millisecond)
		return ctx.Err()
	})
	global.GVA_DB = db
	require.Equal(t, 1, hubTick(time.Now()))
	waitFor(t, started)
	StopTimers()
	var task integrationModel.HubTask
	require.NoError(t, db.First(&task).Error)
	require.Equal(t, integrationModel.HubStatusPending, task.Status)
	require.Zero(t, task.Attempts)
}

func TestStopTimersSharesOneLimit(t *testing.T) {
	started, release := make(chan struct{}), make(chan struct{})
	db := useHubFlow(t, func(context.Context, *hub.Exec) error { close(started); <-release; return nil })
	integrationShutdownWait = 500 * time.Millisecond
	global.GVA_DB = db
	runner := hub.NewRunner(db, hubFlows(), zap.NewNop())
	hubRunner, hubRunnerDB = runner, db
	require.Equal(t, 1, hubTick(time.Now()))
	waitFor(t, started)

	now := time.Now()
	require.NoError(t, db.Create(&integrationModel.KingdeeLingxingSchedule{ScheduleType: integrationModel.ScheduleTypeRetry, Enabled: true, IntervalMinutes: 5, NextRunAt: &now}).Error)
	syncing := make(chan struct{})
	scheduler := integrationService.NewKingdeeLingxingScheduler(db, func() (integrationService.ScheduleRunner, error) {
		close(syncing)
		<-release
		return nil, integrationService.ErrRuntimeNotConfigured
	}, zap.NewNop())
	integrationScheduler, integrationSchedulerDB = scheduler, db
	require.Equal(t, 1, integrationTick(now.Add(time.Second)))
	waitFor(t, syncing)

	begin := time.Now()
	StopTimers()
	took := time.Since(begin)
	close(release)
	runner.Wait()
	scheduler.Wait()
	require.GreaterOrEqual(t, took, 500*time.Millisecond)
	require.Less(t, took, 900*time.Millisecond)
}

package initialize

import (
	"testing"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	integrationModel "github.com/flipped-aurora/gin-vue-admin/server/model/integration"
	"github.com/glebarez/sqlite"
	"github.com/robfig/cron/v3"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// A first start through the web DB-init page sets GVA_DB after Timer() ran and
// never calls Timer() again, so the tick must be registered without a database
// and pick it up once it exists.
func TestIntegrationSchedulerRegistersBeforeDatabaseExists(t *testing.T) {
	previousDB, previousLog := global.GVA_DB, global.GVA_LOG
	global.GVA_DB, global.GVA_LOG = nil, zap.NewNop()
	t.Cleanup(func() {
		StopTimers()
		global.GVA_DB, global.GVA_LOG = previousDB, previousLog
	})

	registerIntegrationScheduler([]cron.Option{cron.WithSeconds()})
	_, registered := global.GVA_Timer.FindCron(integrationSchedulerCron)
	require.True(t, registered)
	require.Equal(t, 0, integrationTick(time.Now()))

	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&integrationModel.KingdeeLingxingSchedule{}))
	now := time.Now()
	require.NoError(t, db.Create(&integrationModel.KingdeeLingxingSchedule{ScheduleType: integrationModel.ScheduleTypeRetry, Enabled: true, IntervalMinutes: 5, NextRunAt: &now}).Error)
	global.GVA_DB = db

	require.Equal(t, 1, integrationTick(now.Add(time.Second)))
}

func TestBlogProjectSyncRegistersOnceAndSkipsWithoutDatabase(t *testing.T) {
	previousDB, previousLog := global.GVA_DB, global.GVA_LOG
	global.GVA_DB, global.GVA_LOG = nil, zap.NewNop()
	t.Cleanup(func() {
		StopTimers()
		global.GVA_DB, global.GVA_LOG = previousDB, previousLog
	})

	registerBlogProjectSync([]cron.Option{cron.WithSeconds()})
	registerBlogProjectSync([]cron.Option{cron.WithSeconds()})
	_, registered := global.GVA_Timer.FindCron(blogProjectSyncCron)
	require.True(t, registered)
	_, found := global.GVA_Timer.FindTask(blogProjectSyncCron, "同步博客开源项目 GitHub 数据")
	require.True(t, found)
	require.NotPanics(t, blogProjectSyncTick)
}

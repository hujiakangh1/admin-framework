package initialize

import (
	"sync"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/flows"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/hub"
	"github.com/robfig/cron/v3"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

// hubCron owns the one-minute tick of the integration hub.
const hubCron = "IntegrationHub"

var (
	hubFlows = flows.All // replaced in tests

	hubMu       sync.Mutex
	hubRunner   *hub.Runner
	hubRunnerDB *gorm.DB
)

// registerHub (re)registers the tick. Like registerIntegrationScheduler it
// needs no database yet and never leaves two ticks running.
func registerHub(option []cron.Option) {
	if runner := takeHubRunner(); runner != nil {
		runner.Stop()
	}
	global.GVA_Timer.Clear(hubCron)
	_, err := global.GVA_Timer.AddTaskByFunc(hubCron, "0 * * * * *", func() {
		hubTick(time.Now())
	}, "集成平台流程派发", option...)
	if err != nil {
		global.GVA_LOG.Error("注册集成平台流程任务失败", zap.Error(err))
	}
}

// takeHubRunner removes the current runner, so that the caller can stop it.
func takeHubRunner() *hub.Runner {
	hubMu.Lock()
	defer hubMu.Unlock()
	runner := hubRunner
	hubRunner, hubRunnerDB = nil, nil
	return runner
}

// hubTick starts the due flows with a runner bound to the current database,
// replacing it when GVA_DB has changed. It returns how many started.
func hubTick(now time.Time) int {
	db := global.GVA_DB
	if db == nil {
		return 0
	}
	hubMu.Lock()
	if hubRunner == nil || hubRunnerDB != db {
		if hubRunner != nil {
			hubRunner.Stop()
		}
		hubRunner, hubRunnerDB = hub.NewRunner(db, hubFlows(), global.GVA_LOG), db
	}
	runner := hubRunner
	hubMu.Unlock()
	return runner.Tick(now)
}

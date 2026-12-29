package initialize

import (
	"context"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/flows"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/reconcile"
	"github.com/robfig/cron/v3"
	"go.uber.org/zap"
)

// reconcileCron looks every minute whether the daily comparison is due.
const reconcileCron = "IntegrationReconcile"

var reconcileChecks = flows.Checks // replaced in tests

func registerReconcile(option []cron.Option) {
	global.GVA_Timer.Clear(reconcileCron)
	_, err := global.GVA_Timer.AddTaskByFunc(reconcileCron, "15 * * * * *", func() {
		reconcileTick(time.Now())
	}, "集成平台每日对账", option...)
	if err != nil {
		global.GVA_LOG.Error("注册每日对账任务失败", zap.Error(err))
	}
}

// reconcileTick can take minutes. The next ticks see that it is running. It
// only reads the other systems, so a shutdown need not wait for it.
func reconcileTick(now time.Time) {
	db := global.GVA_DB
	if db == nil {
		return
	}
	if _, err := reconcile.NewService(db, reconcileChecks(), global.GVA_LOG).Tick(context.Background(), now); err != nil {
		global.GVA_LOG.Error("每日对账没有完成", zap.Error(err))
	}
}

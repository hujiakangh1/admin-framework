package initialize

import (
	"context"
	"net/http"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/notify"
	"github.com/robfig/cron/v3"
	"go.uber.org/zap"
)

// hubAlertCron looks for problems to report. It is apart from hubCron, so that
// a slow Feishu never delays the flows.
const hubAlertCron = "IntegrationHubAlerts"

// It runs in the middle of the minute, when short rounds have finished, and
// away from the full hour, when Feishu limits robots most.
const hubAlertSpec = "30 * * * * *"

const hubAlertTimeout = 50 * time.Second

var hubAlertClient *http.Client // replaced in tests

func registerHubAlerts(option []cron.Option) {
	global.GVA_Timer.Clear(hubAlertCron)
	_, err := global.GVA_Timer.AddTaskByFunc(hubAlertCron, hubAlertSpec, func() {
		hubAlertTick(time.Now())
	}, "集成平台异常提醒", option...)
	if err != nil {
		global.GVA_LOG.Error("注册集成平台异常提醒任务失败", zap.Error(err))
	}
}

func hubAlertTick(now time.Time) {
	db := global.GVA_DB
	if db == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), hubAlertTimeout)
	defer cancel()
	if err := notify.NewService(db, hubAlertClient).Check(ctx, hubFlows(), now); err != nil {
		global.GVA_LOG.Error("集成平台异常提醒没有发出", zap.Error(err))
	}
}

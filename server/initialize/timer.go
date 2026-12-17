package initialize

import (
	"fmt"
	"sync"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	fileService "github.com/flipped-aurora/gin-vue-admin/server/service/example"
	integrationService "github.com/flipped-aurora/gin-vue-admin/server/service/integration"
	"github.com/flipped-aurora/gin-vue-admin/server/task"
	"github.com/robfig/cron/v3"
	"go.uber.org/zap"
)

func Timer() {
	go func() {
		var option []cron.Option
		option = append(option, cron.WithSeconds())

		_, err := global.GVA_Timer.AddTaskByFunc("ClearDB", "@daily", func() {
			err := task.ClearTable(global.GVA_DB)
			if err != nil {
				fmt.Println("timer error:", err)
			}
		}, "定时清理数据库【日志，黑名单】内容", option...)
		if err != nil {
			fmt.Println("add timer error:", err)
		}
		_, err = global.GVA_Timer.AddTaskByFunc("ManagedAttachmentCleanup", "0 15 * * * *", func() {
			if global.GVA_DB == nil {
				return
			}
			if err := fileService.FileUploadAndDownloadServiceApp.CleanupExpiredFiles(time.Now()); err != nil {
				global.GVA_LOG.Error("附件清理失败", zap.Error(err))
			}
			if err := fileService.FileUploadAndDownloadServiceApp.CleanupExpiredChunks(time.Now()); err != nil {
				global.GVA_LOG.Error("过期分片清理失败", zap.Error(err))
			}
		}, "清理过期临时附件并重试删除", option...)
		if err != nil {
			global.GVA_LOG.Error("注册附件清理任务失败", zap.Error(err))
		}

		registerIntegrationScheduler(option)
	}()
}

// integrationSchedulerCron owns the one-minute tick that dispatches automatic
// Kingdee/Lingxing syncs; the plans themselves live in kdlx_schedules.
const integrationSchedulerCron = "KingdeeLingxingScheduler"

// integrationShutdownWait lets canceled runs record their results before exit.
const integrationShutdownWait = 10 * time.Second

var (
	integrationSchedulerMu sync.Mutex
	integrationScheduler   *integrationService.KingdeeLingxingScheduler
)

// registerIntegrationScheduler replaces any earlier scheduler, so Reload()
// calling Timer() again never leaves two ticks running.
func registerIntegrationScheduler(option []cron.Option) {
	integrationSchedulerMu.Lock()
	defer integrationSchedulerMu.Unlock()
	if integrationScheduler != nil {
		integrationScheduler.Stop()
		integrationScheduler = nil
	}
	global.GVA_Timer.Clear(integrationSchedulerCron)
	db := global.GVA_DB
	if db == nil {
		return
	}
	scheduler := integrationService.NewKingdeeLingxingScheduler(db, func() (integrationService.ScheduleRunner, error) {
		runtime, err := integrationService.NewDefaultRuntime(db)
		if err != nil {
			return nil, err
		}
		return runtime, nil
	}, global.GVA_LOG)
	_, err := global.GVA_Timer.AddTaskByFunc(integrationSchedulerCron, "0 * * * * *", func() {
		scheduler.Tick(time.Now())
	}, "金蝶领星自动同步派发", option...)
	if err != nil {
		global.GVA_LOG.Error("注册金蝶领星自动同步任务失败", zap.Error(err))
		return
	}
	integrationScheduler = scheduler
}

// StopTimers stops every timer and cancels running automatic syncs.
func StopTimers() {
	integrationSchedulerMu.Lock()
	scheduler := integrationScheduler
	integrationScheduler = nil
	integrationSchedulerMu.Unlock()
	global.GVA_Timer.Close()
	if scheduler == nil {
		return
	}
	scheduler.Stop()
	done := make(chan struct{})
	go func() {
		scheduler.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(integrationShutdownWait):
		global.GVA_LOG.Warn("自动同步未能在关闭前结束")
	}
}

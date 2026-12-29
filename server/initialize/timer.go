package initialize

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	blogService "github.com/flipped-aurora/gin-vue-admin/server/service/blog"
	fileService "github.com/flipped-aurora/gin-vue-admin/server/service/example"
	integrationService "github.com/flipped-aurora/gin-vue-admin/server/service/integration"
	"github.com/flipped-aurora/gin-vue-admin/server/task"
	"github.com/robfig/cron/v3"
	"go.uber.org/zap"
	"gorm.io/gorm"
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
		registerHub(option)
		registerHubAlerts(option)
		registerReconcile(option)
		registerBlogProjectSync(option)
	}()
}

// blogProjectSyncCron refreshes GitHub metadata for the blog's open source
// projects every six hours.
const blogProjectSyncCron = "BlogGitHubProjectSync"

func registerBlogProjectSync(option []cron.Option) {
	global.GVA_Timer.Clear(blogProjectSyncCron)
	_, err := global.GVA_Timer.AddTaskByFunc(blogProjectSyncCron, "0 0 */6 * * *", blogProjectSyncTick, "同步博客开源项目 GitHub 数据", option...)
	if err != nil {
		global.GVA_LOG.Error("注册开源项目同步任务失败", zap.Error(err))
	}
}

func blogProjectSyncTick() {
	db := global.GVA_DB
	if db == nil {
		return
	}
	err := blogService.GitHubProjectSyncerFor(db).SyncAll(context.Background())
	if err != nil && !errors.Is(err, blogService.ErrSyncAllRunning) {
		global.GVA_LOG.Error("开源项目同步失败", zap.Error(err))
	}
}

// integrationSchedulerCron owns the one-minute tick that dispatches automatic
// Kingdee/Lingxing syncs; the plans themselves live in kdlx_schedules.
const integrationSchedulerCron = "KingdeeLingxingScheduler"

// integrationShutdownWait lets canceled syncs and hub flows record their
// results before exit. They share it. Tests shorten it.
var integrationShutdownWait = 10 * time.Second

var (
	integrationSchedulerMu sync.Mutex
	integrationScheduler   *integrationService.KingdeeLingxingScheduler
	integrationSchedulerDB *gorm.DB
)

// registerIntegrationScheduler (re)registers the one-minute tick. It is
// registered even without a database: a first start through the web DB-init
// page sets GVA_DB later without calling Timer() again. Clearing first means
// Reload() calling Timer() again never leaves two ticks running.
func registerIntegrationScheduler(option []cron.Option) {
	integrationSchedulerMu.Lock()
	if integrationScheduler != nil {
		integrationScheduler.Stop()
		integrationScheduler, integrationSchedulerDB = nil, nil
	}
	integrationSchedulerMu.Unlock()
	global.GVA_Timer.Clear(integrationSchedulerCron)
	_, err := global.GVA_Timer.AddTaskByFunc(integrationSchedulerCron, "0 * * * * *", func() {
		integrationTick(time.Now())
	}, "金蝶领星自动同步派发", option...)
	if err != nil {
		global.GVA_LOG.Error("注册金蝶领星自动同步任务失败", zap.Error(err))
	}
}

// integrationTick dispatches due plans with a scheduler bound to the current
// database, replacing it when GVA_DB has changed. It returns how many started.
func integrationTick(now time.Time) int {
	db := global.GVA_DB
	if db == nil {
		return 0
	}
	integrationSchedulerMu.Lock()
	if integrationScheduler == nil || integrationSchedulerDB != db {
		if integrationScheduler != nil {
			integrationScheduler.Stop()
		}
		integrationScheduler = integrationService.NewKingdeeLingxingScheduler(db, func() (integrationService.ScheduleRunner, error) {
			runtime, err := integrationService.NewDefaultRuntime(db)
			if err != nil {
				return nil, err
			}
			return runtime, nil
		}, global.GVA_LOG)
		integrationSchedulerDB = db
	}
	scheduler := integrationScheduler
	integrationSchedulerMu.Unlock()
	return scheduler.Tick(now)
}

// StopTimers stops every timer and cancels running automatic syncs and hub
// flows.
func StopTimers() {
	integrationSchedulerMu.Lock()
	scheduler := integrationScheduler
	integrationScheduler, integrationSchedulerDB = nil, nil
	integrationSchedulerMu.Unlock()
	runner := takeHubRunner()
	global.GVA_Timer.Close()
	// Stop both before waiting for either.
	if scheduler != nil {
		scheduler.Stop()
	}
	if runner != nil {
		runner.Stop()
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		if scheduler != nil {
			scheduler.Wait()
		}
		if runner != nil {
			runner.Wait()
		}
	}()
	select {
	case <-done:
	case <-time.After(integrationShutdownWait):
		global.GVA_LOG.Warn("自动同步或集成流程未能在关闭前结束")
	}
}

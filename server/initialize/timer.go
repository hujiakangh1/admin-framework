package initialize

import (
	"fmt"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	fileService "github.com/flipped-aurora/gin-vue-admin/server/service/example"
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

		_, err = global.GVA_Timer.AddTaskByFunc("KingdeeLingxingSalesOrderSync", "0 */10 * * * *", func() {
			global.GVA_LOG.Info("Kingdee Lingxing sales order sync timer tick")
		}, "金蝶领星销售订单同步", option...)
		if err != nil {
			fmt.Println("add timer error:", err)
		}

		_, err = global.GVA_Timer.AddTaskByFunc("KingdeeLingxingWarehouseSync", "0 */30 * * * *", func() {
			global.GVA_LOG.Info("Kingdee Lingxing warehouse sync timer tick")
		}, "金蝶领星仓库同步", option...)
		if err != nil {
			fmt.Println("add timer error:", err)
		}

		_, err = global.GVA_Timer.AddTaskByFunc("KingdeeLingxingMaterialSync", "0 0 */1 * * *", func() {
			global.GVA_LOG.Info("Kingdee Lingxing material sync timer tick")
		}, "金蝶领星物料同步", option...)
		if err != nil {
			fmt.Println("add timer error:", err)
		}

		_, err = global.GVA_Timer.AddTaskByFunc("KingdeeLingxingRetrySync", "0 */5 * * * *", func() {
			global.GVA_LOG.Info("Kingdee Lingxing retry sync timer tick")
		}, "金蝶领星失败重试同步", option...)
		if err != nil {
			fmt.Println("add timer error:", err)
		}
	}()
}

package integration

import (
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
)

type KingdeeLingxingRunLog struct {
	global.GVA_MODEL
	RunID        string     `json:"runId" form:"runId" gorm:"size:64;not null;uniqueIndex;comment:运行批次ID"`
	SyncType     string     `json:"syncType" form:"syncType" gorm:"size:80;not null;index;comment:同步类型"`
	TriggerType  string     `json:"triggerType" form:"triggerType" gorm:"size:32;not null;comment:触发类型"`
	StartedAt    time.Time  `json:"startedAt" form:"startedAt" gorm:"comment:开始时间"`
	FinishedAt   *time.Time `json:"finishedAt" form:"finishedAt" gorm:"comment:完成时间"`
	Status       string     `json:"status" form:"status" gorm:"size:32;not null;index;comment:运行状态"`
	TotalCount   int        `json:"totalCount" form:"totalCount" gorm:"comment:总数"`
	SuccessCount int        `json:"successCount" form:"successCount" gorm:"comment:成功数"`
	FailedCount  int        `json:"failedCount" form:"failedCount" gorm:"comment:失败数"`
	SkippedCount int        `json:"skippedCount" form:"skippedCount" gorm:"comment:跳过数"`
	Summary      string     `json:"summary" form:"summary" gorm:"type:text;comment:摘要"`
}

func (KingdeeLingxingRunLog) TableName() string {
	return "kdlx_run_logs"
}

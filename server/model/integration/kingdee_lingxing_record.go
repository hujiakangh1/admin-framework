package integration

import (
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
)

type KingdeeLingxingRecord struct {
	global.GVA_MODEL
	RunID               string     `json:"runId" form:"runId" gorm:"size:64;index;comment:运行批次ID"`
	SyncType            string     `json:"syncType" form:"syncType" gorm:"size:80;not null;index;comment:同步类型"`
	SourceSystem        string     `json:"sourceSystem" form:"sourceSystem" gorm:"size:32;not null;comment:来源系统"`
	SourceBizNo         string     `json:"sourceBizNo" form:"sourceBizNo" gorm:"size:128;not null;comment:来源业务编号"`
	SourceUpdatedAt     *time.Time `json:"sourceUpdatedAt" form:"sourceUpdatedAt" gorm:"comment:来源更新时间"`
	TargetSystem        string     `json:"targetSystem" form:"targetSystem" gorm:"size:32;not null;comment:目标系统"`
	TargetBizType       string     `json:"targetBizType" form:"targetBizType" gorm:"size:64;not null;comment:目标业务类型"`
	TargetBizNo         string     `json:"targetBizNo" form:"targetBizNo" gorm:"size:128;comment:目标业务编号"`
	TargetBizID         string     `json:"targetBizId" form:"targetBizId" gorm:"size:128;comment:目标业务ID"`
	IdempotencyKey      string     `json:"idempotencyKey" form:"idempotencyKey" gorm:"size:255;not null;uniqueIndex;comment:幂等键"`
	Status              string     `json:"status" form:"status" gorm:"size:32;not null;index;comment:同步状态"`
	RetryCount          int        `json:"retryCount" form:"retryCount" gorm:"comment:重试次数"`
	NextRetryAt         *time.Time `json:"nextRetryAt" form:"nextRetryAt" gorm:"index;comment:下次重试时间"`
	LastErrorCode       string     `json:"lastErrorCode" form:"lastErrorCode" gorm:"size:64;comment:最后错误码"`
	LastErrorMessage    string     `json:"lastErrorMessage" form:"lastErrorMessage" gorm:"type:text;comment:最后错误信息"`
	LastPayloadSnapshot string     `json:"lastPayloadSnapshot" form:"lastPayloadSnapshot" gorm:"type:text;comment:脱敏请求响应摘要"`
}

func (KingdeeLingxingRecord) TableName() string {
	return "kdlx_records"
}

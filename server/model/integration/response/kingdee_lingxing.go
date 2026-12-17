package response

import (
	"time"

	integrationModel "github.com/flipped-aurora/gin-vue-admin/server/model/integration"
)

type ConfigResponse struct {
	ID              uint       `json:"id"`
	CreatedAt       time.Time  `json:"createdAt"`
	UpdatedAt       time.Time  `json:"updatedAt"`
	Name            string     `json:"name"`
	SystemType      string     `json:"systemType"`
	BaseURL         string     `json:"baseUrl"`
	TenantID        string     `json:"tenantId"`
	AccountID       string     `json:"accountId"`
	AppKey          string     `json:"appKey"`
	AppSecret       string     `json:"appSecret"`
	Username        string     `json:"username"`
	Password        string     `json:"password"`
	ExtraConfigJSON string     `json:"extraConfigJson"`
	IsActive        bool       `json:"isActive"`
	IsDefault       bool       `json:"isDefault"`
	Remark          string     `json:"remark"`
	DeletedAt       *time.Time `json:"-"`
}

type ConnectionTestResponse struct {
	OK      bool   `json:"ok"`
	Message string `json:"message"`
}

type SyncRunResponse struct {
	RunID        string `json:"runId"`
	SyncType     string `json:"syncType"`
	TriggerType  string `json:"triggerType"`
	Status       string `json:"status"`
	TotalCount   int    `json:"totalCount"`
	SuccessCount int    `json:"successCount"`
	FailedCount  int    `json:"failedCount"`
	SkippedCount int    `json:"skippedCount"`
	Summary      string `json:"summary"`
}

func SyncRunResponseFromModel(run integrationModel.KingdeeLingxingRunLog) SyncRunResponse {
	return SyncRunResponse{RunID: run.RunID, SyncType: run.SyncType, TriggerType: run.TriggerType, Status: run.Status, TotalCount: run.TotalCount, SuccessCount: run.SuccessCount, FailedCount: run.FailedCount, SkippedCount: run.SkippedCount, Summary: run.Summary}
}

type RetrySyncResponse struct {
	Runs []SyncRunResponse `json:"runs"`
}

func MappingResponseFromModel(m integrationModel.KingdeeLingxingMapping) integrationModel.KingdeeLingxingMapping {
	return m
}

// ScheduleListResponse lists every automatic sync plan and the frequencies a plan may use.
type ScheduleListResponse struct {
	List      []integrationModel.KingdeeLingxingSchedule `json:"list"`
	Intervals []int                                      `json:"intervals"`
}

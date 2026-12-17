package request

import commonReq "github.com/flipped-aurora/gin-vue-admin/server/model/common/request"

type SaveConfigReq struct {
	ID              uint   `json:"id" form:"id"`
	Name            string `json:"name" form:"name"`
	SystemType      string `json:"systemType" form:"systemType"`
	BaseURL         string `json:"baseUrl" form:"baseUrl"`
	TenantID        string `json:"tenantId" form:"tenantId"`
	AccountID       string `json:"accountId" form:"accountId"`
	AppKey          string `json:"appKey" form:"appKey"`
	AppSecret       string `json:"appSecret" form:"appSecret"`
	Username        string `json:"username" form:"username"`
	Password        string `json:"password" form:"password"`
	PreserveSecrets bool   `json:"preserveSecrets" form:"preserveSecrets"`
	ExtraConfigJSON string `json:"extraConfigJson" form:"extraConfigJson"`
	IsActive        bool   `json:"isActive" form:"isActive"`
	IsDefault       bool   `json:"isDefault" form:"isDefault"`
	Remark          string `json:"remark" form:"remark"`
}

type ConfigListReq struct {
	SystemType string `json:"systemType" form:"systemType"`
	commonReq.PageInfo
}

type SetDefaultConfigReq struct {
	ID         uint   `json:"id" form:"id"`
	SystemType string `json:"systemType" form:"systemType"`
}

type TestConnectionReq struct {
	ID         uint   `json:"id" form:"id"`
	SystemType string `json:"systemType" form:"systemType"`
}

type SaveMappingReq struct {
	ID           uint   `json:"id" form:"id"`
	MappingType  string `json:"mappingType" form:"mappingType"`
	SourceSystem string `json:"sourceSystem" form:"sourceSystem"`
	SourceCode   string `json:"sourceCode" form:"sourceCode"`
	SourceName   string `json:"sourceName" form:"sourceName"`
	TargetSystem string `json:"targetSystem" form:"targetSystem"`
	TargetCode   string `json:"targetCode" form:"targetCode"`
	TargetName   string `json:"targetName" form:"targetName"`
	ProfileID    string `json:"profileId" form:"profileId"`
	IsActive     bool   `json:"isActive" form:"isActive"`
	Remark       string `json:"remark" form:"remark"`
}

type MappingListReq struct {
	MappingType  string `json:"mappingType" form:"mappingType"`
	SourceSystem string `json:"sourceSystem" form:"sourceSystem"`
	TargetSystem string `json:"targetSystem" form:"targetSystem"`
	ProfileID    string `json:"profileId" form:"profileId"`
	commonReq.PageInfo
}

type ManualSyncReq struct {
	StartTime string `json:"startTime" form:"startTime"`
	EndTime   string `json:"endTime" form:"endTime"`
	FullSync  bool   `json:"fullSync" form:"fullSync"`
}

type RetrySyncReq struct {
	RecordID uint   `json:"recordId" form:"recordId"`
	RunID    string `json:"runId" form:"runId"`
}

type SyncLogListReq struct {
	SyncType    string `json:"syncType" form:"syncType"`
	TriggerType string `json:"triggerType" form:"triggerType"`
	Status      string `json:"status" form:"status"`
	commonReq.PageInfo
}

type SyncRecordListReq struct {
	SyncType      string `json:"syncType" form:"syncType"`
	Status        string `json:"status" form:"status"`
	SourceBizNo   string `json:"sourceBizNo" form:"sourceBizNo"`
	TargetBizNo   string `json:"targetBizNo" form:"targetBizNo"`
	LastErrorCode string `json:"lastErrorCode" form:"lastErrorCode"`
	RunID         string `json:"runId" form:"runId"`
	commonReq.PageInfo
}

type UpdateScheduleReq struct {
	ScheduleType    string `json:"scheduleType" form:"scheduleType"`
	Enabled         bool   `json:"enabled" form:"enabled"`
	IntervalMinutes int    `json:"intervalMinutes" form:"intervalMinutes"`
}

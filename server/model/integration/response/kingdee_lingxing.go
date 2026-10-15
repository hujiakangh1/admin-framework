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
	RunID string `json:"runId"`
}

func MappingResponseFromModel(m integrationModel.KingdeeLingxingMapping) integrationModel.KingdeeLingxingMapping {
	return m
}

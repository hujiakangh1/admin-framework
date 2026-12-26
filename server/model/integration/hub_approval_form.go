package integration

import "time"

// HubApprovalForm says how one Feishu approval form becomes a Kingdee
// document. Config is JSON, read and written by service/integration/approval.
type HubApprovalForm struct {
	HubModel
	Purpose      string `json:"purpose" gorm:"size:32;not null;comment:用途"`
	ApprovalCode string `json:"approvalCode" gorm:"size:64;not null;uniqueIndex;comment:飞书审批定义代码"`
	Name         string `json:"name" gorm:"size:255;comment:表单名称"`
	Config       string `json:"-" gorm:"size:16777215;comment:字段对应关系"`
	Enabled      bool   `json:"enabled" gorm:"not null;default:false;comment:是否启用"`
	// StartAt is nil until the form is switched on for the first time.
	StartAt   *time.Time `json:"startAt" gorm:"comment:只处理这个时间之后通过的审批"`
	UpdatedBy uint       `json:"updatedBy" gorm:"comment:最后修改人"`
}

func (HubApprovalForm) TableName() string { return "hub_approval_forms" }

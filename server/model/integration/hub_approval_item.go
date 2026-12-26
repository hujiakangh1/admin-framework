package integration

import "time"

// HubApprovalItem is an approval that was handed to a flow, with the version it
// had. It outlives the source data of the task, which is cleared when the task
// succeeds. KeyHash covers ApprovalCode and InstanceCode.
type HubApprovalItem struct {
	HubModel
	KeyHash      string    `json:"-" gorm:"size:64;not null;uniqueIndex;comment:审批定义和实例的摘要"`
	ApprovalCode string    `json:"approvalCode" gorm:"size:64;not null;index:idx_hub_approval_items_recent,priority:1;comment:飞书审批定义代码"`
	InstanceCode string    `json:"instanceCode" gorm:"size:64;not null;comment:飞书审批实例"`
	BizKey       string    `json:"bizKey" gorm:"size:128;not null;comment:业务键"`
	Version      int64     `json:"version" gorm:"not null;comment:最近交给流程的版本"`
	StartedAt    time.Time `json:"startedAt" gorm:"not null;index:idx_hub_approval_items_recent,priority:2;comment:发起时间"`
	Reverted     bool      `json:"reverted" gorm:"not null;default:false;comment:是否已撤销"`
}

func (HubApprovalItem) TableName() string { return "hub_approval_items" }

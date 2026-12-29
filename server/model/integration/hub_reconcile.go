package integration

import "time"

// Status of a reconcile check.
const (
	ReconcileCheckSuccess = "success"
	ReconcileCheckFailed  = "failed"
	ReconcileCheckSkipped = "skipped" // what it compares is switched off
)

// Status of a difference. One that is gone has no row any more.
const (
	ReconcileItemOpen    = "open"
	ReconcileItemIgnored = "ignored"
)

// HubReconcileSetting is the only row that says when to reconcile.
type HubReconcileSetting struct {
	HubModel
	Name        string     `json:"-" gorm:"size:32;not null;uniqueIndex;comment:固定值"`
	Enabled     bool       `json:"enabled" gorm:"not null;default:false;comment:是否每天对账"`
	RunAt       string     `json:"runAt" gorm:"size:5;not null;comment:每天开始的时间(北京时间)"`
	NextRunAt   *time.Time `json:"nextRunAt" gorm:"comment:下次对账时间"`
	RequestedAt *time.Time `json:"requestedAt" gorm:"comment:手动要求对账的时间"`
	LeaseUntil  *time.Time `json:"-" gorm:"comment:正在对账，最晚到这个时间"`
	LastRunAt   *time.Time `json:"lastRunAt" gorm:"comment:上次对账完成时间"`
	UpdatedBy   uint       `json:"-" gorm:"comment:最后修改人"`
}

func (HubReconcileSetting) TableName() string { return "hub_reconcile_settings" }

// HubReconcileCheck is the last result of one check.
type HubReconcileCheck struct {
	HubModel
	CheckName string     `json:"name" gorm:"size:64;not null;uniqueIndex;comment:对账项目"`
	Status    string     `json:"status" gorm:"size:32;not null;comment:上次结果"`
	Message   string     `json:"message" gorm:"size:500;comment:没有完成的原因"`
	Compared  int        `json:"compared" gorm:"not null;default:0;comment:核对的数量"`
	CheckedAt *time.Time `json:"checkedAt" gorm:"comment:上次对账时间"`
	OKAt      *time.Time `json:"okAt" gorm:"column:ok_at;comment:上次完成时间"`
}

func (HubReconcileCheck) TableName() string { return "hub_reconcile_checks" }

// HubReconcileItem is one difference, by codes and numbers only: no names and
// no amounts. KeyHash covers CheckName, BizKey and Kind.
type HubReconcileItem struct {
	HubModel
	KeyHash     string    `json:"-" gorm:"size:64;not null;uniqueIndex;comment:项目、业务键和差异的摘要"`
	CheckName   string    `json:"check" gorm:"size:64;not null;index:idx_hub_reconcile_items_list,priority:1;comment:对账项目"`
	BizKey      string    `json:"bizKey" gorm:"size:128;not null;comment:业务键"`
	Kind        string    `json:"kind" gorm:"size:64;not null;comment:差异"`
	Detail      string    `json:"detail" gorm:"size:500;comment:说明"`
	Status      string    `json:"status" gorm:"size:32;not null;index:idx_hub_reconcile_items_list,priority:2;comment:状态"`
	FirstSeenAt time.Time `json:"firstSeenAt" gorm:"not null;comment:首次发现时间"`
	LastSeenAt  time.Time `json:"lastSeenAt" gorm:"not null;comment:最近发现时间"`
	Reason      string    `json:"reason" gorm:"size:255;comment:忽略原因"`
	OperatorID  uint      `json:"operatorId" gorm:"comment:忽略的人"`
}

func (HubReconcileItem) TableName() string { return "hub_reconcile_items" }

package integration

import "time"

// HubFlow is the switch and polling progress of one integration flow.
type HubFlow struct {
	HubModel
	Flow            string     `json:"flow" gorm:"size:64;not null;uniqueIndex;comment:流程"`
	Enabled         bool       `json:"enabled" gorm:"not null;default:false;comment:是否开启"`
	IntervalMinutes int        `json:"intervalMinutes" gorm:"not null;comment:拉取频率(分钟)"`
	NextPollAt      *time.Time `json:"nextPollAt" gorm:"comment:下次拉取时间"`
	CursorTime      *time.Time `json:"cursorTime" gorm:"comment:已拉取到的来源时间"`
	HoldUntil       *time.Time `json:"holdUntil" gorm:"comment:暂停到"`
	HoldReason      string     `json:"holdReason" gorm:"size:500;comment:暂停原因"`
	LastPollAt      *time.Time `json:"lastPollAt" gorm:"comment:上次拉取时间"`
	LastPollStatus  string     `json:"lastPollStatus" gorm:"size:32;comment:上次拉取结果"`
	LastPollMessage string     `json:"lastPollMessage" gorm:"size:500;comment:上次拉取说明"`
	FailedPolls     int        `json:"failedPolls" gorm:"not null;default:0;comment:连续拉取失败次数"`
	// PollOKAt is reset when the flow is enabled, so a flow that was off for a
	// while is not reported as overdue.
	PollOKAt  *time.Time `json:"pollOkAt" gorm:"column:poll_ok_at;comment:最近一次拉取成功或开启的时间"`
	UpdatedBy uint       `json:"updatedBy" gorm:"comment:最后修改人"`
	// PendingRemovals is how many removals of the last snapshot wait for a
	// person. An approval covers these objects in the next snapshot only.
	PendingRemovals int        `json:"pendingRemovals" gorm:"not null;default:0;comment:等待确认的停用和缺失数量"`
	PendingItems    string     `json:"-" gorm:"size:16777215;comment:等待确认的业务键和状态"`
	ApprovedUntil   *time.Time `json:"-" gorm:"comment:确认的有效期"`
	ApprovedBy      uint       `json:"-" gorm:"comment:确认人"`
}

func (HubFlow) TableName() string { return "hub_flows" }

package integration

import "time"

// HubSourceItem is one object of a source that is read as a whole, with the
// state it had in the last accepted snapshot. KeyHash covers Flow and BizKey.
type HubSourceItem struct {
	HubModel
	KeyHash      string     `json:"-" gorm:"size:64;not null;uniqueIndex;comment:流程和业务键的摘要"`
	Flow         string     `json:"flow" gorm:"size:64;not null;index:idx_hub_source_items_state,priority:1;comment:流程"`
	BizKey       string     `json:"bizKey" gorm:"size:128;not null;comment:业务键"`
	State        string     `json:"state" gorm:"size:32;not null;index:idx_hub_source_items_state,priority:2;comment:来源状态"`
	MissingSince *time.Time `json:"missingSince" gorm:"comment:来源不再返回的时间"`
}

func (HubSourceItem) TableName() string { return "hub_source_items" }

package integration

// HubDocLink records which target document a source number became. KeyHash
// covers Flow, SourceNo and TargetType.
type HubDocLink struct {
	HubModel
	KeyHash       string `json:"-" gorm:"size:64;not null;uniqueIndex;comment:流程、来源单号和目标类型的摘要"`
	TaskID        uint   `json:"taskId" gorm:"index;comment:任务ID"`
	Flow          string `json:"flow" gorm:"size:64;not null;comment:流程"`
	SourceNo      string `json:"sourceNo" gorm:"size:128;not null;index;comment:来源单号"`
	TargetSystem  string `json:"targetSystem" gorm:"size:32;not null;comment:目标系统"`
	TargetType    string `json:"targetType" gorm:"size:64;not null;comment:目标类型"`
	TargetID      string `json:"targetId" gorm:"size:128;comment:目标内码"`
	TargetNo      string `json:"targetNo" gorm:"size:128;comment:目标单号"`
	SourceVersion int64  `json:"sourceVersion" gorm:"comment:来源版本"`
}

func (HubDocLink) TableName() string { return "hub_doc_links" }

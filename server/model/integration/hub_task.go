package integration

import "time"

// HubTask is the one row a business object has in a flow. KeyHash covers Flow
// and BizKey.
type HubTask struct {
	HubModel
	KeyHash          string     `json:"-" gorm:"size:64;not null;uniqueIndex;comment:流程和业务键的摘要"`
	Flow             string     `json:"flow" gorm:"size:64;not null;index:idx_hub_tasks_due,priority:1;comment:流程"`
	BizKey           string     `json:"bizKey" gorm:"size:128;not null;index;comment:业务键"`
	SourceVersion    int64      `json:"sourceVersion" gorm:"not null;comment:来源版本"`
	PayloadHash      string     `json:"-" gorm:"size:64;comment:来源数据摘要"`
	PayloadEncrypted string     `json:"-" gorm:"size:16777215;comment:来源数据密文"`
	Status           string     `json:"status" gorm:"size:32;not null;index:idx_hub_tasks_due,priority:2;comment:状态"`
	Step             string     `json:"step" gorm:"size:64;comment:当前步骤"`
	Attempts         int        `json:"attempts" gorm:"not null;default:0;comment:当前步骤已失败次数"`
	NextRunAt        *time.Time `json:"nextRunAt" gorm:"index:idx_hub_tasks_due,priority:3;comment:下次执行时间"`
	LeaseToken       string     `json:"-" gorm:"size:64;comment:领取凭证"`
	LeaseUntil       *time.Time `json:"leaseUntil" gorm:"comment:凭证到期时间"`
	Dirty            bool       `json:"dirty" gorm:"not null;default:false;comment:执行期间来源有变化"`
	LastErrorCode    string     `json:"lastErrorCode" gorm:"size:80;comment:最近错误码"`
	LastErrorMessage string     `json:"lastErrorMessage" gorm:"size:500;comment:最近错误说明"`
	ManualSince      *time.Time `json:"manualSince" gorm:"comment:转人工时间"`
	WaitingSince     *time.Time `json:"waitingSince" gorm:"comment:开始等待的时间"`
}

func (HubTask) TableName() string { return "hub_tasks" }

// HubTaskLog is one line of a task's history. It never holds source data.
type HubTaskLog struct {
	HubModel
	TaskID        uint   `json:"taskId" gorm:"not null;index;comment:任务ID"`
	SourceVersion int64  `json:"sourceVersion" gorm:"comment:来源版本"`
	Step          string `json:"step" gorm:"size:64;comment:步骤"`
	Result        string `json:"result" gorm:"size:32;not null;comment:结果"`
	ErrorCode     string `json:"errorCode" gorm:"size:80;comment:错误码"`
	Message       string `json:"message" gorm:"size:500;comment:说明"`
	DurationMs    int64  `json:"durationMs" gorm:"comment:耗时(毫秒)"`
	OperatorID    uint   `json:"operatorId" gorm:"comment:操作人"`
}

func (HubTaskLog) TableName() string { return "hub_task_logs" }

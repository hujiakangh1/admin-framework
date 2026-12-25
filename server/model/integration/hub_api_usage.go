package integration

// HubAPIUsage counts the requests sent through one connection on one day.
type HubAPIUsage struct {
	ConfigID uint   `json:"configId" gorm:"primaryKey;autoIncrement:false;comment:连接ID"`
	Day      string `json:"day" gorm:"primaryKey;size:10;comment:日期(北京时间)"`
	Calls    int64  `json:"calls" gorm:"not null;default:0;comment:调用次数"`
}

func (HubAPIUsage) TableName() string { return "hub_api_usage" }

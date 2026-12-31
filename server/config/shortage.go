package config

// Shortage configures the shortage analysis. The model key is not part of it:
// the system settings page shows and stores this configuration.
type Shortage struct {
	Source          string `mapstructure:"source" json:"source" yaml:"source"`                                  // 数据来源：mock（默认）或 kingdee
	BaseDate        string `mapstructure:"base-date" json:"base-date" yaml:"base-date"`                         // 模拟数据的基准日，例如 2027-01-04；留空为当天
	KingdeeConfigID uint   `mapstructure:"kingdee-config-id" json:"kingdee-config-id" yaml:"kingdee-config-id"` // 金蝶连接 ID，必须明确填写
	KingdeeFields   string `mapstructure:"kingdee-fields" json:"kingdee-fields" yaml:"kingdee-fields"`          // 金蝶单据和字段文件的路径
}

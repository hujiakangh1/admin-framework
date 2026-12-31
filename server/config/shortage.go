package config

// Shortage configures the shortage analysis. The model key is not part of it:
// the system settings page shows and stores this configuration.
type Shortage struct {
	Source          string `mapstructure:"source" json:"source" yaml:"source"`                                  // 数据来源：mock（默认）或 kingdee
	BaseDate        string `mapstructure:"base-date" json:"base-date" yaml:"base-date"`                         // 模拟数据的基准日，例如 2027-01-04；留空为当天
	KingdeeConfigID uint   `mapstructure:"kingdee-config-id" json:"kingdee-config-id" yaml:"kingdee-config-id"` // 金蝶连接 ID，必须明确填写
	KingdeeFields   string `mapstructure:"kingdee-fields" json:"kingdee-fields" yaml:"kingdee-fields"`          // 金蝶单据和字段文件的路径

	LLMBaseURL       string `mapstructure:"llm-base-url" json:"llm-base-url" yaml:"llm-base-url"`                      // 大模型地址（OpenAI 兼容协议），留空不启用
	LLMModel         string `mapstructure:"llm-model" json:"llm-model" yaml:"llm-model"`                               // 大模型名称，留空不启用
	LLMAllowRealData bool   `mapstructure:"llm-allow-real-data" json:"llm-allow-real-data" yaml:"llm-allow-real-data"` // 是否允许把金蝶数据发给大模型
	MaxToolCalls     int    `mapstructure:"max-tool-calls" json:"max-tool-calls" yaml:"max-tool-calls"`                // 每次提问最多调用工具的次数，0 表示默认的 8
}

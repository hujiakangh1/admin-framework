package config

type Local struct {
	Path        string `mapstructure:"path" json:"path" yaml:"path"`                         // 本地文件访问路径
	StorePath   string `mapstructure:"store-path" json:"store-path" yaml:"store-path"`       // 本地文件存储路径
	PrivatePath string `mapstructure:"private-path" json:"private-path" yaml:"private-path"` // 私有附件目录，必须位于公开目录之外
}

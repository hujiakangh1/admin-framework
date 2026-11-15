package config

// Upload limits use bytes and pixels. Zero values select safe built-in defaults.
// Content types are deliberately server-controlled rather than user-configurable.
type Upload struct {
	Image      UploadScene `mapstructure:"image" json:"image" yaml:"image"`
	Richtext   UploadScene `mapstructure:"richtext" json:"richtext" yaml:"richtext"`
	Attachment UploadScene `mapstructure:"attachment" json:"attachment" yaml:"attachment"`
}

type UploadScene struct {
	MaxSize   int64 `mapstructure:"max-size" json:"maxSize" yaml:"max-size"`
	MaxWidth  int   `mapstructure:"max-width" json:"maxWidth" yaml:"max-width"`
	MaxHeight int   `mapstructure:"max-height" json:"maxHeight" yaml:"max-height"`
}

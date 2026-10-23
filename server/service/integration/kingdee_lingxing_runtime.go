package integration

import (
	"errors"
	"os"

	"gorm.io/gorm"
)

// NewRuntimeConfigService keeps the key out of the readable system configuration.
func NewRuntimeConfigService(db *gorm.DB) (*KingdeeLingxingConfigService, error) {
	key := os.Getenv("INTEGRATION_SECRET_KEY")
	if key == "" {
		return nil, errors.New("INTEGRATION_SECRET_KEY is required for integration configuration")
	}
	codec, err := NewSecretCodec(key)
	if err != nil {
		return nil, errors.New("INTEGRATION_SECRET_KEY must contain 16, 24, or 32 bytes")
	}
	return NewKingdeeLingxingConfigService(db, codec, nil, nil), nil
}

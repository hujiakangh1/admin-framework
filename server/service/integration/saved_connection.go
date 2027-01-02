package integration

import (
	"errors"
	"fmt"

	integrationModel "github.com/flipped-aurora/gin-vue-admin/server/model/integration"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/beisen"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/feishu"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/kingdee"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/lingxing"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/transport"
	"gorm.io/gorm"
)

// NewKingdeeClient builds a Kingdee client from a saved connection, or from
// the active default one when configID is 0. Its errors are safe to display.
func NewKingdeeClient(db *gorm.DB, configID uint) (*kingdee.HTTPClient, integrationModel.KingdeeLingxingConfig, error) {
	config, credentials, err := loadConnection(db, configID, integrationModel.SystemTypeKingdee)
	if err != nil {
		return nil, config, err
	}
	return kingdee.NewHTTPClient(config, CountingHTTPClient(db, config.ID), credentials), config, nil
}

// NewReadOnlyKingdeeClient builds a client that can only query. The connection
// must be named, because the default one may be the production account.
func NewReadOnlyKingdeeClient(db *gorm.DB, configID uint) (*kingdee.ReadOnly, error) {
	if configID == 0 {
		return nil, fmt.Errorf("%w: a kingdee connection must be chosen explicitly", ErrRuntimeNotConfigured)
	}
	config, credentials, err := loadConnection(db, configID, integrationModel.SystemTypeKingdee)
	if err != nil {
		return nil, err
	}
	return kingdee.NewReadOnly(config, CountingHTTPClient(db, config.ID), credentials), nil
}

// NewBeisenClient is NewKingdeeClient for Beisen.
func NewBeisenClient(db *gorm.DB, configID uint) (*beisen.HTTPClient, integrationModel.KingdeeLingxingConfig, error) {
	config, credentials, err := loadConnection(db, configID, integrationModel.SystemTypeBeisen)
	if err != nil {
		return nil, config, err
	}
	return beisen.NewHTTPClient(config, nil, credentials), config, nil
}

// NewLingxingClient is NewKingdeeClient for Lingxing.
func NewLingxingClient(db *gorm.DB, configID uint) (*lingxing.HTTPClient, integrationModel.KingdeeLingxingConfig, error) {
	config, credentials, err := loadConnection(db, configID, integrationModel.SystemTypeLingxing)
	if err != nil {
		return nil, config, err
	}
	return lingxing.NewHTTPClient(config, nil, credentials), config, nil
}

// NewFeishuClient is NewKingdeeClient for Feishu.
func NewFeishuClient(db *gorm.DB, configID uint) (*feishu.HTTPClient, integrationModel.KingdeeLingxingConfig, error) {
	config, credentials, err := loadConnection(db, configID, integrationModel.SystemTypeFeishu)
	if err != nil {
		return nil, config, err
	}
	return feishu.NewHTTPClient(config, nil, credentials), config, nil
}

// loadConnection reads a saved connection of one system and decrypts its
// credentials. On error the returned connection is empty.
func loadConnection(db *gorm.DB, configID uint, systemType string) (integrationModel.KingdeeLingxingConfig, transport.Credentials, error) {
	fail := func(err error) (integrationModel.KingdeeLingxingConfig, transport.Credentials, error) {
		return integrationModel.KingdeeLingxingConfig{}, transport.Credentials{}, err
	}
	if db == nil {
		return fail(errors.New("database is required"))
	}
	var config integrationModel.KingdeeLingxingConfig
	var err error
	if configID == 0 {
		config, err = NewKingdeeLingxingConfigService(db, nil, nil, nil).GetDefaultConfig(systemType)
	} else {
		err = db.First(&config, configID).Error
	}
	switch {
	case errors.Is(err, gorm.ErrRecordNotFound) && configID == 0:
		return fail(fmt.Errorf("%w: no active default connection for %s", ErrRuntimeNotConfigured, systemType))
	case errors.Is(err, gorm.ErrRecordNotFound):
		return fail(fmt.Errorf("%w: connection %d does not exist", ErrRuntimeNotConfigured, configID))
	case err != nil:
		return fail(errors.New("could not load connection configuration"))
	case config.SystemType != systemType:
		return fail(fmt.Errorf("%w: connection %d is not a %s connection", ErrInvalidSyncRequest, configID, systemType))
	}
	codec, err := NewRuntimeCodec()
	if err != nil {
		return fail(err)
	}
	credentials, err := decryptCredentials(codec, config)
	if err != nil {
		return fail(err)
	}
	return config, credentials, nil
}

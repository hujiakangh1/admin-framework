package integration

import (
	"errors"
	"fmt"

	integrationModel "github.com/flipped-aurora/gin-vue-admin/server/model/integration"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/kingdee"
	"gorm.io/gorm"
)

// NewKingdeeClient builds a Kingdee client from a saved connection, or from
// the active default one when configID is 0. Its errors are safe to display.
func NewKingdeeClient(db *gorm.DB, configID uint) (*kingdee.HTTPClient, integrationModel.KingdeeLingxingConfig, error) {
	none := integrationModel.KingdeeLingxingConfig{}
	if db == nil {
		return nil, none, errors.New("database is required")
	}
	var config integrationModel.KingdeeLingxingConfig
	var err error
	if configID == 0 {
		config, err = NewKingdeeLingxingConfigService(db, nil, nil, nil).GetDefaultConfig(integrationModel.SystemTypeKingdee)
	} else {
		err = db.First(&config, configID).Error
	}
	switch {
	case errors.Is(err, gorm.ErrRecordNotFound) && configID == 0:
		return nil, none, fmt.Errorf("%w: no active default connection for kingdee", ErrRuntimeNotConfigured)
	case errors.Is(err, gorm.ErrRecordNotFound):
		return nil, none, fmt.Errorf("%w: connection %d does not exist", ErrRuntimeNotConfigured, configID)
	case err != nil:
		return nil, none, errors.New("could not load connection configuration")
	case config.SystemType != integrationModel.SystemTypeKingdee:
		return nil, none, fmt.Errorf("%w: connection %d is not a kingdee connection", ErrInvalidSyncRequest, configID)
	}
	codec, err := NewRuntimeCodec()
	if err != nil {
		return nil, none, err
	}
	credentials, err := decryptCredentials(codec, config)
	if err != nil {
		return nil, none, err
	}
	return kingdee.NewHTTPClient(config, CountingHTTPClient(db, config.ID), credentials), config, nil
}

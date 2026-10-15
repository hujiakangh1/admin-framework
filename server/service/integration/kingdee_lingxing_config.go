package integration

import (
	"errors"
	"fmt"
	"sync"

	commonReq "github.com/flipped-aurora/gin-vue-admin/server/model/common/request"
	integrationModel "github.com/flipped-aurora/gin-vue-admin/server/model/integration"
	integrationReq "github.com/flipped-aurora/gin-vue-admin/server/model/integration/request"
	integrationRes "github.com/flipped-aurora/gin-vue-admin/server/model/integration/response"
	"gorm.io/gorm"
)

var (
	errSecretCodecRequired = errors.New("secret codec is required when encrypting secret fields")
	defaultConfigMu        sync.Mutex
)

type ConnectionTester interface {
	TestConnection(config integrationModel.KingdeeLingxingConfig) error
}

type KingdeeLingxingConfigService struct {
	db             *gorm.DB
	codec          *SecretCodec
	kingdeeTester  ConnectionTester
	lingxingTester ConnectionTester
}

func NewKingdeeLingxingConfigService(db *gorm.DB, codec *SecretCodec, kingdeeTester ConnectionTester, lingxingTester ConnectionTester) *KingdeeLingxingConfigService {
	return &KingdeeLingxingConfigService{db: db, codec: codec, kingdeeTester: kingdeeTester, lingxingTester: lingxingTester}
}

func (s *KingdeeLingxingConfigService) SaveConfig(req integrationReq.SaveConfigReq) (integrationRes.ConfigResponse, error) {
	if s.db == nil {
		return integrationRes.ConfigResponse{}, errors.New("database is required")
	}
	if req.Name == "" || req.SystemType == "" || req.BaseURL == "" {
		return integrationRes.ConfigResponse{}, errors.New("name, systemType and baseUrl are required")
	}
	if err := validateSystemType(req.SystemType); err != nil {
		return integrationRes.ConfigResponse{}, err
	}

	var entity integrationModel.KingdeeLingxingConfig
	if req.ID > 0 {
		if err := s.db.First(&entity, req.ID).Error; err != nil {
			return integrationRes.ConfigResponse{}, err
		}
	}

	entity.Name = req.Name
	entity.SystemType = req.SystemType
	entity.BaseURL = req.BaseURL
	entity.TenantID = req.TenantID
	entity.AccountID = req.AccountID
	entity.AppKey = req.AppKey
	entity.ExtraConfigJSON = req.ExtraConfigJSON
	entity.IsActive = req.IsActive
	entity.IsDefault = req.IsDefault
	entity.Remark = req.Remark

	if err := s.encryptRequestedSecrets(req, &entity); err != nil {
		return integrationRes.ConfigResponse{}, err
	}

	err := s.saveConfig(&entity)
	if err != nil {
		return integrationRes.ConfigResponse{}, err
	}
	return s.configResponse(entity), nil
}

func (s *KingdeeLingxingConfigService) saveConfig(entity *integrationModel.KingdeeLingxingConfig) error {
	if entity.IsDefault && entity.IsActive {
		defaultConfigMu.Lock()
		defer defaultConfigMu.Unlock()
	}

	return s.db.Transaction(func(tx *gorm.DB) error {
		if entity.IsDefault && entity.IsActive {
			if err := tx.Model(&integrationModel.KingdeeLingxingConfig{}).
				Where("system_type = ? AND id <> ?", entity.SystemType, entity.ID).
				Updates(map[string]interface{}{"is_default": false}).Error; err != nil {
				return err
			}
		}
		return tx.Save(entity).Error
	})
}

func (s *KingdeeLingxingConfigService) GetConfigList(req integrationReq.ConfigListReq) (list []integrationRes.ConfigResponse, total int64, err error) {
	if s.db == nil {
		return nil, 0, errors.New("database is required")
	}
	db := s.db.Model(&integrationModel.KingdeeLingxingConfig{})
	if req.SystemType != "" {
		db = db.Where("system_type = ?", req.SystemType)
	}
	if req.Keyword != "" {
		db = db.Where("name LIKE ? OR base_url LIKE ?", "%"+req.Keyword+"%", "%"+req.Keyword+"%")
	}

	if err = db.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	page := commonReq.PageInfo{Page: req.Page, PageSize: req.PageSize}
	var entities []integrationModel.KingdeeLingxingConfig
	if err = db.Scopes(page.Paginate()).Order("id DESC").Find(&entities).Error; err != nil {
		return nil, 0, err
	}
	for _, entity := range entities {
		list = append(list, s.configResponse(entity))
	}
	return list, total, nil
}

func (s *KingdeeLingxingConfigService) SetDefaultConfig(req integrationReq.SetDefaultConfigReq) error {
	if s.db == nil {
		return errors.New("database is required")
	}
	if req.ID == 0 || req.SystemType == "" {
		return errors.New("id and systemType are required")
	}
	if err := validateSystemType(req.SystemType); err != nil {
		return err
	}

	defaultConfigMu.Lock()
	defer defaultConfigMu.Unlock()

	return s.db.Transaction(func(tx *gorm.DB) error {
		var entity integrationModel.KingdeeLingxingConfig
		if err := tx.Where("id = ? AND system_type = ?", req.ID, req.SystemType).First(&entity).Error; err != nil {
			return err
		}
		if err := tx.Model(&integrationModel.KingdeeLingxingConfig{}).Where("system_type = ?", req.SystemType).Updates(map[string]interface{}{"is_default": false}).Error; err != nil {
			return err
		}
		return tx.Model(&entity).Updates(map[string]interface{}{"is_active": true, "is_default": true}).Error
	})
}

func (s *KingdeeLingxingConfigService) GetDefaultConfig(systemType string) (integrationModel.KingdeeLingxingConfig, error) {
	var entity integrationModel.KingdeeLingxingConfig
	if s.db == nil {
		return entity, errors.New("database is required")
	}
	err := s.db.Where("system_type = ? AND is_active = ? AND is_default = ?", systemType, true, true).First(&entity).Error
	return entity, err
}

func (s *KingdeeLingxingConfigService) TestConnection(req integrationReq.TestConnectionReq) error {
	if s.db == nil {
		return errors.New("database is required")
	}
	var entity integrationModel.KingdeeLingxingConfig
	if err := s.db.First(&entity, req.ID).Error; err != nil {
		return err
	}
	switch entity.SystemType {
	case integrationModel.SystemTypeKingdee:
		if s.kingdeeTester == nil {
			return fmt.Errorf("kingdee tester is not configured")
		}
		return s.kingdeeTester.TestConnection(entity)
	case integrationModel.SystemTypeLingxing:
		if s.lingxingTester == nil {
			return fmt.Errorf("lingxing tester is not configured")
		}
		return s.lingxingTester.TestConnection(entity)
	default:
		return fmt.Errorf("unsupported system type: %s", entity.SystemType)
	}
}

func validateSystemType(systemType string) error {
	if systemType != integrationModel.SystemTypeKingdee && systemType != integrationModel.SystemTypeLingxing {
		return errors.New("invalid systemType")
	}
	return nil
}

func (s *KingdeeLingxingConfigService) encryptRequestedSecrets(req integrationReq.SaveConfigReq, entity *integrationModel.KingdeeLingxingConfig) error {
	if req.AppSecret == "" && req.Username == "" && req.Password == "" {
		return nil
	}
	if s.codec == nil {
		return errSecretCodecRequired
	}
	var err error
	if req.AppSecret != "" {
		entity.AppSecretEncrypted, err = s.codec.Encrypt(req.AppSecret)
		if err != nil {
			return err
		}
	}
	if req.Username != "" {
		entity.UsernameEncrypted, err = s.codec.Encrypt(req.Username)
		if err != nil {
			return err
		}
	}
	if req.Password != "" {
		entity.PasswordEncrypted, err = s.codec.Encrypt(req.Password)
		if err != nil {
			return err
		}
	}
	return nil
}

func (s *KingdeeLingxingConfigService) configResponse(entity integrationModel.KingdeeLingxingConfig) integrationRes.ConfigResponse {
	return integrationRes.ConfigResponse{
		ID:              entity.ID,
		CreatedAt:       entity.CreatedAt,
		UpdatedAt:       entity.UpdatedAt,
		Name:            entity.Name,
		SystemType:      entity.SystemType,
		BaseURL:         entity.BaseURL,
		TenantID:        entity.TenantID,
		AccountID:       entity.AccountID,
		AppKey:          MaskSecret(entity.AppKey),
		AppSecret:       MaskSecret(mustDecryptForMask(s.codec, entity.AppSecretEncrypted)),
		Username:        MaskSecret(mustDecryptForMask(s.codec, entity.UsernameEncrypted)),
		Password:        MaskSecret(mustDecryptForMask(s.codec, entity.PasswordEncrypted)),
		ExtraConfigJSON: entity.ExtraConfigJSON,
		IsActive:        entity.IsActive,
		IsDefault:       entity.IsDefault,
		Remark:          entity.Remark,
	}
}

func mustDecryptForMask(codec *SecretCodec, value string) string {
	if codec == nil || value == "" {
		return ""
	}
	plain, err := codec.Decrypt(value)
	if err != nil {
		return ""
	}
	return plain
}

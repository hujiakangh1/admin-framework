package integration

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"

	commonReq "github.com/flipped-aurora/gin-vue-admin/server/model/common/request"
	integrationModel "github.com/flipped-aurora/gin-vue-admin/server/model/integration"
	integrationReq "github.com/flipped-aurora/gin-vue-admin/server/model/integration/request"
	integrationRes "github.com/flipped-aurora/gin-vue-admin/server/model/integration/response"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/transport"
	"gorm.io/gorm"
)

var (
	errSecretCodecRequired = errors.New("secret codec is required when encrypting secret fields")
	defaultConfigMu        sync.Mutex
)

type ConnectionTester interface {
	TestConnection(ctx context.Context, config integrationModel.KingdeeLingxingConfig) error
}

type KingdeeLingxingConfigService struct {
	db             *gorm.DB
	codec          *SecretCodec
	kingdeeTester  ConnectionTester
	lingxingTester ConnectionTester
}

func NewKingdeeLingxingConfigService(db *gorm.DB, codec *SecretCodec, kingdeeTester ConnectionTester, lingxingTester ConnectionTester) *KingdeeLingxingConfigService {
	if kingdeeTester == nil {
		kingdeeTester = &savedConnectionTester{codec: codec}
	}
	if lingxingTester == nil {
		lingxingTester = &savedConnectionTester{codec: codec}
	}
	return &KingdeeLingxingConfigService{db: db, codec: codec, kingdeeTester: kingdeeTester, lingxingTester: lingxingTester}
}

func hasRetainedCredentials(req integrationReq.SaveConfigReq, entity integrationModel.KingdeeLingxingConfig) bool {
	if req.PreserveSecrets {
		return entity.AppSecretEncrypted != "" || entity.UsernameEncrypted != "" || entity.PasswordEncrypted != ""
	}
	return false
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
	req.Name = strings.TrimSpace(req.Name)
	req.BaseURL = strings.TrimRight(strings.TrimSpace(req.BaseURL), "/")
	if req.Name == "" {
		return integrationRes.ConfigResponse{}, errors.New("name is required")
	}
	if err := transport.ValidateBaseURL(req.BaseURL); err != nil {
		return integrationRes.ConfigResponse{}, err
	}
	if _, err := transport.ParseOptions(req.SystemType, req.ExtraConfigJSON); err != nil {
		return integrationRes.ConfigResponse{}, err
	}

	var entity integrationModel.KingdeeLingxingConfig
	if req.ID > 0 {
		if err := s.db.First(&entity, req.ID).Error; err != nil {
			return integrationRes.ConfigResponse{}, err
		}
		if entity.SystemType != req.SystemType {
			return integrationRes.ConfigResponse{}, errors.New("systemType cannot be changed; create a new connection")
		}
		if entity.BaseURL != req.BaseURL && hasRetainedCredentials(req, entity) {
			return integrationRes.ConfigResponse{}, errors.New("credentials must be re-entered when baseUrl changes")
		}
	}

	entity.Name = req.Name
	entity.SystemType = req.SystemType
	entity.BaseURL = req.BaseURL
	entity.TenantID = req.TenantID
	entity.AccountID = req.AccountID
	if req.AppKey != "" {
		if req.AppKey == "****" || (entity.AppKey != "" && req.AppKey == MaskSecret(entity.AppKey)) {
			if entity.AppKey == "" {
				return integrationRes.ConfigResponse{}, errors.New("a masked appKey cannot be used for a new credential")
			}
		} else {
			entity.AppKey = req.AppKey
		}
	}
	entity.ExtraConfigJSON = req.ExtraConfigJSON
	entity.IsActive = req.IsActive
	entity.IsDefault = req.IsDefault
	entity.Remark = req.Remark

	if err := s.encryptRequestedSecrets(req, &entity); err != nil {
		return integrationRes.ConfigResponse{}, err
	}
	for _, value := range []string{entity.AppSecretEncrypted, entity.UsernameEncrypted, entity.PasswordEncrypted} {
		if value == "" {
			continue
		}
		if s.codec == nil {
			return integrationRes.ConfigResponse{}, errSecretCodecRequired
		}
		if _, err := s.codec.Decrypt(value); err != nil {
			return integrationRes.ConfigResponse{}, errors.New("credential decryption failed; restore the matching deployment key or re-enter all saved credentials")
		}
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
	return s.TestConnectionContext(context.Background(), req)
}

func (s *KingdeeLingxingConfigService) TestConnectionContext(ctx context.Context, req integrationReq.TestConnectionReq) error {
	if s.db == nil {
		return errors.New("database is required")
	}
	if req.ID == 0 {
		return errors.New("connection id is required")
	}
	var entity integrationModel.KingdeeLingxingConfig
	if err := s.db.WithContext(ctx).First(&entity, req.ID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return errors.New("connection configuration not found")
		}
		return errors.New("could not load connection configuration")
	}
	if req.SystemType != "" && req.SystemType != entity.SystemType {
		return errors.New("systemType does not match the saved connection")
	}
	switch entity.SystemType {
	case integrationModel.SystemTypeKingdee:
		if s.kingdeeTester == nil {
			return fmt.Errorf("kingdee tester is not configured")
		}
		return s.kingdeeTester.TestConnection(ctx, entity)
	case integrationModel.SystemTypeLingxing:
		if s.lingxingTester == nil {
			return fmt.Errorf("lingxing tester is not configured")
		}
		return s.lingxingTester.TestConnection(ctx, entity)
	case integrationModel.SystemTypeBeisen, integrationModel.SystemTypeFeishu:
		return (&savedConnectionTester{codec: s.codec}).TestConnection(ctx, entity)
	default:
		return fmt.Errorf("unsupported system type: %s", entity.SystemType)
	}
}

func validateSystemType(systemType string) error {
	switch systemType {
	case integrationModel.SystemTypeKingdee, integrationModel.SystemTypeLingxing, integrationModel.SystemTypeBeisen, integrationModel.SystemTypeFeishu:
		return nil
	}
	return errors.New("invalid systemType")
}

func (s *KingdeeLingxingConfigService) encryptRequestedSecrets(req integrationReq.SaveConfigReq, entity *integrationModel.KingdeeLingxingConfig) error {
	if req.PreserveSecrets {
		if req.AppSecret != "" || req.Username != "" || req.Password != "" {
			return errors.New("preserveSecrets cannot be combined with credential values")
		}
		return nil
	}
	if s.codec == nil {
		return errSecretCodecRequired
	}
	for _, field := range []struct {
		incoming string
		stored   *string
	}{
		{req.AppSecret, &entity.AppSecretEncrypted},
		{req.Username, &entity.UsernameEncrypted},
		{req.Password, &entity.PasswordEncrypted},
	} {
		if field.incoming == "" {
			if *field.stored != "" {
				return errors.New("all saved credentials must be supplied unless preserveSecrets is true")
			}
			continue
		}
		value, err := s.codec.Encrypt(field.incoming)
		if err != nil {
			return err
		}
		*field.stored = value
	}
	return nil
}

func (s *KingdeeLingxingConfigService) configResponse(entity integrationModel.KingdeeLingxingConfig) integrationRes.ConfigResponse {
	// Old rows may predate validation; do not echo credential-bearing legacy input.
	if transport.ValidateBaseURL(entity.BaseURL) != nil {
		entity.BaseURL = ""
	}
	if _, err := transport.ParseOptions(entity.SystemType, entity.ExtraConfigJSON); err != nil {
		entity.ExtraConfigJSON = ""
	}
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
		AppSecret:       configuredSecretMask(entity.AppSecretEncrypted),
		Username:        configuredSecretMask(entity.UsernameEncrypted),
		Password:        configuredSecretMask(entity.PasswordEncrypted),
		ExtraConfigJSON: entity.ExtraConfigJSON,
		IsActive:        entity.IsActive,
		IsDefault:       entity.IsDefault,
		Remark:          entity.Remark,
	}
}

func configuredSecretMask(value string) string {
	if value == "" {
		return ""
	}
	return "****"
}

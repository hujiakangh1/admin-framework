package integration

import (
	"errors"

	commonReq "github.com/flipped-aurora/gin-vue-admin/server/model/common/request"
	integrationModel "github.com/flipped-aurora/gin-vue-admin/server/model/integration"
	integrationReq "github.com/flipped-aurora/gin-vue-admin/server/model/integration/request"
	"gorm.io/gorm"
)

var ErrMappingMissing = errors.New("mapping missing")

type KingdeeLingxingMappingService struct {
	db *gorm.DB
}

func NewKingdeeLingxingMappingService(db *gorm.DB) *KingdeeLingxingMappingService {
	return &KingdeeLingxingMappingService{db: db}
}

func (s *KingdeeLingxingMappingService) SaveMapping(req integrationReq.SaveMappingReq) (integrationModel.KingdeeLingxingMapping, error) {
	if req.MappingType == "" || req.SourceSystem == "" || req.SourceCode == "" || req.TargetSystem == "" || req.TargetCode == "" {
		return integrationModel.KingdeeLingxingMapping{}, errors.New("mappingType, sourceSystem, sourceCode, targetSystem and targetCode are required")
	}

	entity := integrationModel.KingdeeLingxingMapping{
		MappingType:  req.MappingType,
		SourceSystem: req.SourceSystem,
		SourceCode:   req.SourceCode,
		SourceName:   req.SourceName,
		TargetSystem: req.TargetSystem,
		TargetCode:   req.TargetCode,
		TargetName:   req.TargetName,
		ProfileID:    req.ProfileID,
		IsActive:     req.IsActive,
		Remark:       req.Remark,
	}
	if req.ID > 0 {
		entity.ID = req.ID
	}

	err := s.db.Save(&entity).Error
	return entity, err
}

func (s *KingdeeLingxingMappingService) GetMappingList(req integrationReq.MappingListReq) (list []integrationModel.KingdeeLingxingMapping, total int64, err error) {
	db := s.db.Model(&integrationModel.KingdeeLingxingMapping{})
	if req.MappingType != "" {
		db = db.Where("mapping_type = ?", req.MappingType)
	}
	if req.SourceSystem != "" {
		db = db.Where("source_system = ?", req.SourceSystem)
	}
	if req.TargetSystem != "" {
		db = db.Where("target_system = ?", req.TargetSystem)
	}
	if req.ProfileID != "" {
		db = db.Where("profile_id = ?", req.ProfileID)
	}
	if req.Keyword != "" {
		keyword := "%" + req.Keyword + "%"
		db = db.Where("source_code LIKE ? OR source_name LIKE ? OR target_code LIKE ? OR target_name LIKE ?", keyword, keyword, keyword, keyword)
	}
	if err = db.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	page := commonReq.PageInfo{Page: req.Page, PageSize: req.PageSize}
	err = db.Scopes(page.Paginate()).Order("id DESC").Find(&list).Error
	return list, total, err
}

func (s *KingdeeLingxingMappingService) FindRequiredMapping(mappingType, sourceSystem, sourceCode, targetSystem, profileID string) (string, error) {
	var entity integrationModel.KingdeeLingxingMapping
	err := s.db.Where("mapping_type = ? AND source_system = ? AND source_code = ? AND target_system = ? AND profile_id = ? AND is_active = ?", mappingType, sourceSystem, sourceCode, targetSystem, profileID, true).First(&entity).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return "", ErrMappingMissing
	}
	if err != nil {
		return "", err
	}
	return entity.TargetCode, nil
}

func (s *KingdeeLingxingMappingService) UpsertWarehouseMapping(kingdeeCode, kingdeeName, lingxingCode, lingxingName, profileID string) error {
	var entity integrationModel.KingdeeLingxingMapping
	err := s.db.Where("mapping_type = ? AND source_system = ? AND source_code = ? AND target_system = ? AND profile_id = ?",
		integrationModel.MappingTypeWarehouse, integrationModel.SystemTypeKingdee, kingdeeCode, integrationModel.SystemTypeLingxing, profileID).First(&entity).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		entity = integrationModel.KingdeeLingxingMapping{
			MappingType:  integrationModel.MappingTypeWarehouse,
			SourceSystem: integrationModel.SystemTypeKingdee,
			SourceCode:   kingdeeCode,
			SourceName:   kingdeeName,
			TargetSystem: integrationModel.SystemTypeLingxing,
			TargetCode:   lingxingCode,
			TargetName:   lingxingName,
			ProfileID:    profileID,
			IsActive:     true,
		}
		return s.db.Create(&entity).Error
	}
	if err != nil {
		return err
	}

	entity.SourceName = kingdeeName
	entity.TargetCode = lingxingCode
	entity.TargetName = lingxingName
	entity.IsActive = true
	return s.db.Save(&entity).Error
}

// UpsertMaterialMapping records a pushed material in both directions:
// Kingdee code → Lingxing SKU for material sync, and Lingxing SKU → Kingdee
// code, which sales-order sync looks up for order lines.
func (s *KingdeeLingxingMappingService) UpsertMaterialMapping(kingdeeCode, kingdeeName, lingxingCode, lingxingName, profileID string) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		if err := upsertMapping(tx, integrationModel.MappingTypeMaterial, integrationModel.SystemTypeKingdee, kingdeeCode, kingdeeName, integrationModel.SystemTypeLingxing, lingxingCode, lingxingName, profileID); err != nil {
			return err
		}
		return upsertMapping(tx, integrationModel.MappingTypeMaterial, integrationModel.SystemTypeLingxing, lingxingCode, lingxingName, integrationModel.SystemTypeKingdee, kingdeeCode, kingdeeName, profileID)
	})
}

func upsertMapping(db *gorm.DB, mappingType, sourceSystem, sourceCode, sourceName, targetSystem, targetCode, targetName, profileID string) error {
	var entity integrationModel.KingdeeLingxingMapping
	err := db.Where("mapping_type = ? AND source_system = ? AND source_code = ? AND target_system = ? AND profile_id = ?",
		mappingType, sourceSystem, sourceCode, targetSystem, profileID).First(&entity).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		entity = integrationModel.KingdeeLingxingMapping{
			MappingType:  mappingType,
			SourceSystem: sourceSystem,
			SourceCode:   sourceCode,
			SourceName:   sourceName,
			TargetSystem: targetSystem,
			TargetCode:   targetCode,
			TargetName:   targetName,
			ProfileID:    profileID,
			IsActive:     true,
		}
		return db.Create(&entity).Error
	}
	if err != nil {
		return err
	}
	entity.SourceName = sourceName
	entity.TargetCode = targetCode
	entity.TargetName = targetName
	entity.IsActive = true
	return db.Save(&entity).Error
}

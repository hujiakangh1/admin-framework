package integration

import (
	"context"
	"errors"
	"fmt"
	"time"

	integrationModel "github.com/flipped-aurora/gin-vue-admin/server/model/integration"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/kingdee"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/lingxing"
	"gorm.io/gorm"
)

type MaterialSyncOptions struct {
	TriggerType         string
	ProfileID           string
	StartTime           *time.Time
	EndTime             *time.Time
	FullSync            bool
	DefaultCategoryCode string
	Now                 time.Time
}

type materialStateService interface {
	StartRun(syncType, triggerType string, now time.Time) (integrationModel.KingdeeLingxingRunLog, error)
	FinishRun(runID string, total, success, failed, skipped int, summary string, now time.Time) error
	GetOrCreateRecord(input GetOrCreateRecordInput) (integrationModel.KingdeeLingxingRecord, bool, error)
	ClaimRecordVersion(record integrationModel.KingdeeLingxingRecord, runID string, updatedAt time.Time) error
	MarkRecordSuccess(id uint, targetBizNo, targetBizID string) error
	MarkRecordFailed(id uint, errorCode, errorMessage, payloadSnapshot string, now time.Time) error
	GetCursor(syncType, profileID string) (integrationModel.KingdeeLingxingCursor, error)
	AdvanceCursor(syncType, profileID string, cursorTime time.Time, now time.Time) error
}

type materialMappingService interface {
	FindRequiredMapping(mappingType, sourceSystem, sourceCode, targetSystem, profileID string) (string, error)
	UpsertMaterialMapping(kingdeeCode, kingdeeName, lingxingCode, lingxingName, profileID string) error
}

type KingdeeLingxingMaterialService struct {
	db       *gorm.DB
	mapping  materialMappingService
	state    materialStateService
	kingdee  kingdee.Client
	lingxing lingxing.Client
}

func NewKingdeeLingxingMaterialService(db *gorm.DB, mapping materialMappingService, state materialStateService, kingdeeClient kingdee.Client, lingxingClient lingxing.Client) *KingdeeLingxingMaterialService {
	return &KingdeeLingxingMaterialService{db: db, mapping: mapping, state: state, kingdee: kingdeeClient, lingxing: lingxingClient}
}

func (s *KingdeeLingxingMaterialService) RunMaterialSync(ctx context.Context, options MaterialSyncOptions) (integrationModel.KingdeeLingxingRunLog, error) {
	if options.Now.IsZero() {
		options.Now = time.Now()
	}
	if options.TriggerType == "" {
		options.TriggerType = integrationModel.TriggerTypeManual
	}
	if options.ProfileID == "" {
		options.ProfileID = "default"
	}
	run, err := s.state.StartRun(integrationModel.SyncTypeMaterialKingdeeToLingxing, options.TriggerType, options.Now)
	if err != nil {
		return run, err
	}

	cursor, err := s.state.GetCursor(integrationModel.SyncTypeMaterialKingdeeToLingxing, options.ProfileID)
	if err != nil {
		finishedRun, finishErr := s.finishRun(run, 0, 0, 1, 0, err.Error(), options.Now)
		return finishedRun, errors.Join(err, finishErr)
	}
	var updatedAfter *time.Time
	if !options.FullSync {
		updatedAfter = cursor.CursorTime
	}
	materials, err := s.kingdee.ListSellableOrdinaryMaterials(ctx, updatedAfter)
	if err != nil {
		finishedRun, finishErr := s.finishRun(run, 0, 0, 1, 0, err.Error(), options.Now)
		return finishedRun, errors.Join(err, finishErr)
	}

	total, success, failed, skipped := len(materials), 0, 0, 0
	var maxUpdatedAt *time.Time
	var operationErr error
	holdCursor := false
	for _, material := range materials {
		if maxUpdatedAt == nil || material.UpdatedAt.After(*maxUpdatedAt) {
			t := material.UpdatedAt
			maxUpdatedAt = &t
		}
		record, _, err := s.state.GetOrCreateRecord(GetOrCreateRecordInput{RunID: run.RunID, ProfileID: options.ProfileID, SyncType: integrationModel.SyncTypeMaterialKingdeeToLingxing, SourceSystem: integrationModel.SystemTypeKingdee, SourceBizNo: material.Code, SourceUpdatedAt: &material.UpdatedAt, TargetSystem: integrationModel.SystemTypeLingxing, TargetBizType: integrationModel.TargetBizTypeProductSKU})
		if err != nil {
			failed++
			operationErr = errors.Join(operationErr, err)
			continue
		}
		if SyncedVersion(record, material.UpdatedAt) {
			skipped++
			continue
		}
		if err = s.state.ClaimRecordVersion(record, run.RunID, material.UpdatedAt); err != nil {
			if errors.Is(err, ErrStateTransitionConflict) {
				// The record is still owned by a retry window or another run;
				// keep the cursor behind it so a later pull sees it again.
				holdCursor = true
				skipped++
				continue
			}
			failed++
			operationErr = errors.Join(operationErr, err)
			continue
		}

		payload, err := s.buildLingxingProductSKUPayload(material, options)
		if err != nil {
			code := integrationModel.ErrorCodeValidationFailed
			if errors.Is(err, ErrMappingMissing) {
				code = integrationModel.ErrorCodeMappingMissing
			}
			markErr := s.state.MarkRecordFailed(record.ID, code, err.Error(), fmt.Sprintf("materialCode=%s", material.Code), options.Now)
			failed++
			if markErr != nil {
				operationErr = errors.Join(operationErr, markErr)
			}
			continue
		}
		result, err := s.lingxing.UpsertProductSKU(ctx, payload)
		if err != nil {
			markErr := s.state.MarkRecordFailed(record.ID, integrationModel.ErrorCodeRemoteError, err.Error(), fmt.Sprintf("materialCode=%s", material.Code), options.Now)
			failed++
			operationErr = errors.Join(operationErr, err, markErr)
			continue
		}
		if err = s.mapping.UpsertMaterialMapping(material.Code, material.Name, result.SKUCode, payload.Name, options.ProfileID); err != nil {
			markErr := s.state.MarkRecordFailed(record.ID, integrationModel.ErrorCodeInternalError, err.Error(), fmt.Sprintf("materialCode=%s", material.Code), options.Now)
			failed++
			operationErr = errors.Join(operationErr, err, markErr)
			continue
		}
		if err := s.state.MarkRecordSuccess(record.ID, result.SKUCode, result.SKUID); err != nil {
			failed++
			operationErr = errors.Join(operationErr, err)
			continue
		}
		success++
	}
	if maxUpdatedAt != nil && failed == 0 && !holdCursor {
		if err := s.state.AdvanceCursor(integrationModel.SyncTypeMaterialKingdeeToLingxing, options.ProfileID, *maxUpdatedAt, options.Now); err != nil {
			failed++
			operationErr = errors.Join(operationErr, err)
		}
	}
	finishedRun, finishErr := s.finishRun(run, total, success, failed, skipped, "material sync finished", options.Now)
	return finishedRun, errors.Join(operationErr, finishErr)
}

func (s *KingdeeLingxingMaterialService) finishRun(run integrationModel.KingdeeLingxingRunLog, total, success, failed, skipped int, summary string, now time.Time) (integrationModel.KingdeeLingxingRunLog, error) {
	if err := s.state.FinishRun(run.RunID, total, success, failed, skipped, summary, now); err != nil {
		return run, err
	}
	return s.reloadRun(run)
}

func (s *KingdeeLingxingMaterialService) reloadRun(run integrationModel.KingdeeLingxingRunLog) (integrationModel.KingdeeLingxingRunLog, error) {
	if s.db == nil {
		return run, nil
	}
	if err := s.db.Where("run_id = ?", run.RunID).First(&run).Error; err != nil {
		return run, err
	}
	return run, nil
}

func (s *KingdeeLingxingMaterialService) buildLingxingProductSKUPayload(material kingdee.Material, options MaterialSyncOptions) (lingxing.ProductSKUPayload, error) {
	if material.Code == "" || material.Name == "" || material.BaseUnitCode == "" {
		return lingxing.ProductSKUPayload{}, errors.New("material code, name and base unit are required")
	}
	unitCode, err := s.mapping.FindRequiredMapping("unit", integrationModel.SystemTypeKingdee, material.BaseUnitCode, integrationModel.SystemTypeLingxing, options.ProfileID)
	if err != nil {
		return lingxing.ProductSKUPayload{}, err
	}
	categoryCode := options.DefaultCategoryCode
	if material.CategoryCode != "" {
		if mappedCategory, err := s.mapping.FindRequiredMapping("category", integrationModel.SystemTypeKingdee, material.CategoryCode, integrationModel.SystemTypeLingxing, options.ProfileID); err == nil {
			categoryCode = mappedCategory
		}
	}
	if categoryCode == "" {
		return lingxing.ProductSKUPayload{}, ErrMappingMissing
	}
	return lingxing.ProductSKUPayload{ExternalCode: material.Code, SKUCode: material.Code, Name: material.Name, BaseUnitCode: unitCode, CategoryCode: categoryCode, BrandCode: material.BrandCode, Specification: material.Specification, Barcode: material.Barcode, Weight: material.Weight, Volume: material.Volume, Remark: material.Remark}, nil
}

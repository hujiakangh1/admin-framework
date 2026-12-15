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

type WarehouseSyncOptions struct {
	TriggerType string
	ProfileID   string
	StartTime   *time.Time
	EndTime     *time.Time
	FullSync    bool
	Now         time.Time
}

type warehouseStateService interface {
	StartRun(syncType, triggerType string, now time.Time) (integrationModel.KingdeeLingxingRunLog, error)
	FinishRun(runID string, total, success, failed, skipped int, summary string, now time.Time) error
	GetOrCreateRecord(input GetOrCreateRecordInput) (integrationModel.KingdeeLingxingRecord, bool, error)
	MarkRecordProcessing(id uint, runID string) error
	MarkRecordSuccess(id uint, targetBizNo, targetBizID string) error
	MarkRecordFailed(id uint, errorCode, errorMessage, payloadSnapshot string, now time.Time) error
	GetCursor(syncType, profileID string) (integrationModel.KingdeeLingxingCursor, error)
	AdvanceCursor(syncType, profileID string, cursorTime time.Time, now time.Time) error
}

type warehouseMappingService interface {
	FindRequiredMapping(mappingType, sourceSystem, sourceCode, targetSystem, profileID string) (string, error)
	UpsertWarehouseMapping(kingdeeCode, kingdeeName, lingxingCode, lingxingName, profileID string) error
}

type KingdeeLingxingWarehouseService struct {
	db       *gorm.DB
	mapping  warehouseMappingService
	state    warehouseStateService
	kingdee  kingdee.Client
	lingxing lingxing.Client
}

func NewKingdeeLingxingWarehouseService(db *gorm.DB, mapping warehouseMappingService, state warehouseStateService, kingdeeClient kingdee.Client, lingxingClient lingxing.Client) *KingdeeLingxingWarehouseService {
	return &KingdeeLingxingWarehouseService{db: db, mapping: mapping, state: state, kingdee: kingdeeClient, lingxing: lingxingClient}
}

func (s *KingdeeLingxingWarehouseService) RunWarehouseSync(ctx context.Context, options WarehouseSyncOptions) (integrationModel.KingdeeLingxingRunLog, error) {
	if options.Now.IsZero() {
		options.Now = time.Now()
	}
	if options.TriggerType == "" {
		options.TriggerType = integrationModel.TriggerTypeManual
	}
	if options.ProfileID == "" {
		options.ProfileID = "default"
	}
	run, err := s.state.StartRun(integrationModel.SyncTypeWarehouseKingdeeToLingxing, options.TriggerType, options.Now)
	if err != nil {
		return run, err
	}

	cursor, err := s.state.GetCursor(integrationModel.SyncTypeWarehouseKingdeeToLingxing, options.ProfileID)
	if err != nil {
		finishedRun, finishErr := s.finishRun(run, 0, 0, 1, 0, err.Error(), options.Now)
		return finishedRun, errors.Join(err, finishErr)
	}
	var updatedAfter *time.Time
	if !options.FullSync {
		updatedAfter = cursor.CursorTime
	}
	warehouses, err := s.kingdee.ListEnabledOrdinaryWarehouses(ctx, updatedAfter)
	if err != nil {
		finishedRun, finishErr := s.finishRun(run, 0, 0, 1, 0, err.Error(), options.Now)
		return finishedRun, errors.Join(err, finishErr)
	}

	total, success, failed, skipped := len(warehouses), 0, 0, 0
	var maxUpdatedAt *time.Time
	var operationErr error
	holdCursor := false
	for _, wh := range warehouses {
		if maxUpdatedAt == nil || wh.UpdatedAt.After(*maxUpdatedAt) {
			t := wh.UpdatedAt
			maxUpdatedAt = &t
		}
		record, _, err := s.state.GetOrCreateRecord(GetOrCreateRecordInput{RunID: run.RunID, ProfileID: options.ProfileID, SyncType: integrationModel.SyncTypeWarehouseKingdeeToLingxing, SourceSystem: integrationModel.SystemTypeKingdee, SourceBizNo: wh.Code, SourceUpdatedAt: &wh.UpdatedAt, TargetSystem: integrationModel.SystemTypeLingxing, TargetBizType: integrationModel.TargetBizTypeWarehouse})
		if err != nil {
			failed++
			operationErr = errors.Join(operationErr, err)
			continue
		}
		if record.Status == integrationModel.SyncStatusSuccess {
			skipped++
			continue
		}
		if err = s.state.MarkRecordProcessing(record.ID, run.RunID); err != nil {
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

		payload, err := s.buildLingxingWarehousePayload(wh, options.ProfileID)
		if err != nil {
			code := integrationModel.ErrorCodeValidationFailed
			if errors.Is(err, ErrMappingMissing) {
				code = integrationModel.ErrorCodeMappingMissing
			}
			markErr := s.state.MarkRecordFailed(record.ID, code, err.Error(), fmt.Sprintf("warehouseCode=%s", wh.Code), options.Now)
			failed++
			if markErr != nil {
				operationErr = errors.Join(operationErr, markErr)
			}
			continue
		}
		result, err := s.lingxing.UpsertWarehouse(ctx, payload)
		if err != nil {
			markErr := s.state.MarkRecordFailed(record.ID, integrationModel.ErrorCodeRemoteError, err.Error(), fmt.Sprintf("warehouseCode=%s", wh.Code), options.Now)
			failed++
			operationErr = errors.Join(operationErr, err, markErr)
			continue
		}
		if err = s.mapping.UpsertWarehouseMapping(wh.Code, wh.Name, result.WarehouseCode, payload.Name, options.ProfileID); err != nil {
			markErr := s.state.MarkRecordFailed(record.ID, integrationModel.ErrorCodeInternalError, err.Error(), fmt.Sprintf("warehouseCode=%s", wh.Code), options.Now)
			failed++
			operationErr = errors.Join(operationErr, err, markErr)
			continue
		}
		if err := s.state.MarkRecordSuccess(record.ID, result.WarehouseCode, result.WarehouseID); err != nil {
			failed++
			operationErr = errors.Join(operationErr, err)
			continue
		}
		success++
	}
	if maxUpdatedAt != nil && failed == 0 && !holdCursor {
		if err := s.state.AdvanceCursor(integrationModel.SyncTypeWarehouseKingdeeToLingxing, options.ProfileID, *maxUpdatedAt, options.Now); err != nil {
			failed++
			operationErr = errors.Join(operationErr, err)
		}
	}
	finishedRun, finishErr := s.finishRun(run, total, success, failed, skipped, "warehouse sync finished", options.Now)
	return finishedRun, errors.Join(operationErr, finishErr)
}

func (s *KingdeeLingxingWarehouseService) finishRun(run integrationModel.KingdeeLingxingRunLog, total, success, failed, skipped int, summary string, now time.Time) (integrationModel.KingdeeLingxingRunLog, error) {
	if err := s.state.FinishRun(run.RunID, total, success, failed, skipped, summary, now); err != nil {
		return run, err
	}
	return s.reloadRun(run)
}

func (s *KingdeeLingxingWarehouseService) reloadRun(run integrationModel.KingdeeLingxingRunLog) (integrationModel.KingdeeLingxingRunLog, error) {
	if s.db == nil {
		return run, nil
	}
	if err := s.db.Where("run_id = ?", run.RunID).First(&run).Error; err != nil {
		return run, err
	}
	return run, nil
}

func (s *KingdeeLingxingWarehouseService) buildLingxingWarehousePayload(wh kingdee.Warehouse, profileID string) (lingxing.WarehousePayload, error) {
	orgCode, err := s.mapping.FindRequiredMapping(integrationModel.MappingTypeOrganization, integrationModel.SystemTypeKingdee, wh.OrganizationCode, integrationModel.SystemTypeLingxing, profileID)
	if err != nil {
		return lingxing.WarehousePayload{}, err
	}
	if wh.Code == "" || wh.Name == "" {
		return lingxing.WarehousePayload{}, errors.New("warehouse code and name are required")
	}
	return lingxing.WarehousePayload{ExternalCode: wh.Code, Code: wh.Code, Name: wh.Name, OrganizationCode: orgCode, WarehouseType: wh.WarehouseType, Address: wh.Address, Remark: wh.Remark}, nil
}

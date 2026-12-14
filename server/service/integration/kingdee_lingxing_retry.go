package integration

import (
	"context"
	"errors"
	"slices"
	"time"

	integrationModel "github.com/flipped-aurora/gin-vue-admin/server/model/integration"
	integrationReq "github.com/flipped-aurora/gin-vue-admin/server/model/integration/request"
)

type RetrySummary struct {
	DueCount        int
	SalesOrderCount int
	WarehouseCount  int
	MaterialCount   int
}

type KingdeeLingxingRetryService struct {
	state      *KingdeeLingxingStateService
	salesOrder *KingdeeLingxingSalesOrderService
	warehouse  *KingdeeLingxingWarehouseService
	material   *KingdeeLingxingMaterialService
}

func NewKingdeeLingxingRetryService(state *KingdeeLingxingStateService, salesOrder *KingdeeLingxingSalesOrderService, warehouse *KingdeeLingxingWarehouseService, material *KingdeeLingxingMaterialService) *KingdeeLingxingRetryService {
	return &KingdeeLingxingRetryService{state: state, salesOrder: salesOrder, warehouse: warehouse, material: material}
}

func (s *KingdeeLingxingRetryService) RunRetrySync(ctx context.Context, now time.Time) (RetrySummary, error) {
	records, err := s.state.ListDueRetryRecords(now, 100)
	if err != nil {
		return RetrySummary{}, err
	}
	summary := RetrySummary{DueCount: len(records)}
	for _, record := range records {
		switch record.SyncType {
		case integrationModel.SyncTypeSalesOrderLingxingToKingdee:
			summary.SalesOrderCount++
		case integrationModel.SyncTypeWarehouseKingdeeToLingxing:
			summary.WarehouseCount++
		case integrationModel.SyncTypeMaterialKingdeeToLingxing:
			summary.MaterialCount++
		}
	}
	return summary, nil
}

// ErrNothingToRetry means the requested scope holds no failed records.
var ErrNothingToRetry = errors.New("no failed records to retry")

var retryableStatuses = []string{integrationModel.SyncStatusFailed, integrationModel.SyncStatusRetrying}

// syncTypeOrder keeps multi-type retries deterministic.
var syncTypeOrder = []string{
	integrationModel.SyncTypeSalesOrderLingxingToKingdee,
	integrationModel.SyncTypeWarehouseKingdeeToLingxing,
	integrationModel.SyncTypeMaterialKingdeeToLingxing,
}

// Retry makes the requested failed records due now and reruns their sync
// types: one record, all failed records of one run, or every due record.
// Failed records stay behind the cursor, so a rerun pulls them again.
func (r *KingdeeLingxingRuntime) Retry(ctx context.Context, req integrationReq.RetrySyncReq, now time.Time) ([]integrationModel.KingdeeLingxingRunLog, error) {
	state := NewKingdeeLingxingStateService(r.db)
	var syncTypes []string
	switch {
	case req.RecordID != 0:
		record, err := NewKingdeeLingxingQueryService(r.db).GetRecord(req.RecordID)
		if err != nil {
			return nil, err
		}
		if !slices.Contains(retryableStatuses, record.Status) {
			return nil, ErrNothingToRetry
		}
		if _, err := state.MarkRecordsDue([]uint{record.ID}, now); err != nil {
			return nil, err
		}
		syncTypes = []string{record.SyncType}
	case req.RunID != "":
		var records []integrationModel.KingdeeLingxingRecord
		if err := r.db.Select("id", "sync_type").Where("run_id = ? AND status IN ?", req.RunID, retryableStatuses).Find(&records).Error; err != nil {
			return nil, err
		}
		if len(records) == 0 {
			return nil, ErrNothingToRetry
		}
		ids := make([]uint, 0, len(records))
		for _, record := range records {
			ids = append(ids, record.ID)
		}
		if _, err := state.MarkRecordsDue(ids, now); err != nil {
			return nil, err
		}
		syncTypes = distinctSyncTypes(records)
	default:
		records, err := state.ListDueRetryRecords(now, 100)
		if err != nil {
			return nil, err
		}
		if len(records) == 0 {
			return nil, ErrNothingToRetry
		}
		syncTypes = distinctSyncTypes(records)
	}

	var runs []integrationModel.KingdeeLingxingRunLog
	var runErr error
	for _, syncType := range syncTypes {
		run, err := r.Run(ctx, ManualSyncInput{SyncType: syncType, TriggerType: integrationModel.TriggerTypeRetry})
		if run.RunID != "" {
			runs = append(runs, run)
		}
		runErr = errors.Join(runErr, err)
	}
	return runs, runErr
}

func distinctSyncTypes(records []integrationModel.KingdeeLingxingRecord) []string {
	var types []string
	for _, syncType := range syncTypeOrder {
		for _, record := range records {
			if record.SyncType == syncType {
				types = append(types, syncType)
				break
			}
		}
	}
	return types
}

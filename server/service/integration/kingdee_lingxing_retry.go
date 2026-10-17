package integration

import (
	"context"
	"time"

	integrationModel "github.com/flipped-aurora/gin-vue-admin/server/model/integration"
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

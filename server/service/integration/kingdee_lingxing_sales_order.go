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

type SalesOrderSyncOptions struct {
	TriggerType string
	ProfileID   string
	StartTime   *time.Time
	EndTime     *time.Time
	Now         time.Time
}

type salesOrderStateService interface {
	StartRun(syncType, triggerType string, now time.Time) (integrationModel.KingdeeLingxingRunLog, error)
	FinishRun(runID string, total, success, failed, skipped int, summary string, now time.Time) error
	GetOrCreateRecord(input GetOrCreateRecordInput) (integrationModel.KingdeeLingxingRecord, bool, error)
	MarkRecordProcessing(id uint, runID string) error
	MarkRecordSuccess(id uint, targetBizNo, targetBizID string) error
	MarkRecordFailed(id uint, errorCode, errorMessage, payloadSnapshot string, now time.Time) error
	GetCursor(syncType, profileID string) (integrationModel.KingdeeLingxingCursor, error)
	AdvanceCursor(syncType, profileID string, cursorTime time.Time, now time.Time) error
}

type KingdeeLingxingSalesOrderService struct {
	db       *gorm.DB
	mapping  *KingdeeLingxingMappingService
	state    salesOrderStateService
	lingxing lingxing.Client
	kingdee  kingdee.Client
}

func NewKingdeeLingxingSalesOrderService(db *gorm.DB, mapping *KingdeeLingxingMappingService, state salesOrderStateService, lingxingClient lingxing.Client, kingdeeClient kingdee.Client) *KingdeeLingxingSalesOrderService {
	return &KingdeeLingxingSalesOrderService{db: db, mapping: mapping, state: state, lingxing: lingxingClient, kingdee: kingdeeClient}
}

func (s *KingdeeLingxingSalesOrderService) finishRun(run integrationModel.KingdeeLingxingRunLog, total, success, failed, skipped int, summary string, now time.Time) (integrationModel.KingdeeLingxingRunLog, error) {
	if err := s.state.FinishRun(run.RunID, total, success, failed, skipped, summary, now); err != nil {
		return run, err
	}
	return s.reloadRun(run)
}

func (s *KingdeeLingxingSalesOrderService) reloadRun(run integrationModel.KingdeeLingxingRunLog) (integrationModel.KingdeeLingxingRunLog, error) {
	if s.db == nil {
		return run, nil
	}
	if err := s.db.Where("run_id = ?", run.RunID).First(&run).Error; err != nil {
		return run, err
	}
	return run, nil
}

func (s *KingdeeLingxingSalesOrderService) RunSalesOrderSync(ctx context.Context, options SalesOrderSyncOptions) (integrationModel.KingdeeLingxingRunLog, error) {
	if options.Now.IsZero() {
		options.Now = time.Now()
	}
	if options.TriggerType == "" {
		options.TriggerType = integrationModel.TriggerTypeManual
	}
	if options.ProfileID == "" {
		options.ProfileID = "default"
	}
	run, err := s.state.StartRun(integrationModel.SyncTypeSalesOrderLingxingToKingdee, options.TriggerType, options.Now)
	if err != nil {
		return run, err
	}

	cursor, err := s.state.GetCursor(integrationModel.SyncTypeSalesOrderLingxingToKingdee, options.ProfileID)
	if err != nil {
		finishedRun, finishErr := s.finishRun(run, 0, 0, 1, 0, err.Error(), options.Now)
		return finishedRun, errors.Join(err, finishErr)
	}
	orders, err := s.lingxing.ListShippedOrCompletedSalesOrders(ctx, cursor.CursorTime, options.StartTime, options.EndTime)
	if err != nil {
		finishedRun, finishErr := s.finishRun(run, 0, 0, 1, 0, err.Error(), options.Now)
		return finishedRun, errors.Join(err, finishErr)
	}

	total, success, failed, skipped := len(orders), 0, 0, 0
	var maxUpdatedAt *time.Time
	var operationErr error
	holdCursor := false
	for _, order := range orders {
		if maxUpdatedAt == nil || order.UpdatedAt.After(*maxUpdatedAt) {
			t := order.UpdatedAt
			maxUpdatedAt = &t
		}
		record, _, err := s.state.GetOrCreateRecord(GetOrCreateRecordInput{RunID: run.RunID, ProfileID: options.ProfileID, SyncType: integrationModel.SyncTypeSalesOrderLingxingToKingdee, SourceSystem: integrationModel.SystemTypeLingxing, SourceBizNo: order.OrderNo, SourceUpdatedAt: &order.UpdatedAt, TargetSystem: integrationModel.SystemTypeKingdee, TargetBizType: integrationModel.TargetBizTypeSalesOrder})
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

		payload, err := s.buildKingdeeSalesOrderPayload(order, options.ProfileID)
		if err != nil {
			code := integrationModel.ErrorCodeValidationFailed
			if errors.Is(err, ErrMappingMissing) {
				code = integrationModel.ErrorCodeMappingMissing
			}
			markErr := s.state.MarkRecordFailed(record.ID, code, err.Error(), fmt.Sprintf("orderNo=%s", order.OrderNo), options.Now)
			failed++
			if markErr != nil {
				operationErr = errors.Join(operationErr, markErr)
			}
			continue
		}
		existing, err := s.kingdee.FindSalesOrderByExternalNo(ctx, order.OrderNo)
		if err != nil {
			markErr := s.state.MarkRecordFailed(record.ID, integrationModel.ErrorCodeRemoteError, err.Error(), fmt.Sprintf("orderNo=%s", order.OrderNo), options.Now)
			failed++
			operationErr = errors.Join(operationErr, err, markErr)
			continue
		}
		if existing != nil {
			if err := s.state.MarkRecordSuccess(record.ID, existing.BillNo, existing.BillID); err != nil {
				failed++
				operationErr = errors.Join(operationErr, err)
				continue
			}
			success++
			continue
		}
		created, err := s.kingdee.CreateSalesOrder(ctx, payload)
		if err != nil {
			markErr := s.state.MarkRecordFailed(record.ID, integrationModel.ErrorCodeRemoteError, err.Error(), fmt.Sprintf("orderNo=%s", order.OrderNo), options.Now)
			failed++
			operationErr = errors.Join(operationErr, err, markErr)
			continue
		}
		if err := s.state.MarkRecordSuccess(record.ID, created.BillNo, created.BillID); err != nil {
			failed++
			operationErr = errors.Join(operationErr, err)
			continue
		}
		success++
	}
	if maxUpdatedAt != nil && failed == 0 && !holdCursor {
		if err := s.state.AdvanceCursor(integrationModel.SyncTypeSalesOrderLingxingToKingdee, options.ProfileID, *maxUpdatedAt, options.Now); err != nil {
			failed++
			operationErr = errors.Join(operationErr, err)
		}
	}
	finishedRun, finishErr := s.finishRun(run, total, success, failed, skipped, "sales order sync finished", options.Now)
	return finishedRun, errors.Join(operationErr, finishErr)
}

func (s *KingdeeLingxingSalesOrderService) buildKingdeeSalesOrderPayload(order lingxing.SalesOrder, profileID string) (kingdee.SalesOrderPayload, error) {
	customerCode, err := s.mapping.FindRequiredMapping(integrationModel.MappingTypeCustomer, integrationModel.SystemTypeLingxing, order.CustomerCode, integrationModel.SystemTypeKingdee, profileID)
	if err != nil {
		return kingdee.SalesOrderPayload{}, err
	}
	currencyCode, err := s.mapping.FindRequiredMapping(integrationModel.MappingTypeCurrency, integrationModel.SystemTypeLingxing, order.CurrencyCode, integrationModel.SystemTypeKingdee, profileID)
	if err != nil {
		return kingdee.SalesOrderPayload{}, err
	}
	saleOrgCode, err := s.mapping.FindRequiredMapping(integrationModel.MappingTypeOrganization, integrationModel.SystemTypeLingxing, order.SaleOrgCode, integrationModel.SystemTypeKingdee, profileID)
	if err != nil {
		return kingdee.SalesOrderPayload{}, err
	}
	settleOrgCode, err := s.mapping.FindRequiredMapping(integrationModel.MappingTypeOrganization, integrationModel.SystemTypeLingxing, order.SettleOrgCode, integrationModel.SystemTypeKingdee, profileID)
	if err != nil {
		return kingdee.SalesOrderPayload{}, err
	}
	payload := kingdee.SalesOrderPayload{ExternalOrderNo: order.OrderNo, BillDate: order.BillDate, CustomerCode: customerCode, CurrencyCode: currencyCode, SaleOrgCode: saleOrgCode, SettleOrgCode: settleOrgCode, StoreName: order.StoreName, PlatformName: order.PlatformName, Remark: order.Remark}
	if payload.BillDate.IsZero() {
		payload.BillDate = order.UpdatedAt
	}
	for _, line := range order.Lines {
		materialCode, err := s.mapping.FindRequiredMapping(integrationModel.MappingTypeMaterial, integrationModel.SystemTypeLingxing, line.SKU, integrationModel.SystemTypeKingdee, profileID)
		if err != nil {
			return kingdee.SalesOrderPayload{}, err
		}
		warehouseCode, err := s.mapping.FindRequiredMapping(integrationModel.MappingTypeWarehouse, integrationModel.SystemTypeLingxing, line.WarehouseCode, integrationModel.SystemTypeKingdee, profileID)
		if err != nil {
			return kingdee.SalesOrderPayload{}, err
		}
		payload.Lines = append(payload.Lines, kingdee.SalesOrderLinePayload{MaterialCode: materialCode, WarehouseCode: warehouseCode, Quantity: line.Quantity, UnitPrice: line.UnitPrice, Amount: line.Amount})
	}
	if len(payload.Lines) == 0 {
		return kingdee.SalesOrderPayload{}, errors.New("sales order lines are required; for Lingxing orders this means the order detail (line prices) was not returned, retry later")
	}
	return payload, nil
}

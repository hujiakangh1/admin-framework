package integration

import (
	"context"
	"errors"
	"testing"
	"time"

	integrationModel "github.com/flipped-aurora/gin-vue-admin/server/model/integration"
	integrationReq "github.com/flipped-aurora/gin-vue-admin/server/model/integration/request"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/kingdee"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/lingxing"
	"github.com/stretchr/testify/require"
)

type fakeKingdeeSalesClient struct {
	created  []kingdee.SalesOrderPayload
	existing map[string]kingdee.SalesOrderResult
}

func (f *fakeKingdeeSalesClient) TestConnection(ctx context.Context) error { return nil }
func (f *fakeKingdeeSalesClient) ListEnabledOrdinaryWarehouses(ctx context.Context, updatedAfter *time.Time) ([]kingdee.Warehouse, error) {
	return nil, nil
}

func (f *fakeKingdeeSalesClient) ListSellableOrdinaryMaterials(ctx context.Context, updatedAfter *time.Time) ([]kingdee.Material, error) {
	return nil, nil
}
func (f *fakeKingdeeSalesClient) FindSalesOrderByExternalNo(ctx context.Context, externalNo string) (*kingdee.SalesOrderResult, error) {
	if f.existing == nil {
		return nil, nil
	}
	result, ok := f.existing[externalNo]
	if !ok {
		return nil, nil
	}
	return &result, nil
}
func (f *fakeKingdeeSalesClient) CreateSalesOrder(ctx context.Context, payload kingdee.SalesOrderPayload) (kingdee.SalesOrderResult, error) {
	f.created = append(f.created, payload)
	return kingdee.SalesOrderResult{BillNo: "KD-SO-1", BillID: "1001"}, nil
}

type fakeLingxingOrderClient struct{ orders []lingxing.SalesOrder }

func (f *fakeLingxingOrderClient) TestConnection(ctx context.Context) error { return nil }
func (f *fakeLingxingOrderClient) ListShippedOrCompletedSalesOrders(ctx context.Context, updatedAfter *time.Time, startTime *time.Time, endTime *time.Time) ([]lingxing.SalesOrder, error) {
	return f.orders, nil
}
func (f *fakeLingxingOrderClient) UpsertWarehouse(ctx context.Context, warehouse lingxing.WarehousePayload) (lingxing.WarehouseResult, error) {
	return lingxing.WarehouseResult{}, nil
}

func (f *fakeLingxingOrderClient) UpsertProductSKU(ctx context.Context, product lingxing.ProductSKUPayload) (lingxing.ProductSKUResult, error) {
	return lingxing.ProductSKUResult{}, nil
}

func TestConnectorTypesCompile(t *testing.T) {
	orderTime := time.Date(2026, 8, 19, 10, 0, 0, 0, time.UTC)
	lx := &fakeLingxingOrderClient{orders: []lingxing.SalesOrder{{OrderNo: "SO-1", UpdatedAt: orderTime, CustomerCode: "C-1", CurrencyCode: "USD", Lines: []lingxing.SalesOrderLine{{SKU: "SKU-1", WarehouseCode: "WH-1", Quantity: 2, Amount: 20}}}}}
	kd := &fakeKingdeeSalesClient{}
	require.Len(t, lx.orders, 1)
	require.NotNil(t, kd)
}

func TestRunSalesOrderSyncCreatesKingdeeSalesOrder(t *testing.T) {
	db := newIntegrationTestDB(t)
	migrateIntegrationModels(t, db)
	mappingSvc := NewKingdeeLingxingMappingService(db)
	stateSvc := NewKingdeeLingxingStateService(db)
	seedSalesOrderMappings(t, mappingSvc)

	orderTime := time.Date(2026, 8, 19, 10, 0, 0, 0, time.UTC)
	lx := &fakeLingxingOrderClient{orders: []lingxing.SalesOrder{{OrderNo: "SO-1", UpdatedAt: orderTime, BillDate: orderTime, CustomerCode: "C-1", CurrencyCode: "USD", SaleOrgCode: "SALE-ORG", SettleOrgCode: "SETTLE-ORG", Lines: []lingxing.SalesOrderLine{{SKU: "SKU-1", WarehouseCode: "LX-WH", Quantity: 2, UnitPrice: 10, Amount: 20}}}}}
	kd := &fakeKingdeeSalesClient{}
	svc := NewKingdeeLingxingSalesOrderService(db, mappingSvc, stateSvc, lx, kd)

	run, err := svc.RunSalesOrderSync(context.Background(), SalesOrderSyncOptions{TriggerType: integrationModel.TriggerTypeManual, ProfileID: "default", Now: orderTime})
	require.NoError(t, err)
	require.Equal(t, 1, run.SuccessCount)
	require.Len(t, kd.created, 1)
	require.Equal(t, "KD-CUST", kd.created[0].CustomerCode)
	require.Equal(t, "KD-MAT", kd.created[0].Lines[0].MaterialCode)

	var record integrationModel.KingdeeLingxingRecord
	require.NoError(t, db.Where("source_biz_no = ?", "SO-1").First(&record).Error)
	require.Equal(t, integrationModel.SyncStatusSuccess, record.Status)
	require.Equal(t, "KD-SO-1", record.TargetBizNo)
}

func TestRunSalesOrderSyncFailsBeforeKingdeeWhenMappingMissing(t *testing.T) {
	db := newIntegrationTestDB(t)
	migrateIntegrationModels(t, db)
	mappingSvc := NewKingdeeLingxingMappingService(db)
	stateSvc := NewKingdeeLingxingStateService(db)
	orderTime := time.Date(2026, 8, 19, 10, 0, 0, 0, time.UTC)
	lx := &fakeLingxingOrderClient{orders: []lingxing.SalesOrder{{OrderNo: "SO-2", UpdatedAt: orderTime, CustomerCode: "C-404", CurrencyCode: "USD", Lines: []lingxing.SalesOrderLine{{SKU: "SKU-1", WarehouseCode: "LX-WH", Quantity: 1, Amount: 10}}}}}
	kd := &fakeKingdeeSalesClient{}
	svc := NewKingdeeLingxingSalesOrderService(db, mappingSvc, stateSvc, lx, kd)

	run, err := svc.RunSalesOrderSync(context.Background(), SalesOrderSyncOptions{TriggerType: integrationModel.TriggerTypeManual, ProfileID: "default", Now: orderTime})
	require.NoError(t, err)
	require.Equal(t, 1, run.FailedCount)
	require.Len(t, kd.created, 0)

	var record integrationModel.KingdeeLingxingRecord
	require.NoError(t, db.Where("source_biz_no = ?", "SO-2").First(&record).Error)
	require.Equal(t, integrationModel.ErrorCodeMappingMissing, record.LastErrorCode)
}

func TestRunSalesOrderSyncDoesNotAdvanceCursorWhenEarlierOrderFails(t *testing.T) {
	db := newIntegrationTestDB(t)
	migrateIntegrationModels(t, db)
	mappingSvc := NewKingdeeLingxingMappingService(db)
	stateSvc := NewKingdeeLingxingStateService(db)
	seedSalesOrderMappings(t, mappingSvc)

	earlier := time.Date(2026, 8, 19, 10, 0, 0, 0, time.UTC)
	later := earlier.Add(time.Hour)
	orders := []lingxing.SalesOrder{
		{OrderNo: "SO-MISSING", UpdatedAt: earlier, BillDate: earlier, CustomerCode: "C-MISSING", CurrencyCode: "USD", SaleOrgCode: "SALE-ORG", SettleOrgCode: "SETTLE-ORG", Lines: []lingxing.SalesOrderLine{{SKU: "SKU-1", WarehouseCode: "LX-WH", Quantity: 1, UnitPrice: 10, Amount: 10}}},
		{OrderNo: "SO-LATER", UpdatedAt: later, BillDate: later, CustomerCode: "C-1", CurrencyCode: "USD", SaleOrgCode: "SALE-ORG", SettleOrgCode: "SETTLE-ORG", Lines: []lingxing.SalesOrderLine{{SKU: "SKU-1", WarehouseCode: "LX-WH", Quantity: 1, UnitPrice: 10, Amount: 10}}},
	}
	svc := NewKingdeeLingxingSalesOrderService(db, mappingSvc, stateSvc, &fakeLingxingOrderClient{orders: orders}, &fakeKingdeeSalesClient{})

	run, err := svc.RunSalesOrderSync(context.Background(), SalesOrderSyncOptions{TriggerType: integrationModel.TriggerTypeManual, ProfileID: "default", Now: later})
	require.NoError(t, err)
	require.Equal(t, 1, run.SuccessCount)
	require.Equal(t, 1, run.FailedCount)

	cursor, err := stateSvc.GetCursor(integrationModel.SyncTypeSalesOrderLingxingToKingdee, "default")
	require.NoError(t, err)
	require.Nil(t, cursor.CursorTime)
}

func TestRunSalesOrderSyncScopesIdempotencyByProfile(t *testing.T) {
	db := newIntegrationTestDB(t)
	migrateIntegrationModels(t, db)
	mappingSvc := NewKingdeeLingxingMappingService(db)
	stateSvc := NewKingdeeLingxingStateService(db)
	seedSalesOrderMappings(t, mappingSvc)
	seedSalesOrderMappingsForProfile(t, mappingSvc, "profile-b")

	orderTime := time.Date(2026, 8, 19, 10, 0, 0, 0, time.UTC)
	order := lingxing.SalesOrder{OrderNo: "SO-SAME", UpdatedAt: orderTime, BillDate: orderTime, CustomerCode: "C-1", CurrencyCode: "USD", SaleOrgCode: "SALE-ORG", SettleOrgCode: "SETTLE-ORG", Lines: []lingxing.SalesOrderLine{{SKU: "SKU-1", WarehouseCode: "LX-WH", Quantity: 2, UnitPrice: 10, Amount: 20}}}

	kdA := &fakeKingdeeSalesClient{}
	svcA := NewKingdeeLingxingSalesOrderService(db, mappingSvc, stateSvc, &fakeLingxingOrderClient{orders: []lingxing.SalesOrder{order}}, kdA)
	runA, err := svcA.RunSalesOrderSync(context.Background(), SalesOrderSyncOptions{TriggerType: integrationModel.TriggerTypeManual, ProfileID: "default", Now: orderTime})
	require.NoError(t, err)
	require.Equal(t, 1, runA.SuccessCount)
	require.Len(t, kdA.created, 1)

	kdB := &fakeKingdeeSalesClient{}
	svcB := NewKingdeeLingxingSalesOrderService(db, mappingSvc, stateSvc, &fakeLingxingOrderClient{orders: []lingxing.SalesOrder{order}}, kdB)
	runB, err := svcB.RunSalesOrderSync(context.Background(), SalesOrderSyncOptions{TriggerType: integrationModel.TriggerTypeManual, ProfileID: "profile-b", Now: orderTime})
	require.NoError(t, err)
	require.Equal(t, 1, runB.SuccessCount)
	require.Equal(t, 0, runB.SkippedCount)
	require.Len(t, kdB.created, 1)
}

func TestRunSalesOrderSyncReturnsErrorAndDoesNotAdvanceCursorWhenMarkSuccessFails(t *testing.T) {
	db := newIntegrationTestDB(t)
	migrateIntegrationModels(t, db)
	mappingSvc := NewKingdeeLingxingMappingService(db)
	stateSvc := newFakeSalesOrderStateService(NewKingdeeLingxingStateService(db))
	stateSvc.markSuccessErr = errors.New("mark success failed")
	seedSalesOrderMappings(t, mappingSvc)

	orderTime := time.Date(2026, 8, 19, 10, 0, 0, 0, time.UTC)
	order := lingxing.SalesOrder{OrderNo: "SO-SUCCESS-PERSIST-FAIL", UpdatedAt: orderTime, BillDate: orderTime, CustomerCode: "C-1", CurrencyCode: "USD", SaleOrgCode: "SALE-ORG", SettleOrgCode: "SETTLE-ORG", Lines: []lingxing.SalesOrderLine{{SKU: "SKU-1", WarehouseCode: "LX-WH", Quantity: 1, UnitPrice: 10, Amount: 10}}}
	svc := NewKingdeeLingxingSalesOrderService(db, mappingSvc, stateSvc, &fakeLingxingOrderClient{orders: []lingxing.SalesOrder{order}}, &fakeKingdeeSalesClient{})

	run, err := svc.RunSalesOrderSync(context.Background(), SalesOrderSyncOptions{TriggerType: integrationModel.TriggerTypeManual, ProfileID: "default", Now: orderTime})
	require.ErrorContains(t, err, "mark success failed")
	require.Equal(t, integrationModel.RunStatusFailed, run.Status)
	require.Equal(t, 1, run.FailedCount)

	cursor, err := stateSvc.GetCursor(integrationModel.SyncTypeSalesOrderLingxingToKingdee, "default")
	require.NoError(t, err)
	require.Nil(t, cursor.CursorTime)
}

func TestRunSalesOrderSyncReturnsErrorAndDoesNotAdvanceCursorWhenMarkFailedFails(t *testing.T) {
	db := newIntegrationTestDB(t)
	migrateIntegrationModels(t, db)
	mappingSvc := NewKingdeeLingxingMappingService(db)
	stateSvc := newFakeSalesOrderStateService(NewKingdeeLingxingStateService(db))
	stateSvc.markFailedErr = errors.New("mark failed failed")

	orderTime := time.Date(2026, 8, 19, 10, 0, 0, 0, time.UTC)
	order := lingxing.SalesOrder{OrderNo: "SO-FAIL-PERSIST-FAIL", UpdatedAt: orderTime, BillDate: orderTime, CustomerCode: "C-MISSING", CurrencyCode: "USD", SaleOrgCode: "SALE-ORG", SettleOrgCode: "SETTLE-ORG", Lines: []lingxing.SalesOrderLine{{SKU: "SKU-1", WarehouseCode: "LX-WH", Quantity: 1, UnitPrice: 10, Amount: 10}}}
	svc := NewKingdeeLingxingSalesOrderService(db, mappingSvc, stateSvc, &fakeLingxingOrderClient{orders: []lingxing.SalesOrder{order}}, &fakeKingdeeSalesClient{})

	run, err := svc.RunSalesOrderSync(context.Background(), SalesOrderSyncOptions{TriggerType: integrationModel.TriggerTypeManual, ProfileID: "default", Now: orderTime})
	require.ErrorContains(t, err, "mark failed failed")
	require.Equal(t, integrationModel.RunStatusFailed, run.Status)
	require.Equal(t, 1, run.FailedCount)

	cursor, err := stateSvc.GetCursor(integrationModel.SyncTypeSalesOrderLingxingToKingdee, "default")
	require.NoError(t, err)
	require.Nil(t, cursor.CursorTime)
}

func TestRunSalesOrderSyncFinishesRunWhenGetCursorFails(t *testing.T) {
	db := newIntegrationTestDB(t)
	migrateIntegrationModels(t, db)
	mappingSvc := NewKingdeeLingxingMappingService(db)
	stateSvc := newFakeSalesOrderStateService(NewKingdeeLingxingStateService(db))
	stateSvc.getCursorErr = errors.New("get cursor failed")
	now := time.Date(2026, 8, 19, 10, 0, 0, 0, time.UTC)
	svc := NewKingdeeLingxingSalesOrderService(db, mappingSvc, stateSvc, &fakeLingxingOrderClient{}, &fakeKingdeeSalesClient{})

	run, err := svc.RunSalesOrderSync(context.Background(), SalesOrderSyncOptions{TriggerType: integrationModel.TriggerTypeManual, ProfileID: "default", Now: now})
	require.ErrorContains(t, err, "get cursor failed")
	require.Equal(t, integrationModel.RunStatusFailed, run.Status)
	require.NotNil(t, run.FinishedAt)
}

func TestRunSalesOrderSyncTreatsClaimConflictAsSkipped(t *testing.T) {
	db := newIntegrationTestDB(t)
	migrateIntegrationModels(t, db)
	mappingSvc := NewKingdeeLingxingMappingService(db)
	stateSvc := newFakeSalesOrderStateService(NewKingdeeLingxingStateService(db))
	stateSvc.markProcessingErr = ErrStateTransitionConflict
	seedSalesOrderMappings(t, mappingSvc)

	orderTime := time.Date(2026, 8, 19, 10, 0, 0, 0, time.UTC)
	order := lingxing.SalesOrder{OrderNo: "SO-CONFLICT", UpdatedAt: orderTime, BillDate: orderTime, CustomerCode: "C-1", CurrencyCode: "USD", SaleOrgCode: "SALE-ORG", SettleOrgCode: "SETTLE-ORG", Lines: []lingxing.SalesOrderLine{{SKU: "SKU-1", WarehouseCode: "LX-WH", Quantity: 1, UnitPrice: 10, Amount: 10}}}
	kd := &fakeKingdeeSalesClient{}
	svc := NewKingdeeLingxingSalesOrderService(db, mappingSvc, stateSvc, &fakeLingxingOrderClient{orders: []lingxing.SalesOrder{order}}, kd)

	run, err := svc.RunSalesOrderSync(context.Background(), SalesOrderSyncOptions{TriggerType: integrationModel.TriggerTypeManual, ProfileID: "default", Now: orderTime})
	require.NoError(t, err)
	require.Equal(t, 0, run.FailedCount)
	require.Equal(t, 1, run.SkippedCount)
	require.Len(t, kd.created, 0)
}

func seedSalesOrderMappings(t *testing.T, svc *KingdeeLingxingMappingService) {
	t.Helper()
	entries := []integrationReq.SaveMappingReq{
		{MappingType: integrationModel.MappingTypeCustomer, SourceSystem: integrationModel.SystemTypeLingxing, SourceCode: "C-1", TargetSystem: integrationModel.SystemTypeKingdee, TargetCode: "KD-CUST", ProfileID: "default", IsActive: true},
		{MappingType: integrationModel.MappingTypeCurrency, SourceSystem: integrationModel.SystemTypeLingxing, SourceCode: "USD", TargetSystem: integrationModel.SystemTypeKingdee, TargetCode: "PRE001", ProfileID: "default", IsActive: true},
		{MappingType: integrationModel.MappingTypeOrganization, SourceSystem: integrationModel.SystemTypeLingxing, SourceCode: "SALE-ORG", TargetSystem: integrationModel.SystemTypeKingdee, TargetCode: "KD-SALE", ProfileID: "default", IsActive: true},
		{MappingType: integrationModel.MappingTypeOrganization, SourceSystem: integrationModel.SystemTypeLingxing, SourceCode: "SETTLE-ORG", TargetSystem: integrationModel.SystemTypeKingdee, TargetCode: "KD-SETTLE", ProfileID: "default", IsActive: true},
		{MappingType: integrationModel.MappingTypeMaterial, SourceSystem: integrationModel.SystemTypeLingxing, SourceCode: "SKU-1", TargetSystem: integrationModel.SystemTypeKingdee, TargetCode: "KD-MAT", ProfileID: "default", IsActive: true},
		{MappingType: integrationModel.MappingTypeWarehouse, SourceSystem: integrationModel.SystemTypeLingxing, SourceCode: "LX-WH", TargetSystem: integrationModel.SystemTypeKingdee, TargetCode: "KD-WH", ProfileID: "default", IsActive: true},
	}
	for _, entry := range entries {
		_, err := svc.SaveMapping(entry)
		require.NoError(t, err)
	}
}

func seedSalesOrderMappingsForProfile(t *testing.T, svc *KingdeeLingxingMappingService, profileID string) {
	t.Helper()
	entries := []integrationReq.SaveMappingReq{
		{MappingType: integrationModel.MappingTypeCustomer, SourceSystem: integrationModel.SystemTypeLingxing, SourceCode: "C-1", TargetSystem: integrationModel.SystemTypeKingdee, TargetCode: "KD-CUST-" + profileID, ProfileID: profileID, IsActive: true},
		{MappingType: integrationModel.MappingTypeCurrency, SourceSystem: integrationModel.SystemTypeLingxing, SourceCode: "USD", TargetSystem: integrationModel.SystemTypeKingdee, TargetCode: "PRE001", ProfileID: profileID, IsActive: true},
		{MappingType: integrationModel.MappingTypeOrganization, SourceSystem: integrationModel.SystemTypeLingxing, SourceCode: "SALE-ORG", TargetSystem: integrationModel.SystemTypeKingdee, TargetCode: "KD-SALE-" + profileID, ProfileID: profileID, IsActive: true},
		{MappingType: integrationModel.MappingTypeOrganization, SourceSystem: integrationModel.SystemTypeLingxing, SourceCode: "SETTLE-ORG", TargetSystem: integrationModel.SystemTypeKingdee, TargetCode: "KD-SETTLE-" + profileID, ProfileID: profileID, IsActive: true},
		{MappingType: integrationModel.MappingTypeMaterial, SourceSystem: integrationModel.SystemTypeLingxing, SourceCode: "SKU-1", TargetSystem: integrationModel.SystemTypeKingdee, TargetCode: "KD-MAT-" + profileID, ProfileID: profileID, IsActive: true},
		{MappingType: integrationModel.MappingTypeWarehouse, SourceSystem: integrationModel.SystemTypeLingxing, SourceCode: "LX-WH", TargetSystem: integrationModel.SystemTypeKingdee, TargetCode: "KD-WH-" + profileID, ProfileID: profileID, IsActive: true},
	}
	for _, entry := range entries {
		_, err := svc.SaveMapping(entry)
		require.NoError(t, err)
	}
}

type fakeSalesOrderStateService struct {
	delegate          *KingdeeLingxingStateService
	getCursorErr      error
	markProcessingErr error
	markSuccessErr    error
	markFailedErr     error
}

func newFakeSalesOrderStateService(delegate *KingdeeLingxingStateService) *fakeSalesOrderStateService {
	return &fakeSalesOrderStateService{delegate: delegate}
}

func (f *fakeSalesOrderStateService) StartRun(syncType, triggerType string, now time.Time) (integrationModel.KingdeeLingxingRunLog, error) {
	return f.delegate.StartRun(syncType, triggerType, now)
}

func (f *fakeSalesOrderStateService) FinishRun(runID string, total, success, failed, skipped int, summary string, now time.Time) error {
	return f.delegate.FinishRun(runID, total, success, failed, skipped, summary, now)
}

func (f *fakeSalesOrderStateService) GetOrCreateRecord(input GetOrCreateRecordInput) (integrationModel.KingdeeLingxingRecord, bool, error) {
	return f.delegate.GetOrCreateRecord(input)
}

func (f *fakeSalesOrderStateService) MarkRecordProcessing(id uint, runID string) error {
	if f.markProcessingErr != nil {
		return f.markProcessingErr
	}
	return f.delegate.MarkRecordProcessing(id, runID)
}

func (f *fakeSalesOrderStateService) MarkRecordSuccess(id uint, targetBizNo, targetBizID string) error {
	if f.markSuccessErr != nil {
		return f.markSuccessErr
	}
	return f.delegate.MarkRecordSuccess(id, targetBizNo, targetBizID)
}

func (f *fakeSalesOrderStateService) MarkRecordFailed(id uint, errorCode, errorMessage, payloadSnapshot string, now time.Time) error {
	if f.markFailedErr != nil {
		return f.markFailedErr
	}
	return f.delegate.MarkRecordFailed(id, errorCode, errorMessage, payloadSnapshot, now)
}

func (f *fakeSalesOrderStateService) GetCursor(syncType, profileID string) (integrationModel.KingdeeLingxingCursor, error) {
	if f.getCursorErr != nil {
		return integrationModel.KingdeeLingxingCursor{}, f.getCursorErr
	}
	return f.delegate.GetCursor(syncType, profileID)
}

func (f *fakeSalesOrderStateService) AdvanceCursor(syncType, profileID string, cursorTime time.Time, now time.Time) error {
	return f.delegate.AdvanceCursor(syncType, profileID, cursorTime, now)
}

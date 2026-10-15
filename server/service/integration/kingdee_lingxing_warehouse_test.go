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

type fakeKingdeeWarehouseClient struct{ warehouses []kingdee.Warehouse }

func (f *fakeKingdeeWarehouseClient) TestConnection(ctx context.Context) error { return nil }
func (f *fakeKingdeeWarehouseClient) ListEnabledOrdinaryWarehouses(ctx context.Context, updatedAfter *time.Time) ([]kingdee.Warehouse, error) {
	return f.warehouses, nil
}
func (f *fakeKingdeeWarehouseClient) ListSellableOrdinaryMaterials(ctx context.Context, updatedAfter *time.Time) ([]kingdee.Material, error) {
	return nil, nil
}
func (f *fakeKingdeeWarehouseClient) FindSalesOrderByExternalNo(ctx context.Context, externalNo string) (*kingdee.SalesOrderResult, error) {
	return nil, nil
}
func (f *fakeKingdeeWarehouseClient) CreateSalesOrder(ctx context.Context, payload kingdee.SalesOrderPayload) (kingdee.SalesOrderResult, error) {
	return kingdee.SalesOrderResult{}, nil
}

type fakeLingxingWarehouseClient struct{ upserted []lingxing.WarehousePayload }

func (f *fakeLingxingWarehouseClient) TestConnection(ctx context.Context) error { return nil }
func (f *fakeLingxingWarehouseClient) ListShippedOrCompletedSalesOrders(ctx context.Context, updatedAfter *time.Time, startTime *time.Time, endTime *time.Time) ([]lingxing.SalesOrder, error) {
	return nil, nil
}
func (f *fakeLingxingWarehouseClient) UpsertWarehouse(ctx context.Context, warehouse lingxing.WarehousePayload) (lingxing.WarehouseResult, error) {
	f.upserted = append(f.upserted, warehouse)
	return lingxing.WarehouseResult{WarehouseID: "LX-ID-1", WarehouseCode: "LX-" + warehouse.Code}, nil
}
func (f *fakeLingxingWarehouseClient) UpsertProductSKU(ctx context.Context, product lingxing.ProductSKUPayload) (lingxing.ProductSKUResult, error) {
	return lingxing.ProductSKUResult{}, nil
}

func TestRunWarehouseSyncUpsertsLingxingWarehouseAndMapping(t *testing.T) {
	db := newIntegrationTestDB(t)
	migrateIntegrationModels(t, db)
	mappingSvc := NewKingdeeLingxingMappingService(db)
	stateSvc := NewKingdeeLingxingStateService(db)
	_, err := mappingSvc.SaveMapping(integrationReq.SaveMappingReq{MappingType: integrationModel.MappingTypeOrganization, SourceSystem: integrationModel.SystemTypeKingdee, SourceCode: "KD-ORG", TargetSystem: integrationModel.SystemTypeLingxing, TargetCode: "LX-ORG", ProfileID: "default", IsActive: true})
	require.NoError(t, err)

	now := time.Date(2026, 8, 19, 10, 0, 0, 0, time.UTC)
	kd := &fakeKingdeeWarehouseClient{warehouses: []kingdee.Warehouse{{Code: "KD-WH", Name: "金蝶仓", OrganizationCode: "KD-ORG", WarehouseType: "ordinary", UpdatedAt: now}}}
	lx := &fakeLingxingWarehouseClient{}
	svc := NewKingdeeLingxingWarehouseService(db, mappingSvc, stateSvc, kd, lx)

	run, err := svc.RunWarehouseSync(context.Background(), WarehouseSyncOptions{TriggerType: integrationModel.TriggerTypeManual, ProfileID: "default", Now: now})
	require.NoError(t, err)
	require.Equal(t, 1, run.SuccessCount)
	require.Len(t, lx.upserted, 1)
	require.Equal(t, "LX-ORG", lx.upserted[0].OrganizationCode)

	mappedCode, err := mappingSvc.FindRequiredMapping(integrationModel.MappingTypeWarehouse, integrationModel.SystemTypeKingdee, "KD-WH", integrationModel.SystemTypeLingxing, "default")
	require.NoError(t, err)
	require.Equal(t, "LX-KD-WH", mappedCode)
}

func TestRunWarehouseSyncDoesNotMarkSuccessWhenMappingUpsertFails(t *testing.T) {
	db := newIntegrationTestDB(t)
	migrateIntegrationModels(t, db)
	stateSvc := NewKingdeeLingxingStateService(db)
	mappingSvc := &fakeWarehouseMappingService{orgCode: "LX-ORG", upsertErr: errors.New("mapping write failed")}

	now := time.Date(2026, 8, 19, 10, 0, 0, 0, time.UTC)
	kd := &fakeKingdeeWarehouseClient{warehouses: []kingdee.Warehouse{{Code: "KD-WH", Name: "金蝶仓", OrganizationCode: "KD-ORG", WarehouseType: "ordinary", UpdatedAt: now}}}
	lx := &fakeLingxingWarehouseClient{}
	svc := NewKingdeeLingxingWarehouseService(db, mappingSvc, stateSvc, kd, lx)

	run, err := svc.RunWarehouseSync(context.Background(), WarehouseSyncOptions{TriggerType: integrationModel.TriggerTypeManual, ProfileID: "default", Now: now})
	require.Error(t, err)
	require.Equal(t, 0, run.SuccessCount)
	require.Equal(t, 1, run.FailedCount)

	var record integrationModel.KingdeeLingxingRecord
	require.NoError(t, db.Where("source_biz_no = ?", "KD-WH").First(&record).Error)
	require.NotEqual(t, integrationModel.SyncStatusSuccess, record.Status)
}

type fakeWarehouseMappingService struct {
	orgCode   string
	upsertErr error
}

func (f *fakeWarehouseMappingService) FindRequiredMapping(mappingType, sourceSystem, sourceCode, targetSystem, profileID string) (string, error) {
	if mappingType == integrationModel.MappingTypeOrganization {
		return f.orgCode, nil
	}
	return "", ErrMappingMissing
}

func (f *fakeWarehouseMappingService) UpsertWarehouseMapping(kingdeeCode, kingdeeName, lingxingCode, lingxingName, profileID string) error {
	return f.upsertErr
}

package integration

import (
	"context"
	"testing"
	"time"

	integrationModel "github.com/flipped-aurora/gin-vue-admin/server/model/integration"
	integrationReq "github.com/flipped-aurora/gin-vue-admin/server/model/integration/request"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/kingdee"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/lingxing"
	"github.com/stretchr/testify/require"
)

type fakeKingdeeMaterialClient struct{ materials []kingdee.Material }

func (f *fakeKingdeeMaterialClient) TestConnection(ctx context.Context) error { return nil }
func (f *fakeKingdeeMaterialClient) ListEnabledOrdinaryWarehouses(ctx context.Context, updatedAfter *time.Time) ([]kingdee.Warehouse, error) {
	return nil, nil
}
func (f *fakeKingdeeMaterialClient) ListSellableOrdinaryMaterials(ctx context.Context, updatedAfter *time.Time) ([]kingdee.Material, error) {
	return f.materials, nil
}
func (f *fakeKingdeeMaterialClient) FindSalesOrderByExternalNo(ctx context.Context, externalNo string) (*kingdee.SalesOrderResult, error) {
	return nil, nil
}
func (f *fakeKingdeeMaterialClient) CreateSalesOrder(ctx context.Context, payload kingdee.SalesOrderPayload) (kingdee.SalesOrderResult, error) {
	return kingdee.SalesOrderResult{}, nil
}

type fakeLingxingProductClient struct{ upserted []lingxing.ProductSKUPayload }

func (f *fakeLingxingProductClient) TestConnection(ctx context.Context) error { return nil }
func (f *fakeLingxingProductClient) ListShippedOrCompletedSalesOrders(ctx context.Context, updatedAfter *time.Time, startTime *time.Time, endTime *time.Time) ([]lingxing.SalesOrder, error) {
	return nil, nil
}
func (f *fakeLingxingProductClient) UpsertWarehouse(ctx context.Context, warehouse lingxing.WarehousePayload) (lingxing.WarehouseResult, error) {
	return lingxing.WarehouseResult{}, nil
}
func (f *fakeLingxingProductClient) UpsertProductSKU(ctx context.Context, product lingxing.ProductSKUPayload) (lingxing.ProductSKUResult, error) {
	f.upserted = append(f.upserted, product)
	return lingxing.ProductSKUResult{ProductID: "LX-P-1", SKUID: "LX-SKU-ID-1", SKUCode: "LX-" + product.SKUCode}, nil
}

func TestRunMaterialSyncUpsertsLingxingProductAndMapping(t *testing.T) {
	db := newIntegrationTestDB(t)
	migrateIntegrationModels(t, db)
	mappingSvc := NewKingdeeLingxingMappingService(db)
	stateSvc := NewKingdeeLingxingStateService(db)
	_, err := mappingSvc.SaveMapping(integrationReq.SaveMappingReq{MappingType: "unit", SourceSystem: integrationModel.SystemTypeKingdee, SourceCode: "PCS", TargetSystem: integrationModel.SystemTypeLingxing, TargetCode: "piece", ProfileID: "default", IsActive: true})
	require.NoError(t, err)

	now := time.Date(2026, 8, 19, 10, 0, 0, 0, time.UTC)
	kd := &fakeKingdeeMaterialClient{materials: []kingdee.Material{{Code: "KD-MAT", Name: "金蝶物料", BaseUnitCode: "PCS", CategoryCode: "CAT-1", Specification: "标准", Barcode: "690000000001", UpdatedAt: now}}}
	lx := &fakeLingxingProductClient{}
	svc := NewKingdeeLingxingMaterialService(db, mappingSvc, stateSvc, kd, lx)

	run, err := svc.RunMaterialSync(context.Background(), MaterialSyncOptions{TriggerType: integrationModel.TriggerTypeManual, ProfileID: "default", DefaultCategoryCode: "DEFAULT-CAT", Now: now})
	require.NoError(t, err)
	require.Equal(t, 1, run.SuccessCount)
	require.Len(t, lx.upserted, 1)
	require.Equal(t, "KD-MAT", lx.upserted[0].SKUCode)
	require.Equal(t, "piece", lx.upserted[0].BaseUnitCode)
	require.Equal(t, "DEFAULT-CAT", lx.upserted[0].CategoryCode)

	mappedCode, err := mappingSvc.FindRequiredMapping(integrationModel.MappingTypeMaterial, integrationModel.SystemTypeKingdee, "KD-MAT", integrationModel.SystemTypeLingxing, "default")
	require.NoError(t, err)
	require.Equal(t, "LX-KD-MAT", mappedCode)
}

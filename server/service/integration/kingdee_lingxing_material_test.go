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

type fakeLingxingProductClient struct {
	upserted []lingxing.ProductSKUPayload
	err      error
}

func (f *fakeLingxingProductClient) TestConnection(ctx context.Context) error { return nil }
func (f *fakeLingxingProductClient) ListShippedOrCompletedSalesOrders(ctx context.Context, updatedAfter *time.Time, startTime *time.Time, endTime *time.Time) ([]lingxing.SalesOrder, error) {
	return nil, nil
}
func (f *fakeLingxingProductClient) UpsertWarehouse(ctx context.Context, warehouse lingxing.WarehousePayload) (lingxing.WarehouseResult, error) {
	return lingxing.WarehouseResult{}, nil
}
func (f *fakeLingxingProductClient) UpsertProductSKU(ctx context.Context, product lingxing.ProductSKUPayload) (lingxing.ProductSKUResult, error) {
	if f.err != nil {
		return lingxing.ProductSKUResult{}, f.err
	}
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

// materialSyncFixture runs full material syncs of one material.
type materialSyncFixture struct {
	t   *testing.T
	kd  *fakeKingdeeMaterialClient
	lx  *fakeLingxingProductClient
	svc *KingdeeLingxingMaterialService
}

func newMaterialSyncFixture(t *testing.T) *materialSyncFixture {
	db := newIntegrationTestDB(t)
	migrateIntegrationModels(t, db)
	mappingSvc := NewKingdeeLingxingMappingService(db)
	_, err := mappingSvc.SaveMapping(integrationReq.SaveMappingReq{MappingType: "unit", SourceSystem: integrationModel.SystemTypeKingdee, SourceCode: "PCS", TargetSystem: integrationModel.SystemTypeLingxing, TargetCode: "piece", ProfileID: "default", IsActive: true})
	require.NoError(t, err)
	kd, lx := &fakeKingdeeMaterialClient{}, &fakeLingxingProductClient{}
	return &materialSyncFixture{t: t, kd: kd, lx: lx, svc: NewKingdeeLingxingMaterialService(db, mappingSvc, NewKingdeeLingxingStateService(db), kd, lx)}
}

func (f *materialSyncFixture) sync(name string, updatedAt time.Time) (integrationModel.KingdeeLingxingRunLog, error) {
	f.kd.materials = []kingdee.Material{{Code: "KD-MAT", Name: name, BaseUnitCode: "PCS", UpdatedAt: updatedAt}}
	return f.svc.RunMaterialSync(context.Background(), MaterialSyncOptions{TriggerType: integrationModel.TriggerTypeManual, FullSync: true, DefaultCategoryCode: "CAT", Now: updatedAt})
}

func (f *materialSyncFixture) record() integrationModel.KingdeeLingxingRecord {
	var records []integrationModel.KingdeeLingxingRecord
	require.NoError(f.t, f.svc.db.Find(&records).Error)
	require.Len(f.t, records, 1)
	return records[0]
}

func TestMaterialSyncPushesMaterialChangedAfterSuccess(t *testing.T) {
	f := newMaterialSyncFixture(t)
	first := time.Date(2026, 8, 19, 10, 0, 0, 0, time.UTC)
	run, err := f.sync("旧名称", first)
	require.NoError(t, err)
	require.Equal(t, 1, run.SuccessCount)

	changed := first.Add(time.Hour)
	run, err = f.sync("新名称", changed)
	require.NoError(t, err)
	require.Equal(t, 1, run.SuccessCount)
	require.Equal(t, 0, run.SkippedCount)
	require.Len(t, f.lx.upserted, 2)
	require.Equal(t, "新名称", f.lx.upserted[1].Name)
	record := f.record()
	require.Equal(t, integrationModel.SyncStatusSuccess, record.Status)
	require.Equal(t, run.RunID, record.RunID)
	require.True(t, record.SourceUpdatedAt.Equal(changed), record.SourceUpdatedAt)

	run, err = f.sync("新名称", changed)
	require.NoError(t, err)
	require.Equal(t, 1, run.SkippedCount)
	require.Len(t, f.lx.upserted, 2)
}

// Databases keep fewer fractional digits than Kingdee may return, so a stored
// time slightly behind the material's is still the same version.
func TestMaterialSyncIgnoresStoredTimeRounding(t *testing.T) {
	f := newMaterialSyncFixture(t)
	at := time.Date(2026, 8, 19, 10, 0, 0, 470600000, time.UTC)
	run, err := f.sync("名称", at)
	require.NoError(t, err)
	require.Equal(t, 1, run.SuccessCount)
	require.NoError(t, f.svc.db.Model(&integrationModel.KingdeeLingxingRecord{}).Where("1 = 1").Update("source_updated_at", at.Truncate(time.Millisecond)).Error)

	run, err = f.sync("名称", at)
	require.NoError(t, err)
	require.Equal(t, 1, run.SkippedCount)
	require.Len(t, f.lx.upserted, 1)
}

func TestMaterialSyncFailedUpdateGetsFreshRetries(t *testing.T) {
	f := newMaterialSyncFixture(t)
	first := time.Date(2026, 8, 19, 10, 0, 0, 0, time.UTC)
	run, err := f.sync("旧名称", first)
	require.NoError(t, err)
	require.Equal(t, 1, run.SuccessCount)
	require.NoError(t, f.svc.db.Model(&integrationModel.KingdeeLingxingRecord{}).Where("1 = 1").Update("retry_count", 4).Error)

	f.lx.err = errors.New("remote_error: down")
	changed := first.Add(time.Hour)
	run, err = f.sync("新名称", changed)
	require.Error(t, err)
	require.Equal(t, 1, run.FailedCount)
	record := f.record()
	require.Equal(t, integrationModel.SyncStatusFailed, record.Status)
	require.Equal(t, 1, record.RetryCount)

	f.lx.err = nil
	_, err = NewKingdeeLingxingStateService(f.svc.db).MarkRecordsDue([]uint{record.ID}, first)
	require.NoError(t, err)
	run, err = f.sync("新名称", changed)
	require.NoError(t, err)
	require.Equal(t, 1, run.SuccessCount)
	require.Equal(t, "新名称", f.lx.upserted[1].Name)
}

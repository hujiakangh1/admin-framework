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

// A record that failed and is still waiting for its retry window must keep
// the cursor behind it; otherwise later incremental pulls never see it again.

func TestSalesOrderSyncHoldsCursorWhenFailedRecordNotDue(t *testing.T) {
	db := newIntegrationTestDB(t)
	migrateIntegrationModels(t, db)
	mappingSvc := NewKingdeeLingxingMappingService(db)
	stateSvc := NewKingdeeLingxingStateService(db)
	seedSalesOrderMappings(t, mappingSvc)

	t1 := time.Now().UTC().Truncate(time.Second)
	t2 := t1.Add(time.Hour)
	failing := lingxing.SalesOrder{OrderNo: "SO-FAIL", UpdatedAt: t1, BillDate: t1, CustomerCode: "C-MISSING", CurrencyCode: "USD", SaleOrgCode: "SALE-ORG", SettleOrgCode: "SETTLE-ORG", Lines: []lingxing.SalesOrderLine{{SKU: "SKU-1", WarehouseCode: "LX-WH", Quantity: 1}}}
	later := lingxing.SalesOrder{OrderNo: "SO-LATER", UpdatedAt: t2, BillDate: t2, CustomerCode: "C-1", CurrencyCode: "USD", SaleOrgCode: "SALE-ORG", SettleOrgCode: "SETTLE-ORG", Lines: []lingxing.SalesOrderLine{{SKU: "SKU-1", WarehouseCode: "LX-WH", Quantity: 1}}}
	lx := &fakeLingxingOrderClient{orders: []lingxing.SalesOrder{failing}}
	svc := NewKingdeeLingxingSalesOrderService(db, mappingSvc, stateSvc, lx, &fakeKingdeeSalesClient{})

	run, err := svc.RunSalesOrderSync(context.Background(), SalesOrderSyncOptions{ProfileID: "default", Now: t1})
	require.NoError(t, err)
	require.Equal(t, 1, run.FailedCount)

	lx.orders = []lingxing.SalesOrder{failing, later}
	run, err = svc.RunSalesOrderSync(context.Background(), SalesOrderSyncOptions{ProfileID: "default", Now: t1.Add(time.Minute)})
	require.NoError(t, err)
	require.Equal(t, 1, run.SuccessCount)
	require.Equal(t, 1, run.SkippedCount)

	cursor, err := stateSvc.GetCursor(integrationModel.SyncTypeSalesOrderLingxingToKingdee, "default")
	require.NoError(t, err)
	require.Nil(t, cursor.CursorTime)
}

func TestWarehouseSyncHoldsCursorWhenFailedRecordNotDue(t *testing.T) {
	db := newIntegrationTestDB(t)
	migrateIntegrationModels(t, db)
	mappingSvc := NewKingdeeLingxingMappingService(db)
	stateSvc := NewKingdeeLingxingStateService(db)

	t1 := time.Now().UTC().Truncate(time.Second)
	failing := kingdee.Warehouse{Code: "KD-WH-A", Name: "A", OrganizationCode: "KD-ORG", WarehouseType: "ordinary", UpdatedAt: t1}
	later := kingdee.Warehouse{Code: "KD-WH-B", Name: "B", OrganizationCode: "KD-ORG", WarehouseType: "ordinary", UpdatedAt: t1.Add(time.Hour)}
	kd := &fakeKingdeeWarehouseClient{warehouses: []kingdee.Warehouse{failing}}
	svc := NewKingdeeLingxingWarehouseService(db, mappingSvc, stateSvc, kd, &fakeLingxingWarehouseClient{})

	run, err := svc.RunWarehouseSync(context.Background(), WarehouseSyncOptions{ProfileID: "default", Now: t1})
	require.NoError(t, err)
	require.Equal(t, 1, run.FailedCount)

	_, err = mappingSvc.SaveMapping(integrationReq.SaveMappingReq{MappingType: integrationModel.MappingTypeOrganization, SourceSystem: integrationModel.SystemTypeKingdee, SourceCode: "KD-ORG", TargetSystem: integrationModel.SystemTypeLingxing, TargetCode: "LX-ORG", ProfileID: "default", IsActive: true})
	require.NoError(t, err)
	kd.warehouses = []kingdee.Warehouse{failing, later}
	run, err = svc.RunWarehouseSync(context.Background(), WarehouseSyncOptions{ProfileID: "default", Now: t1.Add(time.Minute)})
	require.NoError(t, err)
	require.Equal(t, 1, run.SuccessCount)
	require.Equal(t, 1, run.SkippedCount)

	cursor, err := stateSvc.GetCursor(integrationModel.SyncTypeWarehouseKingdeeToLingxing, "default")
	require.NoError(t, err)
	require.Nil(t, cursor.CursorTime)
}

func TestMaterialSyncHoldsCursorWhenFailedRecordNotDue(t *testing.T) {
	db := newIntegrationTestDB(t)
	migrateIntegrationModels(t, db)
	mappingSvc := NewKingdeeLingxingMappingService(db)
	stateSvc := NewKingdeeLingxingStateService(db)

	t1 := time.Now().UTC().Truncate(time.Second)
	failing := kingdee.Material{Code: "KD-MAT-A", Name: "A", BaseUnitCode: "PCS", UpdatedAt: t1}
	later := kingdee.Material{Code: "KD-MAT-B", Name: "B", BaseUnitCode: "PCS", UpdatedAt: t1.Add(time.Hour)}
	kd := &fakeKingdeeMaterialClient{materials: []kingdee.Material{failing}}
	svc := NewKingdeeLingxingMaterialService(db, mappingSvc, stateSvc, kd, &fakeLingxingProductClient{})
	options := MaterialSyncOptions{ProfileID: "default", DefaultCategoryCode: "CAT", Now: t1}

	run, err := svc.RunMaterialSync(context.Background(), options)
	require.NoError(t, err)
	require.Equal(t, 1, run.FailedCount)

	_, err = mappingSvc.SaveMapping(integrationReq.SaveMappingReq{MappingType: "unit", SourceSystem: integrationModel.SystemTypeKingdee, SourceCode: "PCS", TargetSystem: integrationModel.SystemTypeLingxing, TargetCode: "piece", ProfileID: "default", IsActive: true})
	require.NoError(t, err)
	kd.materials = []kingdee.Material{failing, later}
	options.Now = t1.Add(time.Minute)
	run, err = svc.RunMaterialSync(context.Background(), options)
	require.NoError(t, err)
	require.Equal(t, 1, run.SuccessCount)
	require.Equal(t, 1, run.SkippedCount)

	cursor, err := stateSvc.GetCursor(integrationModel.SyncTypeMaterialKingdeeToLingxing, "default")
	require.NoError(t, err)
	require.Nil(t, cursor.CursorTime)
}

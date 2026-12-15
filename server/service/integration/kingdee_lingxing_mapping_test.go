package integration

import (
	"testing"

	commonReq "github.com/flipped-aurora/gin-vue-admin/server/model/common/request"
	integrationModel "github.com/flipped-aurora/gin-vue-admin/server/model/integration"
	integrationReq "github.com/flipped-aurora/gin-vue-admin/server/model/integration/request"
	"github.com/stretchr/testify/require"
)

func TestFindRequiredMappingReturnsTargetCode(t *testing.T) {
	db := newIntegrationTestDB(t)
	migrateIntegrationModels(t, db)
	svc := NewKingdeeLingxingMappingService(db)

	_, err := svc.SaveMapping(integrationReq.SaveMappingReq{
		MappingType:  integrationModel.MappingTypeMaterial,
		SourceSystem: integrationModel.SystemTypeLingxing, SourceCode: "MSKU-1", SourceName: "MSKU 1",
		TargetSystem: integrationModel.SystemTypeKingdee, TargetCode: "BD-MAT-1", TargetName: "物料1",
		ProfileID: "default", IsActive: true,
	})
	require.NoError(t, err)

	code, err := svc.FindRequiredMapping(integrationModel.MappingTypeMaterial, integrationModel.SystemTypeLingxing, "MSKU-1", integrationModel.SystemTypeKingdee, "default")
	require.NoError(t, err)
	require.Equal(t, "BD-MAT-1", code)
}

func TestFindRequiredMappingFailsWhenMissing(t *testing.T) {
	db := newIntegrationTestDB(t)
	migrateIntegrationModels(t, db)
	svc := NewKingdeeLingxingMappingService(db)

	_, err := svc.FindRequiredMapping(integrationModel.MappingTypeCurrency, integrationModel.SystemTypeLingxing, "USD", integrationModel.SystemTypeKingdee, "default")
	require.ErrorIs(t, err, ErrMappingMissing)
}

func TestUpsertWarehouseMappingUpdatesExistingMapping(t *testing.T) {
	db := newIntegrationTestDB(t)
	migrateIntegrationModels(t, db)
	svc := NewKingdeeLingxingMappingService(db)

	require.NoError(t, svc.UpsertWarehouseMapping("KD-WH", "金蝶仓", "LX-WH-1", "领星仓1", "default"))
	require.NoError(t, svc.UpsertWarehouseMapping("KD-WH", "金蝶仓", "LX-WH-2", "领星仓2", "default"))

	code, err := svc.FindRequiredMapping(integrationModel.MappingTypeWarehouse, integrationModel.SystemTypeKingdee, "KD-WH", integrationModel.SystemTypeLingxing, "default")
	require.NoError(t, err)
	require.Equal(t, "LX-WH-2", code)
}

func TestGetMappingListFiltersByKeyword(t *testing.T) {
	db := newIntegrationTestDB(t)
	migrateIntegrationModels(t, db)
	svc := NewKingdeeLingxingMappingService(db)

	_, err := svc.SaveMapping(integrationReq.SaveMappingReq{
		MappingType:  integrationModel.MappingTypeMaterial,
		SourceSystem: integrationModel.SystemTypeLingxing,
		SourceCode:   "MSKU-1",
		SourceName:   "MSKU 1",
		TargetSystem: integrationModel.SystemTypeKingdee,
		TargetCode:   "BD-MAT-1",
		TargetName:   "物料1",
		ProfileID:    "default",
		IsActive:     true,
	})
	require.NoError(t, err)
	_, err = svc.SaveMapping(integrationReq.SaveMappingReq{
		MappingType:  integrationModel.MappingTypeWarehouse,
		SourceSystem: integrationModel.SystemTypeKingdee,
		SourceCode:   "KD-WH",
		SourceName:   "金蝶仓",
		TargetSystem: integrationModel.SystemTypeLingxing,
		TargetCode:   "LX-WH",
		TargetName:   "领星仓",
		ProfileID:    "default",
		IsActive:     true,
	})
	require.NoError(t, err)

	list, total, err := svc.GetMappingList(integrationReq.MappingListReq{
		PageInfo: commonReq.PageInfo{
			Keyword:  "MSKU",
			Page:     1,
			PageSize: 10,
		},
	})
	require.NoError(t, err)
	require.Equal(t, int64(1), total)
	require.Len(t, list, 1)
	require.Equal(t, "MSKU-1", list[0].SourceCode)
}

func TestUpsertMaterialMappingWritesReverseLookupForSalesOrders(t *testing.T) {
	db := newIntegrationTestDB(t)
	migrateIntegrationModels(t, db)
	svc := NewKingdeeLingxingMappingService(db)

	require.NoError(t, svc.UpsertMaterialMapping("M001", "杯子", "M001", "杯子", "default"))
	require.NoError(t, svc.UpsertMaterialMapping("M001", "杯子", "LX-M001", "杯子", "default"))

	code, err := svc.FindRequiredMapping(integrationModel.MappingTypeMaterial, integrationModel.SystemTypeLingxing, "LX-M001", integrationModel.SystemTypeKingdee, "default")
	require.NoError(t, err)
	require.Equal(t, "M001", code)
	code, err = svc.FindRequiredMapping(integrationModel.MappingTypeMaterial, integrationModel.SystemTypeKingdee, "M001", integrationModel.SystemTypeLingxing, "default")
	require.NoError(t, err)
	require.Equal(t, "LX-M001", code)
}

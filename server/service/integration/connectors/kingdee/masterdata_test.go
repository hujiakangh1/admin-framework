package kingdee

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestListWarehousesFilterAndMapping(t *testing.T) {
	f := newFakeKingdee(t)
	f.handlers["ExecuteBillQuery"] = func(r *http.Request, body map[string]any) string {
		data := queryData(body)
		require.Equal(t, "BD_STOCK", data["FormId"])
		require.Equal(t, "FNumber,FName,FUseOrgId.FNumber,FStockProperty,FAddress,FDescription,FModifyDate", data["FieldKeys"])
		filter := data["FilterString"].(string)
		require.Contains(t, filter, "FForbidStatus='A' AND FDocumentStatus='C' AND FStockProperty='1'")
		require.Contains(t, filter, "FModifyDate > '2026-12-01 08:00:00'")
		require.Contains(t, filter, "FUseOrgId.FNumber='100'")
		require.Equal(t, "FModifyDate ASC,FStockId ASC", data["OrderString"])
		return singlePage(body, []any{"CK001", "深圳仓", "100", "1", "深圳市", "主仓", "2026-12-02T09:30:00.47"})
	}
	after := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	got, err := f.client(`{"useOrgNumber":"100"}`).ListEnabledOrdinaryWarehouses(context.Background(), &after)
	require.NoError(t, err)
	require.Len(t, got, 1)
	w := got[0]
	require.Equal(t, "CK001", w.Code)
	require.Equal(t, "深圳仓", w.Name)
	require.Equal(t, "100", w.OrganizationCode)
	require.Equal(t, "1", w.WarehouseType)
	require.Equal(t, "深圳市", w.Address)
	require.Equal(t, "主仓", w.Remark)
	require.True(t, w.UpdatedAt.Equal(time.Date(2026, 12, 2, 1, 30, 0, 470000000, time.UTC)), w.UpdatedAt)
}

func TestListWarehousesFullSyncHasNoTimeFilter(t *testing.T) {
	f := newFakeKingdee(t)
	f.handlers["ExecuteBillQuery"] = func(r *http.Request, body map[string]any) string {
		require.NotContains(t, queryData(body)["FilterString"], "FModifyDate")
		require.NotContains(t, queryData(body)["FilterString"], "FUseOrgId")
		return `[]`
	}
	_, err := f.client("").ListEnabledOrdinaryWarehouses(context.Background(), nil)
	require.NoError(t, err)
}

func TestListMaterialsFilter(t *testing.T) {
	f := newFakeKingdee(t)
	f.handlers["ExecuteBillQuery"] = func(r *http.Request, body map[string]any) string {
		data := queryData(body)
		require.Equal(t, "BD_MATERIAL", data["FormId"])
		require.Equal(t, "FNumber,FName,FBaseUnitId.FNumber,FMaterialGroup.FNumber,FSpecification,FBARCODE,FGROSSWEIGHT,FVOLUME,FDescription,FModifyDate,FUseOrgId.FNumber", data["FieldKeys"])
		require.Contains(t, data["FilterString"], "FForbidStatus='A' AND FDocumentStatus='C' AND FIsSale='1' AND FErpClsID IN ('1','2')")
		require.Equal(t, "FModifyDate ASC,FMaterialId ASC", data["OrderString"])
		return `[]`
	}
	_, err := f.client("").ListSellableOrdinaryMaterials(context.Background(), nil)
	require.NoError(t, err)
}

func TestListMaterialsDedupesByNumberKeepingLatest(t *testing.T) {
	f := newFakeKingdee(t)
	f.handlers["ExecuteBillQuery"] = func(r *http.Request, body map[string]any) string {
		return singlePage(body,
			[]any{"M001", "杯子", "Pcs", "CUP", "500ml", "690001", 0.35, 0.001, "旧", "2026-12-01 10:00:00", "100"},
			[]any{"M002", "盘子", "Pcs", "DISH", "", "", 0, 0, "", "2026-12-01 11:00:00", "100"},
			[]any{"M001", "杯子", "Pcs", "CUP", "500ml", "690001", 0.35, 0.001, "新", "2026-12-02 10:00:00", "200"},
		)
	}
	got, err := f.client("").ListSellableOrdinaryMaterials(context.Background(), nil)
	require.NoError(t, err)
	require.Len(t, got, 2)
	require.Equal(t, "M002", got[0].Code)
	require.Equal(t, "M001", got[1].Code)
	require.Equal(t, "新", got[1].Remark)
	require.Equal(t, Material{Code: "M001", Name: "杯子", BaseUnitCode: "Pcs", CategoryCode: "CUP", Specification: "500ml", Barcode: "690001", Weight: 0.35, Volume: 0.001, Remark: "新", UpdatedAt: got[1].UpdatedAt}, got[1])
}

func TestListMaterialsHandlesNullCells(t *testing.T) {
	f := newFakeKingdee(t)
	f.handlers["ExecuteBillQuery"] = func(r *http.Request, body map[string]any) string {
		return singlePage(body, []any{"M003", "碗", nil, nil, nil, nil, "0.35", nil, nil, "2026-12-01 10:00:00", nil})
	}
	got, err := f.client("").ListSellableOrdinaryMaterials(context.Background(), nil)
	require.NoError(t, err)
	require.Equal(t, "", got[0].Barcode)
	require.Equal(t, 0.35, got[0].Weight)
}

func TestListMaterialsRejectsBadModifyDate(t *testing.T) {
	f := newFakeKingdee(t)
	f.handlers["ExecuteBillQuery"] = func(r *http.Request, body map[string]any) string {
		return singlePage(body, []any{"M003", "碗", nil, nil, nil, nil, nil, nil, nil, "bad", nil})
	}
	_, err := f.client("").ListSellableOrdinaryMaterials(context.Background(), nil)
	require.Error(t, err)
	require.Contains(t, err.Error(), "invalid_response:")
	require.Contains(t, err.Error(), "M003")
}

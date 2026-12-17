package lingxing

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

const (
	warehousePath = "/erp/sc/data/local_inventory/warehouse"
	productPath   = "/erp/sc/routing/storage/product/set"
)

func warehouseHandler(byType map[float64]string, seen map[float64]int) func(*http.Request, map[string]any) string {
	return func(r *http.Request, body map[string]any) string {
		kind := body["type"].(float64)
		seen[kind]++
		if body["is_deleted"].(float64) != 0 {
			panic("is_deleted must be 0")
		}
		data := byType[kind]
		return `{"code":0,"total":` + map[bool]string{true: "0", false: "1"}[data == ""] + `,"data":[` + data + `]}`
	}
}

func TestUpsertWarehouseMatchesByTrimmedName(t *testing.T) {
	f := newFakeLingxing(t)
	seen := map[float64]int{}
	f.handlers[warehousePath] = warehouseHandler(map[float64]string{1: `{"wid":12,"type":1,"name":"深圳仓 "}`}, seen)
	got, err := f.client("").UpsertWarehouse(context.Background(), WarehousePayload{Code: "CK001", Name: " 深圳仓"})
	require.NoError(t, err)
	require.Equal(t, WarehouseResult{WarehouseID: "12", WarehouseCode: "12"}, got)
}

func TestUpsertWarehouseListsOnceAndCoversTypes1And3(t *testing.T) {
	f := newFakeLingxing(t)
	seen := map[float64]int{}
	f.handlers[warehousePath] = warehouseHandler(map[float64]string{1: `{"wid":12,"type":1,"name":"深圳仓"}`, 3: `{"wid":30,"type":3,"name":"美西仓"}`}, seen)
	c := f.client("")
	got, err := c.UpsertWarehouse(context.Background(), WarehousePayload{Name: "美西仓"})
	require.NoError(t, err)
	require.Equal(t, "30", got.WarehouseID)
	_, err = c.UpsertWarehouse(context.Background(), WarehousePayload{Name: "深圳仓"})
	require.NoError(t, err)
	require.Equal(t, map[float64]int{1: 1, 3: 1}, seen)
}

func TestUpsertWarehouseNotFound(t *testing.T) {
	f := newFakeLingxing(t)
	f.handlers[warehousePath] = warehouseHandler(map[float64]string{}, map[float64]int{})
	_, err := f.client("").UpsertWarehouse(context.Background(), WarehousePayload{Name: "广州仓"})
	require.Error(t, err)
	require.True(t, strings.HasPrefix(err.Error(), "not_found:"), err.Error())
	require.Contains(t, err.Error(), "广州仓")
}

func TestUpsertWarehouseDuplicateName(t *testing.T) {
	f := newFakeLingxing(t)
	f.handlers[warehousePath] = warehouseHandler(map[float64]string{1: `{"wid":1,"type":1,"name":"深圳仓"}`, 3: `{"wid":2,"type":3,"name":"深圳仓"}`}, map[float64]int{})
	_, err := f.client("").UpsertWarehouse(context.Background(), WarehousePayload{Name: "深圳仓"})
	require.Error(t, err)
	require.True(t, strings.HasPrefix(err.Error(), "conflict:"), err.Error())
}

func TestUpsertProductSKUSendsBody(t *testing.T) {
	f := newFakeLingxing(t)
	f.handlers[productPath] = func(r *http.Request, body map[string]any) string {
		require.Equal(t, map[string]any{
			"sku":                     "M001",
			"product_name":            "杯子",
			"unit":                    "Pcs",
			"model":                   "500ml",
			"category":                "CUP",
			"cg_product_gross_weight": float64(350),
		}, body)
		return `{"code":0,"data":{"product_id":99,"sku":"M001","sku_identifier":""}}`
	}
	got, err := f.client("").UpsertProductSKU(context.Background(), ProductSKUPayload{ExternalCode: "M001", SKUCode: "M001", Name: "杯子", BaseUnitCode: "Pcs", Specification: "500ml", CategoryCode: "CUP", Weight: 0.35})
	require.NoError(t, err)
	require.Equal(t, ProductSKUResult{ProductID: "99", SKUID: "99", SKUCode: "M001"}, got)
}

func TestUpsertProductSKUFallsBackToExternalCode(t *testing.T) {
	f := newFakeLingxing(t)
	f.handlers[productPath] = func(r *http.Request, body map[string]any) string {
		require.Equal(t, "M002", body["sku"])
		return `{"code":0,"data":{"product_id":"7","sku":"M002"}}`
	}
	got, err := f.client("").UpsertProductSKU(context.Background(), ProductSKUPayload{ExternalCode: "M002", Name: "盘子"})
	require.NoError(t, err)
	require.Equal(t, "7", got.ProductID)
}

func TestUpsertProductSKUMissingProductID(t *testing.T) {
	f := newFakeLingxing(t)
	f.handlers[productPath] = func(r *http.Request, body map[string]any) string {
		return `{"code":0,"data":{"sku":"M001"}}`
	}
	_, err := f.client("").UpsertProductSKU(context.Background(), ProductSKUPayload{SKUCode: "M001", Name: "杯子"})
	require.Error(t, err)
	require.True(t, strings.HasPrefix(err.Error(), "invalid_response:"), err.Error())
}

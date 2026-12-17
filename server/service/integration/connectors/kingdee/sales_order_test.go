package kingdee

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

const salesOptions = `{"externalOrderNoField":"F_ABC_LxOrderNo","taxRate":13}`

func TestFindSalesOrderRequiresField(t *testing.T) {
	f := newFakeKingdee(t)
	_, err := f.client("").FindSalesOrderByExternalNo(context.Background(), "111")
	require.Error(t, err)
	require.True(t, strings.HasPrefix(err.Error(), "configuration_error:"), err.Error())
	require.Contains(t, err.Error(), "externalOrderNoField")
	require.Zero(t, f.logins.Load())
	_, err = f.client("").CreateSalesOrder(context.Background(), SalesOrderPayload{ExternalOrderNo: "111"})
	require.Error(t, err)
	require.True(t, strings.HasPrefix(err.Error(), "configuration_error:"), err.Error())
}

func TestFindSalesOrderEscapesQuote(t *testing.T) {
	f := newFakeKingdee(t)
	f.handlers["ExecuteBillQuery"] = func(r *http.Request, body map[string]any) string {
		data := queryData(body)
		require.Equal(t, "SAL_SaleOrder", data["FormId"])
		require.Equal(t, "FID,FBillNo", data["FieldKeys"])
		require.Equal(t, "F_ABC_LxOrderNo = '111-2''3'", data["FilterString"])
		require.Equal(t, float64(1), data["Limit"])
		return `[]`
	}
	got, err := f.client(salesOptions).FindSalesOrderByExternalNo(context.Background(), "111-2'3")
	require.NoError(t, err)
	require.Nil(t, got)
}

func TestFindSalesOrderFound(t *testing.T) {
	f := newFakeKingdee(t)
	f.handlers["ExecuteBillQuery"] = func(r *http.Request, body map[string]any) string {
		return `[[100001,"XSDD0001"]]`
	}
	got, err := f.client(salesOptions).FindSalesOrderByExternalNo(context.Background(), "111")
	require.NoError(t, err)
	require.Equal(t, &SalesOrderResult{BillID: "100001", BillNo: "XSDD0001"}, got)
	require.Equal(t, int32(1), f.count("ExecuteBillQuery").Load())
}

func samplePayload() SalesOrderPayload {
	return SalesOrderPayload{
		ExternalOrderNo: "111-222",
		BillDate:        time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC),
		CustomerCode:    "CUST01",
		SaleOrgCode:     "100",
		SettleOrgCode:   "101",
		CurrencyCode:    "PRE007",
		StoreName:       "Store-A",
		PlatformName:    "Amazon.com",
		Remark:          "AFN",
		Lines:           []SalesOrderLinePayload{{MaterialCode: "M001", WarehouseCode: "CK001", Quantity: 2, UnitPrice: 12.5, Amount: 25}},
	}
}

func TestCreateSalesOrderBuildsModel(t *testing.T) {
	f := newFakeKingdee(t)
	f.handlers["Save"] = func(r *http.Request, body map[string]any) string {
		require.Equal(t, "SAL_SaleOrder", body["formid"])
		data := body["data"].(map[string]any)
		require.Equal(t, false, data["IsAutoSubmitAndAudit"])
		require.Equal(t, true, data["IsVerifyBaseDataField"])
		model := data["Model"].(map[string]any)
		require.Equal(t, map[string]any{"FNUMBER": "XSDD01_SYS"}, model["FBillTypeID"])
		require.Equal(t, "2026-12-01 08:00:00", model["FDate"])
		require.Equal(t, map[string]any{"FNumber": "100"}, model["FSaleOrgId"])
		require.Equal(t, map[string]any{"FNumber": "CUST01"}, model["FCustId"])
		require.NotContains(t, model, "FSalerId")
		require.NotContains(t, model, "FSaleDeptId")
		require.Equal(t, "111-222", model["F_ABC_LxOrderNo"])
		require.Equal(t, "Amazon.com / Store-A / AFN", model["FNote"])
		require.Equal(t, map[string]any{"FSettleCurrId": map[string]any{"FNumber": "PRE007"}, "FIsIncludedTax": true}, model["FSaleOrderFinance"])
		entries := model["FSaleOrderEntry"].([]any)
		require.Len(t, entries, 1)
		require.Equal(t, map[string]any{
			"FMaterialId":   map[string]any{"FNumber": "M001"},
			"FQty":          float64(2),
			"FTaxPrice":     12.5,
			"FEntryTaxRate": float64(13),
			"FDeliveryDate": "2026-12-01 08:00:00",
			"FSettleOrgIds": map[string]any{"FNumber": "101"},
			"FSOStockId":    map[string]any{"FNumber": "CK001"},
		}, entries[0])
		return `{"Result":{"ResponseStatus":{"IsSuccess":true},"Id":100002,"Number":"XSDD0002"}}`
	}
	got, err := f.client(salesOptions).CreateSalesOrder(context.Background(), samplePayload())
	require.NoError(t, err)
	require.Equal(t, SalesOrderResult{BillNo: "XSDD0002", BillID: "100002"}, got)
}

func TestCreateSalesOrderSendsSalerAndDept(t *testing.T) {
	f := newFakeKingdee(t)
	f.handlers["Save"] = func(r *http.Request, body map[string]any) string {
		model := body["data"].(map[string]any)["Model"].(map[string]any)
		require.Equal(t, map[string]any{"FNumber": "S01"}, model["FSalerId"])
		require.Equal(t, map[string]any{"FNumber": "D01"}, model["FSaleDeptId"])
		require.Equal(t, map[string]any{"FNUMBER": "XSDD02"}, model["FBillTypeID"])
		return `{"Result":{"ResponseStatus":{"IsSuccess":true},"Id":"100003","Number":"XSDD0003"}}`
	}
	got, err := f.client(`{"externalOrderNoField":"F_ABC_LxOrderNo","salerNumber":"S01","saleDeptNumber":"D01","salesOrderBillType":"XSDD02"}`).CreateSalesOrder(context.Background(), samplePayload())
	require.NoError(t, err)
	require.Equal(t, "100003", got.BillID)
}

func TestCreateSalesOrderTruncatesKingdeeErrors(t *testing.T) {
	f := newFakeKingdee(t)
	first, second := strings.Repeat("甲", 150), strings.Repeat("乙", 150)
	f.handlers["Save"] = func(r *http.Request, body map[string]any) string {
		return `{"Result":{"ResponseStatus":{"IsSuccess":false,"MsgCode":11,"Errors":[{"Message":"` + first + `"},{"Message":"` + second + `"}]},"Id":"","Number":""}}`
	}
	_, err := f.client(salesOptions).CreateSalesOrder(context.Background(), samplePayload())
	require.Error(t, err)
	prefix := "remote_error: kingdee sales order save failed: "
	require.True(t, strings.HasPrefix(err.Error(), prefix), err.Error())
	require.LessOrEqual(t, len([]rune(strings.TrimPrefix(err.Error(), prefix))), 201)
	require.Contains(t, err.Error(), "甲甲甲")
}

func TestCreateSalesOrderRequiresBillNumber(t *testing.T) {
	f := newFakeKingdee(t)
	f.handlers["Save"] = func(r *http.Request, body map[string]any) string {
		return `{"Result":{"ResponseStatus":{"IsSuccess":true},"Id":5,"Number":""}}`
	}
	_, err := f.client(salesOptions).CreateSalesOrder(context.Background(), samplePayload())
	require.Error(t, err)
	require.True(t, strings.HasPrefix(err.Error(), "invalid_response:"), err.Error())
}

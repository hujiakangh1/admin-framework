package lingxing

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

const (
	ordersPath = "/erp/sc/data/mws/orders"
	detailPath = "/erp/sc/data/mws/orderDetail"
)

func listOrder(id string, extra string) string {
	if extra != "" {
		extra = "," + extra
	}
	return fmt.Sprintf(`{"amazon_order_id":%q,"seller_name":"Store-A","sales_channel":"Amazon.com","fulfillment_channel":"AFN","order_status":"Shipped","is_mcf_order":0,"order_total_currency_code":"USD","purchase_date_local":"2026-12-14 10:00:00","gmt_modified":"2026-12-15 11:00:00","item_list":[{"local_sku":"LSKU-1","seller_sku":"MSKU-1","quantity_ordered":2}]%s}`, id, extra)
}

func ordersPage(total int, orders ...string) string {
	return fmt.Sprintf(`{"code":0,"msg":"","total":%d,"data":[%s]}`, total, strings.Join(orders, ","))
}

func emptyDetail(r *http.Request, body map[string]any) string {
	return `{"code":0,"data":[]}`
}

func TestListOrdersSendsFiltersAndMapsFields(t *testing.T) {
	f := newFakeLingxing(t)
	f.handlers[ordersPath] = func(r *http.Request, body map[string]any) string {
		require.Equal(t, float64(1000), body["length"])
		require.Equal(t, float64(0), body["offset"])
		require.Equal(t, float64(2), body["date_type"])
		require.Equal(t, float64(2), body["sort_desc_by_date_type"])
		require.Equal(t, []any{"Shipped"}, body["order_status"])
		return ordersPage(3, listOrder("A1", ""), listOrder("A2", ""), listOrder("A3", ""))
	}
	f.handlers[detailPath] = emptyDetail
	start := time.Date(2026, 12, 14, 0, 0, 0, 0, time.UTC)
	end := time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC)
	orders, err := f.client("").ListShippedOrCompletedSalesOrders(context.Background(), nil, &start, &end)
	require.NoError(t, err)
	require.Len(t, orders, 3)
	o := orders[0]
	require.Equal(t, "A1", o.OrderNo)
	require.True(t, o.UpdatedAt.Equal(time.Date(2026, 12, 15, 3, 0, 0, 0, time.UTC)), o.UpdatedAt)
	require.Equal(t, "2026-12-14 10:00:00", o.BillDate.In(chinaForTest()).Format("2006-01-02 15:04:05"))
	require.Equal(t, "Store-A", o.CustomerCode)
	require.Equal(t, "Store-A", o.SaleOrgCode)
	require.Equal(t, "Store-A", o.SettleOrgCode)
	require.Equal(t, "Store-A", o.StoreName)
	require.Equal(t, "USD", o.CurrencyCode)
	require.Equal(t, "Amazon.com", o.PlatformName)
	require.Equal(t, "AFN", o.Remark)
	// The list lines are kept only when a detail exists; with no detail the
	// order carries no lines (see TestListOrdersDropsLinesWhenDetailMissing).
	require.Empty(t, o.Lines)
}

func TestListOrdersFillsPricesFromDetail(t *testing.T) {
	f := newFakeLingxing(t)
	f.handlers[ordersPath] = func(r *http.Request, body map[string]any) string {
		return ordersPage(1, listOrder("A1", ""))
	}
	f.handlers[detailPath] = func(r *http.Request, body map[string]any) string {
		require.Equal(t, "A1", body["order_id"])
		return `{"code":0,"data":[{"amazon_order_id":"A1","item_list":[{"sku":"LSKU-1","seller_sku":"MSKU-1","quantity_ordered":3,"quantity_shipped":2,"unit_price_amount":"12.50","item_price_amount":25}]}]}`
	}
	orders, err := f.client("").ListShippedOrCompletedSalesOrders(context.Background(), nil, nil, nil)
	require.NoError(t, err)
	require.Equal(t, []SalesOrderLine{{SKU: "LSKU-1", WarehouseCode: "Store-A", Quantity: 2, UnitPrice: 12.5, Amount: 25}}, orders[0].Lines)
}

func TestListOrdersBatchesDetailBy200(t *testing.T) {
	f := newFakeLingxing(t)
	all := make([]string, 0, 201)
	for i := 0; i < 201; i++ {
		all = append(all, listOrder(fmt.Sprintf("A%03d", i), ""))
	}
	f.handlers[ordersPath] = func(r *http.Request, body map[string]any) string {
		return ordersPage(201, all...)
	}
	var batches []int
	f.handlers[detailPath] = func(r *http.Request, body map[string]any) string {
		batches = append(batches, len(strings.Split(body["order_id"].(string), ",")))
		return `{"code":0,"data":[]}`
	}
	orders, err := f.client("").ListShippedOrCompletedSalesOrders(context.Background(), nil, nil, nil)
	require.NoError(t, err)
	require.Len(t, orders, 201)
	require.Equal(t, []int{200, 1}, batches)
}

func TestListOrdersSkipsMCF(t *testing.T) {
	f := newFakeLingxing(t)
	f.handlers[ordersPath] = func(r *http.Request, body map[string]any) string {
		return ordersPage(2, listOrder("A1", ""), strings.Replace(listOrder("M1", ""), `"is_mcf_order":0`, `"is_mcf_order":1`, 1))
	}
	f.handlers[detailPath] = emptyDetail
	orders, err := f.client("").ListShippedOrCompletedSalesOrders(context.Background(), nil, nil, nil)
	require.NoError(t, err)
	require.Len(t, orders, 1)
	require.Equal(t, "A1", orders[0].OrderNo)
}

func TestListOrdersKeepsEmptySKUForMappingError(t *testing.T) {
	f := newFakeLingxing(t)
	f.handlers[ordersPath] = func(r *http.Request, body map[string]any) string {
		return ordersPage(1, listOrder("A1", ""))
	}
	f.handlers[detailPath] = func(r *http.Request, body map[string]any) string {
		return `{"code":0,"data":[{"amazon_order_id":"A1","item_list":[{"sku":"","seller_sku":"MSKU-9","quantity_ordered":1,"quantity_shipped":1,"unit_price_amount":5,"item_price_amount":5}]}]}`
	}
	orders, err := f.client("").ListShippedOrCompletedSalesOrders(context.Background(), nil, nil, nil)
	require.NoError(t, err)
	require.Equal(t, "", orders[0].Lines[0].SKU)
}

func TestListOrdersWindowDefaultsAndSlicing(t *testing.T) {
	f := newFakeLingxing(t)
	var windows [][2]string
	f.handlers[ordersPath] = func(r *http.Request, body map[string]any) string {
		windows = append(windows, [2]string{body["start_date"].(string), body["end_date"].(string)})
		return ordersPage(0)
	}
	f.handlers[detailPath] = emptyDetail
	c := f.client("")
	// now = 2026-12-15 12:00 Beijing; no cursor and no range → last 24 hours.
	_, err := c.ListShippedOrCompletedSalesOrders(context.Background(), nil, nil, nil)
	require.NoError(t, err)
	require.Equal(t, [][2]string{{"2026-12-14 12:00:00", "2026-12-15 12:00:00"}}, windows)

	windows = nil
	_, err = f.client(`{"initialLookbackHours":48}`).ListShippedOrCompletedSalesOrders(context.Background(), nil, nil, nil)
	require.NoError(t, err)
	require.Equal(t, "2026-12-13 12:00:00", windows[0][0])

	windows = nil
	now := c.now()
	start, end := now.Add(-15*24*time.Hour), now
	_, err = c.ListShippedOrCompletedSalesOrders(context.Background(), nil, &start, &end)
	require.NoError(t, err)
	require.Equal(t, [][2]string{
		{"2026-11-30 12:00:00", "2026-12-07 12:00:00"},
		{"2026-12-07 12:00:00", "2026-12-14 12:00:00"},
		{"2026-12-14 12:00:00", "2026-12-15 12:00:00"},
	}, windows)

	windows = nil
	cursor := now.Add(-2 * time.Hour)
	_, err = c.ListShippedOrCompletedSalesOrders(context.Background(), &cursor, nil, nil)
	require.NoError(t, err)
	require.Equal(t, [][2]string{{"2026-12-15 10:00:00", "2026-12-15 12:00:00"}}, windows)
}

func TestListOrdersDedupesAcrossSlices(t *testing.T) {
	f := newFakeLingxing(t)
	f.handlers[ordersPath] = func(r *http.Request, body map[string]any) string {
		return ordersPage(1, listOrder("A1", ""))
	}
	f.handlers[detailPath] = emptyDetail
	c := f.client("")
	now := c.now()
	start := now.Add(-10 * 24 * time.Hour)
	orders, err := c.ListShippedOrCompletedSalesOrders(context.Background(), nil, &start, &now)
	require.NoError(t, err)
	require.Len(t, orders, 1)
}

func TestListOrdersRejectsBadUpdateTime(t *testing.T) {
	f := newFakeLingxing(t)
	f.handlers[ordersPath] = func(r *http.Request, body map[string]any) string {
		return ordersPage(1, strings.Replace(listOrder("A1", ""), `"gmt_modified":"2026-12-15 11:00:00"`, `"gmt_modified":""`, 1))
	}
	f.handlers[detailPath] = emptyDetail
	_, err := f.client("").ListShippedOrCompletedSalesOrders(context.Background(), nil, nil, nil)
	require.Error(t, err)
	require.True(t, strings.HasPrefix(err.Error(), "invalid_response:"), err.Error())
	require.Contains(t, err.Error(), "A1")
}

func chinaForTest() *time.Location { return time.FixedZone("CST", 8*3600) }

func TestListOrdersDropsLinesWhenDetailMissing(t *testing.T) {
	f := newFakeLingxing(t)
	f.handlers[ordersPath] = func(r *http.Request, body map[string]any) string {
		return ordersPage(2, listOrder("A1", ""), listOrder("A2", ""))
	}
	f.handlers[detailPath] = func(r *http.Request, body map[string]any) string {
		return `{"code":0,"data":[{"amazon_order_id":"A1","item_list":[{"sku":"LSKU-1","quantity_ordered":1,"quantity_shipped":1,"unit_price_amount":0,"item_price_amount":30}]}]}`
	}
	orders, err := f.client("").ListShippedOrCompletedSalesOrders(context.Background(), nil, nil, nil)
	require.NoError(t, err)
	require.Len(t, orders, 2)
	// Unit price derived from the amount when Lingxing leaves it at 0.
	require.Equal(t, 30.0, orders[0].Lines[0].UnitPrice)
	// No detail: no priced lines, so the record fails upstream instead of
	// saving a zero-price Kingdee order.
	require.Equal(t, "A2", orders[1].OrderNo)
	require.Empty(t, orders[1].Lines)
}

func TestListOrdersPagesByTimeSoModifiedOrdersDoNotShiftPages(t *testing.T) {
	previous := orderPageSize
	orderPageSize = 2
	t.Cleanup(func() { orderPageSize = previous })

	type row struct {
		id       string
		modified string
	}
	data := []row{{"A1", "2026-12-15 10:00:00"}, {"A2", "2026-12-15 10:05:00"}, {"A3", "2026-12-15 10:10:00"}, {"A4", "2026-12-15 10:15:00"}}
	calls := 0
	f := newFakeLingxing(t)
	f.handlers[ordersPath] = func(r *http.Request, body map[string]any) string {
		calls++
		if calls == 2 {
			// A1 is modified after the first page: it leaves the window and
			// offset paging would shift A3 out of the second page.
			data[0].modified = "2026-12-15 13:00:00"
		}
		start, end := body["start_date"].(string), body["end_date"].(string)
		var inWindow []string
		for _, d := range data {
			if d.modified >= start && d.modified <= end {
				inWindow = append(inWindow, strings.Replace(listOrder(d.id, ""), "2026-12-15 11:00:00", d.modified, 1))
			}
		}
		offset := int(body["offset"].(float64))
		pageEnd := offset + orderPageSize
		if offset > len(inWindow) {
			offset = len(inWindow)
		}
		if pageEnd > len(inWindow) {
			pageEnd = len(inWindow)
		}
		return ordersPage(len(inWindow), inWindow[offset:pageEnd]...)
	}
	f.handlers[detailPath] = emptyDetail
	orders, err := f.client("").ListShippedOrCompletedSalesOrders(context.Background(), nil, nil, nil)
	require.NoError(t, err)
	var ids []string
	for _, o := range orders {
		ids = append(ids, o.OrderNo)
	}
	require.ElementsMatch(t, []string{"A1", "A2", "A3", "A4"}, ids)
}

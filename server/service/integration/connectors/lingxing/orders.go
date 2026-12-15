package lingxing

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/transport"
)

const (
	orderPageSize    = 1000
	orderDetailBatch = 200
	orderWindow      = 7 * 24 * time.Hour
)

// flexFloat accepts Lingxing numbers sent as JSON numbers, numeric strings,
// empty strings or null.
type flexFloat float64

func (f *flexFloat) UnmarshalJSON(data []byte) error {
	text := strings.Trim(strings.TrimSpace(string(data)), `"`)
	if text == "" || text == "null" {
		*f = 0
		return nil
	}
	v, err := json.Number(text).Float64()
	if err != nil {
		return err
	}
	*f = flexFloat(v)
	return nil
}

type amazonOrder struct {
	AmazonOrderID      string    `json:"amazon_order_id"`
	SellerName         string    `json:"seller_name"`
	SalesChannel       string    `json:"sales_channel"`
	FulfillmentChannel string    `json:"fulfillment_channel"`
	IsMCFOrder         flexFloat `json:"is_mcf_order"`
	CurrencyCode       string    `json:"order_total_currency_code"`
	PurchaseDateLocal  string    `json:"purchase_date_local"`
	GmtModified        string    `json:"gmt_modified"`
	Items              []struct {
		LocalSKU        string    `json:"local_sku"`
		QuantityOrdered flexFloat `json:"quantity_ordered"`
	} `json:"item_list"`
}

type amazonOrderDetail struct {
	AmazonOrderID string `json:"amazon_order_id"`
	Items         []struct {
		SKU             string    `json:"sku"`
		QuantityOrdered flexFloat `json:"quantity_ordered"`
		QuantityShipped flexFloat `json:"quantity_shipped"`
		UnitPrice       flexFloat `json:"unit_price_amount"`
		ItemPrice       flexFloat `json:"item_price_amount"`
	} `json:"item_list"`
}

// ListShippedOrCompletedSalesOrders pulls shipped Amazon orders by Lingxing
// modify time (Beijing time) and fills line prices from the order details.
func (c *HTTPClient) ListShippedOrCompletedSalesOrders(ctx context.Context, updatedAfter *time.Time, startTime *time.Time, endTime *time.Time) ([]SalesOrder, error) {
	options, err := transport.ParseOptions("lingxing", c.config.ExtraConfigJSON)
	if err != nil {
		return nil, fmt.Errorf("configuration_error: %v", err)
	}
	now := c.now()
	start := now.Add(-time.Duration(options.InitialLookbackHours) * time.Hour)
	if updatedAfter != nil {
		start = *updatedAfter
	}
	if startTime != nil {
		start = *startTime
	}
	end := now
	if endTime != nil {
		end = *endTime
	}

	var orders []SalesOrder
	seen := map[string]bool{}
	for from := start; from.Before(end); from = from.Add(orderWindow) {
		to := from.Add(orderWindow)
		if to.After(end) {
			to = end
		}
		page, err := c.listOrderWindow(ctx, from, to)
		if err != nil {
			return nil, err
		}
		for _, raw := range page {
			if raw.IsMCFOrder == 1 || seen[raw.AmazonOrderID] {
				continue
			}
			seen[raw.AmazonOrderID] = true
			order, err := mapAmazonOrder(raw)
			if err != nil {
				return nil, err
			}
			orders = append(orders, order)
		}
	}
	if err := c.fillOrderDetails(ctx, orders); err != nil {
		return nil, err
	}
	return orders, nil
}

func (c *HTTPClient) listOrderWindow(ctx context.Context, from, to time.Time) ([]amazonOrder, error) {
	var all []amazonOrder
	for offset := 0; ; {
		var resp struct {
			Total int           `json:"total"`
			Data  []amazonOrder `json:"data"`
		}
		body := map[string]any{
			"start_date":             from.In(transport.ChinaTime).Format(transport.TimeLayout),
			"end_date":               to.In(transport.ChinaTime).Format(transport.TimeLayout),
			"date_type":              2,
			"sort_desc_by_date_type": 2,
			"order_status":           []string{"Shipped"},
			"offset":                 offset,
			"length":                 orderPageSize,
		}
		if err := c.call(ctx, "erp/sc/data/mws/orders", "lingxing amazon order list", body, &resp); err != nil {
			return nil, err
		}
		all = append(all, resp.Data...)
		offset += len(resp.Data)
		if len(resp.Data) == 0 || offset >= resp.Total {
			return all, nil
		}
	}
}

func mapAmazonOrder(raw amazonOrder) (SalesOrder, error) {
	updatedAt, err := transport.ParseChinaTime(raw.GmtModified)
	if err != nil {
		return SalesOrder{}, fmt.Errorf("invalid_response: lingxing order %s has an invalid update time", raw.AmazonOrderID)
	}
	// Site-local wall clock kept as is, so the Kingdee bill date shows the
	// marketplace's order date.
	billDate, err := transport.ParseChinaTime(raw.PurchaseDateLocal)
	if err != nil {
		billDate = updatedAt
	}
	store := raw.SellerName
	order := SalesOrder{
		OrderNo:       raw.AmazonOrderID,
		UpdatedAt:     updatedAt,
		BillDate:      billDate,
		CustomerCode:  store,
		CurrencyCode:  raw.CurrencyCode,
		SaleOrgCode:   store,
		SettleOrgCode: store,
		StoreName:     store,
		PlatformName:  raw.SalesChannel,
		Remark:        raw.FulfillmentChannel,
	}
	for _, item := range raw.Items {
		order.Lines = append(order.Lines, SalesOrderLine{SKU: item.LocalSKU, WarehouseCode: store, Quantity: float64(item.QuantityOrdered)})
	}
	return order, nil
}

func (c *HTTPClient) fillOrderDetails(ctx context.Context, orders []SalesOrder) error {
	for start := 0; start < len(orders); start += orderDetailBatch {
		end := start + orderDetailBatch
		if end > len(orders) {
			end = len(orders)
		}
		ids := make([]string, 0, end-start)
		for _, order := range orders[start:end] {
			ids = append(ids, order.OrderNo)
		}
		var resp struct {
			Data []amazonOrderDetail `json:"data"`
		}
		if err := c.call(ctx, "erp/sc/data/mws/orderDetail", "lingxing amazon order detail", map[string]any{"order_id": strings.Join(ids, ",")}, &resp); err != nil {
			return err
		}
		details := make(map[string]amazonOrderDetail, len(resp.Data))
		for _, detail := range resp.Data {
			details[detail.AmazonOrderID] = detail
		}
		for i := start; i < end; i++ {
			detail, ok := details[orders[i].OrderNo]
			if !ok || len(detail.Items) == 0 {
				continue
			}
			lines := make([]SalesOrderLine, 0, len(detail.Items))
			for _, item := range detail.Items {
				quantity := float64(item.QuantityShipped)
				if quantity == 0 {
					quantity = float64(item.QuantityOrdered)
				}
				lines = append(lines, SalesOrderLine{SKU: item.SKU, WarehouseCode: orders[i].StoreName, Quantity: quantity, UnitPrice: float64(item.UnitPrice), Amount: float64(item.ItemPrice)})
			}
			orders[i].Lines = lines
		}
	}
	return nil
}

package kingdee

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/transport"
)

const salesOrderForm = "SAL_SaleOrder"

// salesOrderOptions returns the parsed options once the Lingxing order
// number field, which guards against duplicate orders, is configured.
func (c *HTTPClient) salesOrderOptions() (transport.AuthOptions, error) {
	options, err := c.options()
	if err != nil {
		return options, err
	}
	if options.ExternalOrderNoField == "" {
		return options, transport.WithClass(transport.ClassConnection, errors.New("configuration_error: 未配置金蝶销售订单的领星单号字段（externalOrderNoField），请在连接配置中填写"))
	}
	return options, nil
}

func (c *HTTPClient) FindSalesOrderByExternalNo(ctx context.Context, externalNo string) (*SalesOrderResult, error) {
	options, err := c.salesOrderOptions()
	if err != nil {
		return nil, err
	}
	query := billQuery{FormID: salesOrderForm, FieldKeys: "FID,FBillNo", FilterString: options.ExternalOrderNoField + " = " + quote(externalNo)}
	rows, err := c.queryPage(ctx, query, 0, 1, "kingdee sales order lookup")
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, nil
	}
	return &SalesOrderResult{BillID: cellString(rows[0], 0), BillNo: cellString(rows[0], 1)}, nil
}

func (c *HTTPClient) CreateSalesOrder(ctx context.Context, payload SalesOrderPayload) (SalesOrderResult, error) {
	options, err := c.salesOrderOptions()
	if err != nil {
		return SalesOrderResult{}, err
	}
	billDate := payload.BillDate.In(transport.ChinaTime).Format(transport.TimeLayout)
	model := map[string]any{
		"FBillTypeID":                map[string]string{"FNUMBER": options.SalesOrderBillType},
		"FDate":                      billDate,
		"FSaleOrgId":                 number(payload.SaleOrgCode),
		"FCustId":                    number(payload.CustomerCode),
		options.ExternalOrderNoField: payload.ExternalOrderNo,
		"FNote":                      transport.Truncate(joinNonEmpty(" / ", payload.PlatformName, payload.StoreName, payload.Remark), 255),
		"FSaleOrderFinance":          map[string]any{"FSettleCurrId": number(payload.CurrencyCode), "FIsIncludedTax": true},
	}
	if options.SalerNumber != "" {
		model["FSalerId"] = number(options.SalerNumber)
	}
	if options.SaleDeptNumber != "" {
		model["FSaleDeptId"] = number(options.SaleDeptNumber)
	}
	entries := make([]map[string]any, 0, len(payload.Lines))
	for _, line := range payload.Lines {
		entries = append(entries, map[string]any{
			"FMaterialId":   number(line.MaterialCode),
			"FQty":          line.Quantity,
			"FTaxPrice":     line.UnitPrice,
			"FEntryTaxRate": options.EffectiveTaxRate(),
			"FDeliveryDate": billDate,
			"FSettleOrgIds": number(payload.SettleOrgCode),
			"FSOStockId":    number(line.WarehouseCode),
		})
	}
	model["FSaleOrderEntry"] = entries

	request := map[string]any{"formid": salesOrderForm, "data": map[string]any{
		"IsAutoSubmitAndAudit":  false,
		"IsVerifyBaseDataField": true,
		"Model":                 model,
	}}
	data, err := c.invoke(ctx, "Save", "kingdee sales order save", request)
	if err != nil {
		return SalesOrderResult{}, err
	}
	status, ok := statusOf(data)
	if !ok {
		return SalesOrderResult{}, transport.WithClass(lostReply(true), errors.New("invalid_response: kingdee sales order save returned an unexpected response"))
	}
	if !status.IsSuccess {
		return SalesOrderResult{}, rejection(status, "kingdee sales order save", true)
	}
	var result struct {
		Result struct {
			ID     any    `json:"Id"`
			Number string `json:"Number"`
		} `json:"Result"`
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	if decoder.Decode(&result) != nil || strings.TrimSpace(result.Result.Number) == "" {
		return SalesOrderResult{}, transport.WithClass(lostReply(true), errors.New("invalid_response: kingdee sales order save did not return a bill number"))
	}
	return SalesOrderResult{BillNo: result.Result.Number, BillID: cellString([]any{result.Result.ID}, 0)}, nil
}

func number(code string) map[string]string {
	return map[string]string{"FNumber": code}
}

func joinNonEmpty(sep string, parts ...string) string {
	kept := make([]string, 0, len(parts))
	for _, part := range parts {
		if strings.TrimSpace(part) != "" {
			kept = append(kept, strings.TrimSpace(part))
		}
	}
	return strings.Join(kept, sep)
}

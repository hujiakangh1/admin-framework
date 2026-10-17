package lingxing

import (
	"context"
	"errors"
	"net/http"
	"time"

	integrationModel "github.com/flipped-aurora/gin-vue-admin/server/model/integration"
)

type HTTPClient struct {
	config     integrationModel.KingdeeLingxingConfig
	httpClient *http.Client
}

func NewHTTPClient(config integrationModel.KingdeeLingxingConfig, httpClient *http.Client) *HTTPClient {
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 30 * time.Second}
	}
	return &HTTPClient{config: config, httpClient: httpClient}
}

func (c *HTTPClient) TestConnection(ctx context.Context) error {
	if c.config.BaseURL == "" {
		return errors.New("lingxing base url is required")
	}
	return nil
}

func (c *HTTPClient) ListShippedOrCompletedSalesOrders(ctx context.Context, updatedAfter *time.Time, startTime *time.Time, endTime *time.Time) ([]SalesOrder, error) {
	return nil, errors.New("lingxing sales order API is not configured")
}

func (c *HTTPClient) UpsertWarehouse(ctx context.Context, warehouse WarehousePayload) (WarehouseResult, error) {
	return WarehouseResult{}, errors.New("lingxing warehouse API is not configured")
}

func (c *HTTPClient) UpsertProductSKU(ctx context.Context, product ProductSKUPayload) (ProductSKUResult, error) {
	return ProductSKUResult{}, errors.New("lingxing product SKU API is not configured")
}

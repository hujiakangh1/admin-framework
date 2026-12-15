package lingxing

import (
	"context"
	"fmt"
	"net/http"
	"time"

	integrationModel "github.com/flipped-aurora/gin-vue-admin/server/model/integration"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/transport"
)

type HTTPClient struct {
	config      integrationModel.KingdeeLingxingConfig
	httpClient  *http.Client
	credentials transport.Credentials
	now         func() time.Time

	// Session state lives for one client, which the runtime builds per sync run.
	accessToken  string
	refreshToken string
}

func NewHTTPClient(config integrationModel.KingdeeLingxingConfig, httpClient *http.Client, credentials ...transport.Credentials) *HTTPClient {
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 30 * time.Second}
	}
	client := &HTTPClient{config: config, httpClient: httpClient, now: time.Now}
	if len(credentials) > 0 {
		client.credentials = credentials[0]
	}
	return client
}

func (c *HTTPClient) TestConnection(ctx context.Context) error {
	return c.fetchToken(ctx)
}

func (c *HTTPClient) ListShippedOrCompletedSalesOrders(ctx context.Context, updatedAfter *time.Time, startTime *time.Time, endTime *time.Time) ([]SalesOrder, error) {
	return nil, fmt.Errorf("%w: lingxing sales order list API is not implemented", transport.ErrNotImplemented)
}

func (c *HTTPClient) UpsertWarehouse(ctx context.Context, warehouse WarehousePayload) (WarehouseResult, error) {
	return WarehouseResult{}, fmt.Errorf("%w: lingxing warehouse upsert API is not implemented", transport.ErrNotImplemented)
}

func (c *HTTPClient) UpsertProductSKU(ctx context.Context, product ProductSKUPayload) (ProductSKUResult, error) {
	return ProductSKUResult{}, fmt.Errorf("%w: lingxing product SKU upsert API is not implemented", transport.ErrNotImplemented)
}

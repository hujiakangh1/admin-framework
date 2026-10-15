package kingdee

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
		return errors.New("kingdee base url is required")
	}
	return nil
}

func (c *HTTPClient) ListEnabledOrdinaryWarehouses(ctx context.Context, updatedAfter *time.Time) ([]Warehouse, error) {
	return nil, errors.New("kingdee warehouse API is not configured")
}

func (c *HTTPClient) ListSellableOrdinaryMaterials(ctx context.Context, updatedAfter *time.Time) ([]Material, error) {
	return nil, errors.New("kingdee material API is not configured")
}

func (c *HTTPClient) FindSalesOrderByExternalNo(ctx context.Context, externalNo string) (*SalesOrderResult, error) {
	return nil, errors.New("kingdee sales order lookup API is not configured")
}

func (c *HTTPClient) CreateSalesOrder(ctx context.Context, payload SalesOrderPayload) (SalesOrderResult, error) {
	return SalesOrderResult{}, errors.New("kingdee sales order create API is not configured")
}

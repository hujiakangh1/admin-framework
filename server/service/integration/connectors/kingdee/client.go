package kingdee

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

	// Session state lives for one client, which the runtime builds per sync run.
	cookies  []*http.Cookie
	loggedIn bool
}

func NewHTTPClient(config integrationModel.KingdeeLingxingConfig, httpClient *http.Client, credentials ...transport.Credentials) *HTTPClient {
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 30 * time.Second}
	}
	client := &HTTPClient{config: config, httpClient: httpClient}
	if len(credentials) > 0 {
		client.credentials = credentials[0]
	}
	return client
}

func (c *HTTPClient) TestConnection(ctx context.Context) error {
	return c.login(ctx)
}

func (c *HTTPClient) FindSalesOrderByExternalNo(ctx context.Context, externalNo string) (*SalesOrderResult, error) {
	return nil, fmt.Errorf("%w: kingdee sales order lookup API is not implemented", transport.ErrNotImplemented)
}

func (c *HTTPClient) CreateSalesOrder(ctx context.Context, payload SalesOrderPayload) (SalesOrderResult, error) {
	return SalesOrderResult{}, fmt.Errorf("%w: kingdee sales order create API is not implemented", transport.ErrNotImplemented)
}

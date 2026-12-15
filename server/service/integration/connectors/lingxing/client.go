package lingxing

import (
	"context"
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
	sleep       func(ctx context.Context, d time.Duration) error

	// Session state lives for one client, which the runtime builds per sync run.
	accessToken  string
	refreshToken string
	warehouses   []lxWarehouse // nil until first loaded
}

func NewHTTPClient(config integrationModel.KingdeeLingxingConfig, httpClient *http.Client, credentials ...transport.Credentials) *HTTPClient {
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 30 * time.Second}
	}
	client := &HTTPClient{config: config, httpClient: httpClient, now: time.Now, sleep: sleepContext}
	if len(credentials) > 0 {
		client.credentials = credentials[0]
	}
	return client
}

func (c *HTTPClient) TestConnection(ctx context.Context) error {
	return c.fetchToken(ctx)
}

func sleepContext(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

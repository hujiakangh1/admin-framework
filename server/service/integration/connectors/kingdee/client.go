package kingdee

import (
	"context"
	"net/http"
	"sync"
	"time"

	integrationModel "github.com/flipped-aurora/gin-vue-admin/server/model/integration"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/transport"
)

type HTTPClient struct {
	config      integrationModel.KingdeeLingxingConfig
	httpClient  *http.Client
	credentials transport.Credentials

	// mu lets one request run at a time: calls share the session, and Kingdee
	// writes must not run in parallel.
	mu sync.Mutex
	// Session state lives as long as the client.
	cookies  []*http.Cookie
	loggedIn bool
	logins   int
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
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.login(ctx)
}

// LoginCount returns how often the client has logged in. More than once means
// Kingdee ended its session in between.
func (c *HTTPClient) LoginCount() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.logins
}
